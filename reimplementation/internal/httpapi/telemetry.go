package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
	"github.com/research/specter-reimplementation/internal/telemetry"
)

const maxClientTelemetryHeaderBytes = 2048

type TelemetryDeliveryStatus struct {
	Enabled         bool       `json:"enabled"`
	ConsentAnswered bool       `json:"consentAnswered"`
	RemoteEndpoint  string     `json:"remoteEndpoint"`
	ReportInterval  string     `json:"reportInterval"`
	LastAttemptAt   *time.Time `json:"lastAttemptAt,omitempty"`
	LastStatus      string     `json:"lastStatus"`
	LastError       string     `json:"lastError,omitempty"`
}

func (s *Server) syncTelemetryEnabled(ctx context.Context) bool {
	if s.store == nil {
		return s.telemetry.Enabled()
	}
	enabled, _, _, err := s.store.TelemetryPreferences(ctx)
	if err != nil {
		return s.telemetry.Enabled()
	}
	s.telemetry.SetEnabled(enabled)
	return enabled
}

func (s *Server) telemetryStatus(w http.ResponseWriter, r *http.Request) {
	enabled := s.telemetry.Enabled()
	consentAnswered := false
	if s.store != nil {
		if dbEnabled, dbAnswered, _, err := s.store.TelemetryPreferences(r.Context()); err == nil {
			enabled = dbEnabled
			consentAnswered = dbAnswered
			s.telemetry.SetEnabled(enabled)
		}
	}

	s.reportMu.Lock()
	lastAttempt := s.reportLastAttempt
	lastStatus := s.reportLastStatus
	lastErr := s.reportLastError
	s.reportMu.Unlock()

	if lastStatus == "" {
		if enabled {
			lastStatus = "scheduled"
		} else {
			lastStatus = "disabled"
		}
	}

	writeJSON(w, http.StatusOK, TelemetryDeliveryStatus{
		Enabled:         enabled,
		ConsentAnswered: consentAnswered,
		RemoteEndpoint:  s.cfg.TelemetryRemoteURL,
		ReportInterval:  s.cfg.TelemetryReportInterval.String(),
		LastAttemptAt:   lastAttempt,
		LastStatus:      lastStatus,
		LastError:       lastErr,
	})
}

func (s *Server) updateTelemetryConsent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if s.store != nil {
		if err := s.store.SetTelemetryConsent(r.Context(), body.Enabled); err != nil {
			s.internalError(w, err)
			return
		}
	}
	s.telemetry.SetEnabled(body.Enabled)
	s.reportMu.Lock()
	if !body.Enabled {
		s.reportLastStatus = "disabled"
		s.reportLastError = ""
	} else if s.reportLastStatus == "disabled" {
		s.reportLastStatus = "scheduled"
	}
	s.reportMu.Unlock()

	s.telemetryStatus(w, r)
}

func (s *Server) buildUnifiedTelemetryReport(ctx context.Context) (domain.UnifiedTelemetryReport, error) {
	now := time.Now().UTC()
	snap := s.telemetry.Snapshot()
	coreRaw, err := json.Marshal(snap)
	if err != nil {
		return domain.UnifiedTelemetryReport{}, err
	}

	serverName := "Specter Research Node"
	var sessionAudit domain.TelemetrySessionAuditSummary
	var errorDigest domain.TelemetryErrorDigest
	if s.store != nil {
		_, _, name, prefErr := s.store.TelemetryPreferences(ctx)
		if prefErr == nil && name != "" {
			serverName = name
		}
		sessionAudit, _ = s.store.SummarizeSessionAudit(ctx, 5000)
		errorDigest, _ = s.store.RecentTelemetryErrors(ctx, 24)
	}

	uptimeSeconds := int64(now.Sub(snap.StartedAt).Seconds())
	if uptimeSeconds < 0 {
		uptimeSeconds = 0
	}

	return domain.UnifiedTelemetryReport{
		Schema:      "specter-unified-telemetry-report/v1",
		GeneratedAt: now,
		Instance: map[string]any{
			"serverName":    serverName,
			"buildId":       snap.BuildID,
			"startedAt":     snap.StartedAt,
			"uptimeSeconds": uptimeSeconds,
		},
		Core:         coreRaw,
		SessionAudit: sessionAudit,
		Errors:       errorDigest,
	}, nil
}

func (s *Server) unifiedTelemetryReport(w http.ResponseWriter, r *http.Request) {
	if !s.syncTelemetryEnabled(r.Context()) {
		writeError(w, http.StatusConflict, "anonymous telemetry is currently disabled")
		return
	}
	report, err := s.buildUnifiedTelemetryReport(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) DispatchUnifiedTelemetryReport(ctx context.Context) {
	if !s.syncTelemetryEnabled(ctx) {
		s.reportMu.Lock()
		s.reportLastStatus = "disabled"
		s.reportLastError = ""
		s.reportMu.Unlock()
		return
	}
	if strings.TrimSpace(s.cfg.TelemetryRemoteURL) == "" {
		return
	}

	report, err := s.buildUnifiedTelemetryReport(ctx)
	now := time.Now().UTC()
	if err != nil {
		s.reportMu.Lock()
		s.reportLastAttempt = &now
		s.reportLastStatus = "build_failed"
		s.reportLastError = err.Error()
		s.reportMu.Unlock()
		return
	}

	payload, err := json.Marshal(report)
	if err != nil {
		return
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.cfg.TelemetryRemoteURL, bytes.NewReader(payload))
	if err != nil {
		s.reportMu.Lock()
		s.reportLastAttempt = &now
		s.reportLastStatus = "failed"
		s.reportLastError = err.Error()
		s.reportMu.Unlock()
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "specter-telemetry-reporter/1.0")

	resp, err := http.DefaultClient.Do(req)
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	s.reportLastAttempt = &now
	if err != nil {
		s.reportLastStatus = "failed"
		s.reportLastError = err.Error()
		if s.log != nil {
			s.log.Warn("remote telemetry report delivery failed", "endpoint", s.cfg.TelemetryRemoteURL, "error", err)
		}
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.reportLastStatus = "failed"
		s.reportLastError = fmt.Sprintf("remote endpoint returned HTTP %d", resp.StatusCode)
		if s.log != nil {
			s.log.Warn("remote telemetry endpoint rejected report", "endpoint", s.cfg.TelemetryRemoteURL, "status", resp.StatusCode)
		}
		return
	}

	s.reportLastStatus = "sent"
	s.reportLastError = ""
}

func (s *Server) dispatchTelemetryNow(w http.ResponseWriter, r *http.Request) {
	s.DispatchUnifiedTelemetryReport(r.Context())
	s.telemetryStatus(w, r)
}

func (s *Server) coreTelemetry(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("snapshots"))
	if limit <= 0 {
		limit = 10
	}
	var snapshots []domain.TelemetrySnapshotRecord
	var beaconReports []domain.BeaconTelemetryRecord
	if s.store != nil {
		snapshots, _ = s.store.TelemetrySnapshots(r.Context(), limit)
		beaconReports, _ = s.store.LatestBeaconTelemetry(r.Context())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":       s.syncTelemetryEnabled(r.Context()),
		"live":          s.telemetry.Snapshot(),
		"beaconReports": beaconReports,
		"snapshots":     snapshots,
	})
}

func (s *Server) flushCoreTelemetrySnapshot(w http.ResponseWriter, r *http.Request) {
	if !s.syncTelemetryEnabled(r.Context()) {
		writeError(w, http.StatusConflict, "anonymous telemetry is currently disabled")
		return
	}
	snapshot := s.telemetry.Snapshot()
	raw, err := json.Marshal(snapshot)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if s.store != nil {
		if err := s.store.SaveTelemetrySnapshot(r.Context(), snapshot.BuildID, raw); err != nil {
			s.internalError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusCreated, snapshot)
}

func (s *Server) exportLabTelemetry(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 5000
	}
	file, err := s.store.ExportLabTelemetry(r.Context(), limit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, file)
}

func (s *Server) ingestBeaconTelemetry(ctx context.Context, agentID string, sequence uint64, rawHeader string) {
	if !s.telemetry.Enabled() {
		return
	}
	rawHeader = strings.TrimSpace(rawHeader)
	if rawHeader == "" || len(rawHeader) > maxClientTelemetryHeaderBytes {
		if len(rawHeader) > maxClientTelemetryHeaderBytes {
			s.telemetry.RecordGatewayReject("client_telemetry_too_large")
		}
		return
	}
	var metrics telemetry.BeaconClientMetrics
	dec := json.NewDecoder(bytes.NewReader([]byte(rawHeader)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&metrics); err != nil {
		s.telemetry.RecordGatewayReject("client_telemetry_malformed")
		return
	}
	s.telemetry.RecordBeaconReport(agentID, sequence, metrics)
	if s.store != nil {
		if encoded, err := json.Marshal(metrics); err == nil {
			_ = s.store.SaveBeaconTelemetry(ctx, agentID, sequence, encoded)
		}
	}
}

func (s *Server) emitCoreTelemetryAlert(ctx context.Context, identifier, source, message, details string) {
	if s.store == nil || s.hub == nil || !s.telemetry.Enabled() {
		return
	}
	now := time.Now().UTC()
	s.alertMu.Lock()
	if last, ok := s.alertLast[identifier]; ok && now.Sub(last) < 30*time.Second {
		s.alertMu.Unlock()
		return
	}
	s.alertLast[identifier] = now
	s.alertMu.Unlock()

	event, err := s.store.AddEvent(ctx, domain.Event{
		Identifier: identifier,
		Timestamp:  now,
		Type:       "CoreTelemetryAlert",
		Source:     source,
		Outcome:    "Warning",
		System:     "gateway",
		Message:    message,
		Details:    details,
	})
	if err == nil {
		s.hub.Publish(event)
	}
}

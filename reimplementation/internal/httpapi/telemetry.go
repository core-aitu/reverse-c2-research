package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
	"github.com/research/specter-reimplementation/internal/telemetry"
)

const maxClientTelemetryHeaderBytes = 2048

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
		"live":          s.telemetry.Snapshot(),
		"beaconReports": beaconReports,
		"snapshots":     snapshots,
	})
}

func (s *Server) flushCoreTelemetrySnapshot(w http.ResponseWriter, r *http.Request) {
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
	if s.store == nil || s.hub == nil {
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

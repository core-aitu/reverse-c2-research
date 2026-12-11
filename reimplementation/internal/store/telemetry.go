package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
)

func (s *Store) SaveTelemetrySnapshot(ctx context.Context, buildID string, payload json.RawMessage) error {
	if buildID == "" {
		buildID = "unknown"
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO app_telemetry_snapshots(build_id, recorded_at, payload) VALUES($1, now(), $2)`,
		buildID, payload,
	)
	return err
}

func (s *Store) TelemetrySnapshots(ctx context.Context, limit int) ([]domain.TelemetrySnapshotRecord, error) {
	if limit < 1 || limit > 200 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, build_id, recorded_at, payload
		 FROM app_telemetry_snapshots
		 ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := []domain.TelemetrySnapshotRecord{}
	for rows.Next() {
		var rec domain.TelemetrySnapshotRecord
		if err := rows.Scan(&rec.ID, &rec.BuildID, &rec.RecordedAt, &rec.Payload); err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (s *Store) SaveBeaconTelemetry(ctx context.Context, agentID string, sequence uint64, metrics json.RawMessage) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO app_telemetry_beacon_reports(agent_id, sequence, reported_at, metrics)
		 VALUES($1, $2, now(), $3)
		 ON CONFLICT (agent_id) DO UPDATE SET
		     sequence = EXCLUDED.sequence,
		     reported_at = EXCLUDED.reported_at,
		     metrics = EXCLUDED.metrics
		 WHERE app_telemetry_beacon_reports.sequence <= EXCLUDED.sequence`,
		agentID, sequence, metrics,
	)
	return err
}

func (s *Store) LatestBeaconTelemetry(ctx context.Context) ([]domain.BeaconTelemetryRecord, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT agent_id, sequence, reported_at, metrics
		 FROM app_telemetry_beacon_reports
		 ORDER BY reported_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := []domain.BeaconTelemetryRecord{}
	for rows.Next() {
		var rec domain.BeaconTelemetryRecord
		if err := rows.Scan(&rec.AgentID, &rec.Sequence, &rec.ReportedAt, &rec.Metrics); err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (s *Store) ExportLabTelemetry(ctx context.Context, limit int) (domain.LabTelemetryFile, error) {
	if limit < 1 || limit > 20000 {
		limit = 5000
	}

	identities, err := s.AgentIdentities(ctx)
	if err != nil {
		return domain.LabTelemetryFile{}, err
	}

	events := make([]domain.LabTelemetryEvent, 0, len(identities)*2)
	seenIDs := map[string]bool{}
	addUnique := func(rawID, sessionID string, at time.Time, kind string) {
		if len(events) >= limit || at.IsZero() {
			return
		}
		baseID := sanitizeLabID(rawID, "evt")
		id := baseID
		for suffix := 1; seenIDs[id]; suffix++ {
			id = sanitizeLabID(fmt.Sprintf("%s_%d", baseID, suffix), "evt")
		}
		seenIDs[id] = true
		events = append(events, domain.LabTelemetryEvent{
			ID:      id,
			Session: sanitizeLabID(sessionID, "session"),
			At:      at.UTC(),
			Kind:    kind,
		})
	}

	for _, identity := range identities {
		addUnique("open_"+identity.ID, identity.ID, identity.FirstSeen, "opened")
		if identity.TerminatedAt != nil {
			addUnique("close_"+identity.ID, identity.ID, *identity.TerminatedAt, "closed")
		}
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, identifier, timestamp, type
		 FROM event
		 WHERE type IN ('AgentCheckin', 'AgentTaskResult')
		 ORDER BY id ASC LIMIT $1`, limit)
	if err != nil {
		return domain.LabTelemetryFile{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var eventID int64
		var identifier, eventType string
		var ts time.Time
		if err := rows.Scan(&eventID, &identifier, &ts, &eventType); err != nil {
			return domain.LabTelemetryFile{}, err
		}
		if strings.TrimSpace(identifier) == "" {
			continue
		}
		addUnique(fmt.Sprintf("obs_%d", eventID), identifier, ts, "observed")
	}
	if err := rows.Err(); err != nil {
		return domain.LabTelemetryFile{}, err
	}

	sort.SliceStable(events, func(i, j int) bool {
		return events[i].At.Before(events[j].At)
	})

	return domain.LabTelemetryFile{
		Schema: "lab-telemetry/v1",
		Events: events,
	}, nil
}

func sanitizeLabID(raw, fallback string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
		if b.Len() >= 80 {
			break
		}
	}
	if b.Len() == 0 {
		return fallback
	}
	return b.String()
}

func (s *Store) TelemetryPreferences(ctx context.Context) (enabled bool, consentAnswered bool, serverName string, err error) {
	rows, err := s.pool.Query(ctx,
		`SELECT key, value FROM app_settings WHERE key IN ('telemetry.enabled', 'telemetry.consentAnswered', 'server.name')`)
	if err != nil {
		return false, false, "", err
	}
	defer rows.Close()

	serverName = "Specter Research Node"
	for rows.Next() {
		var k, v string
		if scanErr := rows.Scan(&k, &v); scanErr != nil {
			return false, false, "", scanErr
		}
		switch k {
		case "telemetry.enabled":
			enabled = strings.EqualFold(strings.TrimSpace(v), "true")
		case "telemetry.consentAnswered":
			consentAnswered = strings.EqualFold(strings.TrimSpace(v), "true")
		case "server.name":
			if strings.TrimSpace(v) != "" {
				serverName = strings.TrimSpace(v)
			}
		}
	}
	return enabled, consentAnswered, serverName, rows.Err()
}

func (s *Store) SetTelemetryConsent(ctx context.Context, enabled bool) error {
	val := "false"
	if enabled {
		val = "true"
	}
	return s.PutSettings(ctx, []domain.Setting{
		{Key: "telemetry.enabled", Value: val},
		{Key: "telemetry.consentAnswered", Value: "true"},
	})
}

func (s *Store) SummarizeSessionAudit(ctx context.Context, limit int) (domain.TelemetrySessionAuditSummary, error) {
	file, err := s.ExportLabTelemetry(ctx, limit)
	if err != nil {
		return domain.TelemetrySessionAuditSummary{}, err
	}
	sort.SliceStable(file.Events, func(i, j int) bool {
		return file.Events[i].At.Before(file.Events[j].At)
	})
	summary := domain.TelemetrySessionAuditSummary{
		Schema:     "lab-telemetry-audit/v1",
		EventCount: len(file.Events),
		Sessions:   []domain.TelemetrySessionSummary{},
		Issues:     []domain.TelemetryAuditIssue{},
	}
	bySession := make(map[string]*domain.TelemetrySessionSummary)
	for _, e := range file.Events {
		sess := bySession[e.Session]
		if sess == nil {
			sess = &domain.TelemetrySessionSummary{
				Session:    e.Session,
				State:      "unknown",
				FirstEvent: e.At,
			}
			bySession[e.Session] = sess
		}
		sess.LastEvent = e.At
		var problem string
		switch e.Kind {
		case "opened":
			if sess.State != "unknown" {
				problem = "unexpected_open"
			} else {
				sess.State = "open"
			}
		case "observed":
			sess.Observations++
			if sess.State != "open" {
				problem = "observation_outside_open_session"
			} else {
				sess.ValidObservations++
			}
		case "closed":
			if sess.State != "open" {
				problem = "unexpected_close"
			} else {
				sess.State = "closed"
			}
		}
		if problem != "" {
			summary.Issues = append(summary.Issues, domain.TelemetryAuditIssue{
				EventID: e.ID,
				Session: e.Session,
				Code:    problem,
			})
		}
	}
	for _, sess := range bySession {
		summary.Sessions = append(summary.Sessions, *sess)
	}
	sort.Slice(summary.Sessions, func(i, j int) bool {
		return summary.Sessions[i].Session < summary.Sessions[j].Session
	})
	return summary, nil
}

func (s *Store) RecentTelemetryErrors(ctx context.Context, hours int) (domain.TelemetryErrorDigest, error) {
	if hours <= 0 {
		hours = 24
	}
	digest := domain.TelemetryErrorDigest{
		WindowHours: hours,
		ByType:      map[string]int{},
		ByOutcome:   map[string]int{},
		RecentCodes: []string{},
	}
	rows, err := s.pool.Query(ctx,
		`SELECT type, outcome
		 FROM event
		 WHERE outcome <> 'Success'
		   AND timestamp >= now() - make_interval(hours => $1)
		 ORDER BY id DESC LIMIT 200`, hours)
	if err != nil {
		return digest, err
	}
	defer rows.Close()

	seenCodes := map[string]bool{}
	for rows.Next() {
		var eventType, outcome string
		if scanErr := rows.Scan(&eventType, &outcome); scanErr != nil {
			return digest, scanErr
		}
		digest.TotalErrors++
		digest.ByType[eventType]++
		digest.ByOutcome[outcome]++
		code := eventType + ":" + outcome
		if !seenCodes[code] && len(digest.RecentCodes) < 10 {
			seenCodes[code] = true
			digest.RecentCodes = append(digest.RecentCodes, code)
		}
	}
	return digest, rows.Err()
}

package domain

import (
	"encoding/json"
	"time"
)

type TelemetrySnapshotRecord struct {
	ID         int64           `json:"id"`
	BuildID    string          `json:"buildId"`
	RecordedAt time.Time       `json:"recordedAt"`
	Payload    json.RawMessage `json:"payload"`
}

type BeaconTelemetryRecord struct {
	AgentID    string          `json:"agentId"`
	Sequence   uint64          `json:"sequence"`
	ReportedAt time.Time       `json:"reportedAt"`
	Metrics    json.RawMessage `json:"metrics"`
}

type LabTelemetryEvent struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
}

type LabTelemetryFile struct {
	Schema string              `json:"schema"`
	Events []LabTelemetryEvent `json:"events"`
}

type TelemetrySessionSummary struct {
	Session           string    `json:"session"`
	State             string    `json:"state"`
	FirstEvent        time.Time `json:"firstEvent"`
	LastEvent         time.Time `json:"lastEvent"`
	Observations      int       `json:"observations"`
	ValidObservations int       `json:"validObservations"`
}

type TelemetryAuditIssue struct {
	EventID string `json:"eventId"`
	Session string `json:"session"`
	Code    string `json:"code"`
}

type TelemetrySessionAuditSummary struct {
	Schema     string                    `json:"schema"`
	EventCount int                       `json:"eventCount"`
	Sessions   []TelemetrySessionSummary `json:"sessions"`
	Issues     []TelemetryAuditIssue     `json:"issues"`
}

type TelemetryErrorDigest struct {
	WindowHours int               `json:"windowHours"`
	TotalErrors int               `json:"totalErrors"`
	ByType      map[string]int    `json:"byType"`
	ByOutcome   map[string]int    `json:"byOutcome"`
	RecentCodes []string          `json:"recentCodes"`
}

type UnifiedTelemetryReport struct {
	Schema       string                       `json:"schema"`
	GeneratedAt  time.Time                    `json:"generatedAt"`
	Instance     map[string]any               `json:"instance"`
	Core         json.RawMessage              `json:"core"`
	SessionAudit TelemetrySessionAuditSummary `json:"sessionAudit"`
	Errors       TelemetryErrorDigest         `json:"errors"`
}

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

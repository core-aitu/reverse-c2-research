package domain

import (
	"encoding/json"
	"time"
)

const ImplantTargetWindowsAMD64EXE = "windows-amd64-exe"

type ImplantProfile struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	ListenerPrefix     string     `json:"listenerPrefix"`
	CallbackIntervalMS int64      `json:"callbackIntervalMs"`
	JitterMS           int64      `json:"jitterMs"`
	ExpiresAt          *time.Time `json:"expiresAt"`
	CreatedBy          string     `json:"createdBy"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	DeletedAt          *time.Time `json:"-"`
	BuildCount         int        `json:"buildCount"`
	LastBuiltAt        *time.Time `json:"lastBuiltAt"`
}

type ImplantBuild struct {
	ID              string          `json:"id"`
	ImplantID       string          `json:"implantId"`
	ReleaseID       string          `json:"-"`
	Target          string          `json:"target"`
	Status          string          `json:"status"`
	AgentID         string          `json:"agentId,omitempty"`
	ObjectID        string          `json:"-"`
	TemplateSHA256  string          `json:"templateSha256,omitempty"`
	ConfigSHA256    string          `json:"configSha256,omitempty"`
	OutputSHA256    string          `json:"outputSha256,omitempty"`
	OutputSize      int64           `json:"outputSize"`
	ProfileSnapshot json.RawMessage `json:"profileSnapshot"`
	Manifest        json.RawMessage `json:"manifest"`
	Error           string          `json:"error,omitempty"`
	CreatedBy       string          `json:"createdBy"`
	CreatedAt       time.Time       `json:"createdAt"`
	CompletedAt     *time.Time      `json:"completedAt,omitempty"`
}

type ImplantTemplateView struct {
	Version string `json:"version"`
	Target  string `json:"target"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Ready   bool   `json:"ready"`
}

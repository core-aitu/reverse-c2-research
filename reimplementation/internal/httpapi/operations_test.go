package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/research/specter-reimplementation/internal/gateway"
)

func TestNewShellTaskUsesCommandEnvelope(t *testing.T) {
	task, err := newShellTask("agent-1", "powershell", "Write-Output ready", strings.Repeat("x", 200), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if task.Version != gateway.CommandTaskEnvelopeVersion || task.Kind != "shell" {
		t.Fatalf("unexpected envelope: version=%d kind=%s", task.Version, task.Kind)
	}
	if len(task.IdempotencyKey) > 128 {
		t.Fatalf("idempotency key length=%d", len(task.IdempotencyKey))
	}
	var payload map[string]string
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["interpreter"] != "powershell" || payload["command"] != "Write-Output ready" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

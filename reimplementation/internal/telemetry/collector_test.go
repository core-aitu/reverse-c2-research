package telemetry

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCollectorGatewayAndListenerMetrics(t *testing.T) {
	c := New()
	if c.BuildID() == "" {
		t.Fatal("expected non-empty build ID")
	}

	c.RecordGatewayOp("checkin", 5*time.Millisecond, "")
	c.RecordGatewayOp("checkin", 45*time.Millisecond, "replayed_sequence")
	c.RecordGatewayOp("enroll", 250*time.Millisecond, "")
	c.RecordGatewayOp("enroll", 1500*time.Millisecond, "invalid_enrollment_token")
	c.RecordGatewayReject("invalid_signature")
	c.RecordGatewayReject("invalid_signature")

	c.RecordListenerReconcile(2, "")
	c.RecordListenerReconcile(2, "port_bind_failed")
	c.RecordListenerTLS("")
	c.RecordListenerTLS("tls_cert_material_missing")
	c.RecordListenerStop(true)

	c.RecordBeaconReport("agent-1", 42, BeaconClientMetrics{
		CheckinSucceeded:  10,
		CheckinFailed:     1,
		TasksExecuted:     3,
		PendingQueueDepth: 0,
		ClockOffsetMS:     120,
		LastLatencyMS:     14,
		LastErrorCode:     "transport_error",
		Errors:            map[string]uint64{"transport_error": 1},
	})

	snap := c.Snapshot()
	if snap.Schema != "core-runtime-telemetry/v1" {
		t.Fatalf("unexpected schema: %s", snap.Schema)
	}

	checkin := snap.Gateway.Operations["checkin"]
	if checkin == nil || checkin.Succeeded != 1 || checkin.Failed != 1 {
		t.Fatalf("unexpected checkin metrics: %+v", checkin)
	}
	if checkin.DurationBuckets["lt_10_ms"] != 1 || checkin.DurationBuckets["10_to_99_ms"] != 1 {
		t.Fatalf("unexpected checkin duration buckets: %+v", checkin.DurationBuckets)
	}
	if checkin.Errors["replayed_sequence"] != 1 {
		t.Fatalf("expected replayed_sequence error counter, got %+v", checkin.Errors)
	}

	if snap.Gateway.Rejections["invalid_signature"] != 2 {
		t.Fatalf("expected 2 invalid_signature rejections, got %d", snap.Gateway.Rejections["invalid_signature"])
	}

	if snap.Listener.ActivePorts != 2 || snap.Listener.ReconcileSucceeded != 1 || snap.Listener.ReconcileFailed != 1 {
		t.Fatalf("unexpected listener reconcile metrics: %+v", snap.Listener)
	}
	if snap.Listener.TLSHelloSucceeded != 1 || snap.Listener.TLSHelloFailed != 1 || snap.Listener.UnexpectedStops != 1 {
		t.Fatalf("unexpected listener TLS/stop metrics: %+v", snap.Listener)
	}

	beacon, ok := snap.Beacons["agent-1"]
	if !ok || beacon.Sequence != 42 || beacon.Metrics.CheckinSucceeded != 10 {
		t.Fatalf("unexpected beacon summary: %+v", beacon)
	}

	// Mutating snapshot maps must not mutate internal collector state.
	snap.Gateway.Rejections["invalid_signature"] = 999
	beacon.Metrics.Errors["transport_error"] = 999
	fresh := c.Snapshot()
	if fresh.Gateway.Rejections["invalid_signature"] != 2 {
		t.Fatal("snapshot leaked internal rejections map")
	}
	if fresh.Beacons["agent-1"].Metrics.Errors["transport_error"] != 1 {
		t.Fatal("snapshot leaked internal beacon error map")
	}

	if _, err := json.Marshal(fresh); err != nil {
		t.Fatalf("snapshot JSON marshal failed: %v", err)
	}
}

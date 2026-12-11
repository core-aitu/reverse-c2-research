package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sync"
	"time"
)

type OperationMetrics struct {
	Succeeded       uint64            `json:"succeeded"`
	Failed          uint64            `json:"failed"`
	Errors          map[string]uint64 `json:"errors"`
	DurationBuckets map[string]uint64 `json:"durationBuckets"`
}

type GatewayMetrics struct {
	Operations map[string]*OperationMetrics `json:"operations"`
	Rejections map[string]uint64            `json:"rejections"`
}

type ListenerMetrics struct {
	ActivePorts        int               `json:"activePorts"`
	ReconcileSucceeded uint64            `json:"reconcileSucceeded"`
	ReconcileFailed    uint64            `json:"reconcileFailed"`
	TLSHelloSucceeded  uint64            `json:"tlsHelloSucceeded"`
	TLSHelloFailed     uint64            `json:"tlsHelloFailed"`
	UnexpectedStops    uint64            `json:"unexpectedStops"`
	Errors             map[string]uint64 `json:"errors"`
	LastReconcileAt    *time.Time        `json:"lastReconcileAt,omitempty"`
}

type BeaconClientMetrics struct {
	CheckinSucceeded  uint64            `json:"checkinSucceeded"`
	CheckinFailed     uint64            `json:"checkinFailed"`
	EnrollFailed      uint64            `json:"enrollFailed"`
	RotateFailed      uint64            `json:"rotateFailed"`
	TasksExecuted     uint64            `json:"tasksExecuted"`
	TasksFailed       uint64            `json:"tasksFailed"`
	PendingQueueDepth int               `json:"pendingQueueDepth"`
	ClockOffsetMS     int64             `json:"clockOffsetMs"`
	LastLatencyMS     int64             `json:"lastLatencyMs"`
	LastErrorCode     string            `json:"lastErrorCode,omitempty"`
	Errors            map[string]uint64 `json:"errors"`
}

type BeaconLiveSummary struct {
	AgentID    string              `json:"agentId"`
	Sequence   uint64              `json:"sequence"`
	ObservedAt time.Time           `json:"observedAt"`
	Metrics    BeaconClientMetrics `json:"metrics"`
}

type CoreSnapshot struct {
	Schema      string                       `json:"schema"`
	BuildID     string                       `json:"buildId"`
	StartedAt   time.Time                    `json:"startedAt"`
	CollectedAt time.Time                    `json:"collectedAt"`
	Gateway     GatewayMetrics               `json:"gateway"`
	Listener    ListenerMetrics              `json:"listener"`
	Beacons     map[string]BeaconLiveSummary `json:"beacons"`
}

type Collector struct {
	mu         sync.RWMutex
	enabled    bool
	buildID    string
	startedAt  time.Time
	gatewayOps map[string]*OperationMetrics
	rejections map[string]uint64
	listener   ListenerMetrics
	beacons    map[string]BeaconLiveSummary
}

func New() *Collector {
	return &Collector{
		enabled:    true,
		buildID:    executableBuildID(),
		startedAt:  time.Now().UTC(),
		gatewayOps: map[string]*OperationMetrics{},
		rejections: map[string]uint64{},
		listener: ListenerMetrics{
			Errors: map[string]uint64{},
		},
		beacons: map[string]BeaconLiveSummary{},
	}
}

func (c *Collector) SetEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled = enabled
	if !enabled {
		c.gatewayOps = map[string]*OperationMetrics{}
		c.rejections = map[string]uint64{}
		c.listener = ListenerMetrics{Errors: map[string]uint64{}}
		c.beacons = map[string]BeaconLiveSummary{}
	}
}

func (c *Collector) Enabled() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.enabled
}

func (c *Collector) BuildID() string {
	if c == nil {
		return "unknown"
	}
	return c.buildID
}

func (c *Collector) RecordGatewayOp(operation string, elapsed time.Duration, errorCode string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled {
		return
	}
	op := c.gatewayOps[operation]
	if op == nil {
		op = &OperationMetrics{
			Errors:          map[string]uint64{},
			DurationBuckets: map[string]uint64{},
		}
		c.gatewayOps[operation] = op
	}
	op.DurationBuckets[durationBucket(elapsed)]++
	if errorCode != "" {
		op.Failed++
		op.Errors[errorCode]++
	} else {
		op.Succeeded++
	}
}

func (c *Collector) RecordGatewayReject(reason string) {
	if c == nil || reason == "" {
		return
	}
	c.mu.Lock()
	if !c.enabled {
		c.mu.Unlock()
		return
	}
	c.rejections[reason]++
	c.mu.Unlock()
}

func (c *Collector) RecordListenerReconcile(activePorts int, errorCode string) {
	if c == nil {
		return
	}
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled {
		return
	}
	c.listener.ActivePorts = activePorts
	c.listener.LastReconcileAt = &now
	if errorCode != "" {
		c.listener.ReconcileFailed++
		c.listener.Errors[errorCode]++
	} else {
		c.listener.ReconcileSucceeded++
	}
}

func (c *Collector) RecordListenerTLS(errorCode string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled {
		return
	}
	if errorCode != "" {
		c.listener.TLSHelloFailed++
		c.listener.Errors[errorCode]++
	} else {
		c.listener.TLSHelloSucceeded++
	}
}

func (c *Collector) RecordListenerStop(unexpected bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.enabled {
		c.mu.Unlock()
		return
	}
	if unexpected {
		c.listener.UnexpectedStops++
		c.listener.Errors["listener_unexpected_stop"]++
	}
	c.mu.Unlock()
}

func (c *Collector) RecordBeaconReport(agentID string, sequence uint64, metrics BeaconClientMetrics) {
	if c == nil || agentID == "" {
		return
	}
	copiedErrors := make(map[string]uint64, len(metrics.Errors))
	for k, v := range metrics.Errors {
		copiedErrors[k] = v
	}
	metrics.Errors = copiedErrors

	c.mu.Lock()
	if !c.enabled {
		c.mu.Unlock()
		return
	}
	c.beacons[agentID] = BeaconLiveSummary{
		AgentID:    agentID,
		Sequence:   sequence,
		ObservedAt: time.Now().UTC(),
		Metrics:    metrics,
	}
	c.mu.Unlock()
}

func (c *Collector) Snapshot() CoreSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()

	ops := make(map[string]*OperationMetrics, len(c.gatewayOps))
	for name, src := range c.gatewayOps {
		dst := &OperationMetrics{
			Succeeded:       src.Succeeded,
			Failed:          src.Failed,
			Errors:          make(map[string]uint64, len(src.Errors)),
			DurationBuckets: make(map[string]uint64, len(src.DurationBuckets)),
		}
		for k, v := range src.Errors {
			dst.Errors[k] = v
		}
		for k, v := range src.DurationBuckets {
			dst.DurationBuckets[k] = v
		}
		ops[name] = dst
	}

	rejections := make(map[string]uint64, len(c.rejections))
	for k, v := range c.rejections {
		rejections[k] = v
	}

	listenerErrors := make(map[string]uint64, len(c.listener.Errors))
	for k, v := range c.listener.Errors {
		listenerErrors[k] = v
	}
	listenerCopy := c.listener
	listenerCopy.Errors = listenerErrors

	beacons := make(map[string]BeaconLiveSummary, len(c.beacons))
	for id, summary := range c.beacons {
		errCopy := make(map[string]uint64, len(summary.Metrics.Errors))
		for k, v := range summary.Metrics.Errors {
			errCopy[k] = v
		}
		summary.Metrics.Errors = errCopy
		beacons[id] = summary
	}

	return CoreSnapshot{
		Schema:      "core-runtime-telemetry/v1",
		BuildID:     c.buildID,
		StartedAt:   c.startedAt,
		CollectedAt: time.Now().UTC(),
		Gateway: GatewayMetrics{
			Operations: ops,
			Rejections: rejections,
		},
		Listener: listenerCopy,
		Beacons:  beacons,
	}
}

func durationBucket(elapsed time.Duration) string {
	switch {
	case elapsed < 10*time.Millisecond:
		return "lt_10_ms"
	case elapsed < 100*time.Millisecond:
		return "10_to_99_ms"
	case elapsed < time.Second:
		return "100_to_999_ms"
	default:
		return "gte_1000_ms"
	}
}

func executableBuildID() string {
	path, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	f, err := os.Open(path)
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(sum.Sum(nil))
}

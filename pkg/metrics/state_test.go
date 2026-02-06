package metrics

import (
	"testing"
)

func TestNewStateBuilder(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	if sb.cpuBuckets != 5 {
		t.Errorf("Expected 5 CPU buckets, got %d", sb.cpuBuckets)
	}
	if sb.memoryBuckets != 5 {
		t.Errorf("Expected 5 memory buckets, got %d", sb.memoryBuckets)
	}
	if sb.restartBuckets != 4 {
		t.Errorf("Expected 4 restart buckets, got %d", sb.restartBuckets)
	}
}

func TestDiscretize(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	tests := []struct {
		value    float64
		buckets  int
		expected int
	}{
		{0.0, 5, 0},
		{0.19, 5, 0},
		{0.2, 5, 1},
		{0.5, 5, 2},
		{0.8, 5, 4},
		{1.0, 5, 4}, // Should clamp to max bucket
		{1.5, 5, 4}, // Should clamp values > 1
	}

	for _, tt := range tests {
		result := sb.discretize(tt.value, tt.buckets)
		if result != tt.expected {
			t.Errorf("discretize(%f, %d) = %d, expected %d", tt.value, tt.buckets, result, tt.expected)
		}
	}
}

func TestBuildStateEmpty(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)
	state := sb.BuildState([]PodMetrics{})

	if state.HealthStatus != 2 {
		t.Errorf("Empty pods should be unhealthy, got %d", state.HealthStatus)
	}
}

func TestBuildStateHealthy(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	pods := []PodMetrics{
		{
			PodName:      "pod-1",
			CPUUsage:     0.05, // 10% of max
			MemoryUsage:  50 * 1024 * 1024, // 50MB
			RestartCount: 0,
			Phase:        "Running",
		},
		{
			PodName:      "pod-2",
			CPUUsage:     0.05,
			MemoryUsage:  50 * 1024 * 1024,
			RestartCount: 0,
			Phase:        "Running",
		},
	}

	state := sb.BuildState(pods)

	if state.HealthStatus != 0 {
		t.Errorf("Expected healthy status (0), got %d", state.HealthStatus)
	}
	if state.CPUBucket != 0 {
		t.Errorf("Expected low CPU bucket (0), got %d", state.CPUBucket)
	}
	if state.RestartBucket != 0 {
		t.Errorf("Expected no restarts bucket (0), got %d", state.RestartBucket)
	}
}

func TestBuildStateDegraded(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	pods := []PodMetrics{
		{
			PodName:      "pod-1",
			CPUUsage:     0.1,
			MemoryUsage:  100 * 1024 * 1024,
			RestartCount: 3, // Has restarts
			Phase:        "Running",
		},
	}

	state := sb.BuildState(pods)

	if state.HealthStatus != 1 {
		t.Errorf("Expected degraded status (1), got %d", state.HealthStatus)
	}
}

func TestBuildStateUnhealthy(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	pods := []PodMetrics{
		{PodName: "pod-1", Phase: "Failed"},
		{PodName: "pod-2", Phase: "Failed"},
		{PodName: "pod-3", Phase: "Running"},
	}

	state := sb.BuildState(pods)

	if state.HealthStatus != 2 {
		t.Errorf("Expected unhealthy status (2) when >50%% pods not running, got %d", state.HealthStatus)
	}
}

func TestStateToIndex(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	state1 := State{CPUBucket: 0, MemoryBucket: 0, RestartBucket: 0, HealthStatus: 0}
	state2 := State{CPUBucket: 0, MemoryBucket: 0, RestartBucket: 0, HealthStatus: 1}
	state3 := State{CPUBucket: 1, MemoryBucket: 0, RestartBucket: 0, HealthStatus: 0}

	idx1 := sb.StateToIndex(state1)
	idx2 := sb.StateToIndex(state2)
	idx3 := sb.StateToIndex(state3)

	// All indices should be unique
	if idx1 == idx2 || idx1 == idx3 || idx2 == idx3 {
		t.Errorf("State indices should be unique: %d, %d, %d", idx1, idx2, idx3)
	}

	// Index should be within bounds
	maxIdx := sb.TotalStates()
	if idx1 >= maxIdx || idx2 >= maxIdx || idx3 >= maxIdx {
		t.Errorf("Indices should be < %d, got %d, %d, %d", maxIdx, idx1, idx2, idx3)
	}
}

func TestTotalStates(t *testing.T) {
	sb := NewStateBuilder(5, 5, 4)

	expected := 5 * 5 * 4 * 3 // cpu * memory * restarts * health
	if sb.TotalStates() != expected {
		t.Errorf("Expected %d total states, got %d", expected, sb.TotalStates())
	}
}

func TestStateString(t *testing.T) {
	state := State{CPUBucket: 0, MemoryBucket: 2, RestartBucket: 1, HealthStatus: 1}
	str := state.String()

	if str == "" {
		t.Error("State string should not be empty")
	}

	// Check it contains expected labels
	if !contains(str, "very_low") || !contains(str, "medium") || !contains(str, "degraded") {
		t.Errorf("State string missing expected labels: %s", str)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && (s[:len(substr)] == substr || contains(s[1:], substr)))
}

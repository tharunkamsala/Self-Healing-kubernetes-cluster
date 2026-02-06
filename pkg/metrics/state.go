package metrics

import (
	"fmt"
	"math"
)

// State represents the discretized state for the RL agent
type State struct {
	CPUBucket     int // 0-4: very low, low, medium, high, critical
	MemoryBucket  int // 0-4: very low, low, medium, high, critical
	RestartBucket int // 0-3: none, few, moderate, many
	HealthStatus  int // 0: healthy, 1: degraded, 2: unhealthy
}

// StateBuilder converts raw metrics into discretized states
type StateBuilder struct {
	cpuBuckets     int
	memoryBuckets  int
	restartBuckets int

	// Normalization thresholds
	maxCPU        float64 // 1.0 = 1 core
	maxMemory     float64 // 512MB in bytes
	maxRestarts   int
}

// NewStateBuilder creates a new state builder with default thresholds
func NewStateBuilder(cpuBuckets, memoryBuckets, restartBuckets int) *StateBuilder {
	return &StateBuilder{
		cpuBuckets:     cpuBuckets,
		memoryBuckets:  memoryBuckets,
		restartBuckets: restartBuckets,
		maxCPU:         0.5,                // 500m CPU
		maxMemory:      512 * 1024 * 1024,  // 512MB
		maxRestarts:    10,
	}
}

// BuildState converts pod metrics into a discretized state
// IMPROVED: Better health detection using actual metrics, not just pod phase
func (sb *StateBuilder) BuildState(metrics []PodMetrics) State {
	if len(metrics) == 0 {
		return State{
			CPUBucket:     0,
			MemoryBucket:  0,
			RestartBucket: 0,
			HealthStatus:  2, // Unhealthy - no pods
		}
	}

	// Aggregate metrics across all pods
	var totalCPU, totalMemory float64
	var totalRestarts int
	var runningCount int
	var hasMetrics int

	for _, m := range metrics {
		totalCPU += m.CPUUsage
		totalMemory += m.MemoryUsage
		totalRestarts += m.RestartCount
		
		// IMPROVED: Consider pod as "running" if:
		// 1. Phase is explicitly "Running", OR
		// 2. Phase is unknown but we have CPU/memory metrics (means container is running)
		if m.Phase == "Running" || m.Phase == "" {
			// If we have any metrics, the pod is alive
			if m.CPUUsage > 0 || m.MemoryUsage > 0 {
				hasMetrics++
			}
			runningCount++
		}
	}

	// Average metrics
	avgCPU := totalCPU / float64(len(metrics))
	avgMemory := totalMemory / float64(len(metrics))
	avgRestarts := float64(totalRestarts) / float64(len(metrics))

	// Discretize
	cpuBucket := sb.discretize(avgCPU/sb.maxCPU, sb.cpuBuckets)
	memBucket := sb.discretize(avgMemory/sb.maxMemory, sb.memoryBuckets)
	restartBucket := sb.discretize(avgRestarts/float64(sb.maxRestarts), sb.restartBuckets)

	// IMPROVED: Better health detection logic
	healthStatus := sb.calculateHealthStatus(
		len(metrics),
		runningCount,
		hasMetrics,
		avgCPU,
		avgMemory,
		avgRestarts,
	)

	return State{
		CPUBucket:     cpuBucket,
		MemoryBucket:  memBucket,
		RestartBucket: restartBucket,
		HealthStatus:  healthStatus,
	}
}

// calculateHealthStatus determines health based on multiple factors
func (sb *StateBuilder) calculateHealthStatus(
	totalPods, runningPods, podsWithMetrics int,
	avgCPU, avgMemory, avgRestarts float64,
) int {
	// No pods at all = unhealthy
	if totalPods == 0 {
		return 2
	}

	runningRatio := float64(runningPods) / float64(totalPods)
	metricsRatio := float64(podsWithMetrics) / float64(totalPods)

	// HEALTHY conditions (all must be true):
	// - Most pods running (>80%)
	// - Have metrics from pods (or phase is explicitly Running)
	// - Restarts are low (<2 avg)
	// - CPU not critical (<80% of max)
	if runningRatio >= 0.8 && (metricsRatio > 0 || runningRatio == 1.0) &&
		avgRestarts < 2 && avgCPU < sb.maxCPU*0.8 {
		return 0 // Healthy
	}

	// UNHEALTHY conditions (any true):
	// - Less than 50% pods running
	// - High restart rate (>5 avg)
	// - CPU critically high (>95%)
	if runningRatio < 0.5 || avgRestarts > 5 || avgCPU > sb.maxCPU*0.95 {
		return 2 // Unhealthy
	}

	// Otherwise degraded
	return 1 // Degraded
}

// discretize converts a normalized value (0-1+) into a bucket index
func (sb *StateBuilder) discretize(normalized float64, numBuckets int) int {
	// Clamp to 0-1 range for bucketing
	normalized = math.Max(0, math.Min(1.0, normalized))
	bucket := int(normalized * float64(numBuckets))
	if bucket >= numBuckets {
		bucket = numBuckets - 1
	}
	return bucket
}

// StateToIndex converts a state to a unique integer index for Q-table lookup
func (sb *StateBuilder) StateToIndex(s State) int {
	// Create a unique index from the state components
	healthStates := 3
	return s.CPUBucket*(sb.memoryBuckets*sb.restartBuckets*healthStates) +
		s.MemoryBucket*(sb.restartBuckets*healthStates) +
		s.RestartBucket*healthStates +
		s.HealthStatus
}

// TotalStates returns the total number of possible states
func (sb *StateBuilder) TotalStates() int {
	return sb.cpuBuckets * sb.memoryBuckets * sb.restartBuckets * 3
}

// String returns a human-readable representation of the state
func (s State) String() string {
	cpuLabels := []string{"very_low", "low", "medium", "high", "critical"}
	memLabels := []string{"very_low", "low", "medium", "high", "critical"}
	restartLabels := []string{"none", "few", "moderate", "many"}
	healthLabels := []string{"healthy", "degraded", "unhealthy"}

	cpuLabel := "unknown"
	if s.CPUBucket < len(cpuLabels) {
		cpuLabel = cpuLabels[s.CPUBucket]
	}
	memLabel := "unknown"
	if s.MemoryBucket < len(memLabels) {
		memLabel = memLabels[s.MemoryBucket]
	}
	restartLabel := "unknown"
	if s.RestartBucket < len(restartLabels) {
		restartLabel = restartLabels[s.RestartBucket]
	}
	healthLabel := "unknown"
	if s.HealthStatus < len(healthLabels) {
		healthLabel = healthLabels[s.HealthStatus]
	}

	return fmt.Sprintf("State{CPU: %s, Memory: %s, Restarts: %s, Health: %s}",
		cpuLabel, memLabel, restartLabel, healthLabel)
}

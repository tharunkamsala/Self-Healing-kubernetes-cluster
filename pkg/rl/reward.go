package rl

import (
	"github.com/tharun/self-healing-k8s/pkg/metrics"
)

// RewardWeights holds the weights for different reward components
type RewardWeights struct {
	Stabilization      float64 // Reward for system stabilizing
	ResourceImprovement float64 // Reward for resource usage improving
	UnnecessaryAction  float64 // Penalty for action when not needed
	ActionFailure      float64 // Penalty when action doesn't help
	CriticalRecovery   float64 // Bonus for recovering from critical state
}

// DefaultRewardWeights returns sensible default weights
func DefaultRewardWeights() RewardWeights {
	return RewardWeights{
		Stabilization:      10.0,
		ResourceImprovement: 5.0,
		UnnecessaryAction:  -5.0,
		ActionFailure:      -10.0,
		CriticalRecovery:   15.0,
	}
}

// RewardCalculator computes rewards based on state transitions
type RewardCalculator struct {
	weights RewardWeights
}

// NewRewardCalculator creates a new reward calculator
func NewRewardCalculator(weights RewardWeights) *RewardCalculator {
	return &RewardCalculator{
		weights: weights,
	}
}

// CalculateReward computes reward based on state transition and action taken
func (rc *RewardCalculator) CalculateReward(
	prevState, currentState metrics.State,
	action Action,
) float64 {
	reward := 0.0

	// Was the system healthy before?
	wasHealthy := prevState.HealthStatus == 0
	isHealthy := currentState.HealthStatus == 0
	wasCritical := prevState.HealthStatus == 2
	
	// Check if resources improved
	cpuImproved := currentState.CPUBucket < prevState.CPUBucket
	memImproved := currentState.MemoryBucket < prevState.MemoryBucket
	restartsReduced := currentState.RestartBucket < prevState.RestartBucket

	// Scenario 1: Critical to healthy recovery
	if wasCritical && isHealthy {
		reward += rc.weights.CriticalRecovery
		return reward
	}

	// Scenario 2: System stabilized (unhealthy/degraded → healthy)
	if !wasHealthy && isHealthy {
		reward += rc.weights.Stabilization
		return reward
	}

	// Scenario 3: Took action when already healthy (unnecessary)
	if wasHealthy && action != ActionDoNothing {
		reward += rc.weights.UnnecessaryAction
		return reward
	}

	// Scenario 4: Action taken but state got worse
	if action != ActionDoNothing {
		if currentState.HealthStatus > prevState.HealthStatus {
			// Health degraded after action
			reward += rc.weights.ActionFailure
			return reward
		}

		// Scenario 5: Action improved resources
		improvements := 0
		if cpuImproved {
			improvements++
		}
		if memImproved {
			improvements++
		}
		if restartsReduced {
			improvements++
		}

		if improvements > 0 {
			reward += rc.weights.ResourceImprovement * float64(improvements) / 3.0
		} else {
			// Action had no effect - small penalty
			reward += rc.weights.UnnecessaryAction * 0.5
		}
	}

	// Scenario 6: Correctly did nothing when healthy
	if wasHealthy && isHealthy && action == ActionDoNothing {
		reward += 1.0 // Small positive reward for correct inaction
	}

	return reward
}

// IsTerminalState checks if the current state should end the episode
func (rc *RewardCalculator) IsTerminalState(state metrics.State) bool {
	// Episode ends when system is either fully recovered or completely failed
	// For continuous operation, we don't use terminal states
	return false
}

// StateImproved checks if the new state is better than the previous
func (rc *RewardCalculator) StateImproved(prev, current metrics.State) bool {
	// Health improved
	if current.HealthStatus < prev.HealthStatus {
		return true
	}

	// Same health but resources improved
	if current.HealthStatus == prev.HealthStatus {
		resourceScore := func(s metrics.State) int {
			return s.CPUBucket + s.MemoryBucket + s.RestartBucket
		}
		return resourceScore(current) < resourceScore(prev)
	}

	return false
}

package rl

import (
	"os"
	"testing"

	"github.com/tharun/self-healing-k8s/pkg/metrics"
)

func TestNewAgent(t *testing.T) {
	agent := NewAgent(100, 0.1, 0.95, 1.0, 0.995)

	if agent.LearningRate != 0.1 {
		t.Errorf("Expected learning rate 0.1, got %f", agent.LearningRate)
	}
	if agent.DiscountFactor != 0.95 {
		t.Errorf("Expected discount factor 0.95, got %f", agent.DiscountFactor)
	}
	if agent.ExplorationRate != 1.0 {
		t.Errorf("Expected exploration rate 1.0, got %f", agent.ExplorationRate)
	}
}

func TestSelectBestAction(t *testing.T) {
	agent := NewAgent(100, 0.1, 0.95, 0.0, 0.995) // No exploration

	// Set up known Q-values
	agent.QTable[0] = []float64{1.0, 5.0, 3.0, 2.0} // Action 1 (RESTART_POD) is best

	action := agent.SelectBestAction(0)
	if action != ActionRestartPod {
		t.Errorf("Expected action RESTART_POD (1), got %d", action)
	}
}

func TestQLearningUpdate(t *testing.T) {
	agent := NewAgent(100, 0.5, 0.9, 0.0, 0.995) // High learning rate for test

	// Initialize Q-values
	agent.QTable[0] = []float64{0, 0, 0, 0}
	agent.QTable[1] = []float64{0, 0, 0, 0}

	// Perform update: Q(s=0, a=1) with reward=10, next_state=1
	agent.Update(0, ActionRestartPod, 10.0, 1, false)

	// Q(0,1) should be updated: 0 + 0.5 * (10 + 0.9*0 - 0) = 5.0
	expected := 5.0
	if agent.QTable[0][ActionRestartPod] != expected {
		t.Errorf("Expected Q-value %f, got %f", expected, agent.QTable[0][ActionRestartPod])
	}
}

func TestDecayExploration(t *testing.T) {
	agent := NewAgent(100, 0.1, 0.95, 1.0, 0.9)

	initial := agent.ExplorationRate
	agent.DecayExploration()

	if agent.ExplorationRate >= initial {
		t.Errorf("Exploration rate should decrease, was %f, now %f", initial, agent.ExplorationRate)
	}

	// Decay should respect minimum
	agent.ExplorationRate = 0.02
	agent.EpsilonMin = 0.01
	agent.EpsilonDecay = 0.1 // Very aggressive decay
	agent.DecayExploration()

	if agent.ExplorationRate < agent.EpsilonMin {
		t.Errorf("Exploration rate %f should not go below minimum %f", agent.ExplorationRate, agent.EpsilonMin)
	}
}

func TestSaveLoadQTable(t *testing.T) {
	agent := NewAgent(100, 0.1, 0.95, 0.5, 0.995)

	// Set some Q-values
	agent.QTable[0] = []float64{1.0, 2.0, 3.0, 4.0}
	agent.QTable[5] = []float64{5.0, 6.0, 7.0, 8.0}
	agent.TotalSteps = 100
	agent.TotalReward = 500.0

	// Save to temp file
	tmpFile := "/tmp/test_qtable.json"
	defer os.Remove(tmpFile)

	if err := agent.SaveQTable(tmpFile); err != nil {
		t.Fatalf("Failed to save Q-table: %v", err)
	}

	// Load into new agent
	newAgent := NewAgent(100, 0.1, 0.95, 1.0, 0.995)
	if err := newAgent.LoadQTable(tmpFile); err != nil {
		t.Fatalf("Failed to load Q-table: %v", err)
	}

	// Verify values
	if newAgent.TotalSteps != 100 {
		t.Errorf("Expected 100 steps, got %d", newAgent.TotalSteps)
	}
	if newAgent.QTable[0][0] != 1.0 {
		t.Errorf("Expected Q[0][0]=1.0, got %f", newAgent.QTable[0][0])
	}
}

func TestRewardCalculator(t *testing.T) {
	calc := NewRewardCalculator(DefaultRewardWeights())

	tests := []struct {
		name     string
		prev     metrics.State
		current  metrics.State
		action   Action
		expected float64
	}{
		{
			name:     "Critical to healthy recovery",
			prev:     metrics.State{CPUBucket: 4, MemoryBucket: 4, RestartBucket: 3, HealthStatus: 2},
			current:  metrics.State{CPUBucket: 1, MemoryBucket: 1, RestartBucket: 0, HealthStatus: 0},
			action:   ActionRestartPod,
			expected: 15.0, // CriticalRecovery
		},
		{
			name:     "Unnecessary action when healthy",
			prev:     metrics.State{CPUBucket: 1, MemoryBucket: 1, RestartBucket: 0, HealthStatus: 0},
			current:  metrics.State{CPUBucket: 1, MemoryBucket: 1, RestartBucket: 0, HealthStatus: 0},
			action:   ActionRestartPod,
			expected: -5.0, // UnnecessaryAction
		},
		{
			name:     "Correct inaction when healthy",
			prev:     metrics.State{CPUBucket: 1, MemoryBucket: 1, RestartBucket: 0, HealthStatus: 0},
			current:  metrics.State{CPUBucket: 1, MemoryBucket: 1, RestartBucket: 0, HealthStatus: 0},
			action:   ActionDoNothing,
			expected: 1.0, // Small positive reward
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reward := calc.CalculateReward(tt.prev, tt.current, tt.action)
			if reward != tt.expected {
				t.Errorf("Expected reward %f, got %f", tt.expected, reward)
			}
		})
	}
}

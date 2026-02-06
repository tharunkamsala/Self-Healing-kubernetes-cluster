package rl

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sync"
)

// Action represents possible healing actions
type Action int

const (
	ActionDoNothing Action = iota
	ActionRestartPod
	ActionScaleUp
	ActionScaleDown
)

// ActionNames maps actions to human-readable names
var ActionNames = map[Action]string{
	ActionDoNothing:  "DO_NOTHING",
	ActionRestartPod: "RESTART_POD",
	ActionScaleUp:    "SCALE_UP",
	ActionScaleDown:  "SCALE_DOWN",
}

func (a Action) String() string {
	if name, ok := ActionNames[a]; ok {
		return name
	}
	return "UNKNOWN"
}

// NumActions is the total number of possible actions
const NumActions = 4

// Agent implements Q-Learning with epsilon-greedy exploration
type Agent struct {
	mu sync.RWMutex

	// Q-table: map from state index to action values
	QTable map[int][]float64

	// Hyperparameters
	LearningRate    float64 // Alpha: how much new info overrides old
	DiscountFactor  float64 // Gamma: importance of future rewards
	ExplorationRate float64 // Epsilon: probability of random action
	EpsilonDecay    float64 // How much to decay epsilon each episode
	EpsilonMin      float64 // Minimum exploration rate

	// State space size
	NumStates int

	// Statistics
	TotalSteps     int
	TotalReward    float64
	EpisodeRewards []float64
}

// NewAgent creates a new Q-Learning agent
func NewAgent(numStates int, learningRate, discountFactor, explorationRate, epsilonDecay float64) *Agent {
	// Note: Go 1.20+ auto-seeds the global random source
	return &Agent{
		QTable:          make(map[int][]float64),
		LearningRate:    learningRate,
		DiscountFactor:  discountFactor,
		ExplorationRate: explorationRate,
		EpsilonDecay:    epsilonDecay,
		EpsilonMin:      0.01,
		NumStates:       numStates,
		EpisodeRewards:  make([]float64, 0),
	}
}

// getQValues returns Q-values for a state, initializing if needed
func (a *Agent) getQValues(stateIndex int) []float64 {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, exists := a.QTable[stateIndex]; !exists {
		// Initialize with small random values to break ties
		values := make([]float64, NumActions)
		for i := range values {
			values[i] = rand.Float64() * 0.01
		}
		a.QTable[stateIndex] = values
	}
	return a.QTable[stateIndex]
}

// SelectAction chooses an action using epsilon-greedy policy
func (a *Agent) SelectAction(stateIndex int) Action {
	// Epsilon-greedy: explore with probability epsilon
	if rand.Float64() < a.ExplorationRate {
		return Action(rand.Intn(NumActions))
	}

	// Exploit: choose best action
	return a.SelectBestAction(stateIndex)
}

// SelectBestAction returns the action with highest Q-value
func (a *Agent) SelectBestAction(stateIndex int) Action {
	qValues := a.getQValues(stateIndex)

	bestAction := 0
	bestValue := qValues[0]

	for i := 1; i < len(qValues); i++ {
		if qValues[i] > bestValue {
			bestValue = qValues[i]
			bestAction = i
		}
	}

	return Action(bestAction)
}

// Update performs Q-learning update given transition
func (a *Agent) Update(stateIndex int, action Action, reward float64, nextStateIndex int, done bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Ensure Q-values exist for both states
	if _, exists := a.QTable[stateIndex]; !exists {
		values := make([]float64, NumActions)
		for i := range values {
			values[i] = rand.Float64() * 0.01
		}
		a.QTable[stateIndex] = values
	}
	if _, exists := a.QTable[nextStateIndex]; !exists {
		values := make([]float64, NumActions)
		for i := range values {
			values[i] = rand.Float64() * 0.01
		}
		a.QTable[nextStateIndex] = values
	}

	// Current Q-value
	currentQ := a.QTable[stateIndex][action]

	// Calculate target
	var target float64
	if done {
		target = reward
	} else {
		// Find max Q-value for next state
		maxNextQ := a.QTable[nextStateIndex][0]
		for i := 1; i < NumActions; i++ {
			if a.QTable[nextStateIndex][i] > maxNextQ {
				maxNextQ = a.QTable[nextStateIndex][i]
			}
		}
		target = reward + a.DiscountFactor*maxNextQ
	}

	// Q-learning update: Q(s,a) = Q(s,a) + α * (target - Q(s,a))
	a.QTable[stateIndex][action] = currentQ + a.LearningRate*(target-currentQ)

	// Update statistics
	a.TotalSteps++
	a.TotalReward += reward
}

// DecayExploration reduces exploration rate
func (a *Agent) DecayExploration() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.ExplorationRate = math.Max(a.EpsilonMin, a.ExplorationRate*a.EpsilonDecay)
}

// EndEpisode records episode statistics
func (a *Agent) EndEpisode(episodeReward float64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.EpisodeRewards = append(a.EpisodeRewards, episodeReward)
	a.DecayExploration()
}

// GetStats returns current agent statistics
func (a *Agent) GetStats() map[string]interface{} {
	a.mu.RLock()
	defer a.mu.RUnlock()

	avgReward := 0.0
	if len(a.EpisodeRewards) > 0 {
		sum := 0.0
		for _, r := range a.EpisodeRewards {
			sum += r
		}
		avgReward = sum / float64(len(a.EpisodeRewards))
	}

	return map[string]interface{}{
		"total_steps":        a.TotalSteps,
		"total_reward":       a.TotalReward,
		"exploration_rate":   a.ExplorationRate,
		"episodes":           len(a.EpisodeRewards),
		"avg_episode_reward": avgReward,
		"q_table_size":       len(a.QTable),
	}
}

// SaveQTable saves the Q-table to a JSON file
func (a *Agent) SaveQTable(filepath string) error {
	a.mu.RLock()
	defer a.mu.RUnlock()

	data := struct {
		QTable          map[int][]float64 `json:"q_table"`
		ExplorationRate float64           `json:"exploration_rate"`
		TotalSteps      int               `json:"total_steps"`
		TotalReward     float64           `json:"total_reward"`
	}{
		QTable:          a.QTable,
		ExplorationRate: a.ExplorationRate,
		TotalSteps:      a.TotalSteps,
		TotalReward:     a.TotalReward,
	}

	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal Q-table: %w", err)
	}

	if err := os.WriteFile(filepath, bytes, 0600); err != nil {
		return fmt.Errorf("failed to write Q-table file: %w", err)
	}

	return nil
}

// LoadQTable loads the Q-table from a JSON file
func (a *Agent) LoadQTable(filepath string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	bytes, err := os.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("failed to read Q-table file: %w", err)
	}

	var data struct {
		QTable          map[int][]float64 `json:"q_table"`
		ExplorationRate float64           `json:"exploration_rate"`
		TotalSteps      int               `json:"total_steps"`
		TotalReward     float64           `json:"total_reward"`
	}

	if err := json.Unmarshal(bytes, &data); err != nil {
		return fmt.Errorf("failed to unmarshal Q-table: %w", err)
	}

	a.QTable = data.QTable
	a.ExplorationRate = data.ExplorationRate
	a.TotalSteps = data.TotalSteps
	a.TotalReward = data.TotalReward

	return nil
}

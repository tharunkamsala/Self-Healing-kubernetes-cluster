package rl

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sync"
)

// DQNConfig holds configuration for the DQN agent
type DQNConfig struct {
	InputSize        int     // State space size
	HiddenSize       int     // Hidden layer size
	OutputSize       int     // Action space size
	LearningRate     float64 // Learning rate for gradient descent
	DiscountFactor   float64 // Gamma for future rewards
	ExplorationRate  float64 // Epsilon for exploration
	EpsilonDecay     float64 // Decay rate for epsilon
	EpsilonMin       float64 // Minimum exploration rate
	BatchSize        int     // Mini-batch size for training
	TargetUpdateFreq int     // How often to update target network
}

// DefaultDQNConfig returns sensible defaults
func DefaultDQNConfig() DQNConfig {
	return DQNConfig{
		InputSize:        4, // cpu, memory, restarts, health
		HiddenSize:       32,
		OutputSize:       NumActions,
		LearningRate:     0.001,
		DiscountFactor:   0.95,
		ExplorationRate:  1.0,
		EpsilonDecay:     0.995,
		EpsilonMin:       0.01,
		BatchSize:        32,
		TargetUpdateFreq: 100,
	}
}

// NeuralNetwork represents a simple feedforward neural network
type NeuralNetwork struct {
	// Input -> Hidden weights and biases
	W1 [][]float64 // [hiddenSize][inputSize]
	B1 []float64   // [hiddenSize]

	// Hidden -> Output weights and biases
	W2 [][]float64 // [outputSize][hiddenSize]
	B2 []float64   // [outputSize]
}

// NewNeuralNetwork creates a new neural network with Xavier initialization
func NewNeuralNetwork(inputSize, hiddenSize, outputSize int) *NeuralNetwork {
	nn := &NeuralNetwork{
		W1: make([][]float64, hiddenSize),
		B1: make([]float64, hiddenSize),
		W2: make([][]float64, outputSize),
		B2: make([]float64, outputSize),
	}

	// Xavier initialization for weights
	scale1 := math.Sqrt(2.0 / float64(inputSize))
	scale2 := math.Sqrt(2.0 / float64(hiddenSize))

	for i := 0; i < hiddenSize; i++ {
		nn.W1[i] = make([]float64, inputSize)
		for j := 0; j < inputSize; j++ {
			nn.W1[i][j] = rand.NormFloat64() * scale1
		}
		nn.B1[i] = 0
	}

	for i := 0; i < outputSize; i++ {
		nn.W2[i] = make([]float64, hiddenSize)
		for j := 0; j < hiddenSize; j++ {
			nn.W2[i][j] = rand.NormFloat64() * scale2
		}
		nn.B2[i] = 0
	}

	return nn
}

// Forward performs a forward pass through the network
func (nn *NeuralNetwork) Forward(input []float64) []float64 {
	// Hidden layer with ReLU activation
	hiddenSize := len(nn.W1)
	hidden := make([]float64, hiddenSize)

	for i := 0; i < hiddenSize; i++ {
		sum := nn.B1[i]
		for j := 0; j < len(input); j++ {
			sum += nn.W1[i][j] * input[j]
		}
		// ReLU activation
		hidden[i] = math.Max(0, sum)
	}

	// Output layer (linear activation for Q-values)
	outputSize := len(nn.W2)
	output := make([]float64, outputSize)

	for i := 0; i < outputSize; i++ {
		sum := nn.B2[i]
		for j := 0; j < hiddenSize; j++ {
			sum += nn.W2[i][j] * hidden[j]
		}
		output[i] = sum
	}

	return output
}

// Copy creates a deep copy of the network
func (nn *NeuralNetwork) Copy() *NeuralNetwork {
	copy := &NeuralNetwork{
		W1: make([][]float64, len(nn.W1)),
		B1: make([]float64, len(nn.B1)),
		W2: make([][]float64, len(nn.W2)),
		B2: make([]float64, len(nn.B2)),
	}

	for i := range nn.W1 {
		copy.W1[i] = make([]float64, len(nn.W1[i]))
		for j := range nn.W1[i] {
			copy.W1[i][j] = nn.W1[i][j]
		}
	}
	for i := range nn.B1 {
		copy.B1[i] = nn.B1[i]
	}
	for i := range nn.W2 {
		copy.W2[i] = make([]float64, len(nn.W2[i]))
		for j := range nn.W2[i] {
			copy.W2[i][j] = nn.W2[i][j]
		}
	}
	for i := range nn.B2 {
		copy.B2[i] = nn.B2[i]
	}

	return copy
}

// DQNAgent implements Deep Q-Network learning
type DQNAgent struct {
	mu sync.RWMutex

	// Networks
	PolicyNet *NeuralNetwork // Main network for action selection
	TargetNet *NeuralNetwork // Target network for stable training

	// Experience replay
	ReplayBuffer *ReplayBuffer

	// Configuration
	Config DQNConfig

	// Training state
	StepCount       int
	ExplorationRate float64
	TotalReward     float64
	EpisodeRewards  []float64
}

// NewDQNAgent creates a new DQN agent
func NewDQNAgent(config DQNConfig) *DQNAgent {
	policyNet := NewNeuralNetwork(config.InputSize, config.HiddenSize, config.OutputSize)
	targetNet := policyNet.Copy()

	return &DQNAgent{
		PolicyNet:       policyNet,
		TargetNet:       targetNet,
		ReplayBuffer:    NewReplayBuffer(10000),
		Config:          config,
		ExplorationRate: config.ExplorationRate,
		EpisodeRewards:  make([]float64, 0),
	}
}

// StateToInput converts discrete state to continuous input vector
func StateToInput(cpuBucket, memBucket, restartBucket, healthStatus int) []float64 {
	// Normalize buckets to [0, 1] range
	return []float64{
		float64(cpuBucket) / 4.0,     // 5 buckets (0-4)
		float64(memBucket) / 4.0,     // 5 buckets (0-4)
		float64(restartBucket) / 3.0, // 4 buckets (0-3)
		float64(healthStatus) / 2.0,  // 3 states (0-2)
	}
}

// SelectAction chooses an action using epsilon-greedy policy
func (d *DQNAgent) SelectAction(stateInput []float64) Action {
	d.mu.RLock()
	defer d.mu.RUnlock()

	// Epsilon-greedy exploration
	if rand.Float64() < d.ExplorationRate {
		return Action(rand.Intn(NumActions))
	}

	// Exploit: choose best action from policy network
	qValues := d.PolicyNet.Forward(stateInput)
	return d.argmax(qValues)
}

// SelectBestAction returns the greedy action (no exploration)
func (d *DQNAgent) SelectBestAction(stateInput []float64) Action {
	d.mu.RLock()
	defer d.mu.RUnlock()

	qValues := d.PolicyNet.Forward(stateInput)
	return d.argmax(qValues)
}

func (d *DQNAgent) argmax(values []float64) Action {
	bestIdx := 0
	bestVal := values[0]
	for i := 1; i < len(values); i++ {
		if values[i] > bestVal {
			bestVal = values[i]
			bestIdx = i
		}
	}
	return Action(bestIdx)
}

// StoreExperience adds a transition to the replay buffer
func (d *DQNAgent) StoreExperience(state []float64, action Action, reward float64, nextState []float64, done bool) {
	exp := Experience{
		State:     state,
		Action:    int(action),
		Reward:    reward,
		NextState: nextState,
		Done:      done,
	}
	d.ReplayBuffer.Add(exp)
}

// Train performs one training step using a mini-batch from replay buffer
func (d *DQNAgent) Train() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.ReplayBuffer.Size() < d.Config.BatchSize {
		return 0
	}

	batch := d.ReplayBuffer.Sample(d.Config.BatchSize)
	totalLoss := 0.0

	for _, exp := range batch {
		// Get current Q-values
		currentQ := d.PolicyNet.Forward(exp.State)

		// Get target Q-value
		var targetQ float64
		if exp.Done {
			targetQ = exp.Reward
		} else {
			nextQ := d.TargetNet.Forward(exp.NextState)
			maxNextQ := nextQ[0]
			for i := 1; i < len(nextQ); i++ {
				if nextQ[i] > maxNextQ {
					maxNextQ = nextQ[i]
				}
			}
			targetQ = exp.Reward + d.Config.DiscountFactor*maxNextQ
		}

		// Calculate TD error
		tdError := targetQ - currentQ[exp.Action]
		totalLoss += tdError * tdError

		// Simple gradient descent update for the action taken
		d.updateNetwork(exp.State, exp.Action, tdError)
	}

	d.StepCount++

	// Update target network periodically
	if d.StepCount%d.Config.TargetUpdateFreq == 0 {
		d.TargetNet = d.PolicyNet.Copy()
	}

	return totalLoss / float64(len(batch))
}

// updateNetwork performs a simple gradient update
func (d *DQNAgent) updateNetwork(state []float64, action int, tdError float64) {
	// Forward pass to get hidden activations
	hiddenSize := len(d.PolicyNet.W1)
	hidden := make([]float64, hiddenSize)
	hiddenPreAct := make([]float64, hiddenSize)

	for i := 0; i < hiddenSize; i++ {
		sum := d.PolicyNet.B1[i]
		for j := 0; j < len(state); j++ {
			sum += d.PolicyNet.W1[i][j] * state[j]
		}
		hiddenPreAct[i] = sum
		hidden[i] = math.Max(0, sum) // ReLU
	}

	// Gradient for output layer (only for the action taken)
	lr := d.Config.LearningRate
	for j := 0; j < hiddenSize; j++ {
		d.PolicyNet.W2[action][j] += lr * tdError * hidden[j]
	}
	d.PolicyNet.B2[action] += lr * tdError

	// Backpropagate to hidden layer
	for j := 0; j < hiddenSize; j++ {
		if hiddenPreAct[j] > 0 { // ReLU derivative
			grad := tdError * d.PolicyNet.W2[action][j]
			for k := 0; k < len(state); k++ {
				d.PolicyNet.W1[j][k] += lr * grad * state[k]
			}
			d.PolicyNet.B1[j] += lr * grad
		}
	}
}

// DecayExploration reduces the exploration rate
func (d *DQNAgent) DecayExploration() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.ExplorationRate = math.Max(d.Config.EpsilonMin, d.ExplorationRate*d.Config.EpsilonDecay)
}

// EndEpisode records episode statistics
func (d *DQNAgent) EndEpisode(episodeReward float64) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.EpisodeRewards = append(d.EpisodeRewards, episodeReward)
	d.TotalReward += episodeReward
	d.DecayExploration()
}

// GetStats returns current agent statistics
func (d *DQNAgent) GetStats() map[string]interface{} {
	d.mu.RLock()
	defer d.mu.RUnlock()

	avgReward := 0.0
	if len(d.EpisodeRewards) > 0 {
		sum := 0.0
		for _, r := range d.EpisodeRewards {
			sum += r
		}
		avgReward = sum / float64(len(d.EpisodeRewards))
	}

	return map[string]interface{}{
		"type":               "DQN",
		"total_steps":        d.StepCount,
		"total_reward":       d.TotalReward,
		"exploration_rate":   d.ExplorationRate,
		"episodes":           len(d.EpisodeRewards),
		"avg_episode_reward": avgReward,
		"replay_buffer_size": d.ReplayBuffer.Size(),
	}
}

// DQNModel represents the serializable model state
type DQNModel struct {
	PolicyW1        [][]float64 `json:"policy_w1"`
	PolicyB1        []float64   `json:"policy_b1"`
	PolicyW2        [][]float64 `json:"policy_w2"`
	PolicyB2        []float64   `json:"policy_b2"`
	ExplorationRate float64     `json:"exploration_rate"`
	StepCount       int         `json:"step_count"`
	TotalReward     float64     `json:"total_reward"`
}

// SaveModel saves the DQN model to a file
func (d *DQNAgent) SaveModel(filepath string) error {
	d.mu.RLock()
	defer d.mu.RUnlock()

	model := DQNModel{
		PolicyW1:        d.PolicyNet.W1,
		PolicyB1:        d.PolicyNet.B1,
		PolicyW2:        d.PolicyNet.W2,
		PolicyB2:        d.PolicyNet.B2,
		ExplorationRate: d.ExplorationRate,
		StepCount:       d.StepCount,
		TotalReward:     d.TotalReward,
	}

	bytes, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal DQN model: %w", err)
	}

	if err := os.WriteFile(filepath, bytes, 0600); err != nil {
		return fmt.Errorf("failed to write DQN model file: %w", err)
	}

	return nil
}

// LoadModel loads the DQN model from a file
func (d *DQNAgent) LoadModel(filepath string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	bytes, err := os.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("failed to read DQN model file: %w", err)
	}

	var model DQNModel
	if err := json.Unmarshal(bytes, &model); err != nil {
		return fmt.Errorf("failed to unmarshal DQN model: %w", err)
	}

	d.PolicyNet.W1 = model.PolicyW1
	d.PolicyNet.B1 = model.PolicyB1
	d.PolicyNet.W2 = model.PolicyW2
	d.PolicyNet.B2 = model.PolicyB2
	d.TargetNet = d.PolicyNet.Copy()
	d.ExplorationRate = model.ExplorationRate
	d.StepCount = model.StepCount
	d.TotalReward = model.TotalReward

	return nil
}

package rl

import (
	"encoding/json"
	"math/rand"
	"os"
	"sync"
)

// Experience represents a single experience tuple for DQN (continuous states)
type Experience struct {
	State     []float64 `json:"state"`
	Action    int       `json:"action"`
	Reward    float64   `json:"reward"`
	NextState []float64 `json:"next_state"`
	Done      bool      `json:"done"`
}

// ReplayBuffer implements experience replay for DQN with continuous states
type ReplayBuffer struct {
	mu       sync.RWMutex
	buffer   []Experience
	capacity int
	index    int
	full     bool
}

// NewReplayBuffer creates a new replay buffer for DQN
func NewReplayBuffer(capacity int) *ReplayBuffer {
	return &ReplayBuffer{
		buffer:   make([]Experience, capacity),
		capacity: capacity,
		index:    0,
		full:     false,
	}
}

// Add stores an experience in the buffer
func (rb *ReplayBuffer) Add(exp Experience) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.buffer[rb.index] = exp
	rb.index = (rb.index + 1) % rb.capacity
	if rb.index == 0 {
		rb.full = true
	}
}

// Sample returns a random batch of experiences
func (rb *ReplayBuffer) Sample(batchSize int) []Experience {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	size := rb.Size()
	if batchSize > size {
		batchSize = size
	}

	indices := rand.Perm(size)[:batchSize]
	batch := make([]Experience, batchSize)
	for i, idx := range indices {
		batch[i] = rb.buffer[idx]
	}

	return batch
}

// Size returns the current number of stored experiences
func (rb *ReplayBuffer) Size() int {
	if rb.full {
		return rb.capacity
	}
	return rb.index
}

// Transition represents a single experience tuple (s, a, r, s', done)
type Transition struct {
	State     int     `json:"state"`
	Action    Action  `json:"action"`
	Reward    float64 `json:"reward"`
	NextState int     `json:"next_state"`
	Done      bool    `json:"done"`
}

// ExperienceReplay implements experience replay buffer for more stable learning
type ExperienceReplay struct {
	mu       sync.RWMutex
	buffer   []Transition
	capacity int
	index    int
	full     bool
}

// NewExperienceReplay creates a new replay buffer
func NewExperienceReplay(capacity int) *ExperienceReplay {
	return &ExperienceReplay{
		buffer:   make([]Transition, capacity),
		capacity: capacity,
		index:    0,
		full:     false,
	}
}

// Store adds a transition to the buffer
func (er *ExperienceReplay) Store(state int, action Action, reward float64, nextState int, done bool) {
	er.mu.Lock()
	defer er.mu.Unlock()

	er.buffer[er.index] = Transition{
		State:     state,
		Action:    action,
		Reward:    reward,
		NextState: nextState,
		Done:      done,
	}

	er.index = (er.index + 1) % er.capacity
	if er.index == 0 {
		er.full = true
	}
}

// Sample returns a random batch of transitions
func (er *ExperienceReplay) Sample(batchSize int) []Transition {
	er.mu.RLock()
	defer er.mu.RUnlock()

	size := er.Size()
	if batchSize > size {
		batchSize = size
	}

	// Random sampling without replacement
	indices := rand.Perm(size)[:batchSize]
	batch := make([]Transition, batchSize)
	for i, idx := range indices {
		batch[i] = er.buffer[idx]
	}

	return batch
}

// Size returns the current number of stored transitions
func (er *ExperienceReplay) Size() int {
	if er.full {
		return er.capacity
	}
	return er.index
}

// Save saves the replay buffer to a file
func (er *ExperienceReplay) Save(filepath string) error {
	er.mu.RLock()
	defer er.mu.RUnlock()

	data := struct {
		Transitions []Transition `json:"transitions"`
		Index       int          `json:"index"`
		Full        bool         `json:"full"`
	}{
		Transitions: er.buffer[:er.Size()],
		Index:       er.index,
		Full:        er.full,
	}

	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath, bytes, 0644)
}

// Load loads the replay buffer from a file
func (er *ExperienceReplay) Load(filepath string) error {
	bytes, err := os.ReadFile(filepath)
	if err != nil {
		return err
	}

	var data struct {
		Transitions []Transition `json:"transitions"`
		Index       int          `json:"index"`
		Full        bool         `json:"full"`
	}

	if err := json.Unmarshal(bytes, &data); err != nil {
		return err
	}

	er.mu.Lock()
	defer er.mu.Unlock()

	// Copy transitions to buffer
	for i, t := range data.Transitions {
		if i < er.capacity {
			er.buffer[i] = t
		}
	}
	er.index = data.Index
	er.full = data.Full

	return nil
}

// GetRecentRewards returns rewards from recent transitions
func (er *ExperienceReplay) GetRecentRewards(n int) []float64 {
	er.mu.RLock()
	defer er.mu.RUnlock()

	size := er.Size()
	if n > size {
		n = size
	}

	rewards := make([]float64, n)
	for i := 0; i < n; i++ {
		idx := (er.index - 1 - i + er.capacity) % er.capacity
		if idx < 0 || idx >= size {
			break
		}
		rewards[i] = er.buffer[idx].Reward
	}

	return rewards
}

// BatchUpdate performs batch Q-learning update from replay buffer
func BatchUpdate(agent *Agent, replay *ExperienceReplay, batchSize int) {
	if replay.Size() < batchSize {
		return
	}

	batch := replay.Sample(batchSize)
	for _, t := range batch {
		agent.Update(t.State, t.Action, t.Reward, t.NextState, t.Done)
	}
}

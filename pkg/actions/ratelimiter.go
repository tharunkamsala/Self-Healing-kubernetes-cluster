package actions

import (
	"sync"
	"time"
)

// RateLimiter prevents excessive actions on the cluster
type RateLimiter struct {
	mu            sync.Mutex
	cooldowns     map[string]time.Time // Per-target cooldown tracking
	actionHistory []time.Time          // Global action history
	cooldownPeriod time.Duration
	maxActionsPerWindow int
	windowDuration time.Duration
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(cooldownPeriod time.Duration, maxActionsPerHour int) *RateLimiter {
	return &RateLimiter{
		cooldowns:           make(map[string]time.Time),
		actionHistory:       make([]time.Time, 0),
		cooldownPeriod:      cooldownPeriod,
		maxActionsPerWindow: maxActionsPerHour,
		windowDuration:      time.Hour,
	}
}

// CanExecute checks if an action is allowed for the given target
func (rl *RateLimiter) CanExecute(target string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()

	// Check per-target cooldown
	if lastAction, exists := rl.cooldowns[target]; exists {
		if now.Sub(lastAction) < rl.cooldownPeriod {
			return false
		}
	}

	// Check global rate limit
	rl.cleanupOldActions(now)
	if len(rl.actionHistory) >= rl.maxActionsPerWindow {
		return false
	}

	return true
}

// RecordAction records that an action was taken on a target
func (rl *RateLimiter) RecordAction(target string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	rl.cooldowns[target] = now
	rl.actionHistory = append(rl.actionHistory, now)
}

// cleanupOldActions removes actions outside the window
func (rl *RateLimiter) cleanupOldActions(now time.Time) {
	cutoff := now.Add(-rl.windowDuration)
	newHistory := make([]time.Time, 0)

	for _, t := range rl.actionHistory {
		if t.After(cutoff) {
			newHistory = append(newHistory, t)
		}
	}

	rl.actionHistory = newHistory
}

// RemainingCooldown returns how long until an action is allowed for a target
func (rl *RateLimiter) RemainingCooldown(target string) time.Duration {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if lastAction, exists := rl.cooldowns[target]; exists {
		remaining := rl.cooldownPeriod - time.Since(lastAction)
		if remaining > 0 {
			return remaining
		}
	}
	return 0
}

// ActionsRemaining returns how many actions can still be taken in the window
func (rl *RateLimiter) ActionsRemaining() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.cleanupOldActions(time.Now())
	remaining := rl.maxActionsPerWindow - len(rl.actionHistory)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// Reset clears all cooldowns and history
func (rl *RateLimiter) Reset() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.cooldowns = make(map[string]time.Time)
	rl.actionHistory = make([]time.Time, 0)
}

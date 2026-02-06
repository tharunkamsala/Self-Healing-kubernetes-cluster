package actions

import (
	"testing"
	"time"
)

func TestNewRateLimiter(t *testing.T) {
	rl := NewRateLimiter(30*time.Second, 60)

	if rl.cooldownPeriod != 30*time.Second {
		t.Errorf("Expected 30s cooldown, got %v", rl.cooldownPeriod)
	}
	if rl.maxActionsPerWindow != 60 {
		t.Errorf("Expected 60 max actions, got %d", rl.maxActionsPerWindow)
	}
}

func TestCanExecute(t *testing.T) {
	rl := NewRateLimiter(1*time.Second, 100) // Short cooldown for testing

	// Should be able to execute initially
	if !rl.CanExecute("target1") {
		t.Error("Should be able to execute first action")
	}

	// Record action
	rl.RecordAction("target1")

	// Should be blocked due to cooldown
	if rl.CanExecute("target1") {
		t.Error("Should be blocked during cooldown")
	}

	// Different target should still work
	if !rl.CanExecute("target2") {
		t.Error("Different target should not be blocked")
	}

	// Wait for cooldown
	time.Sleep(1100 * time.Millisecond)

	// Should be able to execute again
	if !rl.CanExecute("target1") {
		t.Error("Should be able to execute after cooldown")
	}
}

func TestRemainingCooldown(t *testing.T) {
	rl := NewRateLimiter(5*time.Second, 100)

	// No cooldown for new target
	if rl.RemainingCooldown("target1") != 0 {
		t.Error("New target should have no cooldown")
	}

	rl.RecordAction("target1")

	// Should have remaining cooldown
	remaining := rl.RemainingCooldown("target1")
	if remaining <= 0 || remaining > 5*time.Second {
		t.Errorf("Expected 0-5s remaining cooldown, got %v", remaining)
	}
}

func TestActionsRemaining(t *testing.T) {
	rl := NewRateLimiter(1*time.Second, 5)

	if rl.ActionsRemaining() != 5 {
		t.Errorf("Expected 5 remaining actions, got %d", rl.ActionsRemaining())
	}

	// Record some actions
	for i := 0; i < 3; i++ {
		rl.RecordAction("target")
	}

	if rl.ActionsRemaining() != 2 {
		t.Errorf("Expected 2 remaining actions, got %d", rl.ActionsRemaining())
	}
}

func TestGlobalRateLimit(t *testing.T) {
	rl := NewRateLimiter(0, 3) // No per-target cooldown, but only 3 actions total

	// Use different targets to avoid per-target cooldown
	for i := 0; i < 3; i++ {
		target := string(rune('a' + i))
		if !rl.CanExecute(target) {
			t.Errorf("Should be able to execute action %d", i+1)
		}
		rl.RecordAction(target)
	}

	// 4th action should be blocked
	if rl.CanExecute("d") {
		t.Error("Should be blocked by global rate limit")
	}
}

func TestReset(t *testing.T) {
	rl := NewRateLimiter(1*time.Hour, 100)

	rl.RecordAction("target1")
	rl.RecordAction("target2")

	rl.Reset()

	// Should be able to execute after reset
	if !rl.CanExecute("target1") {
		t.Error("Should be able to execute after reset")
	}
	if rl.ActionsRemaining() != 100 {
		t.Errorf("Expected 100 actions remaining after reset, got %d", rl.ActionsRemaining())
	}
}

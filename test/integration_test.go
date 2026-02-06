//go:build integration

package test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/tharun/self-healing-k8s/pkg/actions"
	"github.com/tharun/self-healing-k8s/pkg/config"
	"github.com/tharun/self-healing-k8s/pkg/metrics"
	"github.com/tharun/self-healing-k8s/pkg/rl"
)

func getNamespace() string {
	ns := os.Getenv("NAMESPACE")
	if ns == "" {
		return "self-healing"
	}
	return ns
}

func TestIntegration_ExecutorConnectivity(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Namespace = getNamespace()

	executor, err := actions.NewExecutor(cfg.KubeConfig, cfg.Namespace)
	if err != nil {
		t.Fatalf("Failed to create executor: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pods, err := executor.ListPods(ctx, "")
	if err != nil {
		t.Fatalf("Failed to list pods: %v", err)
	}

	t.Logf("Found %d pods in namespace %s", len(pods), cfg.Namespace)
}

func TestIntegration_PrometheusConnectivity(t *testing.T) {
	cfg := config.DefaultConfig()

	// Skip if Prometheus URL is default (not configured)
	if cfg.PrometheusURL == "http://prometheus.self-healing.svc.cluster.local:9090" {
		t.Skip("Prometheus not configured for integration test")
	}

	client := metrics.NewPrometheusClient(cfg.PrometheusURL)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := client.CollectPodMetrics(cfg.Namespace)
	if err != nil {
		t.Logf("Warning: Could not collect metrics: %v", err)
		// Don't fail - Prometheus might not be available
	}
}

func TestIntegration_AgentTraining(t *testing.T) {
	cfg := config.FastConfig()
	stateBuilder := metrics.NewStateBuilder(cfg.CPUBuckets, cfg.MemoryBuckets, cfg.RestartBuckets)

	agent := rl.NewAgent(
		stateBuilder.TotalStates(),
		cfg.LearningRate,
		cfg.DiscountFactor,
		cfg.ExplorationRate,
		cfg.EpsilonDecay,
	)

	// Simulate a few training steps
	for i := 0; i < 10; i++ {
		state := metrics.State{
			CPUBucket:     i % 5,
			MemoryBucket:  i % 5,
			RestartBucket: i % 4,
			HealthStatus:  i % 3,
		}
		stateIndex := stateBuilder.StateToIndex(state)

		action := agent.SelectAction(stateIndex)
		reward := float64(i%3) - 1 // -1, 0, or 1

		nextState := state
		nextState.CPUBucket = (state.CPUBucket + 1) % 5
		nextStateIndex := stateBuilder.StateToIndex(nextState)

		agent.Update(stateIndex, action, reward, nextStateIndex, false)
	}

	stats := agent.GetStats()
	if stats["total_steps"].(int) != 10 {
		t.Errorf("Expected 10 steps, got %v", stats["total_steps"])
	}

	t.Logf("Agent stats: %+v", stats)
}

func TestIntegration_DQNAgent(t *testing.T) {
	dqnConfig := rl.DefaultDQNConfig()
	agent := rl.NewDQNAgent(dqnConfig)

	// Simulate training
	for i := 0; i < 50; i++ {
		state := rl.StateToInput(i%5, i%5, i%4, i%3)
		action := agent.SelectAction(state)

		nextState := rl.StateToInput((i+1)%5, (i+1)%5, (i+1)%4, (i+1)%3)
		reward := float64(i%3) - 1

		agent.StoreExperience(state, action, reward, nextState, false)
		agent.Train()
	}

	stats := agent.GetStats()
	t.Logf("DQN Agent stats: %+v", stats)

	if stats["replay_buffer_size"].(int) < 50 {
		t.Errorf("Expected replay buffer size >= 50, got %v", stats["replay_buffer_size"])
	}
}

func TestIntegration_StateBuilder(t *testing.T) {
	cfg := config.DefaultConfig()
	stateBuilder := metrics.NewStateBuilder(cfg.CPUBuckets, cfg.MemoryBuckets, cfg.RestartBuckets)

	// Test with mock pod metrics
	podMetrics := []metrics.PodMetrics{
		{PodName: "pod-1", CPUUsage: 0.3, MemoryUsage: 0.4, RestartCount: 0, Phase: "Running"},
		{PodName: "pod-2", CPUUsage: 0.5, MemoryUsage: 0.6, RestartCount: 1, Phase: "Running"},
		{PodName: "pod-3", CPUUsage: 0.7, MemoryUsage: 0.8, RestartCount: 2, Phase: "Running"},
	}

	state := stateBuilder.BuildState(podMetrics)

	t.Logf("Built state: %s", state.String())
	t.Logf("State index: %d", stateBuilder.StateToIndex(state))

	if state.HealthStatus < 0 || state.HealthStatus > 2 {
		t.Errorf("Invalid health status: %d", state.HealthStatus)
	}
}

func TestIntegration_PredictorTrends(t *testing.T) {
	predictor := metrics.NewPredictor(20)

	// Simulate rising CPU trend
	for i := 0; i < 15; i++ {
		cpu := 0.3 + float64(i)*0.03
		memory := 0.5
		restarts := 0
		predictor.RecordMetrics(cpu, memory, restarts)
		time.Sleep(10 * time.Millisecond)
	}

	result := predictor.Predict(metrics.DefaultThresholds())

	t.Logf("CPU trend: %s (strength: %.4f)", result.CPU.Trend, result.CPU.TrendStrength)
	t.Logf("Predicted CPU: %.4f", result.CPU.PredictedValue)
	t.Logf("Overall risk: %s", result.OverallRisk)
	t.Logf("Recommended action: %s", result.RecommendedAction)

	if result.CPU.Trend != "rising" {
		t.Errorf("Expected rising CPU trend, got %s", result.CPU.Trend)
	}
}

func TestIntegration_RateLimiter(t *testing.T) {
	rateLimiter := actions.NewRateLimiter(1*time.Second, 10)

	target := "test-deployment"

	// First action should be allowed
	if !rateLimiter.CanExecute(target) {
		t.Error("First action should be allowed")
	}

	rateLimiter.RecordAction(target)

	// Second immediate action should be blocked
	if rateLimiter.CanExecute(target) {
		t.Error("Second immediate action should be blocked")
	}

	// Wait for cooldown
	time.Sleep(1100 * time.Millisecond)

	// Now should be allowed again
	if !rateLimiter.CanExecute(target) {
		t.Error("Action after cooldown should be allowed")
	}
}

func TestIntegration_RewardCalculator(t *testing.T) {
	rewardCalc := rl.NewRewardCalculator(rl.DefaultRewardWeights())

	testCases := []struct {
		name       string
		prevState  metrics.State
		currState  metrics.State
		action     rl.Action
		expectSign int // 1 = positive, -1 = negative, 0 = zero
	}{
		{
			name:       "Recovery from critical",
			prevState:  metrics.State{HealthStatus: 2}, // Critical
			currState:  metrics.State{HealthStatus: 0}, // Healthy
			action:     rl.ActionRestartPod,
			expectSign: 1,
		},
		{
			name:       "Unnecessary action when healthy",
			prevState:  metrics.State{HealthStatus: 0},
			currState:  metrics.State{HealthStatus: 0},
			action:     rl.ActionRestartPod,
			expectSign: -1,
		},
		{
			name:       "Correct inaction when healthy",
			prevState:  metrics.State{HealthStatus: 0},
			currState:  metrics.State{HealthStatus: 0},
			action:     rl.ActionDoNothing,
			expectSign: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reward := rewardCalc.CalculateReward(tc.prevState, tc.currState, tc.action)

			if tc.expectSign == 1 && reward <= 0 {
				t.Errorf("Expected positive reward, got %.2f", reward)
			} else if tc.expectSign == -1 && reward >= 0 {
				t.Errorf("Expected negative reward, got %.2f", reward)
			}

			t.Logf("%s: reward = %.2f", tc.name, reward)
		})
	}
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tharun/self-healing-k8s/pkg/actions"
	"github.com/tharun/self-healing-k8s/pkg/config"
	"github.com/tharun/self-healing-k8s/pkg/metrics"
	"github.com/tharun/self-healing-k8s/pkg/rl"
)

// Global stats for web dashboard
var globalStats = &DashboardStats{}

// DashboardStats holds real-time statistics for the web dashboard
type DashboardStats struct {
	Mode           string             `json:"mode"`
	Episode        int                `json:"episode"`
	TotalEpisodes  int                `json:"total_episodes"`
	Step           int                `json:"step"`
	CurrentState   string             `json:"current_state"`
	LastAction     string             `json:"last_action"`
	LastReward     float64            `json:"last_reward"`
	TotalReward    float64            `json:"total_reward"`
	ExplorationRate float64           `json:"exploration_rate"`
	QTableSize     int                `json:"q_table_size"`
	ActionCounts   map[string]int     `json:"action_counts"`
	RecentRewards  []float64          `json:"recent_rewards"`
}

func main() {
	// Parse command line flags
	mode := flag.String("mode", "inference", "Mode: train or inference")
	episodes := flag.Int("episodes", 100, "Number of training episodes (train mode only)")
	qtablePath := flag.String("qtable", "qtable.json", "Path to Q-table file")
	fast := flag.Bool("fast", false, "Enable fast training mode (3s intervals, 10 steps/episode)")
	dashboard := flag.Bool("dashboard", false, "Enable web dashboard on port 8080")
	flag.Parse()

	// Load configuration
	var cfg *config.Config
	if *fast {
		cfg = config.FastConfig()
		log.Printf("⚡ Fast mode enabled!")
	} else {
		cfg = config.DefaultConfig()
	}

	log.Printf("🚀 Self-Healing Kubernetes Agent Starting...")
	log.Printf("   Mode: %s", *mode)
	log.Printf("   Namespace: %s", cfg.Namespace)
	log.Printf("   Target: %s", cfg.TargetWorkload)
	log.Printf("   Prometheus: %s", cfg.PrometheusURL)
	log.Printf("   Poll Interval: %v", cfg.PollInterval)
	log.Printf("   Steps/Episode: %d", cfg.StepsPerEpisode)

	// Initialize components
	promClient := metrics.NewPrometheusClient(cfg.PrometheusURL)
	stateBuilder := metrics.NewStateBuilder(cfg.CPUBuckets, cfg.MemoryBuckets, cfg.RestartBuckets)

	executor, err := actions.NewExecutor(cfg.KubeConfig, cfg.Namespace)
	if err != nil {
		log.Fatalf("Failed to create K8s executor: %v", err)
	}

	rateLimiter := actions.NewRateLimiter(cfg.ActionCooldown, cfg.MaxActionsPerHour)

	agent := rl.NewAgent(
		stateBuilder.TotalStates(),
		cfg.LearningRate,
		cfg.DiscountFactor,
		cfg.ExplorationRate,
		cfg.EpsilonDecay,
	)

	// Try to load existing Q-table
	if _, err := os.Stat(*qtablePath); err == nil {
		if err := agent.LoadQTable(*qtablePath); err != nil {
			log.Printf("⚠️  Could not load Q-table: %v", err)
		} else {
			log.Printf("✅ Loaded Q-table from %s", *qtablePath)
		}
	}

	rewardCalc := rl.NewRewardCalculator(rl.DefaultRewardWeights())

	// Initialize dashboard stats
	globalStats.Mode = *mode
	globalStats.TotalEpisodes = *episodes
	globalStats.ActionCounts = make(map[string]int)
	globalStats.RecentRewards = make([]float64, 0)

	// Start web dashboard if enabled
	if *dashboard {
		go startDashboard()
		log.Printf("📊 Dashboard available at http://localhost:8080")
	}

	// Setup signal handling
	ctx, cancel := context.WithCancel(context.Background())
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("\n🛑 Shutdown signal received...")
		cancel()
	}()

	// Run main loop
	if *mode == "train" {
		runTrainingLoop(ctx, agent, promClient, stateBuilder, executor, rateLimiter, rewardCalc, cfg, *episodes)
	} else {
		runInferenceLoop(ctx, agent, promClient, stateBuilder, executor, rateLimiter, rewardCalc, cfg)
	}

	// Save Q-table on exit
	if err := agent.SaveQTable(*qtablePath); err != nil {
		log.Printf("❌ Failed to save Q-table: %v", err)
	} else {
		log.Printf("✅ Q-table saved to %s", *qtablePath)
	}

	// Print final stats
	stats := agent.GetStats()
	log.Printf("\n📊 Final Statistics:")
	log.Printf("   Total Steps: %v", stats["total_steps"])
	log.Printf("   Total Reward: %.2f", stats["total_reward"])
	log.Printf("   Exploration Rate: %.4f", stats["exploration_rate"])
	log.Printf("   Q-table Size: %v states", stats["q_table_size"])
	log.Printf("   Action Distribution: %v", globalStats.ActionCounts)
}

func runTrainingLoop(
	ctx context.Context,
	agent *rl.Agent,
	promClient *metrics.PrometheusClient,
	stateBuilder *metrics.StateBuilder,
	executor *actions.Executor,
	rateLimiter *actions.RateLimiter,
	rewardCalc *rl.RewardCalculator,
	cfg *config.Config,
	episodes int,
) {
	log.Printf("\n🎓 Starting Training Mode (%d episodes)", episodes)

	for episode := 0; episode < episodes; episode++ {
		if ctx.Err() != nil {
			break
		}

		episodeReward := 0.0
		stepsInEpisode := 0
		globalStats.Episode = episode + 1

		log.Printf("\n📍 Episode %d/%d (ε=%.4f)", episode+1, episodes, agent.ExplorationRate)

		// Run episode with configurable steps
		for step := 0; step < cfg.StepsPerEpisode; step++ {
			if ctx.Err() != nil {
				break
			}

			globalStats.Step = step + 1
			reward, done := runStep(ctx, agent, promClient, stateBuilder, executor, rateLimiter, rewardCalc, cfg, true)
			episodeReward += reward
			stepsInEpisode++

			// Update dashboard stats
			globalStats.LastReward = reward
			globalStats.ExplorationRate = agent.ExplorationRate
			globalStats.QTableSize = len(agent.QTable)
			globalStats.RecentRewards = append(globalStats.RecentRewards, reward)
			if len(globalStats.RecentRewards) > 50 {
				globalStats.RecentRewards = globalStats.RecentRewards[1:]
			}

			if done {
				break
			}

			time.Sleep(cfg.PollInterval)
		}

		agent.EndEpisode(episodeReward)
		globalStats.TotalReward += episodeReward
		log.Printf("   Episode %d complete: reward=%.2f, steps=%d", episode+1, episodeReward, stepsInEpisode)
	}
}

func runInferenceLoop(
	ctx context.Context,
	agent *rl.Agent,
	promClient *metrics.PrometheusClient,
	stateBuilder *metrics.StateBuilder,
	executor *actions.Executor,
	rateLimiter *actions.RateLimiter,
	rewardCalc *rl.RewardCalculator,
	cfg *config.Config,
) {
	log.Printf("\n🔮 Starting Inference Mode (continuous monitoring)")

	// In inference mode, disable exploration
	agent.ExplorationRate = 0.0
	step := 0

	for {
		if ctx.Err() != nil {
			break
		}

		step++
		globalStats.Step = step
		reward, _ := runStep(ctx, agent, promClient, stateBuilder, executor, rateLimiter, rewardCalc, cfg, false)
		globalStats.LastReward = reward
		globalStats.TotalReward += reward

		time.Sleep(cfg.PollInterval)
	}
}

func runStep(
	ctx context.Context,
	agent *rl.Agent,
	promClient *metrics.PrometheusClient,
	stateBuilder *metrics.StateBuilder,
	executor *actions.Executor,
	rateLimiter *actions.RateLimiter,
	rewardCalc *rl.RewardCalculator,
	cfg *config.Config,
	training bool,
) (float64, bool) {
	// 1. Collect metrics
	podMetrics, err := promClient.CollectPodMetrics(cfg.Namespace)
	if err != nil {
		log.Printf("⚠️  Failed to collect metrics: %v", err)
		return 0, false
	}

	if len(podMetrics) == 0 {
		log.Printf("⚠️  No pods found in namespace %s", cfg.Namespace)
		return 0, false
	}

	// 2. Build state
	state := stateBuilder.BuildState(podMetrics)
	stateIndex := stateBuilder.StateToIndex(state)
	globalStats.CurrentState = state.String()

	log.Printf("📊 %s [%d pods]", state.String(), len(podMetrics))

	// 3. Select action
	var action rl.Action
	if training {
		action = agent.SelectAction(stateIndex)
	} else {
		action = agent.SelectBestAction(stateIndex)
	}

	// 4. Execute action (if allowed by rate limiter)
	actionTarget := cfg.TargetWorkload
	if action != rl.ActionDoNothing {
		if !rateLimiter.CanExecute(actionTarget) {
			cooldown := rateLimiter.RemainingCooldown(actionTarget)
			log.Printf("⏳ Action %s blocked (cooldown: %v)", action, cooldown)
			action = rl.ActionDoNothing
		} else {
			// IMPROVEMENT: Get fresh pod list RIGHT BEFORE executing RESTART_POD
			if action == rl.ActionRestartPod {
				freshPods, err := promClient.CollectPodMetrics(cfg.Namespace)
				if err == nil && len(freshPods) > 0 {
					podMetrics = freshPods
				}
			}
			
			if err := executeAction(ctx, executor, action, actionTarget, podMetrics, cfg); err != nil {
				log.Printf("❌ Action %s failed: %v", action, err)
			} else {
				log.Printf("✅ Executed: %s", action)
				rateLimiter.RecordAction(actionTarget)
				globalStats.ActionCounts[action.String()]++
			}
		}
	} else {
		log.Printf("💤 Action: DO_NOTHING")
		globalStats.ActionCounts["DO_NOTHING"]++
	}
	globalStats.LastAction = action.String()

	// 5. Wait for action to take effect
	time.Sleep(cfg.ActionDelay)

	// 6. Observe new state
	newPodMetrics, err := promClient.CollectPodMetrics(cfg.Namespace)
	if err != nil {
		log.Printf("⚠️  Failed to collect post-action metrics: %v", err)
		return 0, false
	}

	newState := stateBuilder.BuildState(newPodMetrics)
	newStateIndex := stateBuilder.StateToIndex(newState)

	// 7. Calculate reward
	reward := rewardCalc.CalculateReward(state, newState, action)
	done := rewardCalc.IsTerminalState(newState)

	log.Printf("🏆 Reward: %.2f", reward)

	// 8. Update agent (training only)
	if training {
		agent.Update(stateIndex, action, reward, newStateIndex, done)
	}

	return reward, done
}

func executeAction(ctx context.Context, executor *actions.Executor, action rl.Action, target string, podMetrics []metrics.PodMetrics, cfg *config.Config) error {
	switch action {
	case rl.ActionRestartPod:
		// IMPROVEMENT: Prefer pods with issues, then pick any running pod
		for _, pm := range podMetrics {
			if pm.Phase != "Running" || pm.RestartCount > 0 {
				return executor.RestartPod(ctx, pm.PodName)
			}
		}
		// Pick a running pod (we verified it exists right before)
		for _, pm := range podMetrics {
			if pm.Phase == "Running" || pm.Phase == "" {
				return executor.RestartPod(ctx, pm.PodName)
			}
		}
		if len(podMetrics) > 0 {
			return executor.RestartPod(ctx, podMetrics[0].PodName)
		}
		return fmt.Errorf("no pods available to restart")

	case rl.ActionScaleUp:
		currentReplicas, err := executor.GetDeploymentReplicas(ctx, target)
		if err != nil {
			return err
		}
		// Limit max replicas to prevent runaway scaling
		if currentReplicas >= 10 {
			return fmt.Errorf("already at max replicas (10)")
		}
		return executor.ScaleDeployment(ctx, target, currentReplicas+1)

	case rl.ActionScaleDown:
		currentReplicas, err := executor.GetDeploymentReplicas(ctx, target)
		if err != nil {
			return err
		}
		if currentReplicas > 1 {
			return executor.ScaleDeployment(ctx, target, currentReplicas-1)
		}
		return fmt.Errorf("cannot scale below 1 replica")

	case rl.ActionDoNothing:
		return nil
	}

	return nil
}

// startDashboard starts a simple HTTP server for real-time stats
func startDashboard() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		html := `<!DOCTYPE html>
<html>
<head>
    <title>Self-Healing K8s Dashboard</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; 
               background: #1a1a2e; color: #eee; padding: 20px; }
        .card { background: #16213e; border-radius: 10px; padding: 20px; margin: 10px; display: inline-block; min-width: 200px; }
        .title { color: #4ecca3; font-size: 14px; margin-bottom: 5px; }
        .value { font-size: 32px; font-weight: bold; }
        .grid { display: flex; flex-wrap: wrap; }
        h1 { color: #4ecca3; }
        pre { background: #0f0f1a; padding: 15px; border-radius: 8px; overflow-x: auto; }
    </style>
    <script>
        setInterval(async () => {
            const resp = await fetch('/api/stats');
            const data = await resp.json();
            document.getElementById('stats').innerHTML = JSON.stringify(data, null, 2);
            document.getElementById('episode').innerText = data.episode + '/' + data.total_episodes;
            document.getElementById('step').innerText = data.step;
            document.getElementById('state').innerText = data.current_state;
            document.getElementById('action').innerText = data.last_action;
            document.getElementById('reward').innerText = data.last_reward.toFixed(2);
            document.getElementById('total').innerText = data.total_reward.toFixed(2);
            document.getElementById('epsilon').innerText = data.exploration_rate.toFixed(4);
        }, 1000);
    </script>
</head>
<body>
    <h1>🤖 Self-Healing Kubernetes Dashboard</h1>
    <div class="grid">
        <div class="card"><div class="title">Episode</div><div class="value" id="episode">-</div></div>
        <div class="card"><div class="title">Step</div><div class="value" id="step">-</div></div>
        <div class="card"><div class="title">Current State</div><div class="value" id="state" style="font-size:14px;">-</div></div>
        <div class="card"><div class="title">Last Action</div><div class="value" id="action">-</div></div>
        <div class="card"><div class="title">Last Reward</div><div class="value" id="reward">-</div></div>
        <div class="card"><div class="title">Total Reward</div><div class="value" id="total">-</div></div>
        <div class="card"><div class="title">Exploration (ε)</div><div class="value" id="epsilon">-</div></div>
    </div>
    <h2>Raw Stats</h2>
    <pre id="stats">Loading...</pre>
</body>
</html>`
		w.Write([]byte(html))
	})

	http.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(globalStats)
	})

	http.ListenAndServe(":8080", nil)
}

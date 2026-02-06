package metrics

import (
	"fmt"
	"log"
	"net/http"
	"sync"
)

// MetricsExporter exposes agent metrics for Prometheus scraping
type MetricsExporter struct {
	mu sync.RWMutex

	// Counters
	totalActions     map[string]int
	totalRewards     float64
	totalSteps       int
	totalEpisodes    int
	successfulActions int
	failedActions    int

	// Gauges
	currentState      string
	explorationRate   float64
	qTableSize        int
	replayBufferSize  int
}

// NewMetricsExporter creates a new metrics exporter
func NewMetricsExporter() *MetricsExporter {
	return &MetricsExporter{
		totalActions: make(map[string]int),
	}
}

// RecordAction records an action taken
func (me *MetricsExporter) RecordAction(action string, success bool) {
	me.mu.Lock()
	defer me.mu.Unlock()

	me.totalActions[action]++
	if success {
		me.successfulActions++
	} else {
		me.failedActions++
	}
}

// RecordReward records a reward
func (me *MetricsExporter) RecordReward(reward float64) {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.totalRewards += reward
	me.totalSteps++
}

// RecordEpisode records episode completion
func (me *MetricsExporter) RecordEpisode() {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.totalEpisodes++
}

// UpdateGauges updates gauge values
func (me *MetricsExporter) UpdateGauges(state string, epsilon float64, qTableSize, replaySize int) {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.currentState = state
	me.explorationRate = epsilon
	me.qTableSize = qTableSize
	me.replayBufferSize = replaySize
}

// ServeHTTP serves Prometheus metrics
func (me *MetricsExporter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	me.mu.RLock()
	defer me.mu.RUnlock()

	w.Header().Set("Content-Type", "text/plain")

	// Counters
	fmt.Fprintf(w, "# HELP selfhealing_total_steps Total number of steps taken\n")
	fmt.Fprintf(w, "# TYPE selfhealing_total_steps counter\n")
	fmt.Fprintf(w, "selfhealing_total_steps %d\n\n", me.totalSteps)

	fmt.Fprintf(w, "# HELP selfhealing_total_episodes Total number of episodes completed\n")
	fmt.Fprintf(w, "# TYPE selfhealing_total_episodes counter\n")
	fmt.Fprintf(w, "selfhealing_total_episodes %d\n\n", me.totalEpisodes)

	fmt.Fprintf(w, "# HELP selfhealing_total_rewards Cumulative reward\n")
	fmt.Fprintf(w, "# TYPE selfhealing_total_rewards counter\n")
	fmt.Fprintf(w, "selfhealing_total_rewards %.2f\n\n", me.totalRewards)

	fmt.Fprintf(w, "# HELP selfhealing_actions_total Total actions by type\n")
	fmt.Fprintf(w, "# TYPE selfhealing_actions_total counter\n")
	for action, count := range me.totalActions {
		fmt.Fprintf(w, "selfhealing_actions_total{action=\"%s\"} %d\n", action, count)
	}
	fmt.Fprintf(w, "\n")

	fmt.Fprintf(w, "# HELP selfhealing_actions_success_total Successful actions\n")
	fmt.Fprintf(w, "# TYPE selfhealing_actions_success_total counter\n")
	fmt.Fprintf(w, "selfhealing_actions_success_total %d\n\n", me.successfulActions)

	fmt.Fprintf(w, "# HELP selfhealing_actions_failed_total Failed actions\n")
	fmt.Fprintf(w, "# TYPE selfhealing_actions_failed_total counter\n")
	fmt.Fprintf(w, "selfhealing_actions_failed_total %d\n\n", me.failedActions)

	// Gauges
	fmt.Fprintf(w, "# HELP selfhealing_exploration_rate Current exploration rate (epsilon)\n")
	fmt.Fprintf(w, "# TYPE selfhealing_exploration_rate gauge\n")
	fmt.Fprintf(w, "selfhealing_exploration_rate %.4f\n\n", me.explorationRate)

	fmt.Fprintf(w, "# HELP selfhealing_qtable_size Number of states in Q-table\n")
	fmt.Fprintf(w, "# TYPE selfhealing_qtable_size gauge\n")
	fmt.Fprintf(w, "selfhealing_qtable_size %d\n\n", me.qTableSize)

	fmt.Fprintf(w, "# HELP selfhealing_replay_buffer_size Number of experiences in replay buffer\n")
	fmt.Fprintf(w, "# TYPE selfhealing_replay_buffer_size gauge\n")
	fmt.Fprintf(w, "selfhealing_replay_buffer_size %d\n\n", me.replayBufferSize)
}

// StartMetricsServer starts the Prometheus metrics server
func (me *MetricsExporter) StartMetricsServer(port int) {
	http.Handle("/metrics", me)
	addr := fmt.Sprintf(":%d", port)
	log.Printf("📈 Prometheus metrics available at http://localhost%s/metrics", addr)
	go http.ListenAndServe(addr, nil)
}

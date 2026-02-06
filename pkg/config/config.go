package config

import (
	"os"
	"time"
)

// Config holds all configuration for the self-healing agent
type Config struct {
	// Prometheus settings
	PrometheusURL string

	// Kubernetes settings
	Namespace      string
	TargetWorkload string
	KubeConfig     string

	// Polling settings
	PollInterval   time.Duration
	ActionDelay    time.Duration
	StepsPerEpisode int

	// RL Hyperparameters
	LearningRate    float64 // Alpha
	DiscountFactor  float64 // Gamma
	ExplorationRate float64 // Epsilon
	EpsilonDecay    float64

	// Action rate limiting
	ActionCooldown    time.Duration
	MaxActionsPerHour int

	// State discretization buckets
	CPUBuckets     int
	MemoryBuckets  int
	RestartBuckets int

	// Fast mode for quick training
	FastMode bool
}

// DefaultConfig returns a configuration with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		PrometheusURL:     getEnv("PROMETHEUS_URL", "http://prometheus.self-healing.svc.cluster.local:9090"),
		Namespace:         getEnv("NAMESPACE", "self-healing"),
		TargetWorkload:    getEnv("TARGET_WORKLOAD", "sample-app"),
		KubeConfig:        getEnv("KUBECONFIG", ""),
		PollInterval:      10 * time.Second,
		ActionDelay:       5 * time.Second,
		StepsPerEpisode:   20,
		LearningRate:      0.1,
		DiscountFactor:    0.95,
		ExplorationRate:   1.0,
		EpsilonDecay:      0.995,
		ActionCooldown:    30 * time.Second,
		MaxActionsPerHour: 60,
		CPUBuckets:        5,
		MemoryBuckets:     5,
		RestartBuckets:    4,
		FastMode:          false,
	}
}

// FastConfig returns a configuration optimized for fast training
func FastConfig() *Config {
	cfg := DefaultConfig()
	cfg.PollInterval = 3 * time.Second     // 3s instead of 10s
	cfg.ActionDelay = 2 * time.Second      // 2s instead of 5s
	cfg.StepsPerEpisode = 10               // 10 steps instead of 20
	cfg.ActionCooldown = 10 * time.Second  // 10s instead of 30s
	cfg.EpsilonDecay = 0.9                 // Faster decay for quicker learning
	cfg.FastMode = true
	return cfg
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

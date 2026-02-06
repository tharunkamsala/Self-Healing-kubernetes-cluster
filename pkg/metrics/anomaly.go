package metrics

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// AnomalyDetector detects unusual patterns in metrics
type AnomalyDetector struct {
	mu sync.RWMutex

	// Historical data for each metric
	cpuHistory     []float64
	memoryHistory  []float64
	restartHistory []int

	// Configuration
	windowSize    int
	stdDevThreshold float64

	// Last anomaly times (for cooldown)
	lastAnomalies map[string]time.Time
	cooldown      time.Duration
}

// Anomaly represents a detected anomaly
type Anomaly struct {
	Type      string    `json:"type"`
	Metric    string    `json:"metric"`
	Value     float64   `json:"value"`
	Expected  float64   `json:"expected"`
	Deviation float64   `json:"deviation"`
	Severity  string    `json:"severity"` // low, medium, high, critical
	Timestamp time.Time `json:"timestamp"`
}

// NewAnomalyDetector creates a new anomaly detector
func NewAnomalyDetector(windowSize int, stdDevThreshold float64) *AnomalyDetector {
	return &AnomalyDetector{
		cpuHistory:      make([]float64, 0, windowSize),
		memoryHistory:   make([]float64, 0, windowSize),
		restartHistory:  make([]int, 0, windowSize),
		windowSize:      windowSize,
		stdDevThreshold: stdDevThreshold,
		lastAnomalies:   make(map[string]time.Time),
		cooldown:        1 * time.Minute,
	}
}

// Analyze checks for anomalies in the current metrics
func (ad *AnomalyDetector) Analyze(ctx context.Context, podMetrics []PodMetrics) []Anomaly {
	ad.mu.Lock()
	defer ad.mu.Unlock()

	var anomalies []Anomaly

	if len(podMetrics) == 0 {
		return anomalies
	}

	// Aggregate current metrics
	var totalCPU, totalMemory float64
	var totalRestarts int
	for _, pm := range podMetrics {
		totalCPU += pm.CPUUsage
		totalMemory += pm.MemoryUsage
		totalRestarts += pm.RestartCount
	}
	avgCPU := totalCPU / float64(len(podMetrics))
	avgMemory := totalMemory / float64(len(podMetrics))
	avgRestarts := totalRestarts / len(podMetrics)

	// Check for CPU anomaly
	if cpuAnomaly := ad.checkAnomaly("cpu", avgCPU, ad.cpuHistory); cpuAnomaly != nil {
		anomalies = append(anomalies, *cpuAnomaly)
	}
	ad.cpuHistory = append(ad.cpuHistory, avgCPU)
	if len(ad.cpuHistory) > ad.windowSize {
		ad.cpuHistory = ad.cpuHistory[1:]
	}

	// Check for memory anomaly
	if memAnomaly := ad.checkAnomaly("memory", avgMemory, ad.memoryHistory); memAnomaly != nil {
		anomalies = append(anomalies, *memAnomaly)
	}
	ad.memoryHistory = append(ad.memoryHistory, avgMemory)
	if len(ad.memoryHistory) > ad.windowSize {
		ad.memoryHistory = ad.memoryHistory[1:]
	}

	// Check for restart spike
	if restartAnomaly := ad.checkRestartSpike(avgRestarts); restartAnomaly != nil {
		anomalies = append(anomalies, *restartAnomaly)
	}
	ad.restartHistory = append(ad.restartHistory, avgRestarts)
	if len(ad.restartHistory) > ad.windowSize {
		ad.restartHistory = ad.restartHistory[1:]
	}

	return anomalies
}

func (ad *AnomalyDetector) checkAnomaly(metricName string, current float64, history []float64) *Anomaly {
	if len(history) < 5 {
		return nil // Need baseline
	}

	// Check cooldown
	if lastTime, exists := ad.lastAnomalies[metricName]; exists {
		if time.Since(lastTime) < ad.cooldown {
			return nil
		}
	}

	mean := calculateMean(history)
	stdDev := calculateStdDev(history, mean)

	if stdDev == 0 {
		return nil
	}

	deviation := (current - mean) / stdDev

	if deviation > ad.stdDevThreshold {
		ad.lastAnomalies[metricName] = time.Now()
		severity := "low"
		if deviation > 3 {
			severity = "high"
		} else if deviation > 2 {
			severity = "medium"
		}

		return &Anomaly{
			Type:      "spike",
			Metric:    metricName,
			Value:     current,
			Expected:  mean,
			Deviation: deviation,
			Severity:  severity,
			Timestamp: time.Now(),
		}
	}

	return nil
}

func (ad *AnomalyDetector) checkRestartSpike(current int) *Anomaly {
	if len(ad.restartHistory) < 3 {
		return nil
	}

	// Check cooldown
	if lastTime, exists := ad.lastAnomalies["restarts"]; exists {
		if time.Since(lastTime) < ad.cooldown {
			return nil
		}
	}

	// Check if restarts suddenly increased
	lastValue := ad.restartHistory[len(ad.restartHistory)-1]
	if current > lastValue+2 {
		ad.lastAnomalies["restarts"] = time.Now()
		severity := "medium"
		if current > lastValue+5 {
			severity = "critical"
		}

		return &Anomaly{
			Type:      "restart_spike",
			Metric:    "restarts",
			Value:     float64(current),
			Expected:  float64(lastValue),
			Deviation: float64(current - lastValue),
			Severity:  severity,
			Timestamp: time.Now(),
		}
	}

	return nil
}

func calculateMean(data []float64) float64 {
	if len(data) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range data {
		sum += v
	}
	return sum / float64(len(data))
}

func calculateStdDev(data []float64, mean float64) float64 {
	if len(data) == 0 {
		return 0
	}
	sumSquares := 0.0
	for _, v := range data {
		sumSquares += (v - mean) * (v - mean)
	}
	return sumSquares / float64(len(data))
}

// LogAnomalies logs detected anomalies
func LogAnomalies(anomalies []Anomaly) {
	for _, a := range anomalies {
		icon := "⚠️"
		if a.Severity == "critical" {
			icon = "🚨"
		} else if a.Severity == "high" {
			icon = "🔴"
		}
		log.Printf("%s Anomaly detected: %s %s (value=%.2f, expected=%.2f, deviation=%.2f)",
			icon, a.Severity, a.Metric, a.Value, a.Expected, a.Deviation)
	}
}

// ShouldTakePreemptiveAction recommends if a preemptive action should be taken
func (ad *AnomalyDetector) ShouldTakePreemptiveAction(anomalies []Anomaly) (bool, string) {
	for _, a := range anomalies {
		if a.Severity == "critical" {
			return true, fmt.Sprintf("Critical %s anomaly detected", a.Metric)
		}
		if a.Severity == "high" && a.Metric == "restarts" {
			return true, "High restart rate detected"
		}
	}
	return false, ""
}

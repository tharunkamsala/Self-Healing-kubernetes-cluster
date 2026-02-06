package metrics

import (
	"math"
	"sync"
	"time"
)

// Predictor implements time-series prediction for proactive healing
type Predictor struct {
	mu sync.RWMutex

	// Historical data for predictions
	cpuHistory     []TimestampedValue
	memoryHistory  []TimestampedValue
	restartHistory []TimestampedValue

	// Configuration
	windowSize   int
	emaAlpha     float64 // Exponential moving average smoothing factor
	horizonSteps int     // How many steps ahead to predict
}

// TimestampedValue holds a value with its timestamp
type TimestampedValue struct {
	Timestamp time.Time
	Value     float64
}

// Prediction represents a predicted future state
type Prediction struct {
	Metric          string        `json:"metric"`
	CurrentValue    float64       `json:"current_value"`
	PredictedValue  float64       `json:"predicted_value"`
	Trend           string        `json:"trend"` // "rising", "falling", "stable"
	TrendStrength   float64       `json:"trend_strength"`
	TimeToThreshold time.Duration `json:"time_to_threshold,omitempty"`
	Alert           bool          `json:"alert"`
	AlertMessage    string        `json:"alert_message,omitempty"`
}

// PredictionResult contains predictions for all metrics
type PredictionResult struct {
	Timestamp         time.Time  `json:"timestamp"`
	CPU               Prediction `json:"cpu"`
	Memory            Prediction `json:"memory"`
	Restarts          Prediction `json:"restarts"`
	OverallRisk       string     `json:"overall_risk"` // "low", "medium", "high", "critical"
	RecommendedAction string     `json:"recommended_action"`
}

// Thresholds for predictions
type Thresholds struct {
	CPUCritical     float64
	MemoryCritical  float64
	RestartCritical int
}

// DefaultThresholds returns sensible default thresholds
func DefaultThresholds() Thresholds {
	return Thresholds{
		CPUCritical:     0.85,
		MemoryCritical:  0.85,
		RestartCritical: 5,
	}
}

// NewPredictor creates a new predictor
func NewPredictor(windowSize int) *Predictor {
	return &Predictor{
		cpuHistory:     make([]TimestampedValue, 0, windowSize),
		memoryHistory:  make([]TimestampedValue, 0, windowSize),
		restartHistory: make([]TimestampedValue, 0, windowSize),
		windowSize:     windowSize,
		emaAlpha:       0.3, // Higher = more weight to recent values
		horizonSteps:   5,   // Predict 5 steps ahead
	}
}

// RecordMetrics adds current metrics to history
func (p *Predictor) RecordMetrics(cpu, memory float64, restarts int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()

	p.cpuHistory = append(p.cpuHistory, TimestampedValue{now, cpu})
	p.memoryHistory = append(p.memoryHistory, TimestampedValue{now, memory})
	p.restartHistory = append(p.restartHistory, TimestampedValue{now, float64(restarts)})

	// Trim to window size
	if len(p.cpuHistory) > p.windowSize {
		p.cpuHistory = p.cpuHistory[1:]
	}
	if len(p.memoryHistory) > p.windowSize {
		p.memoryHistory = p.memoryHistory[1:]
	}
	if len(p.restartHistory) > p.windowSize {
		p.restartHistory = p.restartHistory[1:]
	}
}

// Predict generates predictions based on historical data
func (p *Predictor) Predict(thresholds Thresholds) PredictionResult {
	p.mu.RLock()
	defer p.mu.RUnlock()

	result := PredictionResult{
		Timestamp: time.Now(),
	}

	result.CPU = p.predictMetric("cpu", p.cpuHistory, thresholds.CPUCritical)
	result.Memory = p.predictMetric("memory", p.memoryHistory, thresholds.MemoryCritical)
	result.Restarts = p.predictMetric("restarts", p.restartHistory, float64(thresholds.RestartCritical))

	// Determine overall risk
	result.OverallRisk = p.calculateOverallRisk(result)
	result.RecommendedAction = p.recommendAction(result)

	return result
}

func (p *Predictor) predictMetric(name string, history []TimestampedValue, threshold float64) Prediction {
	pred := Prediction{
		Metric: name,
	}

	if len(history) < 3 {
		pred.Trend = "unknown"
		return pred
	}

	// Get current value
	pred.CurrentValue = history[len(history)-1].Value

	// Calculate trend using linear regression
	slope, _ := p.linearRegression(history)
	pred.TrendStrength = math.Abs(slope)

	if slope > 0.01 {
		pred.Trend = "rising"
	} else if slope < -0.01 {
		pred.Trend = "falling"
	} else {
		pred.Trend = "stable"
	}

	// Predict future value using EMA + trend
	emaValue := p.exponentialMovingAverage(history)
	pred.PredictedValue = emaValue + slope*float64(p.horizonSteps)

	// Check if prediction exceeds threshold
	if pred.PredictedValue > threshold && pred.Trend == "rising" {
		pred.Alert = true

		// Estimate time to threshold
		if slope > 0 {
			stepsToThreshold := (threshold - pred.CurrentValue) / slope
			if stepsToThreshold > 0 {
				// Assuming ~10s per step
				pred.TimeToThreshold = time.Duration(stepsToThreshold*10) * time.Second
			}
		}

		pred.AlertMessage = generateAlertMessage(name, pred.CurrentValue, pred.PredictedValue, threshold)
	}

	return pred
}

func (p *Predictor) linearRegression(history []TimestampedValue) (slope, intercept float64) {
	n := float64(len(history))
	if n < 2 {
		return 0, 0
	}

	var sumX, sumY, sumXY, sumX2 float64

	for i, v := range history {
		x := float64(i)
		y := v.Value
		sumX += x
		sumY += y
		sumXY += x * y
		sumX2 += x * x
	}

	denominator := n*sumX2 - sumX*sumX
	if denominator == 0 {
		return 0, sumY / n
	}

	slope = (n*sumXY - sumX*sumY) / denominator
	intercept = (sumY - slope*sumX) / n

	return slope, intercept
}

func (p *Predictor) exponentialMovingAverage(history []TimestampedValue) float64 {
	if len(history) == 0 {
		return 0
	}

	ema := history[0].Value
	for i := 1; i < len(history); i++ {
		ema = p.emaAlpha*history[i].Value + (1-p.emaAlpha)*ema
	}

	return ema
}

func (p *Predictor) calculateOverallRisk(result PredictionResult) string {
	alertCount := 0
	if result.CPU.Alert {
		alertCount++
	}
	if result.Memory.Alert {
		alertCount++
	}
	if result.Restarts.Alert {
		alertCount++
	}

	// Also consider current values being close to thresholds
	if result.CPU.CurrentValue > 0.7 || result.Memory.CurrentValue > 0.7 {
		alertCount++
	}

	switch {
	case alertCount >= 3:
		return "critical"
	case alertCount == 2:
		return "high"
	case alertCount == 1:
		return "medium"
	default:
		return "low"
	}
}

func (p *Predictor) recommendAction(result PredictionResult) string {
	switch result.OverallRisk {
	case "critical":
		return "IMMEDIATE_SCALE_UP"
	case "high":
		if result.Restarts.Alert {
			return "RESTART_UNHEALTHY_PODS"
		}
		return "PREEMPTIVE_SCALE_UP"
	case "medium":
		if result.CPU.Trend == "rising" || result.Memory.Trend == "rising" {
			return "MONITOR_CLOSELY"
		}
		return "NO_ACTION"
	default:
		return "NO_ACTION"
	}
}

func generateAlertMessage(metric string, current, predicted, threshold float64) string {
	switch metric {
	case "cpu":
		return "CPU usage trending toward critical levels. Consider scaling up or optimizing workloads."
	case "memory":
		return "Memory usage trending toward critical levels. Risk of OOM. Consider scaling or investigation."
	case "restarts":
		return "Pod restart rate increasing. Investigate root cause of instability."
	default:
		return "Metric trending toward threshold."
	}
}

// GetTrendSummary returns a human-readable summary of current trends
func (p *Predictor) GetTrendSummary() string {
	p.mu.RLock()
	defer p.mu.RUnlock()

	thresholds := DefaultThresholds()
	result := p.Predict(thresholds)

	return formatTrendSummary(result)
}

func formatTrendSummary(r PredictionResult) string {
	summary := "📊 Trend Summary:\n"
	summary += formatMetricTrend("CPU", r.CPU)
	summary += formatMetricTrend("Memory", r.Memory)
	summary += formatMetricTrend("Restarts", r.Restarts)
	summary += "\n🎯 Risk: " + r.OverallRisk
	if r.RecommendedAction != "NO_ACTION" {
		summary += "\n⚡ Recommended: " + r.RecommendedAction
	}
	return summary
}

func formatMetricTrend(name string, p Prediction) string {
	trendIcon := "→"
	switch p.Trend {
	case "rising":
		trendIcon = "↗️"
	case "falling":
		trendIcon = "↘️"
	}

	alertIcon := ""
	if p.Alert {
		alertIcon = " ⚠️"
	}

	return "  " + name + ": " + trendIcon + " " + p.Trend + alertIcon + "\n"
}

// MovingAverage calculates simple moving average
func MovingAverage(values []float64, window int) float64 {
	if len(values) == 0 {
		return 0
	}

	start := len(values) - window
	if start < 0 {
		start = 0
	}

	sum := 0.0
	count := 0
	for i := start; i < len(values); i++ {
		sum += values[i]
		count++
	}

	return sum / float64(count)
}

// DetectSpike checks if the latest value is a significant spike
func DetectSpike(values []float64, stdDevMultiplier float64) (bool, float64) {
	if len(values) < 5 {
		return false, 0
	}

	// Calculate mean and std dev of all but the last value
	history := values[:len(values)-1]
	latest := values[len(values)-1]

	mean := 0.0
	for _, v := range history {
		mean += v
	}
	mean /= float64(len(history))

	variance := 0.0
	for _, v := range history {
		diff := v - mean
		variance += diff * diff
	}
	variance /= float64(len(history))
	stdDev := math.Sqrt(variance)

	if stdDev == 0 {
		return false, 0
	}

	deviation := (latest - mean) / stdDev

	return deviation > stdDevMultiplier, deviation
}

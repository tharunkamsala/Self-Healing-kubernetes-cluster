package metrics

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// PrometheusClient handles queries to the Prometheus API
type PrometheusClient struct {
	baseURL    string
	httpClient *http.Client
}

// PrometheusResponse represents the API response structure
type PrometheusResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}     `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// PodMetrics holds raw metrics for a single pod
type PodMetrics struct {
	PodName      string
	Namespace    string
	CPUUsage     float64 // CPU usage in cores
	MemoryUsage  float64 // Memory usage in bytes
	RestartCount int
	Phase        string // Running, Pending, Failed, etc.
}

// NewPrometheusClient creates a new Prometheus client
func NewPrometheusClient(baseURL string) *PrometheusClient {
	return &PrometheusClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Query executes a PromQL query and returns the response
func (p *PrometheusClient) Query(query string) (*PrometheusResponse, error) {
	endpoint := fmt.Sprintf("%s/api/v1/query", p.baseURL)
	
	params := url.Values{}
	params.Add("query", query)
	
	resp, err := p.httpClient.Get(fmt.Sprintf("%s?%s", endpoint, params.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to query prometheus: %w", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	
	var result PrometheusResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	
	if result.Status != "success" {
		return nil, fmt.Errorf("query failed with status: %s", result.Status)
	}
	
	return &result, nil
}

// GetPodCPUUsage returns CPU usage for pods in a namespace
func (p *PrometheusClient) GetPodCPUUsage(namespace string) (map[string]float64, error) {
	query := fmt.Sprintf(
		`sum(rate(container_cpu_usage_seconds_total{namespace="%s",container!="",container!="POD"}[1m])) by (pod)`,
		namespace,
	)
	
	resp, err := p.Query(query)
	if err != nil {
		return nil, err
	}
	
	result := make(map[string]float64)
	for _, r := range resp.Data.Result {
		podName := r.Metric["pod"]
		if len(r.Value) >= 2 {
			if val, ok := r.Value[1].(string); ok {
				if parsed, err := strconv.ParseFloat(val, 64); err == nil {
					result[podName] = parsed
				}
			}
		}
	}
	return result, nil
}

// GetPodMemoryUsage returns memory usage for pods in a namespace
func (p *PrometheusClient) GetPodMemoryUsage(namespace string) (map[string]float64, error) {
	query := fmt.Sprintf(
		`sum(container_memory_usage_bytes{namespace="%s",container!="",container!="POD"}) by (pod)`,
		namespace,
	)
	
	resp, err := p.Query(query)
	if err != nil {
		return nil, err
	}
	
	result := make(map[string]float64)
	for _, r := range resp.Data.Result {
		podName := r.Metric["pod"]
		if len(r.Value) >= 2 {
			if val, ok := r.Value[1].(string); ok {
				if parsed, err := strconv.ParseFloat(val, 64); err == nil {
					result[podName] = parsed
				}
			}
		}
	}
	return result, nil
}

// GetPodRestartCounts returns restart counts for pods in a namespace
func (p *PrometheusClient) GetPodRestartCounts(namespace string) (map[string]int, error) {
	query := fmt.Sprintf(
		`sum(kube_pod_container_status_restarts_total{namespace="%s"}) by (pod)`,
		namespace,
	)
	
	resp, err := p.Query(query)
	if err != nil {
		return nil, err
	}
	
	result := make(map[string]int)
	for _, r := range resp.Data.Result {
		podName := r.Metric["pod"]
		if len(r.Value) >= 2 {
			if val, ok := r.Value[1].(string); ok {
				if parsed, err := strconv.ParseFloat(val, 64); err == nil {
					result[podName] = int(parsed)
				}
			}
		}
	}
	return result, nil
}

// GetPodPhases returns the phase of each pod in a namespace
func (p *PrometheusClient) GetPodPhases(namespace string) (map[string]string, error) {
	query := fmt.Sprintf(
		`kube_pod_status_phase{namespace="%s"} == 1`,
		namespace,
	)
	
	resp, err := p.Query(query)
	if err != nil {
		return nil, err
	}
	
	result := make(map[string]string)
	for _, r := range resp.Data.Result {
		podName := r.Metric["pod"]
		phase := r.Metric["phase"]
		result[podName] = phase
	}
	return result, nil
}

// CollectPodMetrics gathers all metrics for pods in a namespace
func (p *PrometheusClient) CollectPodMetrics(namespace string) ([]PodMetrics, error) {
	cpuUsage, err := p.GetPodCPUUsage(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to get CPU usage: %w", err)
	}
	
	memUsage, err := p.GetPodMemoryUsage(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to get memory usage: %w", err)
	}
	
	restarts, err := p.GetPodRestartCounts(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to get restart counts: %w", err)
	}
	
	phases, err := p.GetPodPhases(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to get pod phases: %w", err)
	}
	
	// Combine all metrics by pod name
	podSet := make(map[string]bool)
	for pod := range cpuUsage {
		podSet[pod] = true
	}
	for pod := range memUsage {
		podSet[pod] = true
	}
	
	var metrics []PodMetrics
	for pod := range podSet {
		m := PodMetrics{
			PodName:      pod,
			Namespace:    namespace,
			CPUUsage:     cpuUsage[pod],
			MemoryUsage:  memUsage[pod],
			RestartCount: restarts[pod],
			Phase:        phases[pod],
		}
		if m.Phase == "" {
			m.Phase = "Unknown"
		}
		metrics = append(metrics, m)
	}
	
	return metrics, nil
}

package actions

import (
	"context"
	"fmt"
	"log"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// HPAManager manages Horizontal Pod Autoscaler interactions
type HPAManager struct {
	executor *Executor
}

// NewHPAManager creates a new HPA manager
func NewHPAManager(executor *Executor) *HPAManager {
	return &HPAManager{executor: executor}
}

// GetHPA returns the HPA for a deployment if it exists
func (h *HPAManager) GetHPA(ctx context.Context, deploymentName string) (*autoscalingv2.HorizontalPodAutoscaler, error) {
	hpaList, err := h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	for _, hpa := range hpaList.Items {
		if hpa.Spec.ScaleTargetRef.Name == deploymentName {
			return &hpa, nil
		}
	}

	return nil, fmt.Errorf("no HPA found for deployment %s", deploymentName)
}

// SetMinReplicas sets the minimum replicas for an HPA
func (h *HPAManager) SetMinReplicas(ctx context.Context, hpaName string, minReplicas int32) error {
	hpa, err := h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Get(ctx, hpaName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	hpa.Spec.MinReplicas = &minReplicas

	_, err = h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Update(ctx, hpa, metav1.UpdateOptions{})
	if err != nil {
		return err
	}

	log.Printf("[ACTION] Set HPA %s min replicas to %d", hpaName, minReplicas)
	return nil
}

// SetMaxReplicas sets the maximum replicas for an HPA
func (h *HPAManager) SetMaxReplicas(ctx context.Context, hpaName string, maxReplicas int32) error {
	hpa, err := h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Get(ctx, hpaName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	hpa.Spec.MaxReplicas = maxReplicas

	_, err = h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Update(ctx, hpa, metav1.UpdateOptions{})
	if err != nil {
		return err
	}

	log.Printf("[ACTION] Set HPA %s max replicas to %d", hpaName, maxReplicas)
	return nil
}

// AdjustCPUThreshold adjusts the CPU target utilization threshold
func (h *HPAManager) AdjustCPUThreshold(ctx context.Context, hpaName string, targetPercent int32) error {
	hpa, err := h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Get(ctx, hpaName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	// Find and update CPU metric
	for i := range hpa.Spec.Metrics {
		metric := &hpa.Spec.Metrics[i]
		if metric.Type == autoscalingv2.ResourceMetricSourceType &&
			metric.Resource != nil &&
			metric.Resource.Name == "cpu" {
			metric.Resource.Target.AverageUtilization = &targetPercent
			break
		}
	}

	_, err = h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Update(ctx, hpa, metav1.UpdateOptions{})
	if err != nil {
		return err
	}

	log.Printf("[ACTION] Set HPA %s CPU threshold to %d%%", hpaName, targetPercent)
	return nil
}

// GetHPAStatus returns current HPA status
func (h *HPAManager) GetHPAStatus(ctx context.Context, hpaName string) (*HPAStatus, error) {
	hpa, err := h.executor.clientset.AutoscalingV2().HorizontalPodAutoscalers(h.executor.namespace).
		Get(ctx, hpaName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	status := &HPAStatus{
		Name:            hpa.Name,
		CurrentReplicas: hpa.Status.CurrentReplicas,
		DesiredReplicas: hpa.Status.DesiredReplicas,
		MaxReplicas:     hpa.Spec.MaxReplicas,
	}

	if hpa.Spec.MinReplicas != nil {
		status.MinReplicas = *hpa.Spec.MinReplicas
	}

	return status, nil
}

// HPAStatus holds HPA status information
type HPAStatus struct {
	Name            string
	CurrentReplicas int32
	DesiredReplicas int32
	MinReplicas     int32
	MaxReplicas     int32
}

// IsAtMax returns true if HPA is at max replicas
func (s *HPAStatus) IsAtMax() bool {
	return s.CurrentReplicas >= s.MaxReplicas
}

// IsAtMin returns true if HPA is at min replicas
func (s *HPAStatus) IsAtMin() bool {
	return s.CurrentReplicas <= s.MinReplicas
}

package actions

import (
	"context"
	"fmt"
	"log"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ResourceAdjuster handles resource limit/request adjustments
type ResourceAdjuster struct {
	executor *Executor
}

// NewResourceAdjuster creates a new resource adjuster
func NewResourceAdjuster(executor *Executor) *ResourceAdjuster {
	return &ResourceAdjuster{executor: executor}
}

// IncreaseCPULimit increases CPU limits for a deployment
func (ra *ResourceAdjuster) IncreaseCPULimit(ctx context.Context, deploymentName string, percentIncrease int) error {
	deployment, err := ra.executor.clientset.AppsV1().Deployments(ra.executor.namespace).
		Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get deployment: %w", err)
	}

	// Update container resources
	for i := range deployment.Spec.Template.Spec.Containers {
		container := &deployment.Spec.Template.Spec.Containers[i]
		if container.Resources.Limits == nil {
			container.Resources.Limits = make(corev1.ResourceList)
		}

		currentCPU := container.Resources.Limits.Cpu()
		if currentCPU.IsZero() {
			// Set default if not set
			container.Resources.Limits[corev1.ResourceCPU] = resource.MustParse("200m")
		} else {
			// Increase by percentage
			newValue := currentCPU.MilliValue() * int64(100+percentIncrease) / 100
			container.Resources.Limits[corev1.ResourceCPU] = *resource.NewMilliQuantity(newValue, resource.DecimalSI)
		}
	}

	_, err = ra.executor.clientset.AppsV1().Deployments(ra.executor.namespace).
		Update(ctx, deployment, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update deployment: %w", err)
	}

	log.Printf("[ACTION] Increased CPU limit for %s by %d%%", deploymentName, percentIncrease)
	return nil
}

// IncreaseMemoryLimit increases memory limits for a deployment
func (ra *ResourceAdjuster) IncreaseMemoryLimit(ctx context.Context, deploymentName string, percentIncrease int) error {
	deployment, err := ra.executor.clientset.AppsV1().Deployments(ra.executor.namespace).
		Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get deployment: %w", err)
	}

	// Update container resources
	for i := range deployment.Spec.Template.Spec.Containers {
		container := &deployment.Spec.Template.Spec.Containers[i]
		if container.Resources.Limits == nil {
			container.Resources.Limits = make(corev1.ResourceList)
		}

		currentMem := container.Resources.Limits.Memory()
		if currentMem.IsZero() {
			// Set default if not set
			container.Resources.Limits[corev1.ResourceMemory] = resource.MustParse("256Mi")
		} else {
			// Increase by percentage
			newValue := currentMem.Value() * int64(100+percentIncrease) / 100
			container.Resources.Limits[corev1.ResourceMemory] = *resource.NewQuantity(newValue, resource.BinarySI)
		}
	}

	_, err = ra.executor.clientset.AppsV1().Deployments(ra.executor.namespace).
		Update(ctx, deployment, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update deployment: %w", err)
	}

	log.Printf("[ACTION] Increased memory limit for %s by %d%%", deploymentName, percentIncrease)
	return nil
}

// GetCurrentResources returns current resource limits for a deployment
func (ra *ResourceAdjuster) GetCurrentResources(ctx context.Context, deploymentName string) (map[string]string, error) {
	deployment, err := ra.executor.clientset.AppsV1().Deployments(ra.executor.namespace).
		Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	resources := make(map[string]string)
	for _, container := range deployment.Spec.Template.Spec.Containers {
		prefix := container.Name + "_"
		if container.Resources.Limits != nil {
			if cpu := container.Resources.Limits.Cpu(); !cpu.IsZero() {
				resources[prefix+"cpu_limit"] = cpu.String()
			}
			if mem := container.Resources.Limits.Memory(); !mem.IsZero() {
				resources[prefix+"memory_limit"] = mem.String()
			}
		}
		if container.Resources.Requests != nil {
			if cpu := container.Resources.Requests.Cpu(); !cpu.IsZero() {
				resources[prefix+"cpu_request"] = cpu.String()
			}
			if mem := container.Resources.Requests.Memory(); !mem.IsZero() {
				resources[prefix+"memory_request"] = mem.String()
			}
		}
	}

	return resources, nil
}

package actions

import (
	"context"
	"fmt"
	"log"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Executor handles Kubernetes API operations for self-healing actions
type Executor struct {
	clientset *kubernetes.Clientset
	namespace string
}

// NewExecutor creates a new Kubernetes executor
// If kubeconfig is empty, it will try in-cluster config first
func NewExecutor(kubeconfig, namespace string) (*Executor, error) {
	var config *rest.Config
	var err error

	if kubeconfig != "" {
		// Use the provided kubeconfig
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
	} else {
		// Try in-cluster config first
		config, err = rest.InClusterConfig()
		if err != nil {
			// Fall back to default kubeconfig location
			loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
			configOverrides := &clientcmd.ConfigOverrides{}
			kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)
			config, err = kubeConfig.ClientConfig()
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes client: %w", err)
	}

	return &Executor{
		clientset: clientset,
		namespace: namespace,
	}, nil
}

// validateName checks if a Kubernetes resource name is valid
func validateName(name string) error {
	if name == "" {
		return fmt.Errorf("name cannot be empty")
	}
	if len(name) > 253 {
		return fmt.Errorf("name too long (max 253 chars)")
	}
	// Basic validation - K8s names should be alphanumeric with dashes
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.') {
			return fmt.Errorf("invalid character in name: %c", c)
		}
	}
	return nil
}

// RestartPod deletes a pod, allowing the controller to recreate it
func (e *Executor) RestartPod(ctx context.Context, podName string) error {
	// Input validation
	if err := validateName(podName); err != nil {
		return fmt.Errorf("invalid pod name: %w", err)
	}

	log.Printf("[ACTION] Restarting pod: %s/%s", e.namespace, podName)

	err := e.clientset.CoreV1().Pods(e.namespace).Delete(ctx, podName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod %s: %w", podName, err)
	}

	log.Printf("[ACTION] Pod %s deleted, controller will recreate", podName)
	return nil
}

// ScaleDeployment changes the replica count of a deployment
func (e *Executor) ScaleDeployment(ctx context.Context, deploymentName string, replicas int32) error {
	// Input validation
	if err := validateName(deploymentName); err != nil {
		return fmt.Errorf("invalid deployment name: %w", err)
	}
	if replicas < 0 {
		return fmt.Errorf("replicas cannot be negative: %d", replicas)
	}
	if replicas > 100 {
		return fmt.Errorf("replicas too high (max 100): %d", replicas)
	}

	log.Printf("[ACTION] Scaling deployment %s/%s to %d replicas", e.namespace, deploymentName, replicas)

	deployment, err := e.clientset.AppsV1().Deployments(e.namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get deployment %s: %w", deploymentName, err)
	}

	deployment.Spec.Replicas = &replicas

	_, err = e.clientset.AppsV1().Deployments(e.namespace).Update(ctx, deployment, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update deployment %s: %w", deploymentName, err)
	}

	log.Printf("[ACTION] Deployment %s scaled to %d replicas", deploymentName, replicas)
	return nil
}

// GetDeploymentReplicas returns the current desired replica count
func (e *Executor) GetDeploymentReplicas(ctx context.Context, deploymentName string) (int32, error) {
	deployment, err := e.clientset.AppsV1().Deployments(e.namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return 0, fmt.Errorf("failed to get deployment %s: %w", deploymentName, err)
	}

	if deployment.Spec.Replicas == nil {
		return 1, nil // Default to 1 if not set
	}
	return *deployment.Spec.Replicas, nil
}

// ReschedulePod cordons the node and deletes the pod to reschedule elsewhere
// Note: This is a simplified version that just deletes the pod
func (e *Executor) ReschedulePod(ctx context.Context, podName string) error {
	log.Printf("[ACTION] Rescheduling pod: %s/%s", e.namespace, podName)

	// Get pod info to know which node it's on
	pod, err := e.clientset.CoreV1().Pods(e.namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get pod %s: %w", podName, err)
	}

	log.Printf("[ACTION] Pod %s is on node %s, deleting to reschedule", podName, pod.Spec.NodeName)

	// Delete the pod - the scheduler will place it on a suitable node
	err = e.clientset.CoreV1().Pods(e.namespace).Delete(ctx, podName, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod %s: %w", podName, err)
	}

	return nil
}

// ListPods returns all pods in the namespace matching the label selector
func (e *Executor) ListPods(ctx context.Context, labelSelector string) ([]string, error) {
	pods, err := e.clientset.CoreV1().Pods(e.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list pods: %w", err)
	}

	var names []string
	for _, pod := range pods.Items {
		names = append(names, pod.Name)
	}
	return names, nil
}

// GetPodStatus returns the phase of a specific pod
func (e *Executor) GetPodStatus(ctx context.Context, podName string) (string, error) {
	pod, err := e.clientset.CoreV1().Pods(e.namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("failed to get pod %s: %w", podName, err)
	}
	return string(pod.Status.Phase), nil
}

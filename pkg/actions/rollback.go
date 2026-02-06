package actions

import (
	"context"
	"fmt"
	"log"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// RollbackManager handles deployment rollbacks
type RollbackManager struct {
	executor *Executor
}

// NewRollbackManager creates a new rollback manager
func NewRollbackManager(executor *Executor) *RollbackManager {
	return &RollbackManager{executor: executor}
}

// Rollback rolls back a deployment to the previous revision
func (rm *RollbackManager) Rollback(ctx context.Context, deploymentName string) error {
	// Get deployment
	deployment, err := rm.executor.clientset.AppsV1().Deployments(rm.executor.namespace).
		Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get deployment: %w", err)
	}

	// Get current revision
	currentRevision := deployment.Annotations["deployment.kubernetes.io/revision"]

	// Get ReplicaSets for this deployment
	selector, err := metav1.LabelSelectorAsSelector(deployment.Spec.Selector)
	if err != nil {
		return fmt.Errorf("failed to parse selector: %w", err)
	}

	rsList, err := rm.executor.clientset.AppsV1().ReplicaSets(rm.executor.namespace).
		List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return fmt.Errorf("failed to list replicasets: %w", err)
	}

	// Find previous revision
	var previousRS *appsv1.ReplicaSet
	for i := range rsList.Items {
		rs := &rsList.Items[i]
		if rs.Annotations["deployment.kubernetes.io/revision"] != currentRevision {
			if previousRS == nil || rs.CreationTimestamp.After(previousRS.CreationTimestamp.Time) {
				previousRS = rs
			}
		}
	}

	if previousRS == nil {
		return fmt.Errorf("no previous revision found for deployment %s", deploymentName)
	}

	// Perform rollback by updating deployment spec to match previous RS
	deployment.Spec.Template = previousRS.Spec.Template

	_, err = rm.executor.clientset.AppsV1().Deployments(rm.executor.namespace).
		Update(ctx, deployment, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to rollback deployment: %w", err)
	}

	log.Printf("[ACTION] Rolled back deployment %s to previous revision", deploymentName)
	return nil
}

// GetRevisionHistory returns the revision history for a deployment
func (rm *RollbackManager) GetRevisionHistory(ctx context.Context, deploymentName string) ([]RevisionInfo, error) {
	deployment, err := rm.executor.clientset.AppsV1().Deployments(rm.executor.namespace).
		Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}

	selector, err := metav1.LabelSelectorAsSelector(deployment.Spec.Selector)
	if err != nil {
		return nil, err
	}

	rsList, err := rm.executor.clientset.AppsV1().ReplicaSets(rm.executor.namespace).
		List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return nil, err
	}

	var revisions []RevisionInfo
	for _, rs := range rsList.Items {
		rev := RevisionInfo{
			Revision:    rs.Annotations["deployment.kubernetes.io/revision"],
			CreatedAt:   rs.CreationTimestamp.Time,
			Replicas:    *rs.Spec.Replicas,
			Ready:       rs.Status.ReadyReplicas,
			Name:        rs.Name,
		}
		revisions = append(revisions, rev)
	}

	return revisions, nil
}

// RevisionInfo holds information about a deployment revision
type RevisionInfo struct {
	Revision  string
	CreatedAt time.Time
	Replicas  int32
	Ready     int32
	Name      string
}

// CanRollback returns true if the deployment has previous revisions
func (rm *RollbackManager) CanRollback(ctx context.Context, deploymentName string) (bool, error) {
	revisions, err := rm.GetRevisionHistory(ctx, deploymentName)
	if err != nil {
		return false, err
	}
	return len(revisions) > 1, nil
}

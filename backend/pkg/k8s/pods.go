/*
 * File: backend/pkg/k8s/pods.go
 * Author: Tariq Scott
 * Date: July 27, 2026
 * Description: Provides pod listing, filtering, and status extraction for
 *              KubeGazer. Maps corev1.Pod resources to lightweight PodSummary
 *              DTOs, handling termination grace periods and container wait states.
 */

package k8s

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type PodSummary struct {
	Name      string   `json:"name"`
	Namespace string   `json:"namespace"`
	Status    string   `json:"status"`
	Restarts  int32    `json:"restarts"`
	Images    []string `json:"images"`
	// Containers holds main container names, parallel to Images. The UI
	// needs names to offer a container picker for multi-container logs.
	Containers []string      `json:"containers"`
	Node       string        `json:"node"`
	Age        time.Duration `json:"age"` // nanoseconds on the wire
}

// ListPods returns a PodSummary per pod. namespace == "" lists cluster-wide
func ListPods(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]PodSummary, error) {
	list, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	summaries := make([]PodSummary, 0, len(list.Items))
	for _, pod := range list.Items {
		summaries = append(summaries, toPodSummary(pod))
	}
	return summaries, nil
}

// getPodStatus reports the most specific status available for a pod.
//
// Phase alone is too coarse: a pod stuck in CrashLoopBackOff still reads
// as Running, and one that cannot pull its image still reads as Pending.
// The container waiting reason is where the actual diagnosis lives, so it
// wins over the phase. Init containers are checked first because a pod
// blocked in init never starts its main containers at all.
//
// Terminated reasons are deliberately not surfaced here. A healthy pod's
// init containers terminate with reason Completed, so reporting terminated
// reasons unconditionally would label healthy pods "Completed".
func getPodStatus(pod corev1.Pod) string {
	if pod.DeletionTimestamp != nil {
		return "Terminating"
	}
	for _, cs := range pod.Status.InitContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			return cs.State.Waiting.Reason
		}
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			return cs.State.Waiting.Reason
		}
	}
	return string(pod.Status.Phase)
}

func toPodSummary(pod corev1.Pod) PodSummary {
	status := getPodStatus(pod)

	var restarts int32
	var images []string
	var containers []string

	// Decision #2: Include init container restarts as well
	for _, containerStatus := range pod.Status.ContainerStatuses {
		restarts += containerStatus.RestartCount
		images = append(images, containerStatus.Image)
		containers = append(containers, containerStatus.Name)
	}

	for _, initStatus := range pod.Status.InitContainerStatuses {
		restarts += initStatus.RestartCount
		// images = append(images, initStatus.Image) <-- unsure if needed, may clog UI
	}

	return PodSummary{
		Name:       pod.Name,
		Namespace:  pod.Namespace,
		Status:     status,
		Node:       pod.Spec.NodeName,
		Age:        time.Since(pod.CreationTimestamp.Time),
		Restarts:   restarts,
		Images:     images,
		Containers: containers,
	}
}

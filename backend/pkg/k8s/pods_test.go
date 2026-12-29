package k8s

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func waiting(reason string) corev1.ContainerState {
	return corev1.ContainerState{
		Waiting: &corev1.ContainerStateWaiting{Reason: reason},
	}
}

func terminated(reason string) corev1.ContainerState {
	return corev1.ContainerState{
		Terminated: &corev1.ContainerStateTerminated{Reason: reason},
	}
}

func TestGetPodStatus(t *testing.T) {
	now := metav1.Now()

	tests := []struct {
		name string
		pod  corev1.Pod
		want string
	}{
		{
			name: "terminating wins over everything",
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{DeletionTimestamp: &now},
				Status: corev1.PodStatus{
					Phase: corev1.PodRunning,
					ContainerStatuses: []corev1.ContainerStatus{
						{State: waiting("CrashLoopBackOff")},
					},
				},
			},
			want: "Terminating",
		},
		{
			name: "crashloop surfaces instead of bare Running phase",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodRunning,
					ContainerStatuses: []corev1.ContainerStatus{
						{State: waiting("CrashLoopBackOff"), RestartCount: 7},
					},
				},
			},
			want: "CrashLoopBackOff",
		},
		{
			name: "image pull failure surfaces instead of bare Pending phase",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodPending,
					ContainerStatuses: []corev1.ContainerStatus{
						{State: waiting("ImagePullBackOff")},
					},
				},
			},
			want: "ImagePullBackOff",
		},
		{
			name: "init container waiting wins over main container waiting",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodPending,
					InitContainerStatuses: []corev1.ContainerStatus{
						{State: waiting("PodInitializing")},
					},
					ContainerStatuses: []corev1.ContainerStatus{
						{State: waiting("ContainerCreating")},
					},
				},
			},
			want: "PodInitializing",
		},
		{
			name: "healthy pod with completed init container stays Running",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodRunning,
					InitContainerStatuses: []corev1.ContainerStatus{
						{State: terminated("Completed")},
					},
					ContainerStatuses: []corev1.ContainerStatus{
						{State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
					},
				},
			},
			want: "Running",
		},
		{
			name: "empty waiting reason falls back to phase",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodPending,
					ContainerStatuses: []corev1.ContainerStatus{
						{State: waiting("")},
					},
				},
			},
			want: "Pending",
		},
		{
			name: "no container statuses falls back to phase",
			pod: corev1.Pod{
				Status: corev1.PodStatus{Phase: corev1.PodSucceeded},
			},
			want: "Succeeded",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := getPodStatus(tt.pod); got != tt.want {
				t.Errorf("getPodStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestToPodSummaryRestartsAndImages(t *testing.T) {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "billing-abc", Namespace: "prod"},
		Spec:       corev1.PodSpec{NodeName: "node-3"},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			InitContainerStatuses: []corev1.ContainerStatus{
				{Image: "init:1.0", RestartCount: 2},
			},
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "billing", Image: "billing:1.4", RestartCount: 7},
				{Name: "sidecar", Image: "sidecar:0.9", RestartCount: 1},
			},
		},
	}

	got := toPodSummary(pod)

	if got.Restarts != 10 {
		t.Errorf("Restarts = %d, want 10 (init restarts included)", got.Restarts)
	}
	if len(got.Images) != 2 || got.Images[0] != "billing:1.4" || got.Images[1] != "sidecar:0.9" {
		t.Errorf("Images = %v, want main container images only", got.Images)
	}
	if len(got.Containers) != 2 || got.Containers[0] != "billing" || got.Containers[1] != "sidecar" {
		t.Errorf("Containers = %v, want main container names", got.Containers)
	}
	if got.Node != "node-3" {
		t.Errorf("Node = %q, want node-3", got.Node)
	}
}

package k8s

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// captureLogOptions installs a reactor that records the PodLogOptions the
// fake clientset was called with and returns canned log output.
func captureLogOptions(t *testing.T, clientset *fake.Clientset) **corev1.PodLogOptions {
	t.Helper()
	var captured *corev1.PodLogOptions
	clientset.PrependReactor("get", "pods", func(action ktesting.Action) (bool, runtime.Object, error) {
		generic, ok := action.(ktesting.GenericAction)
		if !ok || generic.GetSubresource() != "log" {
			return false, nil, nil
		}
		opts, ok := generic.GetValue().(*corev1.PodLogOptions)
		if !ok {
			t.Fatalf("log options type = %T, want *corev1.PodLogOptions", generic.GetValue())
		}
		captured = opts
		return true, &runtime.Unknown{Raw: []byte("line one\nline two\n")}, nil
	})
	return &captured
}

func TestGetPodLogsDefaults(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	captured := captureLogOptions(t, clientset)

	logs, err := GetPodLogs(context.Background(), clientset, "prod", "billing-abc", LogOptions{})
	if err != nil {
		t.Fatalf("GetPodLogs: %v", err)
	}
	if logs != "line one\nline two\n" {
		t.Errorf("logs = %q, want canned output", logs)
	}
	if (*captured).TailLines == nil || *(*captured).TailLines != DefaultTailLines {
		t.Errorf("TailLines = %v, want default %d", (*captured).TailLines, DefaultTailLines)
	}
}

func TestGetPodLogsOptionsAndCap(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	captured := captureLogOptions(t, clientset)

	_, err := GetPodLogs(context.Background(), clientset, "prod", "billing-abc", LogOptions{
		Container:  "billing",
		TailLines:  MaxTailLines * 10,
		Previous:   true,
		Timestamps: true,
	})
	if err != nil {
		t.Fatalf("GetPodLogs: %v", err)
	}
	opts := *captured
	if opts.Container != "billing" || !opts.Previous || !opts.Timestamps {
		t.Errorf("options not passed through: %+v", opts)
	}
	if opts.TailLines == nil || *opts.TailLines != MaxTailLines {
		t.Errorf("TailLines = %v, want capped at %d", opts.TailLines, MaxTailLines)
	}
}

/*
 * File: backend/pkg/k8s/logs.go
 * Author: Tariq Scott
 * Date: 2026-12-17
 * Description: Pod log retrieval for KubeGazer. Wraps the pods/log
 *              subresource so pkg/api never touches client-go types.
 */

package k8s

import (
	"context"
	"io"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
)

// DefaultTailLines bounds a log response when the caller does not ask
// for a specific amount. A chatty pod can have gigabytes of logs; the
// API should never try to ship all of it by default.
const DefaultTailLines = 500

// MaxTailLines caps even an explicit tailLines request.
const MaxTailLines = 10000

// LogOptions is the small set of log knobs the API exposes. It maps onto
// corev1.PodLogOptions without leaking that type above this package.
type LogOptions struct {
	// Container selects one container in a multi-container pod. Empty
	// lets the API server pick, which errors if the pod has more than
	// one container and none is marked default.
	Container string
	// TailLines is how many lines from the end of the log to return.
	// Zero means DefaultTailLines; values above MaxTailLines are capped.
	TailLines int64
	// Previous returns logs from the previous terminated container
	// instance. This is the one you want for a CrashLoopBackOff pod:
	// the current instance may not have produced anything yet.
	Previous bool
	// Timestamps prefixes each line with an RFC3339 timestamp.
	Timestamps bool
}

// GetPodLogs returns the logs for one pod as plain text.
func GetPodLogs(ctx context.Context, clientset kubernetes.Interface, namespace, name string, opts LogOptions) (string, error) {
	tail := opts.TailLines
	if tail <= 0 {
		tail = DefaultTailLines
	}
	if tail > MaxTailLines {
		tail = MaxTailLines
	}

	req := clientset.CoreV1().Pods(namespace).GetLogs(name, &corev1.PodLogOptions{
		Container:  opts.Container,
		TailLines:  &tail,
		Previous:   opts.Previous,
		Timestamps: opts.Timestamps,
	})

	stream, err := req.Stream(ctx)
	if err != nil {
		return "", err
	}
	defer stream.Close()

	body, err := io.ReadAll(stream)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

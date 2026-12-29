package k8s

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func syncedCache(t *testing.T, objects ...*corev1.Pod) *Cache {
	t.Helper()
	clientset := fake.NewSimpleClientset()
	for _, pod := range objects {
		if _, err := clientset.CoreV1().Pods(pod.Namespace).Create(context.Background(), pod, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	cache := NewCache(clientset)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cache.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return cache
}

func TestCachePodsFromInformer(t *testing.T) {
	cache := syncedCache(t,
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "billing-abc", Namespace: "prod"}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "coredns-xyz", Namespace: "kube-system"}},
	)

	all, err := cache.Pods("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("Pods(\"\") = %d pods, want 2", len(all))
	}
	prod, err := cache.Pods("prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(prod) != 1 || prod[0].Name != "billing-abc" {
		t.Errorf("Pods(prod) = %+v, want just billing-abc", prod)
	}
}

func TestCacheEventsSortedAndLimited(t *testing.T) {
	now := time.Now()
	clientset := fake.NewSimpleClientset()
	events := []*corev1.Event{
		{
			ObjectMeta:     metav1.ObjectMeta{Name: "old", Namespace: "prod"},
			Type:           corev1.EventTypeNormal,
			Reason:         "Scheduled",
			LastTimestamp:  metav1.NewTime(now.Add(-time.Hour)),
			FirstTimestamp: metav1.NewTime(now.Add(-time.Hour)),
		},
		{
			ObjectMeta:     metav1.ObjectMeta{Name: "new", Namespace: "prod"},
			Type:           corev1.EventTypeWarning,
			Reason:         "BackOff",
			Message:        "Back-off restarting failed container",
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "billing-abc"},
			Count:          7,
			LastTimestamp:  metav1.NewTime(now),
			FirstTimestamp: metav1.NewTime(now.Add(-30 * time.Minute)),
		},
		{
			ObjectMeta:    metav1.ObjectMeta{Name: "other-ns", Namespace: "kube-system"},
			Type:          corev1.EventTypeNormal,
			Reason:        "Started",
			LastTimestamp: metav1.NewTime(now.Add(time.Minute)),
		},
	}
	for _, event := range events {
		if _, err := clientset.CoreV1().Events(event.Namespace).Create(context.Background(), event, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	cache := NewCache(clientset)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cache.Start(ctx); err != nil {
		t.Fatal(err)
	}

	got, err := cache.Events("prod", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("Events(prod) = %d, want 2", len(got))
	}
	if got[0].Reason != "BackOff" || got[0].InvolvedName != "billing-abc" || got[0].Count != 7 {
		t.Errorf("most recent event = %+v, want the BackOff warning first", got[0])
	}

	limited, err := cache.Events("", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 1 {
		t.Errorf("Events with limit 1 = %d, want 1", len(limited))
	}
}

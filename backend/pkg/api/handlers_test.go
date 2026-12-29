package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/tariqsco/kubegazer/backend/pkg/k8s"
)

func testServer() *Server {
	node := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-1"},
		Status: corev1.NodeStatus{
			Capacity: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("4"),
				corev1.ResourceMemory: resource.MustParse("8Gi"),
			},
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
			NodeInfo: corev1.NodeSystemInfo{KubeletVersion: "v1.36.0", OSImage: "Debian 13"},
		},
	}
	billing := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "billing-abc", Namespace: "prod"},
		Spec:       corev1.PodSpec{NodeName: "node-1"},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{
				{
					Image:        "billing:1.4",
					RestartCount: 7,
					State: corev1.ContainerState{
						Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
					},
				},
			},
		},
	}
	dns := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "coredns-xyz", Namespace: "kube-system"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	backoff := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "billing-backoff", Namespace: "prod"},
		Type:           corev1.EventTypeWarning,
		Reason:         "BackOff",
		Message:        "Back-off restarting failed container",
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "billing-abc"},
		Count:          7,
	}
	clientset := fake.NewSimpleClientset(node, billing, dns, backoff)
	cache := k8s.NewCache(clientset)
	// The informers run for the life of the test binary; syncing here
	// is what makes list reads deterministic.
	if err := cache.Start(context.Background()); err != nil {
		panic(err)
	}
	return NewServer(clientset, cache)
}

func get(t *testing.T, s *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, body: %s", path, rec.Code, rec.Body.String())
	}
	return rec
}

func TestHandleListNodes(t *testing.T) {
	rec := get(t, testServer(), "/api/v1/nodes")

	var nodes []k8s.NodeSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &nodes); err != nil {
		t.Fatalf("decode nodes: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("got %d nodes, want 1", len(nodes))
	}
	if !nodes[0].IsReady || nodes[0].CPUCapacityMilli != 4000 {
		t.Errorf("unexpected node summary: %+v", nodes[0])
	}
}

func TestHandleListPodsAllNamespaces(t *testing.T) {
	rec := get(t, testServer(), "/api/v1/pods")

	var pods []k8s.PodSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &pods); err != nil {
		t.Fatalf("decode pods: %v", err)
	}
	if len(pods) != 2 {
		t.Fatalf("got %d pods, want 2", len(pods))
	}
}

func TestHandleListPodsNamespaceFilter(t *testing.T) {
	rec := get(t, testServer(), "/api/v1/pods?namespace=prod")

	var pods []k8s.PodSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &pods); err != nil {
		t.Fatalf("decode pods: %v", err)
	}
	if len(pods) != 1 {
		t.Fatalf("got %d pods, want 1", len(pods))
	}
	if pods[0].Status != "CrashLoopBackOff" {
		t.Errorf("Status = %q, want CrashLoopBackOff", pods[0].Status)
	}
}

func TestHandlePodLogs(t *testing.T) {
	s := testServer()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/pods/prod/billing-abc/logs?tailLines=100&previous=true", nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET logs = %d, body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
	// The fake clientset's pods/log subresource returns canned output.
	if rec.Body.String() != "fake logs" {
		t.Errorf("body = %q, want fake logs", rec.Body.String())
	}
}

func TestHandlePodLogsBadParams(t *testing.T) {
	s := testServer()
	for _, path := range []string{
		"/api/v1/pods/prod/billing-abc/logs?tailLines=abc",
		"/api/v1/pods/prod/billing-abc/logs?tailLines=-5",
		"/api/v1/pods/prod/billing-abc/logs?previous=maybe",
		"/api/v1/pods/prod/billing-abc/logs?timestamps=1x",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", path, rec.Code)
		}
	}
}

func TestHandleHealthz(t *testing.T) {
	rec := get(t, testServer(), "/healthz")
	if rec.Body.String() != `{"status":"ok"}` {
		t.Errorf("body = %q, want status ok", rec.Body.String())
	}
}

func TestServesFrontend(t *testing.T) {
	s := testServer()
	for _, path := range []string{"/", "/app.js", "/style.css"} {
		rec := get(t, s, path)
		if rec.Body.Len() == 0 {
			t.Errorf("GET %s returned an empty body", path)
		}
	}
	rec := get(t, s, "/")
	if !strings.Contains(rec.Body.String(), "KubeGazer") {
		t.Errorf("index page does not mention KubeGazer: %s", rec.Body.String()[:200])
	}
}

func TestHandleListEvents(t *testing.T) {
	rec := get(t, testServer(), "/api/v1/events?namespace=prod")

	var events []k8s.EventSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &events); err != nil {
		t.Fatalf("decode events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if events[0].Reason != "BackOff" || events[0].Type != "Warning" || events[0].InvolvedName != "billing-abc" {
		t.Errorf("unexpected event summary: %+v", events[0])
	}
}

func TestHandleListEventsBadLimit(t *testing.T) {
	s := testServer()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events?limit=banana", nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("GET events?limit=banana = %d, want 400", rec.Code)
	}
}

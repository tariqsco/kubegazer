/*
 * File: backend/pkg/api/handlers.go
 * Author: Tariq Scott
 * Date: 2026-08-02
 * Description: Defines the HTTP handlers for the API
 * References:
 * - https://grafana.com/blog/how-i-write-http-services-in-go-after-13-years/
 */

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/tariqsco/kubegazer/backend/pkg/k8s"
)

// writeJSON marshals before touching the ResponseWriter so an encode
// failure can still become a clean 500 instead of a truncated 200.
func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"failed to encode response"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// List handlers read from the informer cache, not the API server:
// the watch keeps the cache current, so a dashboard refresh costs
// no cluster calls.
func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.cache.Nodes()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, nodes)
}

// handleListPods serves GET /api/v1/pods. The optional ?namespace= query
// parameter scopes the list to one namespace; empty means all namespaces.
func (s *Server) handleListPods(w http.ResponseWriter, r *http.Request) {
	namespace := r.URL.Query().Get("namespace")
	pods, err := s.cache.Pods(namespace)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, pods)
}

// handlePodLogs serves GET /api/v1/pods/{namespace}/{name}/logs as plain
// text, the way kubectl logs prints it. Query parameters:
//
//	container   container name, for multi-container pods
//	tailLines   lines from the end of the log (default 500, max 10000)
//	previous    true for the previous terminated container instance
//	timestamps  true to prefix each line with an RFC3339 timestamp
func (s *Server) handlePodLogs(w http.ResponseWriter, r *http.Request) {
	opts, err := parseLogOptions(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	logs, err := k8s.GetPodLogs(r.Context(), s.clientset, r.PathValue("namespace"), r.PathValue("name"), opts)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(logs))
}

func parseLogOptions(r *http.Request) (k8s.LogOptions, error) {
	q := r.URL.Query()
	opts := k8s.LogOptions{Container: q.Get("container")}

	if v := q.Get("tailLines"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return opts, fmt.Errorf("tailLines must be a positive integer, got %q", v)
		}
		opts.TailLines = n
	}
	if v := q.Get("previous"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return opts, fmt.Errorf("previous must be true or false, got %q", v)
		}
		opts.Previous = b
	}
	if v := q.Get("timestamps"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return opts, fmt.Errorf("timestamps must be true or false, got %q", v)
		}
		opts.Timestamps = b
	}
	return opts, nil
}

// handleHealthz serves GET /healthz for Kubernetes liveness/readiness
// probes. It deliberately does not call the cluster API: a probe should
// answer "is this process up", not "is the cluster reachable", otherwise
// a cluster blip restarts every KubeGazer pod at once.
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleListEvents serves GET /api/v1/events, most recent first. The
// optional ?namespace= scopes to one namespace; ?limit= caps the page
// size (default 50, max 500).
func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	namespace := r.URL.Query().Get("namespace")
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit must be a non-negative integer"})
			return
		}
		limit = parsed
	}
	events, err := s.cache.Events(namespace, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, events)
}

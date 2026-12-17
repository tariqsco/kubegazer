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
	"net/http"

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

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := k8s.ListNodes(r.Context(), s.clientset)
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
	pods, err := k8s.ListPods(r.Context(), s.clientset, namespace)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, pods)
}

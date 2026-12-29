/*
 * File:
 * Author: Tariq Scott
 * Date: 2026-07-30
 * Description: API Server lifecycle, route registration,
 *              and graceful shutdown for KubeGazer.
 */

package api

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/tariqsco/kubegazer/backend/pkg/k8s"
	"k8s.io/client-go/kubernetes"
)

// The frontend is embedded in the binary and served from the same port
// as the API. One artifact to deploy, and no CORS to configure because
// the page and the API share an origin.
//
//go:embed static
var staticFiles embed.FS

type Server struct {
	// clientset is for calls the cache cannot answer (pod logs).
	// List reads come from the informer cache.
	clientset kubernetes.Interface
	cache     *k8s.Cache
	mux       *http.ServeMux
}

func NewServer(clientset kubernetes.Interface, cache *k8s.Cache) *Server {
	s := &Server{
		clientset: clientset,
		cache:     cache,
		mux:       http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /api/v1/nodes", s.handleListNodes)
	s.mux.HandleFunc("GET /api/v1/pods", s.handleListPods)
	s.mux.HandleFunc("GET /api/v1/pods/{namespace}/{name}/logs", s.handlePodLogs)
	s.mux.HandleFunc("GET /api/v1/events", s.handleListEvents)

	// Everything else is the frontend. The API patterns above are more
	// specific, so they win over this catch-all.
	staticRoot, err := fs.Sub(staticFiles, "static")
	if err != nil {
		// The embed path is fixed at compile time; this cannot fail in
		// practice, and a server without its UI should not start.
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(staticRoot))
}

func (s *Server) Run(ctx context.Context, addr string) error {
	httpServer := &http.Server{Addr: addr, Handler: s.mux}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("listening on %s", addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

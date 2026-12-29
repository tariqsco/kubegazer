// Package main serves as the entry point for the Kubegazer application server.
//
// Author: Tariq Scott
// Date: 2026-07-27
// Description: Kubegazer is a lightweight Kubernetes cluster visualization tool.
// This main package handles process initialization, OS signal trapping for graceful
// shutdown, client setup, and HTTP server lifecycle management.

package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/tariqsco/kubegazer/backend/pkg/api"
	"github.com/tariqsco/kubegazer/backend/pkg/k8s"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Println("👁️ KubeGazer starting up...")

	cfg, err := k8s.LoadKubeConfig()
	if err != nil {
		log.Fatalf("load kubeconfig: %v", err)
	}

	clientset, err := k8s.NewClientset(cfg)
	if err != nil {
		log.Fatalf("create clientset: %v", err)
	}

	// Run blocks until ctx is cancelled (Ctrl-C / SIGTERM) and then
	// shuts the HTTP server down gracefully, so there is no separate
	// wait on ctx.Done() here.
	cache := k8s.NewCache(clientset)
	syncCtx, cancel := context.WithTimeout(ctx, k8s.SyncTimeout)
	if err := cache.Start(syncCtx); err != nil {
		cancel()
		log.Fatalf("informer cache sync: %v", err)
	}
	cancel()
	log.Println("informer cache synced (nodes, pods, events)")

	srv := api.NewServer(clientset, cache)
	if err := srv.Run(ctx, ":8080"); err != nil {
		log.Fatalf("server: %v", err)
	}

	log.Println("👁️ KubeGazer shutting down...")
}

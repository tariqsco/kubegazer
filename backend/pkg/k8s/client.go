/*
 * File: backend/pkg/k8s/client.go
 * Author: Tariq Scott
 * Date: July 26, 2026
 * Description: Initializes and manages the Kubernetes client configuration
 *              for KubeGazer. Supports both deployment modes: in-cluster
 *              via the pod's service account (Helm/kind), and out-of-cluster
 *              via a local kubeconfig for development.
 */

package k8s

import (
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// LoadKubeConfig resolves cluster credentials for either deployment mode.
//
// In-cluster first: when KubeGazer runs as a pod, the API server injects
// KUBERNETES_SERVICE_HOST/PORT and mounts a service account token, and
// rest.InClusterConfig picks both up. That is the Helm deployment path.
//
// Out-of-cluster fallback: on a laptop there is no service account, so
// InClusterConfig fails and we load the kubeconfig instead, respecting
// $KUBECONFIG and the default loading rules (~/.kube/config, context
// merging). That is the local development path.
//
// The same binary works in both places; nothing above this function
// knows or cares which mode produced the config.
func LoadKubeConfig() (*rest.Config, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
		overrides := &clientcmd.ConfigOverrides{}
		cfg, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, overrides).ClientConfig()
		if err != nil {
			return nil, err
		}
	}

	// default QPS/Burst is 5/10 - throttles fast once a page fires off
	// pods+nodes+logs concurrently. Raising it here, not per-call
	cfg.QPS = 50
	cfg.Burst = 100

	return cfg, nil
}

func NewClientset(cfg *rest.Config) (*kubernetes.Clientset, error) {
	return kubernetes.NewForConfig(cfg)
}

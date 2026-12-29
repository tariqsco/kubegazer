/*
 * File: backend/pkg/k8s/cache.go
 * Author: Tariq Scott
 * Description: Informer-backed cache for nodes, pods, and events.
 *              v0.1 polled the API server on every HTTP request; the
 *              cache lists once, watches for changes, and serves reads
 *              from memory.
 */

package k8s

import (
	"context"
	"fmt"
	"sort"
	"time"

	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"
)

// Cache holds informer listers for the resources KubeGazer displays.
// Reads never touch the API server; the watch keeps them current.
type Cache struct {
	factory informers.SharedInformerFactory
	nodes   corelisters.NodeLister
	pods    corelisters.PodLister
	events  corelisters.EventLister
	synced  []cache.InformerSynced
}

// NewCache builds informers for nodes, pods, and events. Nothing is
// fetched until Start.
func NewCache(clientset kubernetes.Interface) *Cache {
	// Resync period 0: the watch delivers changes as they happen, and
	// a periodic full resync would only re-deliver what we already
	// have. Relist on watch failure is handled by the informer itself.
	factory := informers.NewSharedInformerFactory(clientset, 0)
	nodeInformer := factory.Core().V1().Nodes()
	podInformer := factory.Core().V1().Pods()
	eventInformer := factory.Core().V1().Events()
	return &Cache{
		factory: factory,
		nodes:   nodeInformer.Lister(),
		pods:    podInformer.Lister(),
		events:  eventInformer.Lister(),
		synced: []cache.InformerSynced{
			nodeInformer.Informer().HasSynced,
			podInformer.Informer().HasSynced,
			eventInformer.Informer().HasSynced,
		},
	}
}

// Start launches the informers and blocks until the initial list has
// synced or ctx is cancelled, so the first HTTP request never sees an
// empty cluster that is actually full.
func (c *Cache) Start(ctx context.Context) error {
	c.factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), c.synced...) {
		return fmt.Errorf("informer cache sync failed: %w", ctx.Err())
	}
	return nil
}

// Nodes returns node summaries from the cache, sorted by name.
func (c *Cache) Nodes() ([]NodeSummary, error) {
	nodes, err := c.nodes.List(labels.Everything())
	if err != nil {
		return nil, err
	}
	summaries := make([]NodeSummary, 0, len(nodes))
	for _, node := range nodes {
		summaries = append(summaries, toNodeSummary(*node))
	}
	sort.Slice(summaries, func(i, j int) bool { return summaries[i].Name < summaries[j].Name })
	return summaries, nil
}

// Pods returns pod summaries from the cache. namespace == "" means all
// namespaces. Sorted by namespace, then name.
func (c *Cache) Pods(namespace string) ([]PodSummary, error) {
	list, err := c.pods.List(labels.Everything())
	if err != nil {
		return nil, err
	}
	summaries := make([]PodSummary, 0, len(list))
	for _, pod := range list {
		if namespace != "" && pod.Namespace != namespace {
			continue
		}
		summaries = append(summaries, toPodSummary(*pod))
	}
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].Namespace != summaries[j].Namespace {
			return summaries[i].Namespace < summaries[j].Namespace
		}
		return summaries[i].Name < summaries[j].Name
	})
	return summaries, nil
}

// Events returns event summaries most recent first. namespace == ""
// means all namespaces. limit <= 0 means the default page size.
func (c *Cache) Events(namespace string, limit int) ([]EventSummary, error) {
	if limit <= 0 {
		limit = DefaultEventLimit
	}
	if limit > MaxEventLimit {
		limit = MaxEventLimit
	}
	list, err := c.events.List(labels.Everything())
	if err != nil {
		return nil, err
	}
	summaries := make([]EventSummary, 0, len(list))
	for _, event := range list {
		if namespace != "" && event.Namespace != namespace {
			continue
		}
		summaries = append(summaries, toEventSummary(*event))
	}
	sortEvents(summaries)
	if len(summaries) > limit {
		summaries = summaries[:limit]
	}
	return summaries, nil
}

const (
	DefaultEventLimit = 50
	MaxEventLimit     = 500
)

// SyncTimeout bounds how long startup waits for the initial list.
const SyncTimeout = 30 * time.Second

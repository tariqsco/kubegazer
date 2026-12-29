# pkg/k8s

The Kubernetes access and translation layer for KubeGazer.

This package is the only part of the backend that talks to a Kubernetes
cluster. It connects with client-go, asks the cluster API for raw resources
(nodes and pods), and translates each one into a small summary type (a DTO)
that the rest of the application works with. Nothing above this package ever
touches a raw `corev1.Pod` or `corev1.Node`.

```text
pkg/api  (HTTP handlers, JSON)
   |
   |  []NodeSummary, []PodSummary
   v
pkg/k8s  (this package)
   |
   |  client-go calls
   v
Kubernetes API
```

## What this package is not

- No HTTP. Routing, handlers, and JSON encoding live in `pkg/api`.
- No UI concerns. This package decides what data exists, not how it renders.
- No caching or watching. Every list call goes to the cluster API when it is
  called (polling by design for v0.1, informers are a deliberate v0.2 topic).

## Files

### client.go: connecting to the cluster

- `LoadKubeConfig() (*rest.Config, error)`
  Resolves credentials for either deployment mode. It tries in-cluster
  config first (service account token, the Helm/kind deployment path) and
  falls back to kubeconfig loading with the default loading rules
  (`$KUBECONFIG` if set, otherwise `~/.kube/config`, contexts merged the
  usual way) for local development. Same binary, both places.

  It also raises the client rate limit to QPS 50 / Burst 100 on the returned
  config. The client-go defaults (5/10) throttle quickly once several list
  calls fire at once. The raise happens here, once, not per call.

- `NewClientset(cfg *rest.Config) (*kubernetes.Clientset, error)`
  Builds the typed clientset from the config. The clientset is the object
  every list call in this package is made through.

### nodes.go: node summaries

- `ListNodes(ctx, clientset) ([]NodeSummary, error)`
  Lists all nodes cluster-wide and translates each one.
- `toNodeSummary(node)` does the per-node translation.
- `isNodeReady(conditions)` scans the node conditions for the `Ready`
  condition and reports whether its status is `True`. A node with no Ready
  condition reports not ready.

### pods.go: pod summaries

- `ListPods(ctx, clientset, namespace) ([]PodSummary, error)`
  Lists pods and translates each one. An empty namespace string lists pods
  across all namespaces. A non-empty namespace lists only that namespace.
- `toPodSummary(pod)` does the per-pod translation, including the status,
  restart total, and image list described below.

### logs.go: pod logs

- `GetPodLogs(ctx, clientset, namespace, name, opts) (string, error)`
  Returns one pod's logs as plain text. `LogOptions` exposes container,
  tail lines, previous-instance, and timestamps without leaking
  `corev1.PodLogOptions` above this package. Tail lines default to 500
  and are capped at 10000, so a chatty pod cannot make the API ship
  gigabytes by default. `Previous` is the flag that matters for a
  CrashLoopBackOff pod: it reads the previous terminated instance, which
  is where the crash output lives.

## The DTOs

### NodeSummary

| Field | Meaning |
| --- | --- |
| `Name` | Node name |
| `IsReady` | Whether the node's Ready condition is `True` |
| `KubeletVersion` | Kubelet version reported by the node |
| `OSImage` | OS image reported by the node |
| `CPUCapacityMilli` | Total CPU capacity in millicores (4000 means 4 cores) |
| `MemCapacityBytes` | Total memory capacity in bytes |

Capacity is the node's total hardware capacity (`Status.Capacity`), not
allocatable. Allocatable subtracts what kubelet reserves for itself. Using
capacity for v0.1 was a deliberate choice, not an oversight.

### PodSummary

| Field | Meaning |
| --- | --- |
| `Name` | Pod name |
| `Namespace` | Pod namespace |
| `Status` | See "Pod status" below |
| `Restarts` | Total restart count across all containers, including init containers |
| `Images` | Image of each main container. Init container images are excluded on purpose, they would clog the UI |
| `Containers` | Name of each main container, parallel to `Images`. The UI uses these for the log viewer's container picker |
| `Node` | Name of the node the pod is scheduled on (`Spec.NodeName`) |
| `Age` | `time.Duration` since the pod was created, computed at translation time |

Because `Age` is computed when the summary is built, a summary is a snapshot.
It does not keep aging if it is held onto.

## Pod status

A pod's raw `Status.Phase` is coarse: Pending, Running, Succeeded, Failed,
Unknown. A pod whose container cannot start sits at Pending or Running and
the phase alone does not say why.

`getPodStatus` reports the most specific status available, in this order:

1. `Terminating`, if the pod has a deletion timestamp.
2. The first container waiting reason it finds, checking init containers
   before main containers: CrashLoopBackOff, ImagePullBackOff,
   ContainerCreating, and the rest of the
   `ContainerStatuses[].State.Waiting.Reason` family. Init containers go
   first because a pod blocked in init never starts its main containers.
3. The bare phase, when nothing is waiting.

Terminated reasons are deliberately not surfaced. A healthy pod's init
containers terminate with reason `Completed`, so reporting terminated
reasons unconditionally would label healthy pods "Completed".

## Design decisions

- **The DTO boundary lives here, not in pkg/api.** Handlers and any future
  transport (CLI, gRPC) all consume the same small summaries instead of
  client-go types. That keeps translation in one place.
- **List functions take `kubernetes.Interface`, not `*kubernetes.Clientset`.**
  `NewClientset` returns the concrete type, which satisfies the interface.
  Accepting the interface is what lets tests pass in the fake clientset from
  `k8s.io/client-go/kubernetes/fake` and run with no cluster at all.
- **Polling, not informers.** List calls are simple and stateless, which is
  the right trade for proving the vertical slice first. An informer cache is
  a planned refactor, not missing code.
- **Context in, error out.** Both list functions take the caller's
  `context.Context` (in the API layer, that is the HTTP request's context, so
  a client disconnect cancels the cluster call too) and return errors to the
  caller instead of logging or handling them here.

## Usage

```go
cfg, err := k8s.LoadKubeConfig()
if err != nil {
    // handle error
}
clientset, err := k8s.NewClientset(cfg)
if err != nil {
    // handle error
}

nodes, err := k8s.ListNodes(ctx, clientset)
pods, err := k8s.ListPods(ctx, clientset, "") // "" means all namespaces
```

## Not here yet

- Events, deployments, or any resource other than nodes and pods.
- Any form of caching between calls.

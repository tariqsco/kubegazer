# KubeGazer

KubeGazer is a lightweight Kubernetes cluster observability tool. It talks
to the Kubernetes API with client-go, translates nodes and pods into small
summary DTOs, and serves them as JSON over a plain stdlib HTTP server. No
metrics infrastructure, no third-party agents in the cluster.

## Status

The backend works end to end: the binary connects to the cluster
(kubeconfig locally, service account in-cluster) and serves node and
pod summaries and pod logs.
Pod status surfaces the container waiting reason (CrashLoopBackOff,
ImagePullBackOff, ContainerCreating, ...) instead of the bare pod phase,
so a crashing pod says why it is crashing.

The browser UI is served by the same binary at `/`: node cards, a
filterable pod table with unhealthy pods first, a log viewer per pod,
and a cluster events feed.

## Architecture

```text
[ Browser / UI ]
       │ (REST / JSON)
       ▼
[ pkg/api ] ── HTTP server & request handlers
       │  []NodeSummary, []PodSummary
       ▼
[ pkg/k8s ] ── DTOs & resource translators (nodes / pods)
       │
[ k8s.io/client-go ]
       │
       ▼
[ Kubernetes API server ]
```

Design notes:

- **DTO boundary in `pkg/k8s`.** Nothing above that package touches a raw
  `corev1.Pod` or `corev1.Node`. See
  [backend/pkg/k8s/README.md](backend/pkg/k8s/README.md) for the details.
- **Informer cache.** Nodes, pods, and events are listed once at
  startup and kept current by watches; HTTP reads serve from memory
  and cost no cluster calls. Pod logs still call the API server
  directly, because logs are a stream, not state.
- **Stdlib HTTP.** `net/http` with the Go 1.22+ `ServeMux` method patterns,
  graceful shutdown on SIGINT/SIGTERM. No web framework.
- **Embedded frontend.** Vanilla HTML/CSS/JS under
  `backend/pkg/api/static/`, embedded with `go:embed` and served from the
  same port as the API. No build step, no separate static host, no CORS.
- **Both deployment modes, one binary.** In a cluster it uses its service
  account (in-cluster config); on a laptop it falls back to your
  kubeconfig. The Helm chart grants read-only cluster access: get/list/watch on
  nodes, pods, and events, get on pods/log, nothing else.

## Running it

You need Go and a kubeconfig (`$KUBECONFIG` or `~/.kube/config`) pointing
at a cluster you can read nodes and pods from. A local
[kind](https://kind.sigs.k8s.io/) cluster works fine.

```bash
make run        # or: go run ./backend/cmd/kubegazer
```

Then:

```bash
open http://localhost:8080          # the UI
curl localhost:8080/api/v1/nodes
curl localhost:8080/api/v1/pods
curl "localhost:8080/api/v1/pods?namespace=kube-system"
curl "localhost:8080/api/v1/pods/kube-system/<pod-name>/logs?tailLines=100"
```

## API

| Endpoint | Description |
| --- | --- |
| `GET /healthz` | Liveness/readiness probe target |
| `GET /api/v1/nodes` | All nodes: readiness, kubelet version, OS image, CPU/memory capacity |
| `GET /api/v1/pods` | All pods across all namespaces: status, restarts, images, node, age |
| `GET /api/v1/pods?namespace=<ns>` | Pods in one namespace |
| `GET /api/v1/pods/{namespace}/{name}/logs` | Pod logs as plain text. Query: `container`, `tailLines` (default 500, max 10000), `previous`, `timestamps` |
| `GET /api/v1/events` | Cluster events, most recent first. Query: `namespace`, `limit` (default 50, max 500) |

Example pod summary:

```json
{
  "name": "billing-7d9f8c6b5-x2kqm",
  "namespace": "prod",
  "status": "CrashLoopBackOff",
  "restarts": 7,
  "images": ["billing:1.4"],
  "node": "node-3",
  "age": 86400000000000
}
```

`age` is a Go `time.Duration`, so it is nanoseconds on the wire.

## Deploying to kind

```bash
kind create cluster
make kind-deploy   # docker build + kind load + helm upgrade --install
kubectl port-forward -n kubegazer svc/kubegazer 8080:8080
curl localhost:8080/api/v1/pods
```

The image is a static binary on a distroless nonroot base. The chart
lives in [deploy/helm/kubegazer](deploy/helm/kubegazer) and defaults to
the locally built `kubegazer:latest` image with `IfNotPresent` pull
policy, which is what `kind load` needs.

## Development

```bash
make build   # binary into ./bin/kubegazer
make test    # unit tests (fake clientset, no cluster needed)
make vet
```

## Roadmap


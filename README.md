# KubeGazer

KubeGazer is a lightweight Kubernetes cluster observability tool. It talks
to the Kubernetes API with client-go, translates nodes and pods into small
summary DTOs, and serves them as JSON over a plain stdlib HTTP server. No
metrics infrastructure, no third-party agents in the cluster.

## Status

The backend vertical slice works end to end: the binary loads your
kubeconfig, connects to the cluster, and serves node and pod summaries.
Pod status surfaces the container waiting reason (CrashLoopBackOff,
ImagePullBackOff, ContainerCreating, ...) instead of the bare pod phase,
so a crashing pod says why it is crashing.

Not built yet: the browser UI, in-cluster deployment
(Dockerfile / Helm). Those are tracked in the open issues.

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
- **Polling, not informers (v0.1).** List calls are simple and stateless.
  An informer cache is a planned v0.2 refactor, not missing code.
- **Stdlib HTTP.** `net/http` with the Go 1.22+ `ServeMux` method patterns,
  graceful shutdown on SIGINT/SIGTERM. No web framework.
- **Out-of-cluster for now.** KubeGazer runs as a local process pointed at
  a cluster through your kubeconfig. In-cluster config and RBAC come with
  the Helm work.

## Running it

You need Go and a kubeconfig (`$KUBECONFIG` or `~/.kube/config`) pointing
at a cluster you can read nodes and pods from. A local
[kind](https://kind.sigs.k8s.io/) cluster works fine.

```bash
make run        # or: go run ./backend/cmd/kubegazer
```

Then:

```bash
curl localhost:8080/api/v1/nodes
curl localhost:8080/api/v1/pods
curl "localhost:8080/api/v1/pods?namespace=kube-system"
curl "localhost:8080/api/v1/pods/kube-system/<pod-name>/logs?tailLines=100"
```

## API

| Endpoint | Description |
| --- | --- |
| `GET /api/v1/nodes` | All nodes: readiness, kubelet version, OS image, CPU/memory capacity |
| `GET /api/v1/pods` | All pods across all namespaces: status, restarts, images, node, age |
| `GET /api/v1/pods?namespace=<ns>` | Pods in one namespace |
| `GET /api/v1/pods/{namespace}/{name}/logs` | Pod logs as plain text. Query: `container`, `tailLines` (default 500, max 10000), `previous`, `timestamps` |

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

## Development

```bash
make build   # binary into ./bin/kubegazer
make test    # unit tests (fake clientset, no cluster needed)
make vet
```

## Roadmap

- Browser UI served by the same binary
- Dockerfile + Helm chart for running in-cluster on kind
- Informer-backed cache replacing per-request list calls

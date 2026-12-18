# syntax=docker/dockerfile:1

# Build stage: compile a static binary. CGO is off so the result runs
# on a distroless base with no libc.
FROM golang:1.26-alpine AS build
WORKDIR /src

# Download modules first so this layer caches unless go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY backend/ ./backend/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/kubegazer ./backend/cmd/kubegazer

# Runtime stage: distroless static, nonroot. No shell, no package
# manager, nothing to exploit beyond the binary itself.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/kubegazer /kubegazer

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/kubegazer"]

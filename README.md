# Self-Healing Kubernetes Platform

> A metrics-driven self-healing Kubernetes system where a **reinforcement learning agent** dynamically chooses recovery actions based on cluster health, improving reliability over time.

## 🎯 Features

- **RL-Based Decision Making**: Q-Learning agent learns optimal recovery strategies
- **Real-time Metrics**: Prometheus integration for CPU, memory, and pod health
- **Intelligent Actions**: Restart pods, scale deployments, or do nothing based on state
- **Rate Limiting**: Prevents action flooding with cooldowns
- **Chaos Engineering**: Built-in failure injection for training

## 🏗️ Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                  Kubernetes Cluster (kind)                  │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐  │
│  │ Sample App  │  │ Prometheus  │  │ kube-state-metrics  │  │
│  └─────────────┘  └──────┬──────┘  └─────────────────────┘  │
└──────────────────────────┼──────────────────────────────────┘
                           │ Metrics
        ┌──────────────────────────────────────┐
        │         Self-Healing Agent           │
        │  ┌────────────┐  ┌───────────────┐   │
        │  │   State    │─▶│  Q-Learning   │   │
        │  │  Builder   │  │    Agent      │   │
        │  └────────────┘  └───────┬───────┘   │
        │                          │ Action    │
        │  ┌────────────────────┐  │           │
        │  │  Action Executor   │◀─┘           │
        │  │  (Rate Limited)    │              │
        │  └─────────┬──────────┘              │
        └────────────┼─────────────────────────┘
                     │ K8s API
                     ▼
            [Restart/Scale/Reschedule]
```

## 📦 Prerequisites

- **Go 1.21+**
- **Docker Desktop** (for kind)
- **kind** or **minikube**
- **kubectl**

### Install kind (if not installed)

```bash
# macOS
brew install kind

# Linux
curl -Lo ./kind https://kind.sigs.k8s.io/dl/v0.20.0/kind-linux-amd64
chmod +x ./kind
sudo mv ./kind /usr/local/bin/kind
```

## 🚀 Quick Start

### 1. Create Cluster

```bash
# Create kind cluster
kind create cluster --name self-healing

# Verify cluster
kubectl cluster-info --context kind-self-healing
```

### 2. Deploy Components

```bash
# Deploy namespace, Prometheus, and sample workload
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/prometheus/
kubectl apply -f k8s/sample-workload/

# Wait for pods to be ready
kubectl wait --for=condition=ready pod -l app=prometheus -n self-healing --timeout=120s
kubectl wait --for=condition=ready pod -l app=sample-app -n self-healing --timeout=120s
```

### 3. Port Forward Prometheus (optional)

```bash
kubectl port-forward -n self-healing svc/prometheus 9090:9090 &
```

### 4. Build the Agent

```bash
# Download dependencies
go mod tidy

# Build
go build -o bin/healer ./cmd/healer
go build -o bin/chaos ./cmd/chaos
```

### 5. Run in Training Mode

```bash
# Terminal 1: Run the healer in training mode
./bin/healer --mode=train --episodes=50

# Terminal 2: Inject failures to generate training scenarios
./bin/chaos --type=kill-random --continuous --interval=45s
```

### 6. Run in Inference Mode

```bash
# Use the trained Q-table for production monitoring
./bin/healer --mode=inference
```

## 📁 Project Structure

```
self-healing/
├── cmd/
│   ├── healer/main.go     # Main orchestrator
│   └── chaos/main.go      # Failure injection
├── pkg/
│   ├── config/            # Configuration
│   ├── metrics/           # Prometheus client + state builder
│   ├── rl/                # Q-Learning agent + rewards
│   └── actions/           # K8s executor + rate limiter
├── k8s/
│   ├── namespace.yaml
│   ├── prometheus/        # Prometheus deployment
│   └── sample-workload/   # Test application
├── go.mod
└── README.md
```

## 🧠 RL Design

### State Space

| Dimension | Buckets | Description |
|-----------|---------|-------------|
| CPU | 5 | very_low, low, medium, high, critical |
| Memory | 5 | very_low, low, medium, high, critical |
| Restarts | 4 | none, few, moderate, many |
| Health | 3 | healthy, degraded, unhealthy |

**Total States**: 5 × 5 × 4 × 3 = **300 states**

### Action Space

| Action | Description |
|--------|-------------|
| `DO_NOTHING` | No intervention needed |
| `RESTART_POD` | Delete pod for controller to recreate |
| `SCALE_UP` | Increase replica count |
| `SCALE_DOWN` | Decrease replica count |

### Reward Function

| Scenario | Reward |
|----------|--------|
| Critical → Healthy | +15 |
| Degraded → Healthy | +10 |
| Resource Improvement | +5 |
| Unnecessary Action | -5 |
| Action Made Things Worse | -10 |

## ⚙️ Configuration

Set via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `PROMETHEUS_URL` | `http://prometheus.self-healing.svc.cluster.local:9090` | Prometheus endpoint |
| `NAMESPACE` | `self-healing` | Target namespace |
| `TARGET_WORKLOAD` | `sample-app` | Deployment to heal |
| `KUBECONFIG` | (auto-detect) | Path to kubeconfig |

## 🧪 Testing

```bash
# Run all tests
go test ./... -v

# Test specific package
go test ./pkg/rl -v
```

## 📊 Monitoring

### Prometheus Queries

```promql
# CPU usage by pod
sum(rate(container_cpu_usage_seconds_total{namespace="self-healing"}[1m])) by (pod)

# Memory usage by pod
sum(container_memory_usage_bytes{namespace="self-healing"}) by (pod)

# Pod restarts
sum(kube_pod_container_status_restarts_total{namespace="self-healing"}) by (pod)
```

## 🎤 Interview One-Liner

> "I built a metrics-driven self-healing Kubernetes system in Go where a Q-Learning agent dynamically chooses recovery actions based on cluster health, improving reliability over time through reinforcement learning."

## 🔮 Future Enhancements

- [ ] Deep Q-Network (DQN) for larger state spaces
- [ ] Multi-cluster support
- [ ] Predictive healing using time-series forecasting
- [ ] SLA-aware reward shaping
- [ ] Grafana dashboard integration

## 📄 License

MIT

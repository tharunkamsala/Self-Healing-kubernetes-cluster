#!/bin/bash
# setup.sh - Complete setup script for Self-Healing Kubernetes Platform

set -e

echo "🚀 Self-Healing Kubernetes Platform Setup"
echo "=========================================="

# Check prerequisites
check_prerequisite() {
    if ! command -v $1 &> /dev/null; then
        echo "❌ $1 is not installed. Please install it first."
        exit 1
    fi
    echo "✅ $1 is installed"
}

echo ""
echo "📋 Checking prerequisites..."
check_prerequisite "go"
check_prerequisite "docker"
check_prerequisite "kubectl"
check_prerequisite "kind"

echo ""
echo "🏗️ Creating kind cluster..."
if kind get clusters | grep -q "self-healing"; then
    echo "   Cluster 'self-healing' already exists"
else
    kind create cluster --name self-healing
fi

echo ""
echo "📦 Deploying Kubernetes resources..."
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/kube-state-metrics/
kubectl apply -f k8s/prometheus/
kubectl apply -f k8s/sample-workload/
kubectl apply -f k8s/grafana/

echo ""
echo "⏳ Waiting for pods to be ready..."
kubectl wait --for=condition=ready pod -l app=prometheus -n self-healing --timeout=120s
kubectl wait --for=condition=ready pod -l app=sample-app -n self-healing --timeout=120s
kubectl wait --for=condition=ready pod -l app=kube-state-metrics -n kube-system --timeout=120s

echo ""
echo "📥 Installing Go dependencies..."
go mod tidy

echo ""
echo "🔨 Building binaries..."
mkdir -p bin
go build -o bin/healer ./cmd/healer
go build -o bin/chaos ./cmd/chaos

echo ""
echo "✅ Setup complete!"
echo ""
echo "📊 Access Grafana: kubectl port-forward -n self-healing svc/grafana 3000:3000"
echo "📈 Access Prometheus: kubectl port-forward -n self-healing svc/prometheus 9090:9090"
echo ""
echo "🎓 Start training: ./bin/healer --mode=train --episodes=100"
echo "💥 Inject chaos:   ./bin/chaos --type=kill-random --continuous"
echo ""

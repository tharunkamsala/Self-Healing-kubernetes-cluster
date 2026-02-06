#!/bin/bash
# demo.sh - Demonstration script for the Self-Healing Platform

set -e

echo "🎬 Self-Healing Kubernetes Demo"
echo "================================"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

# Helper function
print_step() {
    echo -e "${GREEN}▶ $1${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠ $1${NC}"
}

# Check cluster
if ! kubectl cluster-info &> /dev/null; then
    echo -e "${RED}❌ Kubernetes cluster not accessible${NC}"
    exit 1
fi

echo ""
print_step "Current pod status:"
kubectl get pods -n self-healing

echo ""
print_step "Starting healer in inference mode (background)..."
./bin/healer --mode=inference &
HEALER_PID=$!

sleep 5

echo ""
print_step "Injecting failure: Killing a pod..."
PODS=$(kubectl get pods -n self-healing -l app=sample-app -o jsonpath='{.items[0].metadata.name}')
echo "   Killing pod: $PODS"
kubectl delete pod $PODS -n self-healing --wait=false

echo ""
print_step "Watching recovery (30 seconds)..."
for i in {1..6}; do
    echo ""
    echo "--- $((i*5)) seconds ---"
    kubectl get pods -n self-healing -l app=sample-app
    sleep 5
done

echo ""
print_step "Stopping healer..."
kill $HEALER_PID 2>/dev/null || true

echo ""
print_step "Final pod status:"
kubectl get pods -n self-healing

echo ""
echo -e "${GREEN}✅ Demo complete!${NC}"
echo ""
echo "The healer detected the pod failure and Kubernetes recreated the pod."
echo "In training mode, the RL agent learns which actions best help recovery."

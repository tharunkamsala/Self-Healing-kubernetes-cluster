.PHONY: build run train train-fast train-dqn chaos test test-integration clean deploy helm-deploy helm-uninstall dashboard lint

# Build binaries
build:
	@echo "🔨 Building binaries..."
	@mkdir -p bin
	go build -o bin/healer ./cmd/healer
	go build -o bin/chaos ./cmd/chaos
	@echo "✅ Build complete"

# Run in inference mode
run: build
	@echo "🚀 Running healer in inference mode..."
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=inference

# Run with pre-trained model
run-pretrained: build
	@echo "🚀 Running with pre-trained Q-table..."
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=inference --qtable=data/qtable_pretrained.json

# Run in training mode (normal)
train: build
	@echo "🎓 Running healer in training mode..."
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=train --episodes=10

# Run in FAST training mode (1 min per episode)
train-fast: build
	@echo "⚡ Running healer in FAST training mode..."
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=train --episodes=10 --fast

# Run DQN training mode
train-dqn: build
	@echo "🧠 Running DQN training mode..."
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=train --episodes=50 --agent=dqn --fast

# Run with web dashboard
dashboard: build
	@echo "📊 Running with web dashboard on http://localhost:8080..."
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=train --episodes=5 --fast --dashboard

# Run chaos injector (various types)
chaos: build
	@echo "💥 Running chaos injector..."
	./bin/chaos --type=kill-random --continuous --interval=30s

chaos-cpu: build
	@echo "🔥 Running CPU stress chaos..."
	./bin/chaos --type=cpu-stress --intensity=70 --duration=30s

chaos-memory: build
	@echo "🧠 Running memory stress chaos..."
	./bin/chaos --type=memory-stress --intensity=60 --duration=30s

chaos-multi: build
	@echo "💀 Running multi-kill chaos..."
	./bin/chaos --type=multi-kill --kill-count=2

# Run unit tests
test:
	@echo "🧪 Running unit tests..."
	go test ./... -v -cover

# Run integration tests (requires kind cluster)
test-integration:
	@echo "🔬 Running integration tests..."
	go test -v -tags=integration ./test/...

# Run tests with coverage report
test-coverage:
	@echo "📊 Running tests with coverage..."
	go test ./... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "✅ Coverage report: coverage.html"

# Lint code
lint:
	@echo "🔍 Linting code..."
	golangci-lint run ./...

# Clean build artifacts
clean:
	@echo "🧹 Cleaning..."
	rm -rf bin/
	rm -f qtable.json
	rm -f coverage.out coverage.html

# Deploy to Kubernetes cluster
deploy:
	@echo "📦 Deploying to Kubernetes..."
	kubectl apply -f k8s/namespace.yaml
	kubectl apply -f k8s/kube-state-metrics/
	kubectl apply -f k8s/prometheus/
	kubectl apply -f k8s/sample-workload/
	kubectl apply -f k8s/grafana/
	@echo "⏳ Waiting for pods..."
	kubectl wait --for=condition=ready pod -l app=prometheus -n self-healing --timeout=120s || true
	kubectl wait --for=condition=ready pod -l app=kube-state-metrics -n kube-system --timeout=120s || true
	@echo "✅ Deployment complete"

# Deploy using Helm
helm-deploy:
	@echo "⎈ Deploying with Helm..."
	helm upgrade --install self-healing ./helm/self-healing \
		--namespace self-healing --create-namespace \
		--set healer.mode=inference \
		--set dashboard.enabled=true
	@echo "✅ Helm deployment complete"

# Helm dry-run
helm-template:
	@echo "⎈ Rendering Helm templates..."
	helm template self-healing ./helm/self-healing --debug

# Uninstall Helm release
helm-uninstall:
	@echo "⎈ Uninstalling Helm release..."
	helm uninstall self-healing --namespace self-healing

# Create kind cluster
cluster-create:
	@echo "🏗️ Creating kind cluster..."
	kind create cluster --name self-healing
	@echo "✅ Cluster created"

# Delete kind cluster
cluster-delete:
	@echo "🗑️ Deleting kind cluster..."
	kind delete cluster --name self-healing

# Port forward all services
port-forward:
	@echo "🔌 Port forwarding services..."
	kubectl port-forward -n self-healing svc/prometheus 9090:9090 &
	kubectl port-forward -n self-healing svc/grafana 3000:3000 &
	@echo "✅ Prometheus: http://localhost:9090"
	@echo "✅ Grafana: http://localhost:3000"

# Download dependencies
deps:
	@echo "📥 Downloading dependencies..."
	go mod tidy
	go mod download
	@echo "✅ Dependencies ready"

# Full setup: create cluster + deploy + build
setup: cluster-create deps deploy build
	@echo "🎉 Full setup complete!"
	@echo ""
	@echo "Next steps:"
	@echo "  1. make port-forward   # Start port forwarding"
	@echo "  2. make train-fast     # Fast training"
	@echo "  3. make dashboard      # Training with web UI"

# Quick demo with pretrained model
demo: build port-forward
	@echo "🎬 Running demo with pretrained model..."
	sleep 3
	PROMETHEUS_URL=http://localhost:9090 ./bin/healer --mode=inference --qtable=data/qtable_pretrained.json

# Build Docker image
docker-build:
	@echo "🐳 Building Docker image..."
	docker build -t self-healing-k8s:latest .

# Help
help:
	@echo "Self-Healing Kubernetes Platform"
	@echo ""
	@echo "Quick Start:"
	@echo "  make setup           - Full setup (cluster + deploy + build)"
	@echo "  make train-fast      - Fast training (~1 min/episode)"
	@echo "  make dashboard       - Training with live web UI"
	@echo ""
	@echo "Training Commands:"
	@echo "  make train           - Normal Q-Learning training"
	@echo "  make train-fast      - Fast Q-Learning (3s intervals)"
	@echo "  make train-dqn       - DQN neural network training"
	@echo ""
	@echo "Running Commands:"
	@echo "  make run             - Run in inference mode"
	@echo "  make run-pretrained  - Run with pretrained Q-table"
	@echo "  make dashboard       - Training with web dashboard"
	@echo ""
	@echo "Chaos Engineering:"
	@echo "  make chaos           - Random pod kill (continuous)"
	@echo "  make chaos-cpu       - CPU stress injection"
	@echo "  make chaos-memory    - Memory stress injection"
	@echo "  make chaos-multi     - Kill multiple pods"
	@echo ""
	@echo "Deployment:"
	@echo "  make deploy          - Deploy K8s manifests"
	@echo "  make helm-deploy     - Deploy with Helm"
	@echo "  make helm-uninstall  - Uninstall Helm release"
	@echo "  make port-forward    - Port forward services"
	@echo ""
	@echo "Testing:"
	@echo "  make test            - Run unit tests"
	@echo "  make test-integration- Run integration tests"
	@echo "  make test-coverage   - Tests with coverage report"
	@echo "  make lint            - Run linter"
	@echo ""
	@echo "Other:"
	@echo "  make build           - Build binaries"
	@echo "  make clean           - Clean build artifacts"
	@echo "  make docker-build    - Build Docker image"
	@echo "  make demo            - Quick demo"


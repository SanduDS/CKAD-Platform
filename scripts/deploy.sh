#!/bin/bash
set -e

cd "$(dirname "$0")/.."

echo "🚀 Deploying CKAD Practice Platform..."

# Check if kubectl is available and cluster is reachable
if ! kubectl cluster-info &>/dev/null; then
    echo "❌ Cannot connect to Kubernetes cluster. Please ensure your cluster is running."
    exit 1
fi

echo "✅ Connected to Kubernetes cluster"

# Build images
echo "🔨 Building images..."
./scripts/build-images.sh

# Apply platform namespace
echo "📁 Creating platform namespace..."
kubectl apply -f k8s/platform/namespace.yaml

# Apply RBAC
echo "🔐 Setting up RBAC..."
kubectl apply -f k8s/platform/rbac.yaml

# Deploy Postgres
echo "🐘 Deploying PostgreSQL..."
kubectl apply -f k8s/platform/postgres.yaml

# Deploy Redis
echo "📮 Deploying Redis..."
kubectl apply -f k8s/platform/redis.yaml

# Wait for databases to be ready
echo "⏳ Waiting for databases to be ready..."
kubectl wait --namespace=ckad-platform --for=condition=ready pod -l app=postgres --timeout=120s || true
kubectl wait --namespace=ckad-platform --for=condition=ready pod -l app=redis --timeout=120s || true

# Deploy Provisioner
echo "🏗️  Deploying Provisioner..."
kubectl apply -f k8s/platform/provisioner.yaml

# Deploy Backend
echo "🔧 Deploying Backend..."
kubectl apply -f k8s/platform/backend.yaml

# Deploy Frontend
echo "🎨 Deploying Frontend..."
kubectl apply -f k8s/platform/frontend.yaml

# Deploy Cleanup CronJob
echo "🧹 Deploying Cleanup CronJob..."
kubectl apply -f k8s/platform/cleanup-cronjob.yaml

# Wait for all pods to be ready
echo "⏳ Waiting for all pods to be ready..."
sleep 5
kubectl wait --namespace=ckad-platform --for=condition=ready pod --all --timeout=180s || true

echo ""
echo "✅ Deployment complete!"
echo ""
echo "📊 Pod Status:"
kubectl get pods -n ckad-platform
echo ""
echo "🌐 Services:"
kubectl get svc -n ckad-platform
echo ""
echo "🔗 Access the platform using port-forward:"
echo ""
echo "   kubectl port-forward -n ckad-platform svc/frontend 3000:80 &"
echo "   kubectl port-forward -n ckad-platform svc/backend 8080:8080 &"
echo ""
echo "   Then open: http://localhost:3000"
echo ""

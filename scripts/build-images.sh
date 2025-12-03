#!/bin/bash
set -e

echo "🔨 Building Docker images for CKAD Practice Platform..."

cd "$(dirname "$0")/.."

# Build backend
echo "🔨 Building backend image..."
docker build -t ckad-backend:latest ./backend

# Build provisioner  
echo "🔨 Building provisioner image..."
docker build -t ckad-provisioner:latest ./provisioner

# Build frontend
echo "🔨 Building frontend image..."
docker build -t ckad-frontend:latest ./frontend

echo "✅ All images built successfully!"
echo ""
echo "Images available:"
docker images | grep ckad

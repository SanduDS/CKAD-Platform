#!/bin/bash
set -e

echo "🧹 Cleaning up CKAD Practice Platform..."

# Delete lab namespaces
echo "Deleting lab namespaces..."
kubectl get namespaces -l app.kubernetes.io/part-of=ckad-lab -o name | xargs -r kubectl delete --grace-period=0 --force 2>/dev/null || true

# Delete platform namespace
echo "Deleting platform namespace..."
kubectl delete namespace ckad-platform --ignore-not-found=true

# Delete cluster-wide RBAC
echo "Deleting cluster RBAC..."
kubectl delete clusterrole ckad-provisioner-role --ignore-not-found=true
kubectl delete clusterrole ckad-grader-role --ignore-not-found=true
kubectl delete clusterrolebinding ckad-provisioner-binding --ignore-not-found=true
kubectl delete clusterrolebinding ckad-grader-binding --ignore-not-found=true

echo "✅ Cleanup complete!"




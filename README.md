# CKAD Practice Platform

A KodeCloud-like platform for practicing CKAD (Certified Kubernetes Application Developer) exam questions. Each lab creates an ephemeral Kubernetes namespace where users can work on real Kubernetes tasks and get automated grading.

![Architecture](./ARCHITECTURE.md)

## Features

- 🎯 **Real CKAD-style labs** - Practice with production-like Kubernetes scenarios
- 🖥️ **Browser-based terminal** - kubectl access via xterm.js
- ⏱️ **Timed sessions** - Realistic exam conditions with countdown timer
- ✅ **Automated grading** - Instant feedback on your work
- 🔒 **Isolated namespaces** - Each session gets its own sandbox
- 🧹 **Auto cleanup** - Expired namespaces are automatically deleted

## Quick Start

### Prerequisites

- [Minikube](https://minikube.sigs.k8s.io/docs/start/) installed and running
- [Docker](https://docs.docker.com/get-docker/) installed
- [kubectl](https://kubernetes.io/docs/tasks/tools/) installed

### 1. Start Minikube

```bash
minikube start --cpus=4 --memory=8192
```

### 2. Deploy the Platform

```bash
# Make scripts executable
chmod +x scripts/*.sh

# Deploy to Minikube
./scripts/deploy.sh
```

### 3. Access the Platform

Option A: Use port-forward (recommended for quick testing):
```bash
kubectl port-forward -n ckad-platform svc/frontend 3000:80 &
kubectl port-forward -n ckad-platform svc/backend 8080:8080 &
```
Then open http://localhost:3000

Option B: Use Ingress:
```bash
# Get Minikube IP
minikube ip

# Add to /etc/hosts
echo "$(minikube ip) ckad.local" | sudo tee -a /etc/hosts
```
Then open http://ckad.local

### 4. Create an Account and Start Practicing!

1. Register a new account
2. Browse available labs
3. Start a lab session
4. Complete the tasks using kubectl in the terminal
5. Submit for grading and see your score

## Project Structure

```
k8sPractice/
├── backend/                 # Go API server
│   ├── cmd/server/         # Main entry point
│   ├── internal/           # Internal packages
│   │   ├── api/           # HTTP handlers
│   │   ├── models/        # Data models
│   │   ├── repository/    # Database layer
│   │   └── service/       # Business logic
│   └── Dockerfile
├── provisioner/            # Namespace provisioner
│   ├── cmd/provisioner/   # Main entry point
│   ├── internal/          # Internal packages
│   │   ├── api/          # HTTP handlers
│   │   └── k8s/          # Kubernetes client
│   └── Dockerfile
├── frontend/              # React frontend
│   ├── src/
│   │   ├── pages/        # Page components
│   │   └── services/     # API client
│   └── Dockerfile
├── k8s/                   # Kubernetes manifests
│   ├── platform/         # Platform components
│   └── labs/             # Lab templates
├── scripts/              # Deployment scripts
└── docker-compose.yaml   # Local development
```

## Available Labs

| Lab | Difficulty | Category | Time |
|-----|------------|----------|------|
| Create a Basic Pod | Easy | Pods | 15 min |
| Create and Scale a Deployment | Medium | Deployments | 20 min |
| ConfigMaps and Secrets | Medium | Configuration | 20 min |

## Development

### Local Development with Docker Compose

```bash
# Start databases
docker-compose up postgres redis -d

# Run backend locally
cd backend
go run ./cmd/server

# Run frontend locally
cd frontend
npm install
npm run dev
```

### Adding New Labs

1. Create a new lab YAML in `k8s/labs/examples/`:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: lab-instructions
data:
  title: "Your Lab Title"
  description: |
    Lab instructions here...
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: lab-grader-checks
data:
  checks.json: |
    {
      "checks": [
        {
          "id": "check-1",
          "type": "resource_exists",
          "resource": "pod",
          "name": "my-pod",
          "points": 2,
          "message": "Pod must exist"
        }
      ],
      "max_score": 2,
      "pass_threshold": 2
    }
```

2. Add the lab to the database via the seed function or API.

### Grader Check Types

| Type | Description | Parameters |
|------|-------------|------------|
| `resource_exists` | Check if resource exists | `resource`, `name` |
| `field_equals` | Check field value | `resource`, `name`, `jsonpath`, `expected` |
| `label_exists` | Check label exists | `resource`, `name`, `label_key`, `label_value` |
| `pod_status` | Check pod phase | `name`, `expected_status` |
| `deployment_ready` | Check ready replicas | `name`, `expected_ready` |
| `configmap_key` | Check ConfigMap key | `name`, `key`, `expected` |
| `secret_key` | Check Secret key | `name`, `key`, `expected` |
| `pod_env_from` | Check envFrom usage | `name`, `source_type`, `source_name` |

## Architecture

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Frontend  │────▶│   Backend   │────▶│ Provisioner │
│   (React)   │     │   (Go/Gin)  │     │ (Go/client) │
└─────────────┘     └──────┬──────┘     └──────┬──────┘
                           │                    │
                    ┌──────┴──────┐            │
                    │  PostgreSQL │            │
                    │    Redis    │            │
                    └─────────────┘            │
                                               ▼
                    ┌─────────────────────────────────┐
                    │     Kubernetes Cluster          │
                    │  ┌────────────────────────────┐ │
                    │  │  labs-<session-id>         │ │
                    │  │  - ResourceQuota           │ │
                    │  │  - LimitRange              │ │
                    │  │  - NetworkPolicy           │ │
                    │  │  - RBAC                    │ │
                    │  │  - User Resources          │ │
                    │  └────────────────────────────┘ │
                    └─────────────────────────────────┘
```

## Cleanup

```bash
# Remove all platform resources
./scripts/cleanup.sh

# Stop Minikube
minikube stop
```

## Security

- Each lab runs in an isolated namespace
- ResourceQuotas prevent resource exhaustion
- LimitRanges enforce container limits
- NetworkPolicies restrict cross-namespace traffic
- ServiceAccount tokens are time-limited
- Auto-cleanup removes expired sessions

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Submit a pull request

## License

MIT License - feel free to use this for learning and practicing Kubernetes!




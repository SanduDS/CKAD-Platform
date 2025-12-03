package service

import (
	"math/rand"
	"time"
)

// QuestionBank contains pre-built CKAD-style questions
type QuestionBank struct {
	questions []GeneratedQuestion
}

func NewQuestionBank() *QuestionBank {
	return &QuestionBank{
		questions: getAllQuestions(),
	}
}

func (qb *QuestionBank) GetRandomQuestions(category string, count int) []GeneratedQuestion {
	// Filter by category if specified
	var filtered []GeneratedQuestion
	for _, q := range qb.questions {
		if category == "" || category == "mixed" || q.Category == category {
			filtered = append(filtered, q)
		}
	}

	if len(filtered) == 0 {
		filtered = qb.questions
	}

	// Shuffle and select
	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(filtered), func(i, j int) {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	})

	if count > len(filtered) {
		count = len(filtered)
	}

	return filtered[:count]
}

func (qb *QuestionBank) GetCategories() []string {
	return []string{
		"pods", "deployments", "services", "configuration",
		"jobs", "probes", "multicontainer", "storage",
		"networking", "security", "mixed",
	}
}

func getAllQuestions() []GeneratedQuestion {
	return []GeneratedQuestion{
		// === PODS ===
		{
			Title:       "Create a Basic Pod",
			Description: "Create a Pod that runs an nginx web server.",
			Tasks: []string{
				"Create a Pod named 'web-pod'",
				"Use the image nginx:1.21-alpine",
				"Add the label app=web",
				"Expose container port 80",
			},
			Hints:       []string{"Use kubectl run or create a YAML manifest", "kubectl run web-pod --image=nginx:1.21-alpine --port=80 --labels=app=web"},
			Difficulty:  "easy",
			TimeMinutes: 8,
			Category:    "pods",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "web-pod", Points: 2, Message: "Pod 'web-pod' must exist"},
				{ID: "pod-image", Type: "field_equals", Resource: "pod", Name: "web-pod", JSONPath: ".spec.containers[0].image", Expected: "nginx:1.21-alpine", Points: 2, Message: "Pod must use nginx:1.21-alpine image"},
				{ID: "pod-label", Type: "label_exists", Resource: "pod", Name: "web-pod", LabelKey: "app", LabelVal: "web", Points: 1, Message: "Pod must have label app=web"},
			},
		},
		{
			Title:       "Pod with Resource Limits",
			Description: "Create a Pod with specific CPU and memory constraints.",
			Tasks: []string{
				"Create a Pod named 'limited-pod'",
				"Use the image busybox:1.36",
				"Command: sleep 3600",
				"Set memory request: 64Mi, limit: 128Mi",
				"Set CPU request: 100m, limit: 200m",
			},
			Hints:       []string{"Use resources.requests and resources.limits in the container spec"},
			Difficulty:  "easy",
			TimeMinutes: 10,
			Category:    "pods",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "limited-pod", Points: 2, Message: "Pod 'limited-pod' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "limited-pod", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},
		{
			Title:       "Pod with Environment Variables",
			Description: "Create a Pod that uses environment variables.",
			Tasks: []string{
				"Create a Pod named 'env-pod'",
				"Use the image busybox:1.36",
				"Command: sh -c 'echo $APP_ENV && sleep 3600'",
				"Set environment variable APP_ENV=production",
				"Set environment variable LOG_LEVEL=info",
			},
			Hints:       []string{"Use env field in container spec", "Each env entry has name and value"},
			Difficulty:  "easy",
			TimeMinutes: 8,
			Category:    "pods",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "env-pod", Points: 2, Message: "Pod 'env-pod' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "env-pod", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},

		// === DEPLOYMENTS ===
		{
			Title:       "Create a Deployment",
			Description: "Create a Deployment to manage replicated Pods.",
			Tasks: []string{
				"Create a Deployment named 'webapp'",
				"Use the image httpd:2.4-alpine",
				"Set replicas to 3",
				"Add label app=webapp to the pods",
			},
			Hints:       []string{"kubectl create deployment webapp --image=httpd:2.4-alpine --replicas=3"},
			Difficulty:  "easy",
			TimeMinutes: 10,
			Category:    "deployments",
			Checks: []Check{
				{ID: "deploy-exists", Type: "resource_exists", Resource: "deployment", Name: "webapp", Points: 2, Message: "Deployment 'webapp' must exist"},
				{ID: "deploy-replicas", Type: "field_equals", Resource: "deployment", Name: "webapp", JSONPath: ".spec.replicas", Expected: "3", Points: 2, Message: "Deployment must have 3 replicas"},
			},
		},
		{
			Title:       "Scale a Deployment",
			Description: "A deployment exists but needs to be scaled.",
			Tasks: []string{
				"A deployment named 'frontend' exists with 1 replica",
				"Scale it to 5 replicas",
				"Verify all pods are running",
			},
			Hints:       []string{"kubectl scale deployment frontend --replicas=5", "Use kubectl get pods to verify"},
			Difficulty:  "easy",
			TimeMinutes: 5,
			Category:    "deployments",
			Checks: []Check{
				{ID: "deploy-replicas", Type: "field_equals", Resource: "deployment", Name: "frontend", JSONPath: ".spec.replicas", Expected: "5", Points: 3, Message: "Deployment must have 5 replicas"},
			},
			InitialResources: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: frontend
spec:
  replicas: 1
  selector:
    matchLabels:
      app: frontend
  template:
    metadata:
      labels:
        app: frontend
    spec:
      containers:
      - name: nginx
        image: nginx:alpine`,
		},
		{
			Title:       "Rolling Update",
			Description: "Update a Deployment's image version.",
			Tasks: []string{
				"A deployment named 'api-server' exists running nginx:1.19",
				"Update the image to nginx:1.21",
				"Ensure zero-downtime (rolling update)",
			},
			Hints:       []string{"kubectl set image deployment/api-server nginx=nginx:1.21", "Check rollout status with kubectl rollout status"},
			Difficulty:  "medium",
			TimeMinutes: 10,
			Category:    "deployments",
			Checks: []Check{
				{ID: "deploy-image", Type: "field_equals", Resource: "deployment", Name: "api-server", JSONPath: ".spec.template.spec.containers[0].image", Expected: "nginx:1.21", Points: 3, Message: "Deployment must use nginx:1.21"},
			},
			InitialResources: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api-server
spec:
  replicas: 2
  selector:
    matchLabels:
      app: api
  template:
    metadata:
      labels:
        app: api
    spec:
      containers:
      - name: nginx
        image: nginx:1.19`,
		},

		// === SERVICES ===
		{
			Title:       "Expose a Deployment",
			Description: "Create a Service to expose a Deployment.",
			Tasks: []string{
				"A deployment named 'backend' exists",
				"Create a ClusterIP Service named 'backend-svc'",
				"Expose port 80, targeting port 8080",
				"Select pods with label app=backend",
			},
			Hints:       []string{"kubectl expose deployment backend --name=backend-svc --port=80 --target-port=8080"},
			Difficulty:  "easy",
			TimeMinutes: 8,
			Category:    "services",
			Checks: []Check{
				{ID: "svc-exists", Type: "resource_exists", Resource: "service", Name: "backend-svc", Points: 2, Message: "Service 'backend-svc' must exist"},
				{ID: "svc-port", Type: "field_equals", Resource: "service", Name: "backend-svc", JSONPath: ".spec.ports[0].port", Expected: "80", Points: 2, Message: "Service must expose port 80"},
			},
			InitialResources: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: backend
spec:
  replicas: 2
  selector:
    matchLabels:
      app: backend
  template:
    metadata:
      labels:
        app: backend
    spec:
      containers:
      - name: app
        image: nginx:alpine
        ports:
        - containerPort: 8080`,
		},
		{
			Title:       "Create a NodePort Service",
			Description: "Expose an application externally using NodePort.",
			Tasks: []string{
				"Create a Pod named 'web' with image nginx:alpine",
				"Create a NodePort Service named 'web-external'",
				"Service should target port 80",
				"NodePort should be 30080",
			},
			Hints:       []string{"Use type: NodePort in the Service spec", "Specify nodePort: 30080 in the port definition"},
			Difficulty:  "medium",
			TimeMinutes: 12,
			Category:    "services",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "web", Points: 1, Message: "Pod 'web' must exist"},
				{ID: "svc-exists", Type: "resource_exists", Resource: "service", Name: "web-external", Points: 2, Message: "Service 'web-external' must exist"},
			},
		},

		// === CONFIGMAPS & SECRETS ===
		{
			Title:       "Create and Use ConfigMap",
			Description: "Create a ConfigMap and use it in a Pod.",
			Tasks: []string{
				"Create a ConfigMap named 'app-config'",
				"Add key DATABASE_HOST with value 'mysql.db.svc'",
				"Add key DATABASE_PORT with value '3306'",
				"Create a Pod 'app' that loads this ConfigMap as environment variables",
			},
			Hints:       []string{"kubectl create configmap app-config --from-literal=DATABASE_HOST=mysql.db.svc --from-literal=DATABASE_PORT=3306", "Use envFrom.configMapRef in the Pod spec"},
			Difficulty:  "medium",
			TimeMinutes: 12,
			Category:    "configuration",
			Checks: []Check{
				{ID: "cm-exists", Type: "resource_exists", Resource: "configmap", Name: "app-config", Points: 2, Message: "ConfigMap 'app-config' must exist"},
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "app", Points: 2, Message: "Pod 'app' must exist"},
			},
		},
		{
			Title:       "Create and Use Secret",
			Description: "Create a Secret and mount it in a Pod.",
			Tasks: []string{
				"Create a Secret named 'db-credentials'",
				"Add key 'username' with value 'admin'",
				"Add key 'password' with value 'secret123'",
				"Create a Pod 'db-client' that mounts this Secret at /etc/secrets",
			},
			Hints:       []string{"kubectl create secret generic db-credentials --from-literal=username=admin --from-literal=password=secret123", "Use volumes and volumeMounts to mount as files"},
			Difficulty:  "medium",
			TimeMinutes: 12,
			Category:    "configuration",
			Checks: []Check{
				{ID: "secret-exists", Type: "resource_exists", Resource: "secret", Name: "db-credentials", Points: 2, Message: "Secret 'db-credentials' must exist"},
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "db-client", Points: 2, Message: "Pod 'db-client' must exist"},
			},
		},

		// === JOBS ===
		{
			Title:       "Create a Job",
			Description: "Create a Job that runs a one-time task.",
			Tasks: []string{
				"Create a Job named 'backup-job'",
				"Use image busybox:1.36",
				"Command: sh -c 'echo Backup completed && sleep 5'",
				"Set backoffLimit to 2",
			},
			Hints:       []string{"kubectl create job backup-job --image=busybox:1.36 -- sh -c 'echo Backup completed && sleep 5'"},
			Difficulty:  "medium",
			TimeMinutes: 10,
			Category:    "jobs",
			Checks: []Check{
				{ID: "job-exists", Type: "resource_exists", Resource: "job", Name: "backup-job", Points: 3, Message: "Job 'backup-job' must exist"},
			},
		},
		{
			Title:       "Create a CronJob",
			Description: "Create a CronJob for scheduled tasks.",
			Tasks: []string{
				"Create a CronJob named 'cleanup'",
				"Schedule: every 5 minutes (*/5 * * * *)",
				"Use image busybox:1.36",
				"Command: sh -c 'echo Cleaning up...'",
			},
			Hints:       []string{"kubectl create cronjob cleanup --image=busybox:1.36 --schedule='*/5 * * * *' -- sh -c 'echo Cleaning up...'"},
			Difficulty:  "medium",
			TimeMinutes: 10,
			Category:    "jobs",
			Checks: []Check{
				{ID: "cj-exists", Type: "resource_exists", Resource: "cronjob", Name: "cleanup", Points: 3, Message: "CronJob 'cleanup' must exist"},
			},
		},

		// === PROBES ===
		{
			Title:       "Add Liveness Probe",
			Description: "Add a liveness probe to detect unhealthy containers.",
			Tasks: []string{
				"Create a Pod named 'health-check'",
				"Use image nginx:alpine",
				"Add a liveness probe that checks HTTP GET / on port 80",
				"Initial delay: 5 seconds, period: 10 seconds",
			},
			Hints:       []string{"Use livenessProbe with httpGet", "Specify initialDelaySeconds and periodSeconds"},
			Difficulty:  "medium",
			TimeMinutes: 12,
			Category:    "probes",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "health-check", Points: 2, Message: "Pod 'health-check' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "health-check", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},
		{
			Title:       "Add Readiness Probe",
			Description: "Add a readiness probe to control traffic routing.",
			Tasks: []string{
				"Create a Pod named 'api-ready'",
				"Use image nginx:alpine",
				"Add a readiness probe that executes: cat /tmp/ready",
				"Initial delay: 3 seconds",
				"The probe will fail initially (this is expected)",
			},
			Hints:       []string{"Use readinessProbe with exec command", "The file /tmp/ready doesn't exist, so probe fails"},
			Difficulty:  "medium",
			TimeMinutes: 10,
			Category:    "probes",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "api-ready", Points: 3, Message: "Pod 'api-ready' must exist"},
			},
		},

		// === MULTI-CONTAINER ===
		{
			Title:       "Sidecar Container",
			Description: "Create a Pod with a sidecar container pattern.",
			Tasks: []string{
				"Create a Pod named 'web-with-logger'",
				"Main container: nginx:alpine (name: web)",
				"Sidecar container: busybox:1.36 (name: logger)",
				"Logger command: sh -c 'while true; do echo logging...; sleep 5; done'",
				"Both containers should share a volume mounted at /var/log",
			},
			Hints:       []string{"Define two containers in the Pod spec", "Use emptyDir volume shared between containers"},
			Difficulty:  "hard",
			TimeMinutes: 15,
			Category:    "multicontainer",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "web-with-logger", Points: 2, Message: "Pod 'web-with-logger' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "web-with-logger", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},
		{
			Title:       "Init Container",
			Description: "Create a Pod with an init container.",
			Tasks: []string{
				"Create a Pod named 'web-init'",
				"Init container: busybox (name: init)",
				"Init container command: sh -c 'echo initializing > /work/status'",
				"Main container: nginx:alpine (name: web)",
				"Share /work directory between init and main container",
			},
			Hints:       []string{"Use initContainers field in the Pod spec", "Init container runs before main container"},
			Difficulty:  "hard",
			TimeMinutes: 15,
			Category:    "multicontainer",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "web-init", Points: 2, Message: "Pod 'web-init' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "web-init", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},

		// === NETWORKING ===
		{
			Title:       "Create Network Policy",
			Description: "Restrict Pod network access with a NetworkPolicy.",
			Tasks: []string{
				"Create a NetworkPolicy named 'api-allow'",
				"Apply to Pods with label app=api",
				"Allow ingress only from Pods with label access=allowed",
				"Allow ingress on port 8080",
			},
			Hints:       []string{"Use podSelector to target Pods", "Use ingress.from.podSelector to allow traffic"},
			Difficulty:  "hard",
			TimeMinutes: 15,
			Category:    "networking",
			Checks: []Check{
				{ID: "np-exists", Type: "resource_exists", Resource: "networkpolicy", Name: "api-allow", Points: 4, Message: "NetworkPolicy 'api-allow' must exist"},
			},
		},

		// === SECURITY ===
		{
			Title:       "Security Context",
			Description: "Run a Pod with restricted security settings.",
			Tasks: []string{
				"Create a Pod named 'secure-pod'",
				"Use image busybox:1.36",
				"Command: sh -c 'sleep 3600'",
				"Run as non-root user (runAsNonRoot: true)",
				"Run as user ID 1000",
				"Disable privilege escalation",
			},
			Hints:       []string{"Use securityContext at container level", "Set runAsNonRoot, runAsUser, and allowPrivilegeEscalation"},
			Difficulty:  "medium",
			TimeMinutes: 12,
			Category:    "security",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "secure-pod", Points: 2, Message: "Pod 'secure-pod' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "secure-pod", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},
		{
			Title:       "Service Account",
			Description: "Create and use a custom ServiceAccount.",
			Tasks: []string{
				"Create a ServiceAccount named 'app-sa'",
				"Create a Pod named 'app-with-sa'",
				"Use image nginx:alpine",
				"Assign the 'app-sa' ServiceAccount to the Pod",
			},
			Hints:       []string{"kubectl create serviceaccount app-sa", "Use serviceAccountName in Pod spec"},
			Difficulty:  "easy",
			TimeMinutes: 8,
			Category:    "security",
			Checks: []Check{
				{ID: "sa-exists", Type: "resource_exists", Resource: "serviceaccount", Name: "app-sa", Points: 2, Message: "ServiceAccount 'app-sa' must exist"},
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "app-with-sa", Points: 2, Message: "Pod 'app-with-sa' must exist"},
			},
		},

		// === STORAGE ===
		{
			Title:       "EmptyDir Volume",
			Description: "Create a Pod with an emptyDir volume.",
			Tasks: []string{
				"Create a Pod named 'cache-pod'",
				"Use image redis:alpine",
				"Mount an emptyDir volume at /data",
				"Volume name: cache-volume",
			},
			Hints:       []string{"EmptyDir is created when Pod is assigned to a node", "It persists across container restarts"},
			Difficulty:  "easy",
			TimeMinutes: 8,
			Category:    "storage",
			Checks: []Check{
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "cache-pod", Points: 2, Message: "Pod 'cache-pod' must exist"},
				{ID: "pod-running", Type: "pod_status", Name: "cache-pod", Expected: "Running", Points: 2, Message: "Pod must be running"},
			},
		},
		{
			Title:       "PersistentVolumeClaim",
			Description: "Create a PVC and use it in a Pod.",
			Tasks: []string{
				"Create a PersistentVolumeClaim named 'data-pvc'",
				"Request 100Mi of storage",
				"Access mode: ReadWriteOnce",
				"Create a Pod 'pvc-pod' that mounts this PVC at /data",
			},
			Hints:       []string{"Create PVC first, then reference it in Pod's volumes", "Use persistentVolumeClaim in volumes spec"},
			Difficulty:  "medium",
			TimeMinutes: 12,
			Category:    "storage",
			Checks: []Check{
				{ID: "pvc-exists", Type: "resource_exists", Resource: "persistentvolumeclaim", Name: "data-pvc", Points: 2, Message: "PVC 'data-pvc' must exist"},
				{ID: "pod-exists", Type: "resource_exists", Resource: "pod", Name: "pvc-pod", Points: 2, Message: "Pod 'pvc-pod' must exist"},
			},
		},
	}
}

// Check defines a grading check for a question
type Check struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Resource string `json:"resource"`
	Name     string `json:"name"`
	JSONPath string `json:"jsonpath,omitempty"`
	Expected string `json:"expected,omitempty"`
	LabelKey string `json:"label_key,omitempty"`
	LabelVal string `json:"label_value,omitempty"`
	Points   int    `json:"points"`
	Message  string `json:"message"`
}

// GeneratedQuestion represents a CKAD practice question
type GeneratedQuestion struct {
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Tasks            []string `json:"tasks"`
	Hints            []string `json:"hints"`
	Difficulty       string   `json:"difficulty"`
	TimeMinutes      int      `json:"time_minutes"`
	Category         string   `json:"category"`
	Checks           []Check  `json:"checks"`
	InitialResources string   `json:"initial_resources,omitempty"`
}


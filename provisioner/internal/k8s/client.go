package k8s

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	authv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const (
	TerminalsNamespace = "ckad-terminals"
)

type Client struct {
	clientset     *kubernetes.Clientset
	dynamicClient dynamic.Interface
	config        *rest.Config
}

func NewClient() (*Client, error) {
	// Use in-cluster config
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to get in-cluster config: %v", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %v", err)
	}

	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create dynamic client: %v", err)
	}

	return &Client{
		clientset:     clientset,
		dynamicClient: dynamicClient,
		config:        config,
	}, nil
}

func (c *Client) CreateNamespace(ctx context.Context, name string, ttlMinutes int) error {
	expiresAt := time.Now().Add(time.Duration(ttlMinutes) * time.Minute)

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"app.kubernetes.io/part-of":    "ckad-lab",
				"app.kubernetes.io/managed-by": "ckad-provisioner",
			},
			Annotations: map[string]string{
				"ckad.io/expires-at": expiresAt.Format(time.RFC3339),
				"ckad.io/ttl":        fmt.Sprintf("%dm", ttlMinutes),
			},
		},
	}

	_, err := c.clientset.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	return err
}

func (c *Client) DeleteNamespace(ctx context.Context, name string) error {
	return c.clientset.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{})
}

func (c *Client) CreateResourceQuota(ctx context.Context, namespace string, maxPods int, maxCPU, maxMem string) error {
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-quota",
			Namespace: namespace,
		},
		Spec: corev1.ResourceQuotaSpec{
			Hard: corev1.ResourceList{
				corev1.ResourcePods:                   resource.MustParse(fmt.Sprintf("%d", maxPods)),
				corev1.ResourceRequestsCPU:            resource.MustParse(maxCPU),
				corev1.ResourceRequestsMemory:         resource.MustParse(maxMem),
				corev1.ResourceLimitsCPU:              resource.MustParse(fmt.Sprintf("%s", maxCPU)),
				corev1.ResourceLimitsMemory:           resource.MustParse(maxMem),
				corev1.ResourcePersistentVolumeClaims: resource.MustParse("2"),
				corev1.ResourceServices:               resource.MustParse("5"),
				corev1.ResourceSecrets:                resource.MustParse("10"),
				corev1.ResourceConfigMaps:             resource.MustParse("10"),
			},
		},
	}

	_, err := c.clientset.CoreV1().ResourceQuotas(namespace).Create(ctx, quota, metav1.CreateOptions{})
	return err
}

func (c *Client) CreateLimitRange(ctx context.Context, namespace string) error {
	limitRange := &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-limits",
			Namespace: namespace,
		},
		Spec: corev1.LimitRangeSpec{
			Limits: []corev1.LimitRangeItem{
				{
					Type: corev1.LimitTypeContainer,
					Default: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("200m"),
						corev1.ResourceMemory: resource.MustParse("256Mi"),
					},
					DefaultRequest: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("50m"),
						corev1.ResourceMemory: resource.MustParse("64Mi"),
					},
					Max: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("1"),
						corev1.ResourceMemory: resource.MustParse("1Gi"),
					},
					Min: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("10m"),
						corev1.ResourceMemory: resource.MustParse("16Mi"),
					},
				},
			},
		},
	}

	_, err := c.clientset.CoreV1().LimitRanges(namespace).Create(ctx, limitRange, metav1.CreateOptions{})
	return err
}

func (c *Client) CreateLabUserRBAC(ctx context.Context, namespace string) error {
	// Create ServiceAccount
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-user",
			Namespace: namespace,
		},
	}
	_, err := c.clientset.CoreV1().ServiceAccounts(namespace).Create(ctx, sa, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create service account: %v", err)
	}

	// Create Role with full access to namespace resources
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-user-role",
			Namespace: namespace,
		},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{""},
				Resources: []string{"pods", "pods/log", "pods/exec", "services", "configmaps", "secrets", "persistentvolumeclaims", "serviceaccounts", "events"},
				Verbs:     []string{"*"},
			},
			{
				APIGroups: []string{"apps"},
				Resources: []string{"deployments", "statefulsets", "replicasets", "daemonsets"},
				Verbs:     []string{"*"},
			},
			{
				APIGroups: []string{"batch"},
				Resources: []string{"jobs", "cronjobs"},
				Verbs:     []string{"*"},
			},
			{
				APIGroups: []string{"networking.k8s.io"},
				Resources: []string{"networkpolicies", "ingresses"},
				Verbs:     []string{"*"},
			},
			{
				APIGroups: []string{"rbac.authorization.k8s.io"},
				Resources: []string{"roles", "rolebindings"},
				Verbs:     []string{"*"},
			},
		},
	}
	_, err = c.clientset.RbacV1().Roles(namespace).Create(ctx, role, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create role: %v", err)
	}

	// Create RoleBinding for namespace-scoped permissions
	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "lab-user-binding",
			Namespace: namespace,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      "lab-user",
				Namespace: namespace,
			},
		},
		RoleRef: rbacv1.RoleRef{
			Kind:     "Role",
			Name:     "lab-user-role",
			APIGroup: "rbac.authorization.k8s.io",
		},
	}
	_, err = c.clientset.RbacV1().RoleBindings(namespace).Create(ctx, binding, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create role binding: %v", err)
	}

	// Create ClusterRoleBinding for cluster-scoped permissions (read nodes, list namespaces)
	clusterBinding := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("lab-user-%s", namespace),
			Labels: map[string]string{
				"app.kubernetes.io/part-of":    "ckad-lab",
				"app.kubernetes.io/managed-by": "ckad-provisioner",
				"ckad.io/lab-namespace":        namespace,
			},
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      "lab-user",
				Namespace: namespace,
			},
		},
		RoleRef: rbacv1.RoleRef{
			Kind:     "ClusterRole",
			Name:     "ckad-lab-user",
			APIGroup: "rbac.authorization.k8s.io",
		},
	}
	_, err = c.clientset.RbacV1().ClusterRoleBindings().Create(ctx, clusterBinding, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create cluster role binding: %v", err)
	}

	return nil
}

// CreateTerminalPod creates a terminal pod in the ckad-terminals namespace
// that is pre-configured to work with the user's lab namespace
func (c *Client) CreateTerminalPod(ctx context.Context, sessionID, labNamespace, token string) error {
	terminalPodName := fmt.Sprintf("terminal-%s", sessionID)

	// Get the cluster API server address
	apiServer := c.config.Host

	// Create kubeconfig content - default namespace is the lab namespace
	kubeconfig := fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- cluster:
    certificate-authority: /var/run/secrets/kubernetes.io/serviceaccount/ca.crt
    server: %s
  name: ckad-cluster
contexts:
- context:
    cluster: ckad-cluster
    namespace: %s
    user: candidate
  name: ckad
current-context: ckad
users:
- name: candidate
  user:
    token: %s
`, apiServer, labNamespace, token)

	// Create welcome script - CKAD exam style
	welcomeScript := fmt.Sprintf(`#!/bin/bash
clear
echo ""
echo "╔══════════════════════════════════════════════════════════════════════════╗"
echo "║                     CKAD Practice Environment                            ║"
echo "╠══════════════════════════════════════════════════════════════════════════╣"
echo "║                                                                          ║"
echo "║  Welcome to the CKAD Practice Lab!                                       ║"
echo "║                                                                          ║"
echo "║  Context Information:                                                    ║"
echo "║    • Cluster: ckad-cluster                                               ║"
echo "║    • Default namespace: %s                                        ║"
echo "║                                                                          ║"
echo "║  Available Commands:                                                     ║"
echo "║    kubectl, k (alias), vim, nano                                         ║"
echo "║                                                                          ║"
echo "║  Tips:                                                                   ║"
echo "║    • Use 'kubectl config set-context --current --namespace=<ns>'         ║"
echo "║      to switch default namespace                                         ║"
echo "║    • Tab completion is enabled for kubectl                               ║"
echo "║    • You can create and work with multiple namespaces                    ║"
echo "║                                                                          ║"
echo "╚══════════════════════════════════════════════════════════════════════════╝"
echo ""
`, labNamespace)

	// Create bashrc content - CKAD exam style prompt
	bashrc := fmt.Sprintf(`# CKAD Practice Environment
export PS1='\[\033[1;32m\]candidate@ckad-cluster\[\033[0m\]:\[\033[1;34m\]\w\[\033[0m\]\$ '
export KUBECONFIG=/tmp/.kube/config
export HOME=/tmp
export EDITOR=vim

# kubectl alias
alias k=kubectl

# Auto-completion for kubectl
source <(kubectl completion bash 2>/dev/null) || true
complete -F __start_kubectl k 2>/dev/null || true

# Show welcome on first login
if [ ! -f /tmp/.welcomed ]; then
    /tmp/welcome.sh
    touch /tmp/.welcomed
fi

cd /tmp
`, labNamespace)

	// Create the ConfigMap with kubeconfig and scripts
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("terminal-config-%s", sessionID),
			Namespace: TerminalsNamespace,
			Labels: map[string]string{
				"app":        "ckad-terminal",
				"session-id": sessionID,
			},
		},
		Data: map[string]string{
			"kubeconfig": kubeconfig,
			"bashrc":     bashrc,
			"welcome.sh": welcomeScript,
		},
	}

	_, err := c.clientset.CoreV1().ConfigMaps(TerminalsNamespace).Create(ctx, configMap, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create terminal configmap: %v", err)
	}

	// Create the terminal pod
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      terminalPodName,
			Namespace: TerminalsNamespace,
			Labels: map[string]string{
				"app":           "ckad-terminal",
				"session-id":    sessionID,
				"lab-namespace": labNamespace,
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:            "terminal",
					Image:           "ckad-terminal:latest",
					ImagePullPolicy: corev1.PullIfNotPresent,
					Command: []string{
						"/bin/bash",
						"-c",
						`
# Setup kubeconfig
mkdir -p /tmp/.kube
cp /config/kubeconfig /tmp/.kube/config
chmod 600 /tmp/.kube/config
export KUBECONFIG=/tmp/.kube/config

# Setup bashrc
cp /config/bashrc /tmp/.bashrc

# Setup welcome script  
cp /config/welcome.sh /tmp/welcome.sh
chmod +x /tmp/welcome.sh

# Source bashrc and keep running
export HOME=/tmp
cd /tmp
source /tmp/.bashrc
exec /bin/bash --rcfile /tmp/.bashrc
`,
					},
					Stdin: true,
					TTY:   true,
					VolumeMounts: []corev1.VolumeMount{
						{
							Name:      "config",
							MountPath: "/config",
							ReadOnly:  true,
						},
					},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("50m"),
							corev1.ResourceMemory: resource.MustParse("64Mi"),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("200m"),
							corev1.ResourceMemory: resource.MustParse("256Mi"),
						},
					},
				},
			},
			Volumes: []corev1.Volume{
				{
					Name: "config",
					VolumeSource: corev1.VolumeSource{
						ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{
								Name: fmt.Sprintf("terminal-config-%s", sessionID),
							},
						},
					},
				},
			},
		},
	}

	_, err = c.clientset.CoreV1().Pods(TerminalsNamespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create terminal pod: %v", err)
	}

	// Wait for pod to be ready (max 30 seconds)
	for i := 0; i < 30; i++ {
		time.Sleep(time.Second)
		p, err := c.clientset.CoreV1().Pods(TerminalsNamespace).Get(ctx, terminalPodName, metav1.GetOptions{})
		if err != nil {
			continue
		}
		if p.Status.Phase == corev1.PodRunning {
			return nil
		}
	}

	return nil // Return even if not ready yet, the connection will retry
}

// DeleteTerminalPod deletes a terminal pod and its configmap
func (c *Client) DeleteTerminalPod(ctx context.Context, sessionID string) error {
	terminalPodName := fmt.Sprintf("terminal-%s", sessionID)
	configMapName := fmt.Sprintf("terminal-config-%s", sessionID)

	// Delete pod
	err := c.clientset.CoreV1().Pods(TerminalsNamespace).Delete(ctx, terminalPodName, metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete terminal pod: %v", err)
	}

	// Delete configmap
	err = c.clientset.CoreV1().ConfigMaps(TerminalsNamespace).Delete(ctx, configMapName, metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete terminal configmap: %v", err)
	}

	return nil
}

// GetTerminalPodName returns the terminal pod name for a session
func GetTerminalPodName(sessionID string) string {
	return fmt.Sprintf("terminal-%s", sessionID)
}

func (c *Client) CreateServiceAccountToken(ctx context.Context, namespace string, ttlMinutes int) (string, error) {
	tokenRequest := &authv1.TokenRequest{
		Spec: authv1.TokenRequestSpec{
			ExpirationSeconds: int64Ptr(int64(ttlMinutes * 60)),
		},
	}

	token, err := c.clientset.CoreV1().ServiceAccounts(namespace).CreateToken(
		ctx, "lab-user", tokenRequest, metav1.CreateOptions{},
	)
	if err != nil {
		return "", fmt.Errorf("failed to create token: %v", err)
	}

	return token.Status.Token, nil
}

func (c *Client) ApplyYAML(ctx context.Context, namespace, yamlContent string) error {
	// Split YAML by document separator
	docs := strings.Split(yamlContent, "---")

	for _, doc := range docs {
		doc = strings.TrimSpace(doc)
		if doc == "" {
			continue
		}

		// Decode YAML to unstructured object
		obj := &unstructured.Unstructured{}
		decoder := yaml.NewYAMLOrJSONDecoder(strings.NewReader(doc), 4096)
		if err := decoder.Decode(obj); err != nil {
			continue // Skip invalid docs
		}

		// Set namespace if not specified
		if obj.GetNamespace() == "" {
			obj.SetNamespace(namespace)
		}

		// Get GVR for the resource
		gvr := getGVR(obj.GetAPIVersion(), obj.GetKind())

		// Create the resource
		_, err := c.dynamicClient.Resource(gvr).Namespace(namespace).Create(ctx, obj, metav1.CreateOptions{})
		if err != nil && !errors.IsAlreadyExists(err) {
			return fmt.Errorf("failed to create %s/%s: %v", obj.GetKind(), obj.GetName(), err)
		}
	}

	return nil
}

func (c *Client) GetResource(ctx context.Context, namespace, kind, name string) (*unstructured.Unstructured, error) {
	gvr := getGVRForKind(kind)
	return c.dynamicClient.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (c *Client) GetPod(ctx context.Context, namespace, name string) (*corev1.Pod, error) {
	return c.clientset.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (c *Client) GetConfigMap(ctx context.Context, namespace, name string) (*corev1.ConfigMap, error) {
	return c.clientset.CoreV1().ConfigMaps(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (c *Client) GetSecret(ctx context.Context, namespace, name string) (*corev1.Secret, error) {
	return c.clientset.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (c *Client) GetSecretValue(ctx context.Context, namespace, name, key string) (string, error) {
	secret, err := c.GetSecret(ctx, namespace, name)
	if err != nil {
		return "", err
	}
	data, ok := secret.Data[key]
	if !ok {
		return "", fmt.Errorf("key %s not found in secret", key)
	}
	return string(data), nil
}

func (c *Client) GetConfigMapValue(ctx context.Context, namespace, name, key string) (string, error) {
	cm, err := c.GetConfigMap(ctx, namespace, name)
	if err != nil {
		return "", err
	}
	data, ok := cm.Data[key]
	if !ok {
		return "", fmt.Errorf("key %s not found in configmap", key)
	}
	return data, nil
}

func (c *Client) GetDeploymentReplicas(ctx context.Context, namespace, name string) (int32, int32, error) {
	deploy, err := c.clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return 0, 0, err
	}
	return *deploy.Spec.Replicas, deploy.Status.ReadyReplicas, nil
}

// Helper functions
func int64Ptr(i int64) *int64 {
	return &i
}

func getGVR(apiVersion, kind string) schema.GroupVersionResource {
	return getGVRForKind(kind)
}

func getGVRForKind(kind string) schema.GroupVersionResource {
	switch strings.ToLower(kind) {
	case "pod":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	case "service":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}
	case "configmap":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}
	case "secret":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}
	case "deployment":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	case "statefulset":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "statefulsets"}
	case "daemonset":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "daemonsets"}
	case "replicaset":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "replicasets"}
	case "job":
		return schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	case "cronjob":
		return schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "cronjobs"}
	case "ingress":
		return schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}
	case "networkpolicy":
		return schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies"}
	case "persistentvolumeclaim":
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "persistentvolumeclaims"}
	default:
		return schema.GroupVersionResource{Group: "", Version: "v1", Resource: strings.ToLower(kind) + "s"}
	}
}

func DecodeBase64(s string) string {
	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return s
	}
	return string(decoded)
}

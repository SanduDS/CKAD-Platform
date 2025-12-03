package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/ckad-practice/provisioner/internal/k8s"
	corev1 "k8s.io/api/core/v1"
)

type Check struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	Resource       string `json:"resource"`
	Name           string `json:"name"`
	JSONPath       string `json:"jsonpath"`
	Expected       string `json:"expected"`
	LabelKey       string `json:"label_key"`
	LabelValue     string `json:"label_value"`
	ExpectedStatus string `json:"expected_status"`
	ExpectedReady  int    `json:"expected_ready"`
	Key            string `json:"key"`
	SourceType     string `json:"source_type"`
	SourceName     string `json:"source_name"`
	Points         int    `json:"points"`
	Message        string `json:"message"`
}

type Grader struct {
	k8sClient *k8s.Client
}

func NewGrader(client *k8s.Client) *Grader {
	return &Grader{k8sClient: client}
}

func (g *Grader) RunCheck(ctx context.Context, namespace string, check Check) CheckResult {
	result := CheckResult{
		ID:      check.ID,
		Points:  check.Points,
		Message: check.Message,
		Passed:  false,
	}

	switch check.Type {
	case "resource_exists":
		result.Passed = g.checkResourceExists(ctx, namespace, check.Resource, check.Name)
		if !result.Passed {
			result.Message = fmt.Sprintf("%s '%s' not found", check.Resource, check.Name)
		}

	case "field_equals":
		result.Passed = g.checkFieldEquals(ctx, namespace, check.Resource, check.Name, check.JSONPath, check.Expected)
		if !result.Passed {
			result.Message = fmt.Sprintf("Field %s does not match expected value '%s'", check.JSONPath, check.Expected)
		}

	case "label_exists":
		result.Passed = g.checkLabelExists(ctx, namespace, check.Resource, check.Name, check.LabelKey, check.LabelValue)
		if !result.Passed {
			result.Message = fmt.Sprintf("Label %s=%s not found on %s/%s", check.LabelKey, check.LabelValue, check.Resource, check.Name)
		}

	case "pod_status":
		result.Passed = g.checkPodStatus(ctx, namespace, check.Name, check.ExpectedStatus)
		if !result.Passed {
			result.Message = fmt.Sprintf("Pod '%s' is not in %s state", check.Name, check.ExpectedStatus)
		}

	case "deployment_ready":
		result.Passed = g.checkDeploymentReady(ctx, namespace, check.Name, check.ExpectedReady)
		if !result.Passed {
			result.Message = fmt.Sprintf("Deployment '%s' does not have %d ready replicas", check.Name, check.ExpectedReady)
		}

	case "configmap_key":
		result.Passed = g.checkConfigMapKey(ctx, namespace, check.Name, check.Key, check.Expected)
		if !result.Passed {
			result.Message = fmt.Sprintf("ConfigMap '%s' key '%s' does not match expected value", check.Name, check.Key)
		}

	case "secret_key":
		result.Passed = g.checkSecretKey(ctx, namespace, check.Name, check.Key, check.Expected)
		if !result.Passed {
			result.Message = fmt.Sprintf("Secret '%s' key '%s' does not match expected value", check.Name, check.Key)
		}

	case "pod_env_from":
		result.Passed = g.checkPodEnvFrom(ctx, namespace, check.Name, check.SourceType, check.SourceName)
		if !result.Passed {
			result.Message = fmt.Sprintf("Pod '%s' does not use envFrom with %s '%s'", check.Name, check.SourceType, check.SourceName)
		}

	default:
		result.Message = fmt.Sprintf("Unknown check type: %s", check.Type)
	}

	if result.Passed {
		result.Message = "✓ " + check.Message
	} else {
		result.Message = "✗ " + result.Message
	}

	return result
}

func (g *Grader) checkResourceExists(ctx context.Context, namespace, kind, name string) bool {
	_, err := g.k8sClient.GetResource(ctx, namespace, kind, name)
	return err == nil
}

func (g *Grader) checkFieldEquals(ctx context.Context, namespace, kind, name, jsonpath, expected string) bool {
	obj, err := g.k8sClient.GetResource(ctx, namespace, kind, name)
	if err != nil {
		return false
	}

	// Simple JSONPath evaluation
	value := extractJSONPath(obj.Object, jsonpath)
	return fmt.Sprintf("%v", value) == expected
}

func (g *Grader) checkLabelExists(ctx context.Context, namespace, kind, name, key, value string) bool {
	obj, err := g.k8sClient.GetResource(ctx, namespace, kind, name)
	if err != nil {
		return false
	}

	labels := obj.GetLabels()
	if labels == nil {
		return false
	}

	return labels[key] == value
}

func (g *Grader) checkPodStatus(ctx context.Context, namespace, name, expectedStatus string) bool {
	pod, err := g.k8sClient.GetPod(ctx, namespace, name)
	if err != nil {
		return false
	}

	return string(pod.Status.Phase) == expectedStatus
}

func (g *Grader) checkDeploymentReady(ctx context.Context, namespace, name string, expectedReady int) bool {
	_, ready, err := g.k8sClient.GetDeploymentReplicas(ctx, namespace, name)
	if err != nil {
		return false
	}

	return int(ready) >= expectedReady
}

func (g *Grader) checkConfigMapKey(ctx context.Context, namespace, name, key, expected string) bool {
	value, err := g.k8sClient.GetConfigMapValue(ctx, namespace, name, key)
	if err != nil {
		return false
	}

	return value == expected
}

func (g *Grader) checkSecretKey(ctx context.Context, namespace, name, key, expected string) bool {
	value, err := g.k8sClient.GetSecretValue(ctx, namespace, name, key)
	if err != nil {
		return false
	}

	return value == expected
}

func (g *Grader) checkPodEnvFrom(ctx context.Context, namespace, name, sourceType, sourceName string) bool {
	pod, err := g.k8sClient.GetPod(ctx, namespace, name)
	if err != nil {
		return false
	}

	for _, container := range pod.Spec.Containers {
		for _, envFrom := range container.EnvFrom {
			switch sourceType {
			case "configMapRef":
				if envFrom.ConfigMapRef != nil && envFrom.ConfigMapRef.Name == sourceName {
					return true
				}
			case "secretRef":
				if envFrom.SecretRef != nil && envFrom.SecretRef.Name == sourceName {
					return true
				}
			}
		}
	}

	return false
}

// Helper function to extract value from nested map using JSONPath-like syntax
func extractJSONPath(obj map[string]interface{}, path string) interface{} {
	// Simple implementation for common paths
	// Format: .spec.containers[0].image
	path = strings.TrimPrefix(path, ".")
	parts := strings.Split(path, ".")

	var current interface{} = obj
	for _, part := range parts {
		// Handle array index
		if strings.Contains(part, "[") {
			arrayName := part[:strings.Index(part, "[")]
			indexStr := part[strings.Index(part, "[")+1 : strings.Index(part, "]")]
			var index int
			fmt.Sscanf(indexStr, "%d", &index)

			if m, ok := current.(map[string]interface{}); ok {
				if arr, ok := m[arrayName].([]interface{}); ok && index < len(arr) {
					current = arr[index]
					continue
				}
			}
			return nil
		}

		// Handle map key
		if m, ok := current.(map[string]interface{}); ok {
			current = m[part]
		} else {
			return nil
		}
	}

	return current
}

// Helper to check container ports
func hasContainerPort(containers []corev1.Container, port int32) bool {
	for _, c := range containers {
		for _, p := range c.Ports {
			if p.ContainerPort == port {
				return true
			}
		}
	}
	return false
}




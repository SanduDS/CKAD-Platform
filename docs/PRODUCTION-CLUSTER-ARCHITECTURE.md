# Production Architecture: CKAD Practice Platform

## Executive Summary

This document outlines a **production-ready architecture** for a KodeCloud-like CKAD practice platform. It addresses scalability, security, cost, and operational concerns identified during architecture review.

---

## Architecture Options Comparison

| Approach | Isolation | Provisioning | Cost/User | Max Concurrent | Complexity | CKAD Realism |
|----------|-----------|--------------|-----------|----------------|------------|--------------|
| **Namespace + RBAC** | Low | Instant | $0.01/hr | 500+ | Low | ⭐⭐ |
| **vCluster (naive)** | High | 30-60s | $0.05/hr | 10-20 | Medium | ⭐⭐⭐⭐ |
| **vCluster (pooled)** | High | Instant | $0.03/hr | 50-100 | High | ⭐⭐⭐⭐ |
| **k3s on VMs** | Full | 2-5min | $0.08/hr | 20-50 | High | ⭐⭐⭐⭐⭐ |
| **KIND + Pool** | Medium | 5-10s | $0.02/hr | 30-50 | Medium | ⭐⭐⭐ |

---

## Recommended Architecture: Hybrid Tiered Approach

### Tier 1: Namespace Isolation (Default - Free/Basic Users)

For basic practice, namespace isolation is sufficient and cost-effective.

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        Shared Practice Cluster                               │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐    │
│  │ labs-user1   │  │ labs-user2   │  │ labs-user3   │  │ labs-user4   │    │
│  │              │  │              │  │              │  │              │    │
│  │ Namespace    │  │ Namespace    │  │ Namespace    │  │ Namespace    │    │
│  │ isolation    │  │ isolation    │  │ isolation    │  │ isolation    │    │
│  │ + Quotas     │  │ + Quotas     │  │ + Quotas     │  │ + Quotas     │    │
│  └──────────────┘  └──────────────┘  └──────────────┘  └──────────────┘    │
│                                                                              │
│  Constraints per namespace:                                                  │
│  • 10 pods max, 2 CPU, 4Gi memory                                           │
│  • 5 services, 5 configmaps, 5 secrets                                      │
│  • 2 PVCs (1Gi each, ephemeral storage)                                     │
│  • NetworkPolicy: namespace-only communication                               │
│                                                                              │
│  Limitations:                                                                │
│  • Cannot create namespaces                                                  │
│  • Cannot see nodes (faked via kubectl wrapper)                              │
│  • Cannot create ClusterRoles                                                │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

**When to use:** Basic pod, deployment, service exercises.

---

### Tier 2: vCluster Pool (Premium Users / Full CKAD Experience)

Pre-warmed vCluster pool for instant provisioning with proper isolation.

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          vCluster Host Cluster                               │
│                    (Dedicated, not shared with Tier 1)                       │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                        vCluster Controller                              │ │
│  │  • Pool Manager (maintains 10-20 warm clusters)                        │ │
│  │  • Cleanup Controller (TTL-based deletion)                             │ │
│  │  • Resource Watcher (evicts heavy users)                               │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                        Warm Pool (Ready to Assign)                      │ │
│  │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐          │ │
│  │  │vc-pool-1│ │vc-pool-2│ │vc-pool-3│ │vc-pool-4│ │vc-pool-5│  ...     │ │
│  │  │ (idle)  │ │ (idle)  │ │ (idle)  │ │ (idle)  │ │ (idle)  │          │ │
│  │  └─────────┘ └─────────┘ └─────────┘ └─────────┘ └─────────┘          │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                        Active Sessions                                  │ │
│  │  ┌─────────┐ ┌─────────┐ ┌─────────┐                                   │ │
│  │  │vc-usr-a │ │vc-usr-b │ │vc-usr-c │                                   │ │
│  │  │ Alice   │ │ Bob     │ │ Carol   │                                   │ │
│  │  │ TTL:45m │ │ TTL:30m │ │ TTL:55m │                                   │ │
│  │  └─────────┘ └─────────┘ └─────────┘                                   │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
│  Node Pool: 5-10 nodes (m5.xlarge / 4 vCPU, 16GB each)                      │
│  Max vClusters per node: 3-4 (with quotas)                                  │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Critical Design Decisions

### 1. vCluster Configuration (Resource-Constrained)

```yaml
# vcluster-values.yaml - Production config
vcluster:
  image: rancher/k3s:v1.28.2-k3s1
  
  # Use K3s backend (lighter than full k8s)
  # SQLite instead of etcd
  
  resources:
    limits:
      cpu: "500m"        # Cap API server CPU
      memory: "512Mi"    # Cap API server memory
    requests:
      cpu: "100m"
      memory: "128Mi"

syncer:
  resources:
    limits:
      cpu: "200m"
      memory: "256Mi"
    requests:
      cpu: "50m"
      memory: "64Mi"
      
  # Only sync what's needed
  extraArgs:
    - --sync=pods
    - --sync=services
    - --sync=configmaps
    - --sync=secrets
    - --sync=persistentvolumeclaims
    - --sync=ingresses
    # Don't sync nodes, storageclasses (use fake)

# Embedded coredns (no separate pod)
coredns:
  embedded: true

# No separate etcd
storage:
  persistence: false  # Ephemeral - data lost on delete (OK for training)

# Disable features not needed for CKAD
isolation:
  enabled: true
  podSecurityStandard: baseline
  
  resourceQuota:
    enabled: true
    quota:
      requests.cpu: "2"
      requests.memory: "4Gi"
      limits.cpu: "4"
      limits.memory: "8Gi"
      pods: "30"
      services: "10"
      configmaps: "20"
      secrets: "20"
      persistentvolumeclaims: "5"
      
  limitRange:
    enabled: true
    default:
      cpu: "200m"
      memory: "256Mi"
    defaultRequest:
      cpu: "50m"
      memory: "64Mi"
    max:
      cpu: "1"
      memory: "1Gi"

# Network isolation
networkPolicy:
  enabled: true
```

**Per-vCluster Resource Budget:**
- API Server: 500m CPU, 512Mi RAM
- Syncer: 200m CPU, 256Mi RAM
- Total overhead: ~700m CPU, ~768Mi RAM
- User workloads: 2 CPU, 4Gi RAM (quota enforced)

**Max vClusters per m5.xlarge (4 vCPU, 16GB):** 3-4

---

### 2. vCluster Pool Manager

```go
// pool/manager.go
package pool

import (
    "context"
    "sync"
    "time"
)

type PoolManager struct {
    minPoolSize    int           // Minimum warm clusters
    maxPoolSize    int           // Maximum warm clusters
    sessionTTL     time.Duration // Auto-cleanup after TTL
    warmPool       chan *VCluster
    activeSession  map[string]*VCluster
    mu             sync.RWMutex
}

func NewPoolManager(minSize, maxSize int, ttl time.Duration) *PoolManager {
    pm := &PoolManager{
        minPoolSize:   minSize,      // e.g., 10
        maxPoolSize:   maxSize,      // e.g., 30
        sessionTTL:    ttl,          // e.g., 60 minutes
        warmPool:      make(chan *VCluster, maxSize),
        activeSession: make(map[string]*VCluster),
    }
    
    // Start background workers
    go pm.maintainPool()
    go pm.cleanupExpired()
    go pm.watchResourceUsage()
    
    return pm
}

// GetCluster assigns a warm cluster to user (instant)
func (pm *PoolManager) GetCluster(ctx context.Context, userID string) (*ClusterCredentials, error) {
    select {
    case vc := <-pm.warmPool:
        // Assign warm cluster
        vc.AssignedTo = userID
        vc.AssignedAt = time.Now()
        vc.ExpiresAt = time.Now().Add(pm.sessionTTL)
        
        pm.mu.Lock()
        pm.activeSession[userID] = vc
        pm.mu.Unlock()
        
        // Trigger pool replenishment (async)
        go pm.replenishPool()
        
        return vc.GetCredentials(), nil
        
    case <-ctx.Done():
        return nil, ctx.Err()
        
    case <-time.After(5 * time.Second):
        // Pool empty - create on demand (slower)
        return pm.createOnDemand(ctx, userID)
    }
}

// maintainPool ensures minimum warm clusters exist
func (pm *PoolManager) maintainPool() {
    ticker := time.NewTicker(30 * time.Second)
    for range ticker.C {
        currentSize := len(pm.warmPool)
        if currentSize < pm.minPoolSize {
            toCreate := pm.minPoolSize - currentSize
            for i := 0; i < toCreate; i++ {
                go pm.createWarmCluster()
            }
        }
    }
}

// cleanupExpired removes expired sessions
func (pm *PoolManager) cleanupExpired() {
    ticker := time.NewTicker(1 * time.Minute)
    for range ticker.C {
        pm.mu.Lock()
        for userID, vc := range pm.activeSession {
            if time.Now().After(vc.ExpiresAt) {
                go pm.deleteCluster(vc)
                delete(pm.activeSession, userID)
            }
        }
        pm.mu.Unlock()
    }
}

// watchResourceUsage evicts users exceeding limits
func (pm *PoolManager) watchResourceUsage() {
    ticker := time.NewTicker(30 * time.Second)
    for range ticker.C {
        pm.mu.RLock()
        for userID, vc := range pm.activeSession {
            usage := pm.getResourceUsage(vc)
            if usage.CPUPercent > 90 || usage.MemoryPercent > 90 {
                // Warn user first, then evict if persistent
                pm.warnUser(userID, usage)
            }
        }
        pm.mu.RUnlock()
    }
}
```

---

### 3. Storage Strategy

```yaml
# Ephemeral storage class for vCluster PVCs
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: ckad-ephemeral
provisioner: kubernetes.io/no-provisioner  # Or use local-path-provisioner
volumeBindingMode: WaitForFirstConsumer
reclaimPolicy: Delete
parameters:
  # Use emptyDir or hostPath with auto-cleanup
  type: ephemeral

---
# Or use local-path-provisioner with size limits
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: ckad-local
provisioner: rancher.io/local-path
reclaimPolicy: Delete
volumeBindingMode: WaitForFirstConsumer
parameters:
  nodePath: /var/lib/ckad-storage
  # Note: Need cleanup job to prevent disk exhaustion
```

**Storage Limits per vCluster:**
- Max 5 PVCs
- Max 1Gi per PVC (enforced by admission controller)
- Total max: 5Gi per user
- Auto-delete on session end

---

### 4. Networking Strategy

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Ingress Architecture                                 │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  Internet                                                                    │
│      │                                                                       │
│      ▼                                                                       │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                   Shared Ingress Gateway                                │ │
│  │                   (nginx-ingress or Traefik)                           │ │
│  │                   Single LoadBalancer ($25/mo)                         │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│      │                                                                       │
│      │ Path-based routing: /user-abc/* → vc-abc                             │
│      │                     /user-xyz/* → vc-xyz                             │
│      ▼                                                                       │
│  ┌─────────┐  ┌─────────┐  ┌─────────┐                                     │
│  │vc-abc   │  │vc-xyz   │  │vc-123   │                                     │
│  │ :8080   │  │ :8080   │  │ :8080   │  ← ClusterIP only, no LB            │
│  └─────────┘  └─────────┘  └─────────┘                                     │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

**vCluster Networking Config:**
```yaml
# Disable LoadBalancer creation inside vCluster
syncer:
  extraArgs:
    - --service-sync-allowed-types=ClusterIP,NodePort
    # Blocks: LoadBalancer (prevents cost explosion)
```

---

### 5. Security Hardening

```yaml
# Pod Security Standards for vCluster workloads
apiVersion: v1
kind: Namespace
metadata:
  name: vc-user-abc
  labels:
    pod-security.kubernetes.io/enforce: baseline
    pod-security.kubernetes.io/audit: restricted
    pod-security.kubernetes.io/warn: restricted

---
# Admission controller to block dangerous patterns
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingWebhookConfiguration
metadata:
  name: ckad-security
webhooks:
  - name: security.ckad.io
    rules:
      - operations: ["CREATE", "UPDATE"]
        resources: ["pods", "deployments", "daemonsets", "jobs"]
    # Blocks:
    # - hostNetwork: true
    # - hostPID: true
    # - privileged: true
    # - hostPath volumes (except specific paths)
    # - Excessive resource requests (>1 CPU, >2Gi per container)
```

**Blocked Operations:**
- `kubectl drain node` - No node access
- `kubectl cordon node` - No node access
- `kubectl delete node` - No node access
- Creating DaemonSets - Restricted by quota
- Creating LoadBalancer services - Blocked by syncer
- Privileged containers - Blocked by PSS
- HostPath/HostNetwork - Blocked by PSS

---

### 6. Cost Control

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Cost Breakdown (AWS)                                 │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  Infrastructure (Fixed):                                                     │
│  ├─ EKS Control Plane:           $73/month                                  │
│  ├─ Shared Ingress LB:           $25/month                                  │
│  ├─ Platform nodes (2x t3.large): $120/month                                │
│  └─ Total Fixed:                 $218/month                                  │
│                                                                              │
│  vCluster Nodes (Variable - Auto-scale):                                    │
│  ├─ Base: 3x m5.xlarge            $350/month                                │
│  ├─ Peak: +5x m5.xlarge           +$580/month (on-demand)                   │
│  └─ Average (50% peak):           $640/month                                 │
│                                                                              │
│  Storage:                                                                    │
│  ├─ Ephemeral (no EBS):           $0                                        │
│  └─ Or local-path (node disk):    Included in node cost                     │
│                                                                              │
│  Total Monthly:                   ~$858/month                                │
│                                                                              │
│  With 100 active users/month:     $8.58/user/month                          │
│  With 500 active users/month:     $1.72/user/month                          │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

**Cost Controls:**
1. **Session TTL:** Auto-delete after 60 minutes
2. **Idle timeout:** Delete if no kubectl activity for 15 minutes  
3. **Spot instances:** Use spot for vCluster nodes (70% savings)
4. **Right-sizing:** Monitor and reduce node size if underutilized
5. **No PV storage:** Use ephemeral or local-path only

---

### 7. Operational Runbooks

#### Cleanup Controller

```go
// cleanup/controller.go
type CleanupController struct {
    client    kubernetes.Interface
    interval  time.Duration
}

func (c *CleanupController) Run(ctx context.Context) {
    ticker := time.NewTicker(c.interval)
    for {
        select {
        case <-ticker.C:
            c.cleanupExpiredVClusters()
            c.cleanupOrphanedPVCs()
            c.cleanupOrphanedNamespaces()
            c.cleanupStaleHelmReleases()
            c.compactEtcd()  // Prevent etcd bloat
        case <-ctx.Done():
            return
        }
    }
}

func (c *CleanupController) cleanupExpiredVClusters() {
    // Find all vCluster namespaces with expired TTL
    namespaces, _ := c.client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{
        LabelSelector: "app.kubernetes.io/managed-by=vcluster",
    })
    
    for _, ns := range namespaces.Items {
        expiresAt := ns.Annotations["ckad.io/expires-at"]
        if time.Now().After(parseTime(expiresAt)) {
            // Delete vCluster helm release
            exec.Command("vcluster", "delete", ns.Name, "-n", ns.Name).Run()
            // Delete namespace
            c.client.CoreV1().Namespaces().Delete(ctx, ns.Name, metav1.DeleteOptions{})
        }
    }
}

func (c *CleanupController) cleanupOrphanedPVCs() {
    // Find PVCs without associated vCluster
    pvcs, _ := c.client.CoreV1().PersistentVolumeClaims("").List(ctx, metav1.ListOptions{
        LabelSelector: "vcluster.loft.sh/managed-by",
    })
    
    for _, pvc := range pvcs.Items {
        vcName := pvc.Labels["vcluster.loft.sh/managed-by"]
        // Check if vCluster still exists
        _, err := c.client.CoreV1().Namespaces().Get(ctx, vcName, metav1.GetOptions{})
        if errors.IsNotFound(err) {
            // Orphaned PVC - delete
            c.client.CoreV1().PersistentVolumeClaims(pvc.Namespace).Delete(ctx, pvc.Name, metav1.DeleteOptions{})
        }
    }
}
```

#### API Rate Limiting

```yaml
# Rate limit per vCluster to prevent API server overload
apiVersion: v1
kind: ConfigMap
metadata:
  name: vcluster-rate-limit
data:
  config.yaml: |
    rateLimiter:
      qps: 10        # Queries per second per vCluster
      burst: 20      # Burst allowance
      
    # If user exceeds, they see: "rate: Wait(n=1) would exceed context deadline"
```

---

## Revised Capacity Planning

### Single Host Cluster Capacity

| Node Type | vCPU | RAM | Max vClusters | Max Concurrent Users |
|-----------|------|-----|---------------|---------------------|
| m5.large | 2 | 8GB | 1-2 | 2 |
| m5.xlarge | 4 | 16GB | 3-4 | 4 |
| m5.2xlarge | 8 | 32GB | 6-8 | 8 |

**Realistic Capacity:**
- 5x m5.xlarge nodes = 15-20 concurrent vCluster users
- 10x m5.xlarge nodes = 30-40 concurrent vCluster users
- Beyond 50: Consider multi-cluster or regional deployment

### Multi-Region Scale

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Global Architecture                                  │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│                      ┌──────────────────────┐                               │
│                      │   Global Load        │                               │
│                      │   Balancer           │                               │
│                      │   (Route53/CloudFlare)│                               │
│                      └──────────┬───────────┘                               │
│                                 │                                            │
│         ┌───────────────────────┼───────────────────────┐                   │
│         ▼                       ▼                       ▼                   │
│  ┌─────────────┐        ┌─────────────┐        ┌─────────────┐             │
│  │ US-East     │        │ EU-West     │        │ AP-South    │             │
│  │ Cluster     │        │ Cluster     │        │ Cluster     │             │
│  │ 40 users    │        │ 40 users    │        │ 40 users    │             │
│  └─────────────┘        └─────────────┘        └─────────────┘             │
│                                                                              │
│  Total Capacity: ~120 concurrent premium users                              │
│  + Namespace tier: ~500 concurrent basic users                              │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Implementation Phases

### Phase 1: Namespace Isolation (Current - Week 1-2)
- ✅ Namespace per session
- ✅ ResourceQuota + LimitRange
- ✅ RBAC isolation
- ⬜ kubectl wrapper for fake node info
- ⬜ Improve terminal UX

### Phase 2: vCluster Pool (Week 3-6)
- ⬜ Deploy vCluster controller
- ⬜ Implement pool manager
- ⬜ Add cleanup controller
- ⬜ Rate limiting
- ⬜ Monitoring + alerts

### Phase 3: Production Hardening (Week 7-10)
- ⬜ Admission webhooks
- ⬜ Cost monitoring
- ⬜ Auto-scaling
- ⬜ Multi-region support
- ⬜ Disaster recovery

---

## Alternative: KIND-based Architecture

For lower cost with acceptable tradeoffs:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         KIND Pool Architecture                               │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                    Worker VM (32 vCPU, 64GB RAM)                       │ │
│  │                                                                        │ │
│  │  Docker Host                                                           │ │
│  │  ┌────────┐ ┌────────┐ ┌────────┐ ┌────────┐ ┌────────┐              │ │
│  │  │ KIND   │ │ KIND   │ │ KIND   │ │ KIND   │ │ KIND   │              │ │
│  │  │ usr-1  │ │ usr-2  │ │ usr-3  │ │ usr-4  │ │ usr-5  │  ...         │ │
│  │  │ 2CPU   │ │ 2CPU   │ │ 2CPU   │ │ 2CPU   │ │ 2CPU   │              │ │
│  │  │ 4GB    │ │ 4GB    │ │ 4GB    │ │ 4GB    │ │ 4GB    │              │ │
│  │  └────────┘ └────────┘ └────────┘ └────────┘ └────────┘              │ │
│  │                                                                        │ │
│  │  Max clusters: 10-12 per VM                                           │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
│  Pros:                                                                       │
│  • Much faster provisioning (10-15 seconds)                                 │
│  • Lower overhead than vCluster                                             │
│  • True cluster isolation                                                   │
│                                                                              │
│  Cons:                                                                       │
│  • Docker-in-Docker complexity                                              │
│  • Networking setup required                                                │
│  • Not as feature-complete as vCluster                                      │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Summary: Key Corrections from Original Plan

| Original Claim | Reality | Fix |
|----------------|---------|-----|
| "50-100 users per cluster" | 15-40 max with quotas | Multi-cluster or tiered approach |
| "30-60 sec provisioning" | Acceptable with pool | Pre-warm cluster pool |
| "~$200/month for 100 users" | ~$858+ realistically | Tiered pricing, spot instances |
| "Full cluster-admin safe" | Dangerous without limits | ResourceQuota + admission control |
| "vCluster is lightweight" | 700m CPU + 768Mi per cluster | Budget carefully |
| "Storage is simple" | PVC sync issues | Ephemeral storage only |
| "Networking is transparent" | LB/Ingress conflicts | Shared gateway + restrictions |

---

## Next Steps

1. **Immediate:** Fix current namespace-based terminal issues
2. **Short-term:** Add kubectl wrapper for fake `kubectl get nodes`
3. **Medium-term:** Evaluate vCluster vs KIND based on your scale needs
4. **Long-term:** Implement pool-based architecture if user growth justifies

Would you like me to implement any of these components?

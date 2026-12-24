package platform

import "context"

// ClusterKubeconfig returns a kubeconfig for one of the tenant's Kubernetes
// clusters. It holds no secret: it tells kubectl to run a sign-in helper that
// calls ClusterToken.
func (c *Client) ClusterKubeconfig(ctx context.Context, name string) (string, error) {
	var out struct {
		Kubeconfig string `json:"tenantClusterKubeconfig"`
	}
	err := c.Do(ctx, `mutation($name: String!) { tenantClusterKubeconfig(name: $name, kind: EXEC) }`, map[string]any{"name": name}, &out)
	return out.Kubeconfig, err
}

// ClusterToken returns a short-lived credential for one of the tenant's
// Kubernetes clusters, as the ExecCredential JSON kubectl expects from a
// sign-in helper.
func (c *Client) ClusterToken(ctx context.Context, name string, ttlSeconds int) (string, error) {
	var out struct {
		Token struct {
			ExecCredential string `json:"execCredential"`
		} `json:"tenantClusterToken"`
	}
	err := c.Do(ctx, `mutation($name: String!, $ttl: Int!) { tenantClusterToken(name: $name, ttlSeconds: $ttl) { execCredential } }`,
		map[string]any{"name": name, "ttl": ttlSeconds}, &out)
	return out.Token.ExecCredential, err
}

// NodeGroup is a group of identical nodes of a Kubernetes cluster.
type NodeGroup struct {
	Name          string `json:"name,omitempty"`
	Replicas      int    `json:"replicas"`
	ReadyReplicas int    `json:"readyReplicas"`
	VCPU          int    `json:"vcpu"`
	RAMGB         int    `json:"ramGb"`
	DiskGB        int    `json:"diskGb"`
	// Autoscaling is nil for the control plane and for a pool whose number of
	// nodes is fixed. For an autoscaled pool Replicas is what the autoscaler
	// asked for last.
	Autoscaling *PoolAutoscaling `json:"autoscaling,omitempty"`
}

// PoolAutoscaling are the bounds the autoscaler keeps a pool's number of
// nodes between. Quota is held for MaxReplicas nodes.
type PoolAutoscaling struct {
	MinReplicas int `json:"minReplicas"`
	MaxReplicas int `json:"maxReplicas"`
}

// KubernetesCluster is a managed Kubernetes cluster of the tenant.
type KubernetesCluster struct {
	Name string `json:"name"`
	// Status is READY, PROVISIONING, SCALING, UPGRADING, DELETING or FAILED.
	Status       string  `json:"status"`
	StatusReason *string `json:"statusReason"`
	// Version is the oldest version any node still runs.
	Version string `json:"version"`
	// TargetVersion is where an upgrade in progress is going.
	TargetVersion *string `json:"targetVersion"`
	// Endpoint is the Kubernetes API, on the tenant's private network.
	Endpoint *string `json:"endpoint"`
	// KubeconfigAvailable is true once access to the cluster can be issued.
	KubeconfigAvailable bool        `json:"kubeconfigAvailable"`
	ControlPlane        NodeGroup   `json:"controlPlane"`
	Pools               []NodeGroup `json:"pools"`
	CreatedAt           *string     `json:"createdAt"`
}

const kubernetesClusterFields = `name status statusReason version targetVersion endpoint kubeconfigAvailable createdAt controlPlane { replicas readyReplicas vcpu ramGb diskGb } pools { name replicas readyReplicas vcpu ramGb diskGb autoscaling { minReplicas maxReplicas } }`

// ListKubernetesClusters lists the tenant's Kubernetes clusters.
func (c *Client) ListKubernetesClusters(ctx context.Context) ([]KubernetesCluster, error) {
	var out struct {
		Clusters struct {
			Items []KubernetesCluster `json:"items"`
		} `json:"tenantClusters"`
	}
	err := c.Do(ctx, `query { tenantClusters { items { `+kubernetesClusterFields+` } } }`, nil, &out)
	return out.Clusters.Items, err
}

// GetKubernetesCluster returns one Kubernetes cluster.
func (c *Client) GetKubernetesCluster(ctx context.Context, name string) (*KubernetesCluster, error) {
	var out struct {
		Cluster KubernetesCluster `json:"tenantCluster"`
	}
	if err := c.Do(ctx, `query($name: String!) { tenantCluster(name: $name) { `+kubernetesClusterFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Cluster, nil
}

// NodePool describes a pool of worker nodes to create.
type NodePool struct {
	Name string `json:"name"`
	// Replicas is the number of nodes the pool starts with; between the
	// bounds when Autoscaling is set.
	Replicas int `json:"replicas"`
	VCPU     int `json:"vcpu"`
	RAMGB    int `json:"ramGb"`
	DiskGB   int `json:"diskGb"`
	// Autoscaling lets the autoscaler size the pool; nil keeps the number of
	// nodes fixed.
	Autoscaling *PoolAutoscaling `json:"autoscaling,omitempty"`
}

// ControlPlane describes the control plane of a cluster to create. A zero
// value of a field takes the platform's default.
type ControlPlane struct {
	// Replicas is 1, or 3 for high availability.
	Replicas int `json:"replicas,omitempty"`
	VCPU     int `json:"vcpu,omitempty"`
	RAMGB    int `json:"ramGb,omitempty"`
	DiskGB   int `json:"diskGb,omitempty"`
}

// KubernetesClusterInput describes a Kubernetes cluster to create. An empty
// Version takes the platform's default, and so does a nil ControlPlane.
type KubernetesClusterInput struct {
	Name         string        `json:"name"`
	Version      string        `json:"version,omitempty"`
	ControlPlane *ControlPlane `json:"controlPlane,omitempty"`
	Pools        []NodePool    `json:"pools"`
}

// KubernetesOptions is what the platform offers for clusters in the region.
type KubernetesOptions struct {
	// Available is false where the region cannot host clusters.
	Available bool `json:"available"`
	// Versions are the Kubernetes versions on offer, newest first.
	Versions       []string `json:"versions"`
	DefaultVersion *string  `json:"defaultVersion"`
	// AutoscalerAvailable is false where the bounds of an autoscaled pool are
	// stored but nothing changes its number of nodes.
	AutoscalerAvailable bool `json:"autoscalerAvailable"`
}

// GetKubernetesOptions returns what the platform offers for clusters.
func (c *Client) GetKubernetesOptions(ctx context.Context) (*KubernetesOptions, error) {
	var out struct {
		Options KubernetesOptions `json:"tenantClusterOptions"`
	}
	err := c.Do(ctx, `query { tenantClusterOptions { available versions defaultVersion autoscalerAvailable } }`, nil, &out)
	if err != nil {
		return nil, err
	}
	return &out.Options, nil
}

// CreateKubernetesCluster starts creating a Kubernetes cluster.
// WaitKubernetesClusterReady waits until it is usable.
func (c *Client) CreateKubernetesCluster(ctx context.Context, in KubernetesClusterInput) (*KubernetesCluster, error) {
	in.Pools = orEmpty(in.Pools)
	var out struct {
		Cluster KubernetesCluster `json:"createTenantCluster"`
	}
	err := c.Do(ctx, `mutation($input: CreateTenantClusterInput!) { createTenantCluster(input: $input) { `+kubernetesClusterFields+` } }`, map[string]any{"input": in}, &out)
	return &out.Cluster, err
}

// DeleteKubernetesCluster deletes a Kubernetes cluster and everything on it.
func (c *Client) DeleteKubernetesCluster(ctx context.Context, name string) error {
	return c.Do(ctx, `mutation($name: String!) { deleteTenantCluster(name: $name, confirm: $name) }`, map[string]any{"name": name}, nil)
}

// ScaleNodePool sets the number of nodes of a pool. It is refused with a
// conflict for an autoscaled pool.
func (c *Client) ScaleNodePool(ctx context.Context, cluster, pool string, replicas int) (*KubernetesCluster, error) {
	var out struct {
		Cluster KubernetesCluster `json:"scaleTenantClusterPool"`
	}
	err := c.Do(ctx, `mutation($cluster: String!, $pool: String!, $replicas: Int!) { scaleTenantClusterPool(cluster: $cluster, pool: $pool, replicas: $replicas) { `+kubernetesClusterFields+` } }`,
		map[string]any{"cluster": cluster, "pool": pool, "replicas": replicas}, &out)
	return &out.Cluster, err
}

// SetNodePoolAutoscaling lets the autoscaler size a pool between the given
// bounds, or changes them. nil turns autoscaling off; the pool keeps the
// number of nodes it has then.
func (c *Client) SetNodePoolAutoscaling(ctx context.Context, cluster, pool string, bounds *PoolAutoscaling) (*KubernetesCluster, error) {
	var out struct {
		Cluster KubernetesCluster `json:"setTenantClusterPoolAutoscaling"`
	}
	err := c.Do(ctx, `mutation($cluster: String!, $pool: String!, $autoscaling: TenantClusterPoolAutoscalingInput) { setTenantClusterPoolAutoscaling(cluster: $cluster, pool: $pool, autoscaling: $autoscaling) { `+kubernetesClusterFields+` } }`,
		map[string]any{"cluster": cluster, "pool": pool, "autoscaling": bounds}, &out)
	return &out.Cluster, err
}

// AddNodePool adds a pool of worker nodes to a cluster.
func (c *Client) AddNodePool(ctx context.Context, cluster string, pool NodePool) (*KubernetesCluster, error) {
	var out struct {
		Cluster KubernetesCluster `json:"addTenantClusterPool"`
	}
	err := c.Do(ctx, `mutation($cluster: String!, $pool: TenantClusterPoolInput!) { addTenantClusterPool(cluster: $cluster, pool: $pool) { `+kubernetesClusterFields+` } }`,
		map[string]any{"cluster": cluster, "pool": pool}, &out)
	return &out.Cluster, err
}

// RemoveNodePool removes a pool and its nodes from a cluster.
func (c *Client) RemoveNodePool(ctx context.Context, cluster, pool string) (*KubernetesCluster, error) {
	var out struct {
		Cluster KubernetesCluster `json:"removeTenantClusterPool"`
	}
	err := c.Do(ctx, `mutation($cluster: String!, $pool: String!) { removeTenantClusterPool(cluster: $cluster, pool: $pool) { `+kubernetesClusterFields+` } }`,
		map[string]any{"cluster": cluster, "pool": pool}, &out)
	return &out.Cluster, err
}

// UpgradeKubernetesCluster moves a cluster to another Kubernetes version.
func (c *Client) UpgradeKubernetesCluster(ctx context.Context, cluster, version string) (*KubernetesCluster, error) {
	var out struct {
		Cluster KubernetesCluster `json:"upgradeTenantCluster"`
	}
	err := c.Do(ctx, `mutation($cluster: String!, $version: String!) { upgradeTenantCluster(cluster: $cluster, version: $version) { `+kubernetesClusterFields+` } }`,
		map[string]any{"cluster": cluster, "version": version}, &out)
	return &out.Cluster, err
}

// WaitKubernetesClusterReady polls until the cluster is READY. The default
// timeout of two minutes is too short for a new cluster; pass a longer one.
func (c *Client) WaitKubernetesClusterReady(ctx context.Context, name string, o WaitOptions) (*KubernetesCluster, error) {
	var cluster *KubernetesCluster
	err := waitReady(ctx, "Kubernetes cluster "+name, o, func(ctx context.Context) (Status, string, error) {
		var err error
		if cluster, err = c.GetKubernetesCluster(ctx, name); err != nil {
			return "", "", err
		}
		reason := ""
		if cluster.StatusReason != nil {
			reason = *cluster.StatusReason
		}
		switch cluster.Status {
		case "READY":
			return StatusReady, "", nil
		case "FAILED":
			return StatusFailed, reason, nil
		}
		return StatusPending, reason, nil
	})
	return cluster, err
}

// Kinds of kubeconfig.
const (
	// KubeconfigExec holds no secret: kubectl runs a sign-in helper for a
	// fresh credential whenever it needs one.
	KubeconfigExec = "EXEC"
	// KubeconfigSession carries a token that expires within the hour.
	KubeconfigSession = "SESSION"
)

// Kubeconfig returns a kubeconfig of the given kind for a cluster.
func (c *Client) Kubeconfig(ctx context.Context, name, kind string) (string, error) {
	var out struct {
		Kubeconfig string `json:"tenantClusterKubeconfig"`
	}
	err := c.Do(ctx, `mutation($name: String!, $kind: TenantClusterKubeconfigKind!) { tenantClusterKubeconfig(name: $name, kind: $kind) }`,
		map[string]any{"name": name, "kind": kind}, &out)
	return out.Kubeconfig, err
}

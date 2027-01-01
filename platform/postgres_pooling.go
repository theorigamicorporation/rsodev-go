package platform

import "context"

// Where a connection pooler sends connections.
const (
	// PoolerReadWrite goes to the primary.
	PoolerReadWrite = "RW"
	// PoolerReadOnly goes to the replicas; the cluster needs two instances.
	PoolerReadOnly = "RO"
)

// How long a client of a pooler keeps a database connection.
const (
	// PoolSession keeps it until the client disconnects.
	PoolSession = "SESSION"
	// PoolTransaction keeps it during a transaction only. It serves many more
	// clients, but features of a session do not work.
	PoolTransaction = "TRANSACTION"
)

// PostgresVersion is a version of PostgreSQL a new cluster can run.
type PostgresVersion struct {
	Major int `json:"majorVersion"`
	// Version is the release a new cluster starts with, for example "18.7".
	Version string `json:"version"`
	Default bool   `json:"isDefault"`
}

// ListPostgresVersions lists the versions a new cluster can run, the default
// first. It is empty where the platform offers no choice.
func (c *Client) ListPostgresVersions(ctx context.Context) ([]PostgresVersion, error) {
	var out struct {
		Versions []PostgresVersion `json:"postgresVersions"`
	}
	err := c.Do(ctx, `query { postgresVersions { majorVersion version isDefault } }`, nil, &out)
	return out.Versions, err
}

// PostgresPooler is a connection pooler in front of a PostgreSQL cluster.
// Applications connect to its host in place of the cluster's.
type PostgresPooler struct {
	Type     string `json:"type"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	PoolMode string `json:"poolMode"`
	// PoolSize is the connections each instance keeps for each pair of user
	// and database.
	PoolSize             int `json:"poolSize"`
	MaxClientConnections int `json:"maxClientConnections"`
	Instances            int `json:"instances"`
	// ReadyInstances is nil when it could not be read.
	ReadyInstances *int   `json:"readyInstances"`
	Status         string `json:"status"`
}

// PostgresPooling is the connection pooling of a PostgreSQL cluster.
type PostgresPooling struct {
	Available bool             `json:"available"`
	Poolers   []PostgresPooler `json:"poolers"`
	// InstanceVCPU and InstanceRAMGB are what one pooler instance counts as
	// in the quota and on the bill.
	InstanceVCPU  float64 `json:"instanceVcpu"`
	InstanceRAMGB float64 `json:"instanceRamGb"`
}

// PostgresPoolerInput switches a pooler on or changes it. What is left zero
// stays as it is, or takes the platform's default for a new pooler.
type PostgresPoolerInput struct {
	Cluster string `json:"clusterName"`
	// Type is PoolerReadWrite (the default) or PoolerReadOnly.
	Type      string `json:"type,omitempty"`
	PoolMode  string `json:"poolMode,omitempty"`
	PoolSize  int    `json:"poolSize,omitempty"`
	Instances int    `json:"instances,omitempty"`
}

const poolerFields = `type host port poolMode poolSize maxClientConnections instances readyInstances status`

// GetPostgresPooling returns the connection poolers of a cluster.
func (c *Client) GetPostgresPooling(ctx context.Context, cluster string) (*PostgresPooling, error) {
	var out struct {
		Pooling PostgresPooling `json:"postgresPooling"`
	}
	if err := c.Do(ctx, `query($cluster: String!, $namespace: String) { postgresPooling(clusterName: $cluster, namespace: $namespace) { available poolers { `+poolerFields+` } instanceVcpu instanceRamGb } }`,
		map[string]any{"cluster": cluster, "namespace": c.namespace()}, &out); err != nil {
		return nil, err
	}
	return &out.Pooling, nil
}

// SetPostgresPooler switches a connection pooler on, or changes the one there
// is. The database itself is not touched.
func (c *Client) SetPostgresPooler(ctx context.Context, in PostgresPoolerInput) (*PostgresPooler, error) {
	var out struct {
		Pooler PostgresPooler `json:"setPostgresPooler"`
	}
	if err := c.Do(ctx, `mutation($namespace: String, $input: PostgresPoolerInput!) { setPostgresPooler(namespace: $namespace, input: $input) { `+poolerFields+` } }`,
		map[string]any{"namespace": c.namespace(), "input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Pooler, nil
}

// RemovePostgresPooler switches a connection pooler off. Connections through
// it end. It succeeds when there was none. An empty type is PoolerReadWrite.
func (c *Client) RemovePostgresPooler(ctx context.Context, cluster, poolerType string) error {
	return c.Do(ctx, `mutation($cluster: String!, $namespace: String, $type: PostgresPoolerType) { removePostgresPooler(clusterName: $cluster, namespace: $namespace, type: $type) }`,
		map[string]any{"cluster": cluster, "namespace": c.namespace(), "type": optional(poolerType)}, nil)
}

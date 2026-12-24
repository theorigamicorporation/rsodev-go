package platform

import "context"

// States of a worker.
const (
	WorkerRunning  = "RUNNING"
	WorkerStarting = "STARTING"
	WorkerDegraded = "DEGRADED"
	WorkerFailing  = "FAILING"
	WorkerPaused   = "PAUSED"
)

// WorkerEnv is one environment variable of a worker: a literal Value, or a
// key of a secret. Value is nil when it comes from a secret.
type WorkerEnv struct {
	Name       string  `json:"name"`
	Value      *string `json:"value,omitempty"`
	SecretName string  `json:"secretName,omitempty"`
	SecretKey  string  `json:"secretKey,omitempty"`
}

// WorkerHealthCheck is a command run in the container again and again. The
// container is restarted when it keeps failing.
type WorkerHealthCheck struct {
	// Command is the program and its arguments; it is not run in a shell.
	Command          []string `json:"command"`
	IntervalSeconds  int      `json:"intervalSeconds"`
	TimeoutSeconds   int      `json:"timeoutSeconds"`
	FailureThreshold int      `json:"failureThreshold"`
	// StartDelaySeconds is how long after its start a container is first checked.
	StartDelaySeconds int `json:"startDelaySeconds"`
}

// WorkerProblem is why replicas of a worker do not run.
type WorkerProblem struct {
	// Reason is IMAGE_PULL, CRASH_LOOP, OUT_OF_MEMORY, MISSING_SECRET,
	// CANNOT_START, QUOTA, NO_CAPACITY or REFUSED.
	Reason   string `json:"reason"`
	Message  string `json:"message"`
	ExitCode *int   `json:"exitCode"`
	// Replicas is how many have it; 0 when it keeps them from being made.
	Replicas int `json:"replicas"`
}

// Worker is a container that runs all the time and serves no requests, for
// example a consumer of a queue.
type Worker struct {
	Name             string      `json:"name"`
	Image            string      `json:"image"`
	Command          []string    `json:"command"`
	Args             []string    `json:"args"`
	Env              []WorkerEnv `json:"env"`
	ImagePullSecrets []string    `json:"imagePullSecrets"`
	// CPU and MemoryMB are of one replica.
	CPU      float64 `json:"cpu"`
	MemoryMB int     `json:"memoryMb"`
	// Replicas is how many it has while it is not paused.
	Replicas    int                `json:"replicas"`
	HealthCheck *WorkerHealthCheck `json:"healthCheck"`
	Paused      bool               `json:"paused"`
	Status      string             `json:"status"`
	Problems    []WorkerProblem    `json:"problems"`
	// ReadyReplicas is how many run now.
	ReadyReplicas int `json:"readyReplicas"`
	Restarts      int `json:"restarts"`
	// Deleting is true once a delete was accepted and the worker is still there.
	Deleting  bool   `json:"deleting"`
	CreatedAt string `json:"createdAt"`
	// RestartedAt is when RestartWorker was last called for it.
	RestartedAt string `json:"restartedAt"`
}

// WorkerHealthCheckInput describes a health check. What is nil falls back to
// the platform's default.
type WorkerHealthCheckInput struct {
	Command           []string `json:"command"`
	IntervalSeconds   *int     `json:"intervalSeconds,omitempty"`
	TimeoutSeconds    *int     `json:"timeoutSeconds,omitempty"`
	FailureThreshold  *int     `json:"failureThreshold,omitempty"`
	StartDelaySeconds *int     `json:"startDelaySeconds,omitempty"`
}

// WorkerInput is the whole definition of a worker.
type WorkerInput struct {
	Name string `json:"name"`
	// Image is pulled each time a replica starts.
	Image string `json:"image"`
	// Command replaces the image's entrypoint when it is not empty.
	Command          []string    `json:"command,omitempty"`
	Args             []string    `json:"args,omitempty"`
	Env              []WorkerEnv `json:"env,omitempty"`
	ImagePullSecrets []string    `json:"imagePullSecrets,omitempty"`
	CPU              float64     `json:"cpu"`
	MemoryMB         int         `json:"memoryMb"`
	// Replicas is 1 when nil. To run none, pause the worker.
	Replicas *int `json:"replicas,omitempty"`
	// Paused keeps the definition and runs no replica. When nil, a new worker
	// runs and an update leaves it as it is.
	Paused      *bool                   `json:"paused,omitempty"`
	HealthCheck *WorkerHealthCheckInput `json:"healthCheck,omitempty"`
}

// WorkerOptions is what a worker may ask for in the region.
type WorkerOptions struct {
	// Available is false where the platform does not offer workers.
	Available   bool    `json:"available"`
	MinCPU      float64 `json:"minCpu"`
	MaxCPU      float64 `json:"maxCpu"`
	MinMemoryMB int     `json:"minMemoryMb"`
	MaxMemoryMB int     `json:"maxMemoryMb"`
	MaxReplicas int     `json:"maxReplicas"`
}

const workerFields = `name image command args env { name value secretName secretKey } imagePullSecrets cpu memoryMb replicas healthCheck { command intervalSeconds timeoutSeconds failureThreshold startDelaySeconds } paused status problems { reason message exitCode replicas } readyReplicas restarts deleting createdAt restartedAt`

// GetWorkerOptions returns what a worker may ask for in the region.
func (c *Client) GetWorkerOptions(ctx context.Context) (*WorkerOptions, error) {
	var out struct {
		Options WorkerOptions `json:"workerOptions"`
	}
	if err := c.Do(ctx, `query { workerOptions { available minCpu maxCpu minMemoryMb maxMemoryMb maxReplicas } }`, nil, &out); err != nil {
		return nil, err
	}
	return &out.Options, nil
}

// ListWorkers returns the tenant's workers by name; none where the platform
// does not offer workers.
func (c *Client) ListWorkers(ctx context.Context) ([]Worker, error) {
	var out struct {
		Result struct {
			Items []Worker `json:"items"`
		} `json:"workers"`
	}
	err := c.Do(ctx, `query { workers { items { `+workerFields+` } } }`, nil, &out)
	return out.Result.Items, err
}

// GetWorker returns one worker; IsNotFound(err) when there is none.
func (c *Client) GetWorker(ctx context.Context, name string) (*Worker, error) {
	var out struct {
		Worker Worker `json:"worker"`
	}
	if err := c.Do(ctx, `query($name: String!) { worker(name: $name) { `+workerFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Worker, nil
}

// CreateWorker creates a worker and starts it, unless the input is paused. It
// returns before the replicas run.
func (c *Client) CreateWorker(ctx context.Context, in WorkerInput) (*Worker, error) {
	var out struct {
		Worker Worker `json:"createWorker"`
	}
	if err := c.Do(ctx, `mutation($input: WorkerInput!) { createWorker(input: $input) { `+workerFields+` } }`, map[string]any{"input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Worker, nil
}

// UpdateWorker replaces the whole definition of a worker: what the input
// leaves out is removed or goes back to its default. A paused worker stays
// paused unless the input says otherwise.
func (c *Client) UpdateWorker(ctx context.Context, in WorkerInput) (*Worker, error) {
	var out struct {
		Worker Worker `json:"updateWorker"`
	}
	if err := c.Do(ctx, `mutation($input: WorkerInput!) { updateWorker(input: $input) { `+workerFields+` } }`, map[string]any{"input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Worker, nil
}

// SetWorkerPaused stops every replica of a worker and keeps its definition,
// or starts them again.
func (c *Client) SetWorkerPaused(ctx context.Context, name string, paused bool) (*Worker, error) {
	var out struct {
		Worker Worker `json:"setWorkerPaused"`
	}
	if err := c.Do(ctx, `mutation($name: String!, $paused: Boolean!) { setWorkerPaused(name: $name, paused: $paused) { `+workerFields+` } }`,
		map[string]any{"name": name, "paused": paused}, &out); err != nil {
		return nil, err
	}
	return &out.Worker, nil
}

// RestartWorker replaces the replicas of a worker. They read their secrets
// and pull their image again.
func (c *Client) RestartWorker(ctx context.Context, name string) (*Worker, error) {
	var out struct {
		Worker Worker `json:"restartWorker"`
	}
	if err := c.Do(ctx, `mutation($name: String!) { restartWorker(name: $name) { `+workerFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Worker, nil
}

// DeleteWorker stops every replica of a worker and deletes it.
func (c *Client) DeleteWorker(ctx context.Context, name string) error {
	return c.Do(ctx, `mutation($name: String!) { deleteWorker(name: $name) }`, map[string]any{"name": name}, nil)
}

// WorkerLogs returns the recent output of a worker's replicas, merged by
// time. Previous asks for that of the containers before their last restart.
// Container of the options does not apply.
func (c *Client) WorkerLogs(ctx context.Context, name string, o LogOptions) (*Logs, error) {
	var out struct {
		Logs Logs `json:"workerLogs"`
	}
	variables := map[string]any{"name": name, "pod": optional(o.Pod), "previous": o.Previous}
	if o.TailLines > 0 {
		variables["tail"] = o.TailLines
	}
	if o.SinceSeconds > 0 {
		variables["since"] = o.SinceSeconds
	}
	err := c.Do(ctx, `query($name: String!, $pod: String, $tail: Int, $since: Int, $previous: Boolean) { workerLogs(name: $name, pod: $pod, tailLines: $tail, sinceSeconds: $since, previous: $previous) { truncated lines { timestamp pod container message } } }`, variables, &out)
	return &out.Logs, err
}

package platform

import "context"

// Kinds of resources a metric alert rule can watch.
const (
	AlertKindApp      = "APP"
	AlertKindInstance = "VM"
	AlertKindPostgres = "POSTGRES"
	AlertKindVolume   = "VOLUME"
)

// Metrics a rule can watch. Which of them a kind of resource has differs.
const (
	AlertCPUPercent        = "CPU_PERCENT"
	AlertMemoryPercent     = "MEMORY_PERCENT"
	AlertErrorRatePercent  = "ERROR_RATE_PERCENT"
	AlertLatencyP95Seconds = "LATENCY_P95_SECONDS"
	AlertRestarts          = "RESTARTS"
	AlertDiskPercent       = "DISK_PERCENT"
)

// MetricAlertRuleInput describes a metric alert rule. It fires when Metric
// stays above Threshold for DurationMinutes, and for AlertRestarts when there
// were more than Threshold restarts in that time.
type MetricAlertRuleInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// ResourceID is the name of the app, PostgreSQL cluster or volume, or the
	// id of the instance.
	ResourceID      string  `json:"resourceId"`
	Metric          string  `json:"metric"`
	Threshold       float64 `json:"threshold"`
	DurationMinutes int     `json:"durationMinutes"`
	Enabled         bool    `json:"enabled"`
	// ChannelIDs names the channels (ListMetricAlertChannels) told when the
	// rule starts and stops firing. Nil is none for a new rule and keeps those
	// of an existing one; an empty list removes them.
	ChannelIDs []string `json:"channelIds,omitzero"`
}

// MetricAlertRule is a rule of the tenant.
type MetricAlertRule struct {
	MetricAlertRuleInput
	ID string `json:"id"`
	// Unit is PERCENT, SECONDS or COUNT.
	Unit string `json:"unit"`
	// State is UNKNOWN, OK, FIRING or NO_DATA.
	State           string   `json:"state"`
	StateSince      *string  `json:"stateSince"`
	LastValue       *float64 `json:"lastValue"`
	LastEvaluatedAt *string  `json:"lastEvaluatedAt"`
	LastError       *string  `json:"lastError"`
	LastFiredAt     *string  `json:"lastFiredAt"`
	CreatedBy       string   `json:"createdBy"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

const metricAlertRuleFields = `id name kind resourceId metric unit threshold durationMinutes enabled channelIds state stateSince lastValue lastEvaluatedAt lastError lastFiredAt createdBy createdAt updatedAt`

// ListMetricAlertRules lists the tenant's metric alert rules, oldest first.
func (c *Client) ListMetricAlertRules(ctx context.Context) ([]MetricAlertRule, error) {
	var out struct {
		Rules []MetricAlertRule `json:"metricAlertRules"`
	}
	err := c.Do(ctx, `query { metricAlertRules { `+metricAlertRuleFields+` } }`, nil, &out)
	return out.Rules, err
}

// GetMetricAlertRule returns one metric alert rule.
func (c *Client) GetMetricAlertRule(ctx context.Context, id string) (*MetricAlertRule, error) {
	var out struct {
		Rule MetricAlertRule `json:"metricAlertRule"`
	}
	if err := c.Do(ctx, `query($id: ID!) { metricAlertRule(id: $id) { `+metricAlertRuleFields+` } }`, map[string]any{"id": id}, &out); err != nil {
		return nil, err
	}
	return &out.Rule, nil
}

// CreateMetricAlertRule adds a metric alert rule.
func (c *Client) CreateMetricAlertRule(ctx context.Context, in MetricAlertRuleInput) (*MetricAlertRule, error) {
	var out struct {
		Rule MetricAlertRule `json:"createMetricAlertRule"`
	}
	if err := c.Do(ctx, `mutation($input: MetricAlertRuleInput!) { createMetricAlertRule(input: $input) { `+metricAlertRuleFields+` } }`, map[string]any{"input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Rule, nil
}

// UpdateMetricAlertRule replaces the settings of a rule. Another resource or
// metric, or turning the rule off, sets its state back to UNKNOWN.
func (c *Client) UpdateMetricAlertRule(ctx context.Context, id string, in MetricAlertRuleInput) (*MetricAlertRule, error) {
	var out struct {
		Rule MetricAlertRule `json:"updateMetricAlertRule"`
	}
	if err := c.Do(ctx, `mutation($id: ID!, $input: MetricAlertRuleInput!) { updateMetricAlertRule(id: $id, input: $input) { `+metricAlertRuleFields+` } }`, map[string]any{"id": id, "input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Rule, nil
}

// DeleteMetricAlertRule deletes a metric alert rule.
func (c *Client) DeleteMetricAlertRule(ctx context.Context, id string) error {
	return c.Do(ctx, `mutation($id: ID!) { deleteMetricAlertRule(id: $id) }`, map[string]any{"id": id}, nil)
}

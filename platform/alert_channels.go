package platform

import "context"

// Types of notification channels of metric alert rules.
const (
	// AlertChannelWebhook sends an HTTPS POST to a public address, signed
	// when the channel has a secret.
	AlertChannelWebhook = "WEBHOOK"
	// AlertChannelEmail writes to members of the tenant.
	AlertChannelEmail = "EMAIL"
)

// MetricAlertChannel is where metric alert rules are announced. A rule names
// its channels (MetricAlertRuleInput.ChannelIDs).
type MetricAlertChannel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Enabled bool   `json:"enabled"`
	// Destination is the scheme, host and port of a webhook. The rest of its
	// URL is not shown again.
	Destination *string  `json:"destination"`
	Recipients  []string `json:"recipients"`
	// HasSecret says whether webhooks are signed.
	HasSecret bool `json:"hasSecret"`
	// LastStatus is DELIVERED or FAILED, nil before the first attempt.
	LastStatus      *string `json:"lastStatus"`
	LastError       *string `json:"lastError"`
	LastDeliveredAt *string `json:"lastDeliveredAt"`
	CreatedBy       string  `json:"createdBy"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// MetricAlertChannelInput describes a channel to create.
type MetricAlertChannelInput struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// URL is the https address of a webhook, on a public host.
	URL string `json:"url,omitempty"`
	// Secret signs the requests of a webhook: 16 to 256 characters.
	Secret string `json:"secret,omitempty"`
	// Recipients are email addresses of members of the tenant.
	Recipients []string `json:"recipients,omitempty"`
	Enabled    bool     `json:"enabled"`
}

// MetricAlertChannelUpdate changes a channel; nil leaves a setting as it is.
// The type cannot be changed.
type MetricAlertChannelUpdate struct {
	Name *string `json:"name,omitempty"`
	URL  *string `json:"url,omitempty"`
	// Secret: an empty string removes it.
	Secret     *string  `json:"secret,omitempty"`
	Recipients []string `json:"recipients,omitempty"`
	Enabled    *bool    `json:"enabled,omitempty"`
}

const metricAlertChannelFields = `id name type enabled destination recipients hasSecret lastStatus lastError lastDeliveredAt createdBy createdAt updatedAt`

// ListMetricAlertChannels lists the tenant's notification channels, oldest
// first.
func (c *Client) ListMetricAlertChannels(ctx context.Context) ([]MetricAlertChannel, error) {
	var out struct {
		Channels []MetricAlertChannel `json:"metricAlertChannels"`
	}
	err := c.Do(ctx, `query { metricAlertChannels { `+metricAlertChannelFields+` } }`, nil, &out)
	return out.Channels, err
}

// GetMetricAlertChannel returns one notification channel.
func (c *Client) GetMetricAlertChannel(ctx context.Context, id string) (*MetricAlertChannel, error) {
	var out struct {
		Channel MetricAlertChannel `json:"metricAlertChannel"`
	}
	if err := c.Do(ctx, `query($id: ID!) { metricAlertChannel(id: $id) { `+metricAlertChannelFields+` } }`, map[string]any{"id": id}, &out); err != nil {
		return nil, err
	}
	return &out.Channel, nil
}

// CreateMetricAlertChannel adds a notification channel.
func (c *Client) CreateMetricAlertChannel(ctx context.Context, in MetricAlertChannelInput) (*MetricAlertChannel, error) {
	var out struct {
		Channel MetricAlertChannel `json:"createMetricAlertChannel"`
	}
	if err := c.Do(ctx, `mutation($input: CreateMetricAlertChannelInput!) { createMetricAlertChannel(input: $input) { `+metricAlertChannelFields+` } }`, map[string]any{"input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Channel, nil
}

// UpdateMetricAlertChannel changes a notification channel.
func (c *Client) UpdateMetricAlertChannel(ctx context.Context, id string, in MetricAlertChannelUpdate) (*MetricAlertChannel, error) {
	var out struct {
		Channel MetricAlertChannel `json:"updateMetricAlertChannel"`
	}
	if err := c.Do(ctx, `mutation($id: ID!, $input: UpdateMetricAlertChannelInput!) { updateMetricAlertChannel(id: $id, input: $input) { `+metricAlertChannelFields+` } }`, map[string]any{"id": id, "input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Channel, nil
}

// DeleteMetricAlertChannel deletes a notification channel. Rules that name it
// go on without it.
func (c *Client) DeleteMetricAlertChannel(ctx context.Context, id string) error {
	return c.Do(ctx, `mutation($id: ID!) { deleteMetricAlertChannel(id: $id) }`, map[string]any{"id": id}, nil)
}

// TestMetricAlertChannel sends a test notification. It is queued: how it went
// shows on the channel.
func (c *Client) TestMetricAlertChannel(ctx context.Context, id string) error {
	return c.Do(ctx, `mutation($id: ID!) { testMetricAlertChannel(id: $id) { id } }`, map[string]any{"id": id}, nil)
}

package platform

import "context"

// States of an app's revision.
const (
	AppRevisionReady     = "READY"
	AppRevisionDeploying = "DEPLOYING"
	AppRevisionFailed    = "FAILED"
)

// AppRevision is one version of an app. Each change of its template makes
// one, and it never changes after that.
type AppRevision struct {
	Name      string  `json:"name"`
	CreatedAt *string `json:"createdAt"`
	State     string  `json:"state"`
	// Message says why it is not ready.
	Message *string  `json:"message"`
	Images  []string `json:"images"`
	// TrafficPercent is its share of the requests now.
	TrafficPercent int `json:"trafficPercent"`
	// Latest marks the newest one that is ready.
	Latest bool `json:"latest"`
	// Missing lists the secrets and volumes it needs that are gone: it
	// cannot start again without them.
	Missing []AppRevisionReference `json:"missing"`
}

// AppRevisionReference is a secret or a volume a revision needs.
type AppRevisionReference struct {
	// Kind is SECRET or VOLUME.
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	Key  *string `json:"key"`
}

// ListAppRevisions lists the revisions of an app that are still there,
// newest first.
func (c *Client) ListAppRevisions(ctx context.Context, name string) ([]AppRevision, error) {
	var out struct {
		Revisions struct {
			Items []AppRevision `json:"items"`
		} `json:"appRevisions"`
	}
	err := c.Do(ctx, `query($name: String!, $namespace: String) { appRevisions(name: $name, namespace: $namespace) { items { name createdAt state message images trafficPercent latest missing { kind name key } } } }`,
		map[string]any{"name": name, "namespace": c.namespace()}, &out)
	return out.Revisions.Items, err
}

// SetAppTraffic sends an app's requests to one or two of its revisions, in
// shares that make 100. All to an older one is a rollback; all to the latest
// (an empty Revision) is the usual state. While no share is for the latest,
// later changes of the app are deployed but get no requests.
func (c *Client) SetAppTraffic(ctx context.Context, name string, traffic []AppTraffic) (*App, error) {
	targets := make([]map[string]any, 0, len(traffic))
	for _, share := range traffic {
		targets = append(targets, map[string]any{"revisionName": optional(share.Revision), "percent": share.Percent})
	}
	var out struct {
		App App `json:"setAppTraffic"`
	}
	if err := c.Do(ctx, `mutation($name: String!, $traffic: [AppTrafficTargetInput!]!) { setAppTraffic(name: $name, traffic: $traffic) { `+appFields+` } }`,
		map[string]any{"name": name, "traffic": targets}, &out); err != nil {
		return nil, err
	}
	return &out.App, nil
}

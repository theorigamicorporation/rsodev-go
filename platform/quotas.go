package platform

import "context"

// States of a request to change a quota.
const (
	// QuotaChangePending waits for an administrator of the platform.
	QuotaChangePending  = "PENDING"
	QuotaChangeApproved = "APPROVED"
	// QuotaChangeAutoApproved was applied at once.
	QuotaChangeAutoApproved = "AUTO_APPROVED"
	QuotaChangeDenied       = "DENIED"
	QuotaChangeWithdrawn    = "WITHDRAWN"
)

// What PreviewQuotaChange says a request would come to.
const (
	QuotaOutcomeAutomatic     = "AUTOMATIC"
	QuotaOutcomeNeedsApproval = "NEEDS_APPROVAL"
)

// QuotaChange is a change of one quota the tenant asked for.
type QuotaChange struct {
	ID string `json:"id"`
	// Name is the quota, as QuotaUsage.Name.
	Name           string  `json:"name"`
	LimitBefore    float64 `json:"limitBefore"`
	Used           float64 `json:"used"`
	RequestedLimit float64 `json:"requestedLimit"`
	// GrantedLimit is the limit that was set, which may be less than was
	// asked; nil unless approved.
	GrantedLimit *float64 `json:"grantedLimit"`
	Reason       string   `json:"reason"`
	Status       string   `json:"status"`
	RequestedBy  string   `json:"requestedBy"`
	CreatedAt    string   `json:"createdAt"`
	DecidedAt    *string  `json:"decidedAt"`
	// DecisionNote says why it was denied, or remarks on the approval.
	DecisionNote *string `json:"decisionNote"`
}

// QuotaChangePreview is what asking for a limit would come to now.
type QuotaChangePreview struct {
	// Outcome is QuotaOutcomeAutomatic or QuotaOutcomeNeedsApproval; nil when
	// the change would be refused, for the reason in Problem.
	Outcome *string `json:"outcome"`
	Problem *string `json:"problem"`
}

const quotaChangeFields = `id name limitBefore used requestedLimit grantedLimit reason status requestedBy createdAt decidedAt decisionNote`

// ListQuotaChanges lists the quota changes the tenant asked for, newest first.
func (c *Client) ListQuotaChanges(ctx context.Context) ([]QuotaChange, error) {
	var out struct {
		Changes []QuotaChange `json:"quotaChangeRequests"`
	}
	err := c.Do(ctx, `query { quotaChangeRequests { `+quotaChangeFields+` } }`, nil, &out)
	return out.Changes, err
}

// PreviewQuotaChange says whether a limit would be applied at once, wait for
// approval or be refused. It changes nothing.
func (c *Client) PreviewQuotaChange(ctx context.Context, name string, limit float64) (*QuotaChangePreview, error) {
	var out struct {
		Preview QuotaChangePreview `json:"quotaChangePreview"`
	}
	if err := c.Do(ctx, `query($name: String!, $limit: Float!) { quotaChangePreview(name: $name, limit: $limit) { outcome problem } }`,
		map[string]any{"name": name, "limit": limit}, &out); err != nil {
		return nil, err
	}
	return &out.Preview, nil
}

// RequestQuotaChange asks for another limit of one quota. Up to
// QuotaUsage.AutomaticUpTo, and for lowering a limit to no less than is in
// use, it applies at once (QuotaChangeAutoApproved); anything else waits for
// approval. One request per quota waits at a time.
func (c *Client) RequestQuotaChange(ctx context.Context, name string, limit float64, reason string) (*QuotaChange, error) {
	var out struct {
		Change QuotaChange `json:"requestQuotaChange"`
	}
	if err := c.Do(ctx, `mutation($input: RequestQuotaChangeInput!) { requestQuotaChange(input: $input) { `+quotaChangeFields+` } }`,
		map[string]any{"input": map[string]any{"name": name, "limit": limit, "reason": reason}}, &out); err != nil {
		return nil, err
	}
	return &out.Change, nil
}

// WithdrawQuotaChange takes a request back that still waits.
func (c *Client) WithdrawQuotaChange(ctx context.Context, id string) (*QuotaChange, error) {
	var out struct {
		Change QuotaChange `json:"withdrawQuotaChange"`
	}
	if err := c.Do(ctx, `mutation($id: ID!) { withdrawQuotaChange(id: $id) { `+quotaChangeFields+` } }`, map[string]any{"id": id}, &out); err != nil {
		return nil, err
	}
	return &out.Change, nil
}

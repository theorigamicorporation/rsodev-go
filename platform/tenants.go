package platform

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// Regions an organisation can be created in.
const (
	RegionBGCentral1 = "BG_CENTRAL_1"
	RegionEUWest1    = "EU_WEST_1"
)

// TenantState is where an organisation is between being created and being
// usable.
type TenantState string

// The states of an organisation's setup.
const (
	// TenantReady: everything the organisation needs is there.
	TenantReady TenantState = "READY"
	// TenantSettingUp: the setup is running. Ask again.
	TenantSettingUp TenantState = "SETTING_UP"
	// TenantFailed: a part of the setup failed. Waiting does not change it.
	TenantFailed TenantState = "FAILED"
	// TenantNotSetUp: parts are missing and nothing is making them.
	TenantNotSetUp TenantState = "NOT_SET_UP"
)

// Tenant is an organisation (the console also calls it a cloud project).
// Its ID is what WithTenant and ForTenant take.
type Tenant struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Region string   `json:"region"`
	Roles  []string `json:"myRoles"`
}

// TenantSetupPart is one thing an organisation needs before it can be used,
// such as its private network.
type TenantSetupPart struct {
	Part   string `json:"part"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Error  string `json:"error"`
}

// TenantStatus says whether an organisation can be used yet.
type TenantStatus struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Region string      `json:"region"`
	State  TenantState `json:"state"`
	Ready  bool        `json:"ready"`
	// Message says what failed or what is still missing; empty when ready.
	Message string            `json:"message"`
	Parts   []TenantSetupPart `json:"parts"`
	// Selectable reports whether the access token the question was asked
	// with can act in the organisation. A token lists the organisations its
	// bearer belonged to when it was issued, so the token that created an
	// organisation does not list it. See RenewToken.
	Selectable bool `json:"selectable"`
}

// TenantBlocker is one kind of thing an organisation still holds, which
// stops its deletion.
type TenantBlocker struct {
	// Kind is what it is, for example INSTANCES or BUCKETS.
	Kind string `json:"kind"`
	// Count is how many there are; nil when they could not be counted.
	Count *int `json:"count"`
	// Names are some of their names, not necessarily all.
	Names   []string `json:"names"`
	Message string   `json:"message"`
}

// CreateTenant creates an organisation and makes the caller its
// administrator. region is one of the Region constants; empty takes the
// platform's default. It works on a client without a tenant.
//
// An account may have created only so many organisations at a time
// (TenantCreationQuota): at the limit the platform refuses, and
// IsQuotaExceeded reports true for the error.
//
// The organisation is set up in the background: wait with WaitForTenant
// before creating anything in it. Names are not unique; the returned ID is
// what identifies the organisation.
//
// The access token the client holds was issued before the organisation
// existed and cannot act in it. CreateTenant therefore renews the token when
// the client's sign-in allows it (a service account or a person's session);
// a client built with WithAccessToken needs a new token from its caller.
func (c *Client) CreateTenant(ctx context.Context, name, region string) (*Tenant, error) {
	input := map[string]any{"name": name}
	if region != "" {
		input["region"] = region
	}
	var out struct {
		Tenant Tenant `json:"createTenant"`
	}
	// Sent without a tenant, whatever the client is scoped to: creating an
	// organisation is not an act in another one.
	err := c.ForTenant("").Do(ctx, `mutation($input: CreateTenantInput!) { createTenant(input: $input) { id name region myRoles } }`,
		map[string]any{"input": input}, &out)
	if err != nil {
		return nil, err
	}
	// Best effort: WaitForTenant and TenantStatus say whether it worked.
	_ = c.RenewToken(ctx)
	return &out.Tenant, nil
}

// TenantCreationQuota is how many organisations the caller has created and
// may create.
type TenantCreationQuota struct {
	// Limit is the most the account may have at a time; nil means no limit.
	Limit *int `json:"limit"`
	// Used is how many organisations it created that still exist.
	Used int `json:"used"`
}

// TenantCreationQuota returns the caller's limit on organisations it
// creates and how many it has. It works on a client without a tenant. At
// the limit CreateTenant fails with an error IsQuotaExceeded reports.
func (c *Client) TenantCreationQuota(ctx context.Context) (*TenantCreationQuota, error) {
	var out struct {
		Quota TenantCreationQuota `json:"tenantCreationQuota"`
	}
	if err := c.ForTenant("").Do(ctx, `query { tenantCreationQuota { limit used } }`, nil, &out); err != nil {
		return nil, err
	}
	return &out.Quota, nil
}

// ListTenants returns the organisations the caller's access token lists. It
// works on a client without a tenant. One created a moment ago appears once
// the token has been renewed.
func (c *Client) ListTenants(ctx context.Context) ([]Tenant, error) {
	me, err := c.Me(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Tenant, 0, len(me.Tenants))
	for _, tenant := range me.Tenants {
		out = append(out, Tenant(tenant))
	}
	return out, nil
}

// GetTenant returns an organisation the caller is a member of, by id. It
// works on a client without a tenant and for an organisation created a
// moment ago.
func (c *Client) GetTenant(ctx context.Context, id string) (*Tenant, error) {
	status, err := c.TenantStatus(ctx, id)
	if err != nil {
		return nil, err
	}
	return &Tenant{ID: status.ID, Name: status.Name, Region: status.Region}, nil
}

// TenantStatus says whether the organisation can be used yet. It works on a
// client without a tenant, and with the token that created the organisation.
// An organisation the caller is not a member of is not found.
func (c *Client) TenantStatus(ctx context.Context, id string) (*TenantStatus, error) {
	var out struct {
		Status TenantStatus `json:"tenantStatus"`
	}
	err := c.Do(ctx, `query($id: ID!) { tenantStatus(id: $id) { id name region state ready message selectable parts { part state detail error } } }`,
		map[string]any{"id": id}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Status, nil
}

// TenantNotReadyError is WaitForTenant giving up because waiting longer
// would not help: the setup failed, or nothing is setting the organisation
// up.
type TenantNotReadyError struct {
	Status TenantStatus
}

// Error implements error.
func (e *TenantNotReadyError) Error() string {
	return fmt.Sprintf("platform: organisation %s is %s: %s", e.Status.ID, e.Status.State, e.Status.Message)
}

// Defaults of WaitForTenant: an organisation is usually ready within a
// minute or two.
const (
	tenantWaitInterval = 3 * time.Second
	tenantWaitTimeout  = 10 * time.Minute
)

// WaitForTenant polls until the organisation is ready and returns its
// status. It stops when ctx ends or after o.Timeout (ten minutes when zero),
// polling every o.Interval (three seconds when zero). A setup that failed
// ends the wait at once with a *TenantNotReadyError that says what failed.
//
// When the organisation is ready but the client's access token still cannot
// act in it, the token is renewed once if the sign-in allows it; the
// returned status says in Selectable whether tenant-scoped calls will work.
func (c *Client) WaitForTenant(ctx context.Context, id string, o WaitOptions) (*TenantStatus, error) {
	if o.Interval <= 0 {
		o.Interval = tenantWaitInterval
	}
	if o.Timeout <= 0 {
		o.Timeout = tenantWaitTimeout
	}
	deadline := time.Now().Add(o.Timeout)
	for {
		status, err := c.TenantStatus(ctx, id)
		if err != nil {
			return nil, err
		}
		switch status.State {
		case TenantReady:
			if !status.Selectable && c.RenewToken(ctx) == nil {
				if again, err := c.TenantStatus(ctx, id); err == nil {
					status = again
				}
			}
			return status, nil
		case TenantFailed, TenantNotSetUp:
			return status, &TenantNotReadyError{Status: *status}
		}
		if time.Now().After(deadline) {
			return status, fmt.Errorf("platform: organisation %s is still %s after %s: %s", id, status.State, o.Timeout, status.Message)
		}
		select {
		case <-ctx.Done():
			return status, ctx.Err()
		case <-time.After(o.Interval):
		}
	}
}

// DeleteTenant deletes an organisation that holds nothing any more. confirm
// must repeat the organisation's name. The request is sent for that
// organisation whatever tenant the client is scoped to, so the client's
// access token has to list it (see TenantStatus.Selectable).
//
// The platform refuses with a conflict while the organisation still holds
// anything that costs money or keeps data, and never deletes any of it:
// TenantBlockers lists what is in the way. Deleting is switched off on a
// platform that has not enabled it. A deletion that stopped half way is
// finished by calling DeleteTenant again.
func (c *Client) DeleteTenant(ctx context.Context, id, confirm string) error {
	if id == "" {
		return errNoTenant
	}
	err := c.ForTenant(id).Do(ctx, `mutation($id: ID!, $confirm: String!) { deleteTenant(id: $id, confirm: $confirm) }`,
		map[string]any{"id": id, "confirm": confirm}, nil)
	if err == nil || ctx.Err() != nil || !deletionMayStillRun(err) {
		return err
	}
	// Removing the organisation's network can take longer than one request
	// may (the HTTP client's timeout), and the platform carries on after the
	// client stops waiting; a second call then hears that a deletion is
	// already running. Either way, wait for the organisation to be gone.
	return c.waitUntilDeleted(ctx, id, err)
}

// deletionMayStillRun is true when the platform may still be deleting: the
// request timed out, or the answer is a conflict without blockers (another
// deletion of the same organisation is running).
func deletionMayStillRun(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return IsConflict(err) && TenantBlockers(err) == nil
}

// tenantDeleteWait bounds how long DeleteTenant waits for a deletion that
// is still running; tenantDeletePoll is how often it looks.
var (
	tenantDeleteWait = 10 * time.Minute
	tenantDeletePoll = 5 * time.Second
)

// waitUntilDeleted polls until the organisation is no longer found. It
// returns cause when the wait ends first, so the caller sees why it did not
// finish.
func (c *Client) waitUntilDeleted(ctx context.Context, id string, cause error) error {
	deadline := time.Now().Add(tenantDeleteWait)
	for {
		_, err := c.TenantStatus(ctx, id)
		if IsNotFound(err) {
			return nil
		}
		if time.Now().After(deadline) {
			return cause
		}
		select {
		case <-ctx.Done():
			return cause
		case <-time.After(tenantDeletePoll):
		}
	}
}

// TenantDeletionBlockers returns what stops DeleteTenant for the
// organisation right now; an empty list means it would go ahead. It changes
// nothing.
func (c *Client) TenantDeletionBlockers(ctx context.Context, id string) ([]TenantBlocker, error) {
	if id == "" {
		return nil, errNoTenant
	}
	var out struct {
		Blockers []TenantBlocker `json:"tenantDeletionBlockers"`
	}
	err := c.ForTenant(id).Do(ctx, `query { tenantDeletionBlockers { kind count names message } }`, nil, &out)
	return out.Blockers, err
}

// TenantBlockers returns what a refused DeleteTenant said is in the way, or
// nil when err is not such a refusal.
func TenantBlockers(err error) []TenantBlocker {
	var e *Error
	if !errors.As(err, &e) {
		return nil
	}
	var out []TenantBlocker
	for _, ge := range e.Errors {
		list, _ := ge.Extensions["blockers"].([]any)
		for _, item := range list {
			entry, ok := item.(map[string]any)
			if !ok {
				continue
			}
			b := TenantBlocker{}
			b.Kind, _ = entry["kind"].(string)
			b.Message, _ = entry["message"].(string)
			if count, ok := entry["count"].(float64); ok {
				n := int(count)
				b.Count = &n
			}
			names, _ := entry["names"].([]any)
			for _, name := range names {
				if text, ok := name.(string); ok {
					b.Names = append(b.Names, text)
				}
			}
			if b.Kind != "" {
				out = append(out, b)
			}
		}
	}
	return out
}

// ForTenant returns a client for another organisation that shares this
// one's sign-in and settings: after CreateTenant, c.ForTenant(tenant.ID) is
// the client to create its resources with.
func (c *Client) ForTenant(id string) *Client {
	scoped := *c
	scoped.cfg.tenant = id
	return &scoped
}

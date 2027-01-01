package platform

import (
	"context"
	"fmt"
)

// States of a marketplace instance.
const (
	MarketplaceProvisioning = "PROVISIONING"
	MarketplaceActive       = "ACTIVE"
	MarketplaceSuspended    = "SUSPENDED"
	MarketplaceTerminating  = "TERMINATING"
	// MarketplaceTerminated is stopped for good; its data is kept until
	// MarketplaceInstance.DeleteAfter.
	MarketplaceTerminated = "TERMINATED"
	MarketplaceDeleted    = "DELETED"
	MarketplaceFailed     = "FAILED"
)

// MarketplacePlan is a size an app of the marketplace comes in.
type MarketplacePlan struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	StorageBytes *float64 `json:"storageBytes"`
	// UserLimit is nil for unlimited. It is a guide and not enforced.
	UserLimit *int `json:"userLimit"`
}

// MarketplaceApp is an app the tenant can run as a managed instance.
type MarketplaceApp struct {
	ID             string            `json:"id"`
	Title          string            `json:"title"`
	Description    string            `json:"description"`
	Plans          []MarketplacePlan `json:"plans"`
	DefaultVersion string            `json:"defaultVersion"`
	// SelfServiceInstall is false where the tenant cannot install it itself.
	SelfServiceInstall bool `json:"selfServiceInstall"`
	// Backups says whether instances of the app are backed up.
	Backups bool `json:"backups"`
}

// MarketplaceInstance is one managed instance of an app.
type MarketplaceInstance struct {
	ID   string `json:"id"`
	App  string `json:"app"`
	Plan string `json:"plan"`
	// Slug is the first part of the instance's address.
	Slug   string `json:"slug"`
	State  string `json:"state"`
	Health string `json:"health"`
	// StatusMessage says why the instance waits or failed.
	StatusMessage *string `json:"statusMessage"`
	Version       string  `json:"version"`
	URL           string  `json:"url"`
	// CustomDomains are the hosts of the tenant's own it answers at too.
	CustomDomains     []string `json:"customDomains"`
	AdminEmail        string   `json:"adminEmail"`
	StorageUsedBytes  *float64 `json:"storageUsedBytes"`
	StorageLimitBytes *float64 `json:"storageLimitBytes"`
	UserCount         *int     `json:"userCount"`
	CreatedAt         string   `json:"createdAt"`
	TerminatedAt      *string  `json:"terminatedAt"`
	// DeleteAfter is when a terminated instance is deleted with its data.
	DeleteAfter *string `json:"deleteAfter"`
}

// MarketplaceInstallInput describes an instance to install.
type MarketplaceInstallInput struct {
	// App and Plan are ids from ListMarketplaceApps.
	App  string `json:"app"`
	Plan string `json:"plan"`
	// AdminEmail gets a link to set the administrator's password.
	AdminEmail string `json:"adminEmail"`
	// Slug is the first part of the address: 3 to 32 lower-case letters,
	// digits and hyphens. Empty takes the instance's id.
	Slug string `json:"slug,omitempty"`
}

const marketplaceInstanceFields = `id app plan slug state health statusMessage version url customDomains adminEmail storageUsedBytes storageLimitBytes userCount createdAt terminatedAt deleteAfter`

// ListMarketplaceApps lists the apps of the marketplace with their plans. It
// is empty where the marketplace is not switched on.
func (c *Client) ListMarketplaceApps(ctx context.Context) ([]MarketplaceApp, error) {
	var out struct {
		Apps []MarketplaceApp `json:"marketplaceApps"`
	}
	err := c.Do(ctx, `query { marketplaceApps { id title description plans { id title storageBytes userLimit } defaultVersion selfServiceInstall backups } }`, nil, &out)
	return out.Apps, err
}

// ListMarketplaceInstances lists the tenant's instances, oldest first,
// without deleted ones.
func (c *Client) ListMarketplaceInstances(ctx context.Context) ([]MarketplaceInstance, error) {
	var out struct {
		Instances []MarketplaceInstance `json:"marketplaceInstances"`
	}
	err := c.Do(ctx, `query { marketplaceInstances { `+marketplaceInstanceFields+` } }`, nil, &out)
	return out.Instances, err
}

// GetMarketplaceInstance returns one instance by its id.
func (c *Client) GetMarketplaceInstance(ctx context.Context, id string) (*MarketplaceInstance, error) {
	var out struct {
		Instance *MarketplaceInstance `json:"instance"`
	}
	if err := c.Do(ctx, `query($id: ID!) { instance: marketplaceInstance(id: $id) { `+marketplaceInstanceFields+` } }`, map[string]any{"id": id}, &out); err != nil {
		return nil, err
	}
	if out.Instance == nil {
		return nil, notFound("marketplace instance", id)
	}
	return out.Instance, nil
}

func (c *Client) marketplaceCall(ctx context.Context, document string, variables map[string]any) (*MarketplaceInstance, error) {
	var out struct {
		Instance MarketplaceInstance `json:"instance"`
	}
	if err := c.Do(ctx, document, variables, &out); err != nil {
		return nil, err
	}
	return &out.Instance, nil
}

// InstallMarketplaceApp installs an app. It returns at once; the instance is
// ready some minutes later (WaitMarketplaceInstanceReady).
func (c *Client) InstallMarketplaceApp(ctx context.Context, in MarketplaceInstallInput) (*MarketplaceInstance, error) {
	return c.marketplaceCall(ctx, `mutation($input: InstallMarketplaceAppInput!) { instance: installMarketplaceApp(input: $input) { `+marketplaceInstanceFields+` } }`, map[string]any{"input": in})
}

// WaitMarketplaceInstanceReady polls until the instance is up. A failed
// install ends the wait with its reason.
func (c *Client) WaitMarketplaceInstanceReady(ctx context.Context, id string, o WaitOptions) (*MarketplaceInstance, error) {
	var instance *MarketplaceInstance
	err := waitReady(ctx, fmt.Sprintf("marketplace instance %q", id), o, func(ctx context.Context) (Status, string, error) {
		var err error
		if instance, err = c.GetMarketplaceInstance(ctx, id); err != nil {
			return "", "", err
		}
		message := ""
		if instance.StatusMessage != nil {
			message = *instance.StatusMessage
		}
		switch instance.State {
		case MarketplaceActive:
			return StatusReady, "", nil
		case MarketplaceFailed:
			return StatusFailed, message, nil
		}
		return StatusPending, message, nil
	})
	return instance, err
}

// ChangeMarketplacePlan moves an instance to another plan. It is refused when
// the instance uses more storage than that plan has.
func (c *Client) ChangeMarketplacePlan(ctx context.Context, id, plan string) (*MarketplaceInstance, error) {
	return c.marketplaceCall(ctx, `mutation($id: ID!, $plan: String!) { instance: changeMarketplaceInstancePlan(id: $id, plan: $plan) { `+marketplaceInstanceFields+` } }`, map[string]any{"id": id, "plan": plan})
}

// AttachMarketplaceDomain makes an instance answer at a host at or below a
// domain the tenant has verified.
func (c *Client) AttachMarketplaceDomain(ctx context.Context, id, host string) (*MarketplaceInstance, error) {
	return c.marketplaceCall(ctx, `mutation($id: ID!, $host: String!) { instance: attachMarketplaceInstanceDomain(id: $id, host: $host) { `+marketplaceInstanceFields+` } }`, map[string]any{"id": id, "host": host})
}

// DetachMarketplaceDomain takes such a host away again.
func (c *Client) DetachMarketplaceDomain(ctx context.Context, id, host string) (*MarketplaceInstance, error) {
	return c.marketplaceCall(ctx, `mutation($id: ID!, $host: String!) { instance: detachMarketplaceInstanceDomain(id: $id, host: $host) { `+marketplaceInstanceFields+` } }`, map[string]any{"id": id, "host": host})
}

// TerminateMarketplaceInstance stops an instance for good. Its data is kept
// until DeleteAfter and RestoreMarketplaceInstance brings it back until then;
// after that it is deleted. No backup is taken.
func (c *Client) TerminateMarketplaceInstance(ctx context.Context, id string) (*MarketplaceInstance, error) {
	return c.marketplaceCall(ctx, `mutation($id: ID!) { instance: terminateMarketplaceInstance(id: $id) { `+marketplaceInstanceFields+` } }`, map[string]any{"id": id})
}

// RestoreMarketplaceInstance brings a terminated instance back with its data.
func (c *Client) RestoreMarketplaceInstance(ctx context.Context, id string) (*MarketplaceInstance, error) {
	return c.marketplaceCall(ctx, `mutation($id: ID!) { instance: restoreMarketplaceInstance(id: $id) { `+marketplaceInstanceFields+` } }`, map[string]any{"id": id})
}

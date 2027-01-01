package platform

import "context"

// InstanceSnapshot is an earlier state of an instance's disks. It is not a
// backup: it goes when the instance goes.
type InstanceSnapshot struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	// CreatedAt is nil while it is being taken.
	CreatedAt *string `json:"created"`
	Parent    *string `json:"parent"`
	// IncludesRAM: rolling back resumes the instance as it was running.
	IncludesRAM bool `json:"includesRam"`
}

// InstanceSnapshots is the snapshots of an instance.
type InstanceSnapshots struct {
	// Items are newest first.
	Items []InstanceSnapshot `json:"items"`
	// Current is the snapshot the instance's state descends from.
	Current *string `json:"current"`
	// Limit is how many an instance may keep; 0 means they are switched off.
	Limit int `json:"limit"`
	// Supported says whether the instance's disks can have snapshots; nil
	// when it cannot be told.
	Supported *bool `json:"supported"`
}

// ListInstanceSnapshots returns the snapshots of an instance.
func (c *Client) ListInstanceSnapshots(ctx context.Context, id int) (*InstanceSnapshots, error) {
	var out struct {
		Snapshots InstanceSnapshots `json:"instanceSnapshots"`
	}
	if err := c.Do(ctx, `query($id: Int!) { instanceSnapshots(vmid: $id) { items { name description created parent includesRam } current limit supported } }`, map[string]any{"id": id}, &out); err != nil {
		return nil, err
	}
	return &out.Snapshots, nil
}

// CreateInstanceSnapshot takes a snapshot and returns the id of the
// background task that does it; WaitForTask waits for it. includeRAM saves
// the memory of a running instance too.
func (c *Client) CreateInstanceSnapshot(ctx context.Context, id int, name, description string, includeRAM bool) (string, error) {
	var out struct {
		TaskID string `json:"createInstanceSnapshot"`
	}
	err := c.Do(ctx, `mutation($id: Int!, $name: String!, $description: String, $ram: Boolean) { createInstanceSnapshot(vmid: $id, name: $name, description: $description, includeRam: $ram) }`,
		map[string]any{"id": id, "name": name, "description": optional(description), "ram": includeRAM}, &out)
	return out.TaskID, err
}

// RollbackInstanceSnapshot returns an instance to a snapshot: everything
// written since is lost. A running instance is stopped first; start starts it
// again. It returns the id of the background task.
func (c *Client) RollbackInstanceSnapshot(ctx context.Context, id int, name string, start bool) (string, error) {
	var out struct {
		TaskID string `json:"rollbackInstanceSnapshot"`
	}
	err := c.Do(ctx, `mutation($id: Int!, $name: String!, $start: Boolean) { rollbackInstanceSnapshot(vmid: $id, name: $name, start: $start) }`,
		map[string]any{"id": id, "name": name, "start": start}, &out)
	return out.TaskID, err
}

// DeleteInstanceSnapshot deletes a snapshot and returns the id of the
// background task. The instance is not changed.
func (c *Client) DeleteInstanceSnapshot(ctx context.Context, id int, name string) (string, error) {
	var out struct {
		TaskID string `json:"deleteInstanceSnapshot"`
	}
	err := c.Do(ctx, `mutation($id: Int!, $name: String!) { deleteInstanceSnapshot(vmid: $id, name: $name) }`, map[string]any{"id": id, "name": name}, &out)
	return out.TaskID, err
}

// InstanceImage is a reusable copy of an instance's disks, from which new
// instances are made (CreateInstanceInput.ImageID).
type InstanceImage struct {
	ID          int     `json:"vmid"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	// SizeGB is nil while it is not known.
	SizeGB    *float64 `json:"sizeGib"`
	CreatedAt *string  `json:"createdAt"`
	// SourceInstanceID is the instance it was made from, which may be gone.
	SourceInstanceID *int   `json:"sourceVmid"`
	Status           string `json:"status"`
	Deleting         bool   `json:"deleting"`
}

// ListInstanceImages lists the tenant's images in the region, newest first.
func (c *Client) ListInstanceImages(ctx context.Context) ([]InstanceImage, error) {
	var out struct {
		Images struct {
			Items []InstanceImage `json:"items"`
		} `json:"instanceImages"`
	}
	err := c.Do(ctx, `query { instanceImages { items { vmid name description sizeGib createdAt sourceVmid status deleting } } }`, nil, &out)
	return out.Images.Items, err
}

// CreateInstanceImage makes an image of a stopped instance and returns the id
// of the background task. The copy is taken as it is: remove host keys and
// anything private from the instance first.
func (c *Client) CreateInstanceImage(ctx context.Context, instance int, name, description string) (string, error) {
	var out struct {
		TaskID string `json:"createInstanceImage"`
	}
	err := c.Do(ctx, `mutation($id: Int!, $name: String!, $description: String) { createInstanceImage(vmid: $id, name: $name, description: $description) }`,
		map[string]any{"id": instance, "name": name, "description": optional(description)}, &out)
	return out.TaskID, err
}

// DeleteInstanceImage deletes an image. Instances made from it are not changed.
func (c *Client) DeleteInstanceImage(ctx context.Context, id int) error {
	return c.Do(ctx, `mutation($id: Int!) { deleteInstanceImage(vmid: $id) }`, map[string]any{"id": id}, nil)
}

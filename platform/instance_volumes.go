package platform

import (
	"context"
	"math"
)

// InstanceDisk is a disk of one of the tenant's instances.
type InstanceDisk struct {
	// Name identifies the disk while it stays with its instance: detaching
	// and attaching it again keeps the name, handing it to another instance
	// does not. The platform may give the name of a deleted disk to a new one.
	Name string `json:"name"`
	// SizeGB is in decimal gigabytes, as metered; SizeGiB has the size a disk
	// is created with. 0 when SizeKnown is false.
	SizeGB     float64 `json:"sizeGb"`
	SizeKnown  bool    `json:"sizeKnown"`
	InstanceID int     `json:"vmid"`
	// Device is the disk's slot on the instance, such as scsi1, or unused0
	// for a detached disk.
	Device string `json:"device"`
	// Root says whether it is the disk the instance boots from.
	Root bool `json:"root"`
	// Attached is false for a detached disk, which keeps its data and is
	// still metered.
	Attached bool `json:"attached"`
}

// SizeGiB is the size of the disk in whole GiB, 0 when it is not known.
func (d *InstanceDisk) SizeGiB() int { return int(math.Round(d.SizeGB * 1e9 / (1 << 30))) }

// ListInstanceDisks lists the disks of the tenant's instances. It fails when
// some cannot be read, so a disk that is not listed does not exist.
func (c *Client) ListInstanceDisks(ctx context.Context) ([]InstanceDisk, error) {
	var out struct {
		Volumes struct {
			Items []struct {
				InstanceDisk
				Kind string `json:"kind"`
			} `json:"items"`
		} `json:"volumes"`
	}
	err := c.Do(ctx, `query { volumes { items { kind name sizeGb sizeKnown vmid device root attached } } }`, nil, &out)
	if err != nil {
		return nil, err
	}
	disks := []InstanceDisk{}
	for _, item := range out.Volumes.Items {
		if item.Kind == "INSTANCE_DISK" {
			disks = append(disks, item.InstanceDisk)
		}
	}
	return disks, nil
}

// AttachInstanceVolume adds a new, empty disk of 1 to 2048 GiB to an
// instance. The change is queued: ListTasks follows it, and ListInstanceDisks
// shows the disk once it is there.
func (c *Client) AttachInstanceVolume(ctx context.Context, instance, sizeGiB int) error {
	return c.Do(ctx, `mutation($input: AttachInstanceVolumeInput!) { attachInstanceVolume(input: $input) }`,
		map[string]any{"input": map[string]any{"vmid": instance, "sizeGb": sizeGiB}}, nil)
}

// DetachInstanceVolume detaches a disk from its instance. The disk keeps its
// data and is still metered. The change is queued.
func (c *Client) DetachInstanceVolume(ctx context.Context, instance int, device string) error {
	return c.Do(ctx, `mutation($input: InstanceVolumeInput!) { detachInstanceVolume(input: $input) }`,
		map[string]any{"input": map[string]any{"vmid": instance, "device": device}}, nil)
}

// DeleteInstanceVolume deletes a detached disk and its data. The change is
// queued.
func (c *Client) DeleteInstanceVolume(ctx context.Context, instance int, device string) error {
	return c.Do(ctx, `mutation($input: InstanceVolumeInput!) { deleteInstanceVolume(input: $input) }`,
		map[string]any{"input": map[string]any{"vmid": instance, "device": device}}, nil)
}

// MoveInstanceVolume attaches a detached disk again: to its own instance, or
// to another of the tenant's instances on the same host. The change is queued.
func (c *Client) MoveInstanceVolume(ctx context.Context, instance int, device string, target int) error {
	return c.Do(ctx, `mutation($input: MoveInstanceVolumeInput!) { moveInstanceVolume(input: $input) }`,
		map[string]any{"input": map[string]any{"vmid": instance, "device": device, "targetVmid": target}}, nil)
}

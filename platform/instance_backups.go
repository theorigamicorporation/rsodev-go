package platform

import "context"

// InstanceBackupSchedule backs an instance up again and again.
type InstanceBackupSchedule struct {
	ID         string `json:"id"`
	InstanceID int    `json:"vmid"`
	// Name is unique among the instance's schedules.
	Name string `json:"name"`
	// Schedule is a five-field cron expression in UTC.
	Schedule string `json:"schedule"`
	// KeepLast is how many of its own backups the schedule keeps.
	KeepLast int  `json:"keepLast"`
	Enabled  bool `json:"enabled"`
	// NextRunAt is nil while the schedule is off.
	NextRunAt *string `json:"nextRunAt"`
	LastRunAt *string `json:"lastRunAt"`
	// LastStatus is RUNNING, OK or FAILED; nil before the first backup.
	LastStatus *string `json:"lastStatus"`
	LastError  *string `json:"lastError"`
	CreatedBy  string  `json:"createdBy"`
	CreatedAt  string  `json:"createdAt"`
}

const instanceBackupScheduleFields = `id vmid name schedule keepLast enabled nextRunAt lastRunAt lastStatus lastError createdBy createdAt`

// InstanceBackupSchedules are the backup schedules of an instance.
type InstanceBackupSchedules struct {
	// Items are listed oldest first.
	Items []InstanceBackupSchedule `json:"items"`
	// Limit is how many an instance may have. 0: the platform does not offer
	// backup schedules, and Items says nothing.
	Limit int `json:"limit"`
}

// ListInstanceBackupSchedules lists the backup schedules of an instance.
func (c *Client) ListInstanceBackupSchedules(ctx context.Context, instance int) (*InstanceBackupSchedules, error) {
	var out struct {
		Schedules InstanceBackupSchedules `json:"instanceBackupSchedules"`
	}
	err := c.Do(ctx, `query($vmid: Int!) { instanceBackupSchedules(vmid: $vmid) { limit items { `+instanceBackupScheduleFields+` } } }`, map[string]any{"vmid": instance}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Schedules, nil
}

// InstanceBackupScheduleInput describes a backup schedule.
type InstanceBackupScheduleInput struct {
	InstanceID int    `json:"vmid"`
	Name       string `json:"name"`
	// Schedule is a five-field cron expression in UTC, at most one run an hour.
	Schedule string `json:"schedule"`
	// KeepLast is 1 to 30.
	KeepLast int  `json:"keepLast"`
	Enabled  bool `json:"enabled"`
}

// CreateInstanceBackupSchedule adds a backup schedule to an instance.
func (c *Client) CreateInstanceBackupSchedule(ctx context.Context, in InstanceBackupScheduleInput) (*InstanceBackupSchedule, error) {
	var out struct {
		Schedule InstanceBackupSchedule `json:"createInstanceBackupSchedule"`
	}
	err := c.Do(ctx, `mutation($input: CreateInstanceBackupScheduleInput!) { createInstanceBackupSchedule(input: $input) { `+instanceBackupScheduleFields+` } }`, map[string]any{"input": in}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Schedule, nil
}

// UpdateInstanceBackupSchedule replaces the settings of a backup schedule.
func (c *Client) UpdateInstanceBackupSchedule(ctx context.Context, id string, in InstanceBackupScheduleInput) (*InstanceBackupSchedule, error) {
	var out struct {
		Schedule InstanceBackupSchedule `json:"updateInstanceBackupSchedule"`
	}
	err := c.Do(ctx, `mutation($input: UpdateInstanceBackupScheduleInput!) { updateInstanceBackupSchedule(input: $input) { `+instanceBackupScheduleFields+` } }`,
		map[string]any{"input": map[string]any{
			"vmid": in.InstanceID, "id": id, "name": in.Name, "schedule": in.Schedule, "keepLast": in.KeepLast, "enabled": in.Enabled,
		}}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Schedule, nil
}

// DeleteInstanceBackupSchedule deletes a backup schedule. The backups it made
// are kept, and no schedule deletes them any more.
func (c *Client) DeleteInstanceBackupSchedule(ctx context.Context, instance int, id string) error {
	return c.Do(ctx, `mutation($vmid: Int!, $id: ID!) { deleteInstanceBackupSchedule(vmid: $vmid, id: $id) }`, map[string]any{"vmid": instance, "id": id}, nil)
}

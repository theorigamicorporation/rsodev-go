package platform

import (
	"context"
	"fmt"
)

// What a key or a workload may do with the objects of a bucket.
const (
	// BucketRead is reading and listing objects.
	BucketRead = "READ"
	// BucketWrite is reading, writing and deleting objects.
	BucketWrite = "WRITE"
)

// BucketGrant is one bucket and what may be done with its objects.
type BucketGrant struct {
	// Name is what the tenant called the bucket (Bucket.Name).
	Name string `json:"name"`
	// Access is BucketRead or BucketWrite.
	Access string `json:"access"`
}

// Workload is a kind of workload that can use buckets without an access key.
type Workload string

// Workloads that can use buckets without an access key.
const (
	WorkloadApp          Workload = "app"
	WorkloadWorker       Workload = "worker"
	WorkloadScheduledJob Workload = "scheduled job"
)

// BucketAccess is a workload's access to buckets without an access key.
// While it is on, S3 client libraries in the workload get short-lived
// credentials by themselves, for the buckets listed here.
type BucketAccess struct {
	Enabled bool `json:"enabled"`
	// Buckets is what the workload can use; empty means nothing yet.
	Buckets []BucketGrant `json:"buckets"`
	// LastUsedAt is when it last asked for credentials; nil for never.
	LastUsedAt *string `json:"lastUsedAt"`
	// Image is what a worker or a scheduled job runs, with its digest: a tag
	// that is pushed again changes nothing until the next update. Nil for an
	// app, and while the access is off.
	Image *string `json:"image"`
	// SharesVolumesWith names other apps that mount a volume of this one:
	// what they write there, this app may run with its access. Apps only.
	SharesVolumesWith []string `json:"sharesVolumesWith"`
}

const (
	appAccessFields      = `enabled buckets { name access } lastUsedAt sharesVolumesWith`
	workloadAccessFields = `enabled buckets { name access } lastUsedAt image`
)

type bucketAccessDocuments struct{ get, enable, set, disable string }

var bucketAccessCalls = map[Workload]bucketAccessDocuments{
	WorkloadApp: {
		get:     `query($name: String!) { access: appIdentity(name: $name) { ` + appAccessFields + ` } }`,
		enable:  `mutation($name: String!) { access: enableAppIdentity(name: $name) { ` + appAccessFields + ` } }`,
		set:     `mutation($name: String!, $buckets: [ObjectStorageKeyBucketInput!]!) { access: setAppIdentityBuckets(name: $name, buckets: $buckets) { ` + appAccessFields + ` } }`,
		disable: `mutation($name: String!) { access: disableAppIdentity(name: $name) { ` + appAccessFields + ` } }`,
	},
	WorkloadWorker: {
		get:     `query($name: String!) { access: workerIdentity(name: $name) { ` + workloadAccessFields + ` } }`,
		enable:  `mutation($name: String!) { access: enableWorkerIdentity(name: $name) { ` + workloadAccessFields + ` } }`,
		set:     `mutation($name: String!, $buckets: [ObjectStorageKeyBucketInput!]!) { access: setWorkerIdentityBuckets(name: $name, buckets: $buckets) { ` + workloadAccessFields + ` } }`,
		disable: `mutation($name: String!) { access: disableWorkerIdentity(name: $name) { ` + workloadAccessFields + ` } }`,
	},
	WorkloadScheduledJob: {
		get:     `query($name: String!) { access: scheduledJobIdentity(name: $name) { ` + workloadAccessFields + ` } }`,
		enable:  `mutation($name: String!) { access: enableScheduledJobIdentity(name: $name) { ` + workloadAccessFields + ` } }`,
		set:     `mutation($name: String!, $buckets: [ObjectStorageKeyBucketInput!]!) { access: setScheduledJobIdentityBuckets(name: $name, buckets: $buckets) { ` + workloadAccessFields + ` } }`,
		disable: `mutation($name: String!) { access: disableScheduledJobIdentity(name: $name) { ` + workloadAccessFields + ` } }`,
	},
}

func (c *Client) bucketAccessCall(ctx context.Context, workload Workload, pick func(bucketAccessDocuments) string, variables map[string]any) (*BucketAccess, error) {
	documents, ok := bucketAccessCalls[workload]
	if !ok {
		return nil, fmt.Errorf("platform: %q cannot use buckets without an access key", string(workload))
	}
	var out struct {
		Access BucketAccess `json:"access"`
	}
	if err := c.Do(ctx, pick(documents), variables, &out); err != nil {
		return nil, err
	}
	return &out.Access, nil
}

// GetBucketAccess returns a workload's access to buckets without a key. A
// workload that has none answers with Enabled false.
func (c *Client) GetBucketAccess(ctx context.Context, workload Workload, name string) (*BucketAccess, error) {
	return c.bucketAccessCall(ctx, workload, func(d bucketAccessDocuments) string { return d.get }, map[string]any{"name": name})
}

// EnableBucketAccess turns access without a key on, to no bucket yet:
// SetBucketAccess names them. An app is deployed again and a worker
// restarted; runs of a scheduled job that start from then on have it. It is
// refused while the workload sets an access key of its own, and for a worker
// or a scheduled job whose image is neither in a registry of the tenant nor
// named with its digest.
func (c *Client) EnableBucketAccess(ctx context.Context, workload Workload, name string) (*BucketAccess, error) {
	return c.bucketAccessCall(ctx, workload, func(d bucketAccessDocuments) string { return d.enable }, map[string]any{"name": name})
}

// SetBucketAccess replaces the buckets the workload can use, ten at most; an
// empty list takes all away. Nothing is deployed again. What is taken away
// keeps working for up to 30 minutes.
func (c *Client) SetBucketAccess(ctx context.Context, workload Workload, name string, buckets []BucketGrant) (*BucketAccess, error) {
	if buckets == nil {
		buckets = []BucketGrant{}
	}
	return c.bucketAccessCall(ctx, workload, func(d bucketAccessDocuments) string { return d.set }, map[string]any{"name": name, "buckets": buckets})
}

// DisableBucketAccess takes the access away and deploys or restarts the
// workload without it. Credentials it holds keep working for up to 30
// minutes. Older revisions of an app that ran with it can no longer start.
func (c *Client) DisableBucketAccess(ctx context.Context, workload Workload, name string) (*BucketAccess, error) {
	return c.bucketAccessCall(ctx, workload, func(d bucketAccessDocuments) string { return d.disable }, map[string]any{"name": name})
}

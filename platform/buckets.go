package platform

import (
	"context"
	"errors"
)

// Bucket is an object storage bucket of the tenant. Name is what the tenant
// called it; Bucket is the name S3 clients use.
type Bucket struct {
	Name        string  `json:"name"`
	Bucket      string  `json:"bucket"`
	CreatedAt   *string `json:"createdAt"`
	SizeBytes   float64 `json:"sizeBytes"`
	ObjectCount float64 `json:"objectCount"`
	// UsageKnown is false when SizeBytes and ObjectCount could not be read: a
	// zero then says nothing.
	UsageKnown bool   `json:"usageKnown"`
	Endpoint   string `json:"endpoint"`
	Region     string `json:"region"`
	// ManagedBy is set on a bucket the platform keeps for the tenant, such as
	// the backups of its databases. It cannot be changed or deleted here.
	ManagedBy *string `json:"managedBy"`
}

const bucketFields = `name bucket createdAt sizeBytes objectCount usageKnown endpoint region managedBy`

// ListBuckets lists the tenant's buckets.
func (c *Client) ListBuckets(ctx context.Context) ([]Bucket, error) {
	var out struct {
		Buckets []Bucket `json:"buckets"`
	}
	err := c.Do(ctx, `query { buckets { `+bucketFields+` } }`, nil, &out)
	return out.Buckets, err
}

// FindBucket returns the bucket with the given name, or nil.
func (c *Client) FindBucket(ctx context.Context, name string) (*Bucket, error) {
	buckets, err := c.ListBuckets(ctx)
	if err != nil {
		return nil, err
	}
	for i := range buckets {
		if buckets[i].Name == name {
			return &buckets[i], nil
		}
	}
	return nil, nil
}

// CreateBucket creates a bucket.
func (c *Client) CreateBucket(ctx context.Context, name string) (*Bucket, error) {
	var out struct {
		Bucket Bucket `json:"createBucket"`
	}
	err := c.Do(ctx, `mutation($name: String!) { createBucket(name: $name) { `+bucketFields+` } }`, map[string]any{"name": name}, &out)
	return &out.Bucket, err
}

// CreateBucketWithObjectLock creates a bucket whose versions can be locked.
// Versioning is then on for good, and the lock cannot be added or removed
// later. CreateBucket makes one without.
func (c *Client) CreateBucketWithObjectLock(ctx context.Context, name string, lock BucketObjectLock) (*Bucket, error) {
	var out struct {
		Bucket Bucket `json:"createBucket"`
	}
	if err := c.Do(ctx, `mutation($name: String!, $lock: BucketObjectLockInput) { createBucket(name: $name, objectLock: $lock) { `+bucketFields+` } }`,
		map[string]any{"name": name, "lock": lock}, &out); err != nil {
		return nil, err
	}
	return &out.Bucket, nil
}

// DeleteBucket deletes a bucket.
func (c *Client) DeleteBucket(ctx context.Context, name string) error {
	return c.Do(ctx, `mutation($name: String!) { deleteBucket(name: $name) }`, map[string]any{"name": name}, nil)
}

// ObjectStorage is how S3 clients reach the tenant's buckets.
type ObjectStorage struct {
	Endpoint     string `json:"endpoint"`
	Region       string `json:"region"`
	PathStyle    bool   `json:"pathStyle"`
	BucketPrefix string `json:"bucketPrefix"`
	// ScopedKeys says whether an access key can be limited to some buckets.
	ScopedKeys bool `json:"scopedKeys"`
}

// ObjectStorageInfo returns the S3 endpoint and settings of the region.
func (c *Client) ObjectStorageInfo(ctx context.Context) (*ObjectStorage, error) {
	var out struct {
		Info ObjectStorage `json:"objectStorageInfo"`
	}
	err := c.Do(ctx, `query { objectStorageInfo { endpoint region pathStyle bucketPrefix scopedKeys } }`, nil, &out)
	return &out.Info, err
}

// StorageKey is an S3 access key. SecretAccessKey is only set in the answer
// of CreateStorageKey and cannot be read again.
type StorageKey struct {
	Name            string  `json:"name"`
	AccessKeyID     string  `json:"accessKeyId"`
	SecretAccessKey string  `json:"secretAccessKey,omitempty"`
	CreatedAt       *string `json:"createdAt"`
	// Scope is the buckets the key is limited to; nil for a key of every
	// bucket of the tenant, also those created later. A limited key whose
	// buckets were all deleted has an empty, non-nil list and reaches nothing.
	Scope []BucketGrant `json:"scope"`
}

// ListStorageKeys lists the tenant's S3 access keys, without their secrets.
func (c *Client) ListStorageKeys(ctx context.Context) ([]StorageKey, error) {
	var out struct {
		Keys []StorageKey `json:"objectStorageKeys"`
	}
	err := c.Do(ctx, `query { objectStorageKeys { name accessKeyId createdAt scope { name access } } }`, nil, &out)
	return out.Keys, err
}

// CreateStorageKey issues an S3 access key for every bucket of the tenant,
// also those created later. CreateScopedStorageKey limits one.
func (c *Client) CreateStorageKey(ctx context.Context, name string) (*StorageKey, error) {
	var out struct {
		Key StorageKey `json:"createObjectStorageKey"`
	}
	err := c.Do(ctx, `mutation($name: String!) { createObjectStorageKey(name: $name) { name accessKeyId secretAccessKey createdAt scope { name access } } }`, map[string]any{"name": name}, &out)
	return &out.Key, err
}

// CreateScopedStorageKey issues an S3 access key that reaches only the given
// buckets, each to read or to write. It never gains another bucket.
func (c *Client) CreateScopedStorageKey(ctx context.Context, name string, buckets []BucketGrant) (*StorageKey, error) {
	if len(buckets) == 0 {
		// Without a list the platform issues a key of every bucket.
		return nil, errors.New("platform: a limited access key needs at least one bucket")
	}
	var out struct {
		Key StorageKey `json:"createObjectStorageKey"`
	}
	if err := c.Do(ctx, `mutation($name: String!, $buckets: [ObjectStorageKeyBucketInput!]) { createObjectStorageKey(name: $name, buckets: $buckets) { name accessKeyId secretAccessKey createdAt scope { name access } } }`,
		map[string]any{"name": name, "buckets": buckets}, &out); err != nil {
		return nil, err
	}
	return &out.Key, nil
}

// DeleteStorageKey revokes an S3 access key.
func (c *Client) DeleteStorageKey(ctx context.Context, name string) error {
	return c.Do(ctx, `mutation($name: String!) { deleteObjectStorageKey(name: $name) }`, map[string]any{"name": name}, nil)
}

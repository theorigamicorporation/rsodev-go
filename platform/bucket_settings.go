package platform

import "context"

// Whether a bucket keeps the old versions of its objects.
const (
	BucketVersioningOff     = "OFF"
	BucketVersioningEnabled = "ENABLED"
	// BucketVersioningSuspended keeps no new versions; those there are stay.
	BucketVersioningSuspended = "SUSPENDED"
)

// BucketLifecycleRule is what happens by itself, about once a day, to the
// objects whose names start with Prefix. At least one number of days is set,
// each 1 to 3650.
type BucketLifecycleRule struct {
	// Prefix is empty for the whole bucket.
	Prefix string `json:"prefix"`
	// ExpireAfterDays deletes objects this many days after they were written.
	ExpireAfterDays *int `json:"expireAfterDays,omitempty"`
	// ExpireOldVersionsAfterDays deletes an old version for good this many
	// days after it was replaced or deleted.
	ExpireOldVersionsAfterDays *int `json:"expireOldVersionsAfterDays,omitempty"`
	// AbortUploadsAfterDays removes the parts of an upload that was not
	// finished this many days after it began.
	AbortUploadsAfterDays *int `json:"abortUploadsAfterDays,omitempty"`
}

// BucketCORSRule lets the scripts of a web page use the bucket from a
// browser. It grants no access by itself.
type BucketCORSRule struct {
	// AllowedOrigins are as a browser sends them (https://app.example.com),
	// with at most one * in each, or * for every origin.
	AllowedOrigins []string `json:"allowedOrigins"`
	// AllowedMethods are GET, PUT, POST, DELETE and HEAD.
	AllowedMethods []string `json:"allowedMethods"`
	AllowedHeaders []string `json:"allowedHeaders,omitempty"`
	ExposedHeaders []string `json:"exposedHeaders,omitempty"`
	// MaxAgeSeconds is how long a browser remembers the answer, 0 to 86400.
	MaxAgeSeconds *int `json:"maxAgeSeconds,omitempty"`
}

// BucketObjectLock is a bucket's ability to keep versions from being
// deleted for a time. It is chosen when the bucket is created, for good.
type BucketObjectLock struct {
	// DefaultRetentionDays is how long each new object is locked, 1 to 365;
	// nil locks none.
	DefaultRetentionDays *int `json:"defaultRetentionDays,omitempty"`
}

// BucketSettings is how one of the tenant's own buckets behaves.
type BucketSettings struct {
	Name       string `json:"name"`
	Versioning string `json:"versioning"`
	// PublicRead lets anyone on the internet download an object whose name
	// they know, without a key.
	PublicRead bool `json:"publicRead"`
	// PublicURL is what the name of an object follows in its public address;
	// nil unless PublicRead.
	PublicURL *string `json:"publicUrl"`
	// LifecycleAvailable is false where lifecycle rules cannot be set.
	LifecycleAvailable bool                  `json:"lifecycleAvailable"`
	LifecycleRules     []BucketLifecycleRule `json:"lifecycleRules"`
	CORSRules          []BucketCORSRule      `json:"corsRules"`
	// ObjectLock is nil for a bucket created without it.
	ObjectLock *BucketObjectLock `json:"objectLock"`
}

const bucketSettingsFields = `name versioning publicRead publicUrl lifecycleAvailable lifecycleRules { prefix expireAfterDays expireOldVersionsAfterDays abortUploadsAfterDays } corsRules { allowedOrigins allowedMethods allowedHeaders exposedHeaders maxAgeSeconds } objectLock { defaultRetentionDays }`

func (c *Client) bucketSettingsCall(ctx context.Context, document string, variables map[string]any) (*BucketSettings, error) {
	var out struct {
		Settings BucketSettings `json:"settings"`
	}
	if err := c.Do(ctx, document, variables, &out); err != nil {
		return nil, err
	}
	return &out.Settings, nil
}

// GetBucketSettings returns the settings of one of the tenant's own buckets.
func (c *Client) GetBucketSettings(ctx context.Context, bucket string) (*BucketSettings, error) {
	return c.bucketSettingsCall(ctx, `query($name: String!) { settings: bucketSettings(name: $name) { `+bucketSettingsFields+` } }`, map[string]any{"name": bucket})
}

// SetBucketVersioning keeps old versions from now on, or no new ones.
func (c *Client) SetBucketVersioning(ctx context.Context, bucket string, enabled bool) (*BucketSettings, error) {
	return c.bucketSettingsCall(ctx, `mutation($name: String!, $enabled: Boolean!) { settings: setBucketVersioning(name: $name, enabled: $enabled) { `+bucketSettingsFields+` } }`,
		map[string]any{"name": bucket, "enabled": enabled})
}

// SetBucketPublicRead lets anyone on the internet download the objects of
// the bucket, or stops that.
func (c *Client) SetBucketPublicRead(ctx context.Context, bucket string, publicRead bool) (*BucketSettings, error) {
	return c.bucketSettingsCall(ctx, `mutation($name: String!, $public: Boolean!) { settings: setBucketPublicRead(name: $name, publicRead: $public) { `+bucketSettingsFields+` } }`,
		map[string]any{"name": bucket, "public": publicRead})
}

// SetBucketLifecycleRules replaces all lifecycle rules of the bucket; an
// empty list removes them.
func (c *Client) SetBucketLifecycleRules(ctx context.Context, bucket string, rules []BucketLifecycleRule) (*BucketSettings, error) {
	if rules == nil {
		rules = []BucketLifecycleRule{}
	}
	return c.bucketSettingsCall(ctx, `mutation($name: String!, $rules: [BucketLifecycleRuleInput!]!) { settings: setBucketLifecycleRules(name: $name, rules: $rules) { `+bucketSettingsFields+` } }`,
		map[string]any{"name": bucket, "rules": rules})
}

// SetBucketCORSRules replaces all cross-origin rules of the bucket; an empty
// list removes them.
func (c *Client) SetBucketCORSRules(ctx context.Context, bucket string, rules []BucketCORSRule) (*BucketSettings, error) {
	if rules == nil {
		rules = []BucketCORSRule{}
	}
	return c.bucketSettingsCall(ctx, `mutation($name: String!, $rules: [BucketCorsRuleInput!]!) { settings: setBucketCorsRules(name: $name, rules: $rules) { `+bucketSettingsFields+` } }`,
		map[string]any{"name": bucket, "rules": rules})
}

// SetBucketDefaultRetention sets how many days each object written from now
// on is locked for, 1 to 365; zero locks none. It is a conflict for a bucket
// created without object lock.
func (c *Client) SetBucketDefaultRetention(ctx context.Context, bucket string, days int) (*BucketSettings, error) {
	variables := map[string]any{"name": bucket, "days": nil}
	if days > 0 {
		variables["days"] = days
	}
	return c.bucketSettingsCall(ctx, `mutation($name: String!, $days: Int) { settings: setBucketDefaultRetention(name: $name, days: $days) { `+bucketSettingsFields+` } }`, variables)
}

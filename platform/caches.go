package platform

import "context"

// What a cache does when a new key does not fit in its usable memory.
const (
	EvictAllKeysLRU     = "ALLKEYS_LRU"
	EvictAllKeysLFU     = "ALLKEYS_LFU"
	EvictAllKeysRandom  = "ALLKEYS_RANDOM"
	EvictVolatileLRU    = "VOLATILE_LRU"
	EvictVolatileLFU    = "VOLATILE_LFU"
	EvictVolatileRandom = "VOLATILE_RANDOM"
	EvictVolatileTTL    = "VOLATILE_TTL"
	// EvictNothing drops nothing: writes are refused until there is room.
	EvictNothing = "NOEVICTION"
)

// States of a cache.
const (
	CacheStarting = "STARTING"
	CacheReady    = "READY"
	CacheFailing  = "FAILING"
	// CacheOutOfMemory: it went over its limit, and is started again by itself.
	CacheOutOfMemory = "OUT_OF_MEMORY"
	// CacheUnschedulable: the region has no room now; it starts when it has.
	CacheUnschedulable = "UNSCHEDULABLE"
	CacheOverBudget    = "OVER_BUDGET"
	// CacheIncomplete: its creation did not finish; delete it.
	CacheIncomplete = "INCOMPLETE"
	CacheDeleting   = "DELETING"
)

// Cache is a managed Valkey, a cache that speaks the Redis protocol, for the
// tenant's workloads in the region. It is one instance: it cannot be reached
// while it restarts.
type Cache struct {
	Name         string `json:"name"`
	MajorVersion int    `json:"majorVersion"`
	// Version is the release it runs, for example "9.1.5".
	Version string `json:"version"`
	// MemoryMB is what the instance may use, UsableMemoryMB what keys and
	// connections may use of it.
	MemoryMB       int     `json:"memoryMb"`
	UsableMemoryMB int     `json:"usableMemoryMb"`
	VCPU           float64 `json:"vcpu"`
	EvictionPolicy string  `json:"evictionPolicy"`
	// Persistent says whether the data is kept on a disk. Without it a
	// restart empties the cache, and DiskGB is nil.
	Persistent    bool   `json:"persistent"`
	DiskGB        *int   `json:"diskGb"`
	Status        string `json:"status"`
	StatusMessage string `json:"statusMessage"`
	// Host is reachable from the tenant's workloads in the region only.
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	// SecretName is the tenant's secret with the password. URLKey is its key
	// with the whole connection URL, PasswordKey the one with the password.
	// The API never returns their values.
	SecretName  string `json:"secretName"`
	URLKey      string `json:"urlKey"`
	PasswordKey string `json:"passwordKey"`
	CreatedAt   string `json:"createdAt"`
}

// CacheInput describes a cache to create. What is left at its zero value is
// decided by the platform. Only the memory and the eviction policy can be
// changed later.
type CacheInput struct {
	Name         string `json:"name"`
	MajorVersion int    `json:"majorVersion,omitempty"`
	// MemoryMB is one of the sizes of GetCacheOptions.
	MemoryMB       int    `json:"memoryMb"`
	EvictionPolicy string `json:"evictionPolicy,omitempty"`
	Persistent     bool   `json:"persistent,omitempty"`
	// DiskGB is for a persistent cache only.
	DiskGB int `json:"diskGb,omitempty"`
}

// CacheUpdate changes a cache. What is left at its zero value stays as it is.
type CacheUpdate struct {
	Name           string `json:"name"`
	MemoryMB       int    `json:"memoryMb,omitempty"`
	EvictionPolicy string `json:"evictionPolicy,omitempty"`
}

// CacheVersion is a version on offer.
type CacheVersion struct {
	MajorVersion int    `json:"majorVersion"`
	Version      string `json:"version"`
	IsDefault    bool   `json:"isDefault"`
}

// CacheSize is a memory size on offer and what comes with it.
type CacheSize struct {
	MemoryMB                 int     `json:"memoryMb"`
	VCPU                     float64 `json:"vcpu"`
	UsableMemoryMB           int     `json:"usableMemoryMb"`
	UsableMemoryMBPersistent int     `json:"usableMemoryMbPersistent"`
	// MinDiskGB is the smallest disk of a persistent cache of this size.
	MinDiskGB int `json:"minDiskGb"`
}

// CacheOptions is what a cache may be in the region.
type CacheOptions struct {
	// Available is false where the platform does not offer caches.
	Available bool `json:"available"`
	// Versions and Sizes are empty where it is not.
	Versions              []CacheVersion `json:"versions"`
	Sizes                 []CacheSize    `json:"sizes"`
	EvictionPolicies      []string       `json:"evictionPolicies"`
	DefaultEvictionPolicy string         `json:"defaultEvictionPolicy"`
	MaxDiskGB             int            `json:"maxDiskGb"`
}

// CacheMemory is the memory a cache uses.
type CacheMemory struct {
	// UsedMB is nil while there is no measurement.
	UsedMB  *float64 `json:"usedMb"`
	LimitMB int      `json:"limitMb"`
}

const cacheFields = `name majorVersion version memoryMb usableMemoryMb vcpu evictionPolicy persistent diskGb status statusMessage host port username secretName urlKey passwordKey createdAt`

// GetCacheOptions returns what a cache may be in the region.
func (c *Client) GetCacheOptions(ctx context.Context) (*CacheOptions, error) {
	var out struct {
		Options CacheOptions `json:"cacheOptions"`
	}
	if err := c.Do(ctx, `query { cacheOptions { available versions { majorVersion version isDefault } sizes { memoryMb vcpu usableMemoryMb usableMemoryMbPersistent minDiskGb } evictionPolicies defaultEvictionPolicy maxDiskGb } }`, nil, &out); err != nil {
		return nil, err
	}
	return &out.Options, nil
}

// ListCaches returns the tenant's caches by name; none where the platform
// does not offer caches.
func (c *Client) ListCaches(ctx context.Context) ([]Cache, error) {
	var out struct {
		Result struct {
			Items []Cache `json:"items"`
		} `json:"caches"`
	}
	err := c.Do(ctx, `query { caches { items { `+cacheFields+` } } }`, nil, &out)
	return out.Result.Items, err
}

// GetCache returns one cache; IsNotFound(err) when there is none.
func (c *Client) GetCache(ctx context.Context, name string) (*Cache, error) {
	var out struct {
		Cache Cache `json:"cache"`
	}
	if err := c.Do(ctx, `query($name: String!) { cache(name: $name) { `+cacheFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Cache, nil
}

// GetCacheMemory returns the memory a cache uses now.
func (c *Client) GetCacheMemory(ctx context.Context, name string) (*CacheMemory, error) {
	var out struct {
		Memory CacheMemory `json:"cacheMemory"`
	}
	if err := c.Do(ctx, `query($name: String!) { cacheMemory(name: $name) { usedMb limitMb } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Memory, nil
}

// CreateCache creates a cache with a password of its own. It returns before
// the cache is up; WaitCacheReady waits for that. A CONFLICT for which
// IsRetryable is true is about a cache of the name deleted just now: the same
// request works a minute later.
func (c *Client) CreateCache(ctx context.Context, in CacheInput) (*Cache, error) {
	var out struct {
		Cache Cache `json:"createCache"`
	}
	if err := c.Do(ctx, `mutation($input: CreateCacheInput!) { createCache(input: $input) { `+cacheFields+` } }`, map[string]any{"input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Cache, nil
}

// UpdateCache changes the memory or the eviction policy of a cache and
// restarts it: without persistence that empties it. A change that changes
// nothing does not restart it.
func (c *Client) UpdateCache(ctx context.Context, in CacheUpdate) (*Cache, error) {
	var out struct {
		Cache Cache `json:"updateCache"`
	}
	if err := c.Do(ctx, `mutation($input: UpdateCacheInput!) { updateCache(input: $input) { `+cacheFields+` } }`, map[string]any{"input": in}, &out); err != nil {
		return nil, err
	}
	return &out.Cache, nil
}

// RestartCache restarts a cache: without persistence that empties it.
func (c *Client) RestartCache(ctx context.Context, name string) (*Cache, error) {
	var out struct {
		Cache Cache `json:"restartCache"`
	}
	if err := c.Do(ctx, `mutation($name: String!) { restartCache(name: $name) { `+cacheFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Cache, nil
}

// RotateCachePassword gives a cache a new password and restarts it: without
// persistence that empties it. Workloads read the new password from the
// secret when they start again.
func (c *Client) RotateCachePassword(ctx context.Context, name string) (*Cache, error) {
	var out struct {
		Cache Cache `json:"rotateCachePassword"`
	}
	if err := c.Do(ctx, `mutation($name: String!) { rotateCachePassword(name: $name) { `+cacheFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	return &out.Cache, nil
}

// DeleteCache deletes a cache with its data, its disk and its secret.
func (c *Client) DeleteCache(ctx context.Context, name string) error {
	return c.Do(ctx, `mutation($name: String!) { deleteCache(name: $name) }`, map[string]any{"name": name}, nil)
}

// WaitCacheReady polls until a cache can be used. It ends early for a cache
// that is being deleted or whose creation did not finish.
func (c *Client) WaitCacheReady(ctx context.Context, name string, o WaitOptions) (*Cache, error) {
	var cache *Cache
	err := waitReady(ctx, "cache "+name, o, func(ctx context.Context) (Status, string, error) {
		var err error
		if cache, err = c.GetCache(ctx, name); err != nil {
			return "", "", err
		}
		switch cache.Status {
		case CacheReady:
			return StatusReady, "", nil
		case CacheIncomplete, CacheDeleting:
			return StatusFailed, cache.StatusMessage, nil
		}
		return StatusPending, "", nil
	})
	return cache, err
}

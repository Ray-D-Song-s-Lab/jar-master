package servicemetric

import "sync"

const defaultPreviewLimit = 30

// LiveCache holds the latest point and recent sparkline points per service in memory.
type LiveCache struct {
	mu       sync.RWMutex
	latest   map[string]Preview
	previews map[string][]Preview
}

var globalCache = NewLiveCache()

func DefaultCache() *LiveCache {
	return globalCache
}

func NewLiveCache() *LiveCache {
	return &LiveCache{
		latest:   make(map[string]Preview),
		previews: make(map[string][]Preview),
	}
}

func (c *LiveCache) SeedPreviews(data map[string][]Preview) {
	if c == nil || len(data) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, list := range data {
		if len(list) == 0 {
			continue
		}
		copied := make([]Preview, len(list))
		copy(copied, list)
		c.previews[k] = copied
		c.latest[k] = copied[len(copied)-1]
	}
}

func (c *LiveCache) Update(active map[string]Preview) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.latest {
		if _, ok := active[k]; !ok {
			delete(c.latest, k)
		}
	}
	for k, item := range active {
		c.latest[k] = item
		list := append(c.previews[k], item)
		if len(list) > defaultPreviewLimit {
			list = list[len(list)-defaultPreviewLimit:]
		}
		c.previews[k] = list
	}
}

func (c *LiveCache) Get(serviceType, serviceID string) (Preview, []Preview, bool) {
	if c == nil {
		return Preview{}, nil, false
	}
	k := Key(serviceType, serviceID)
	c.mu.RLock()
	defer c.mu.RUnlock()
	latest, ok := c.latest[k]
	list := c.previews[k]
	if len(list) == 0 {
		return latest, nil, ok
	}
	copied := make([]Preview, len(list))
	copy(copied, list)
	return latest, copied, ok
}

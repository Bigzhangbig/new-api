package common

import "sync"

// CachedFunctionCall stores a function call extracted from a Responses API
// response so it can be replayed as an assistant tool_call when a subsequent
// request sends function_call_output without the preceding function_call.
type CachedFunctionCall struct {
	CallID     string
	Name       string
	Arguments  string
	ResponseID string
}

// FunctionCallCache is a concurrent-safe LRU cache keyed by both call_id and
// response_id. It stores function calls emitted by streaming Responses so that
// cross-request references (previous_response_id) can be resolved.
type FunctionCallCache struct {
	mu        sync.RWMutex
	callsByID map[string]*CachedFunctionCall // call_id → cached call
	respOrder []string                       // LRU order (oldest first)
	respCalls map[string][]string            // response_id → []call_id
	maxSize   int
}

var (
	globalFunctionCallCache *FunctionCallCache
	functionCallCacheOnce   sync.Once
)

// GetFunctionCallCache returns the process-wide singleton cache.
func GetFunctionCallCache() *FunctionCallCache {
	functionCallCacheOnce.Do(func() {
		globalFunctionCallCache = NewFunctionCallCache(512)
	})
	return globalFunctionCallCache
}

// NewFunctionCallCache creates a cache that holds at most maxSize response
// entries. When the limit is exceeded the oldest entry is evicted.
func NewFunctionCallCache(maxSize int) *FunctionCallCache {
	if maxSize <= 0 {
		maxSize = 512
	}
	return &FunctionCallCache{
		callsByID: make(map[string]*CachedFunctionCall),
		respCalls: make(map[string][]string),
		maxSize:   maxSize,
	}
}

// Store records one or more function calls associated with a response.
// Existing entries for the same call_id are overwritten. If the response
// already exists, its call list is replaced.
func (c *FunctionCallCache) Store(responseID string, calls []CachedFunctionCall) {
	if responseID == "" || len(calls) == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// If this response already exists, remove its old call_ids from callsByID.
	if oldIDs, ok := c.respCalls[responseID]; ok {
		for _, id := range oldIDs {
			delete(c.callsByID, id)
		}
		c.removeFromOrder(responseID)
	}

	ids := make([]string, 0, len(calls))
	for _, call := range calls {
		if call.CallID == "" {
			continue
		}
		cached := call
		cached.ResponseID = responseID
		c.callsByID[call.CallID] = &cached
		ids = append(ids, call.CallID)
	}

	c.respCalls[responseID] = ids
	c.respOrder = append(c.respOrder, responseID)
	c.evict()
}

// LookupByResponseID returns all cached function calls for a given response_id,
// or nil if not found.
func (c *FunctionCallCache) LookupByResponseID(responseID string) []CachedFunctionCall {
	c.mu.RLock()
	defer c.mu.RUnlock()

	ids, ok := c.respCalls[responseID]
	if !ok || len(ids) == 0 {
		return nil
	}

	result := make([]CachedFunctionCall, 0, len(ids))
	for _, id := range ids {
		if call, ok := c.callsByID[id]; ok {
			result = append(result, *call)
		}
	}
	return result
}

// LookupByCallID returns a single cached function call by its call_id, or nil
// if not found.
func (c *FunctionCallCache) LookupByCallID(callID string) *CachedFunctionCall {
	c.mu.RLock()
	defer c.mu.RUnlock()

	call, ok := c.callsByID[callID]
	if !ok {
		return nil
	}
	cp := *call
	return &cp
}

// evict removes the oldest response entry when the cache exceeds maxSize.
// Caller must hold c.mu.
func (c *FunctionCallCache) evict() {
	for len(c.respOrder) > c.maxSize {
		oldest := c.respOrder[0]
		c.respOrder = c.respOrder[1:]
		if ids, ok := c.respCalls[oldest]; ok {
			for _, id := range ids {
				delete(c.callsByID, id)
			}
			delete(c.respCalls, oldest)
		}
	}
}

// removeFromOrder removes responseID from the LRU order slice.
// Caller must hold c.mu.
func (c *FunctionCallCache) removeFromOrder(responseID string) {
	for i, id := range c.respOrder {
		if id == responseID {
			c.respOrder = append(c.respOrder[:i], c.respOrder[i+1:]...)
			return
		}
	}
}

package common

import (
	"fmt"
	"sync"
	"testing"
)

func TestFunctionCallCache_StoreAndLookupByResponseID(t *testing.T) {
	c := NewFunctionCallCache(10)

	calls := []CachedFunctionCall{
		{CallID: "call_1", Name: "get_weather", Arguments: `{"city":"Beijing"}`},
		{CallID: "call_2", Name: "get_time", Arguments: `{}`},
	}
	c.Store("resp_abc", calls)

	got := c.LookupByResponseID("resp_abc")
	if len(got) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(got))
	}
	if got[0].CallID != "call_1" || got[0].Name != "get_weather" {
		t.Errorf("first call mismatch: %+v", got[0])
	}
	if got[1].CallID != "call_2" || got[1].Name != "get_time" {
		t.Errorf("second call mismatch: %+v", got[1])
	}
	// ResponseID should be set on each cached call.
	for _, g := range got {
		if g.ResponseID != "resp_abc" {
			t.Errorf("expected ResponseID=resp_abc, got %q", g.ResponseID)
		}
	}
}

func TestFunctionCallCache_StoreAndLookupByCallID(t *testing.T) {
	c := NewFunctionCallCache(10)

	c.Store("resp_1", []CachedFunctionCall{
		{CallID: "c100", Name: "search", Arguments: `{"q":"go"}`},
	})

	got := c.LookupByCallID("c100")
	if got == nil {
		t.Fatal("expected non-nil result")
	}
	if got.Name != "search" {
		t.Errorf("expected name=search, got %q", got.Name)
	}
	if got.ResponseID != "resp_1" {
		t.Errorf("expected ResponseID=resp_1, got %q", got.ResponseID)
	}
}

func TestFunctionCallCache_LookupMissReturnsNil(t *testing.T) {
	c := NewFunctionCallCache(10)

	if got := c.LookupByCallID("nonexistent"); got != nil {
		t.Errorf("expected nil, got %+v", got)
	}
	if got := c.LookupByResponseID("nonexistent"); got != nil {
		t.Errorf("expected nil, got %+v", got)
	}
}

func TestFunctionCallCache_LRUEviction(t *testing.T) {
	c := NewFunctionCallCache(3)

	// Fill to capacity.
	for i := 0; i < 3; i++ {
		respID := fmt.Sprintf("resp_%d", i)
		c.Store(respID, []CachedFunctionCall{
			{CallID: fmt.Sprintf("call_%d", i), Name: fmt.Sprintf("fn_%d", i)},
		})
	}

	// Adding a 4th should evict resp_0.
	c.Store("resp_3", []CachedFunctionCall{
		{CallID: "call_3", Name: "fn_3"},
	})

	if got := c.LookupByResponseID("resp_0"); got != nil {
		t.Error("resp_0 should have been evicted")
	}
	if got := c.LookupByCallID("call_0"); got != nil {
		t.Error("call_0 should have been evicted")
	}
	if got := c.LookupByResponseID("resp_3"); got == nil {
		t.Error("resp_3 should still be present")
	}
	if got := c.LookupByCallID("call_3"); got == nil {
		t.Error("call_3 should still be present")
	}
}

func TestFunctionCallCache_OverwriteCallID(t *testing.T) {
	c := NewFunctionCallCache(10)

	c.Store("resp_1", []CachedFunctionCall{
		{CallID: "shared_id", Name: "old_fn"},
	})
	c.Store("resp_2", []CachedFunctionCall{
		{CallID: "shared_id", Name: "new_fn"},
	})

	got := c.LookupByCallID("shared_id")
	if got == nil {
		t.Fatal("expected non-nil")
	}
	if got.Name != "new_fn" {
		t.Errorf("expected name=new_fn after overwrite, got %q", got.Name)
	}
	if got.ResponseID != "resp_2" {
		t.Errorf("expected ResponseID=resp_2, got %q", got.ResponseID)
	}
}

func TestFunctionCallCache_StoreEmptyInputs(t *testing.T) {
	c := NewFunctionCallCache(10)

	// Empty responseID — should be no-op.
	c.Store("", []CachedFunctionCall{{CallID: "x"}})
	if got := c.LookupByCallID("x"); got != nil {
		t.Error("should not store with empty responseID")
	}

	// Empty calls — should be no-op.
	c.Store("resp_1", nil)
	if got := c.LookupByResponseID("resp_1"); got != nil {
		t.Error("should not store with nil calls")
	}
}

func TestFunctionCallCache_ConcurrentAccess(t *testing.T) {
	c := NewFunctionCallCache(100)
	var wg sync.WaitGroup

	// Concurrent writers.
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			respID := fmt.Sprintf("resp_%d", i)
			c.Store(respID, []CachedFunctionCall{
				{CallID: fmt.Sprintf("call_%d", i), Name: fmt.Sprintf("fn_%d", i)},
			})
		}(i)
	}

	// Concurrent readers.
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c.LookupByCallID(fmt.Sprintf("call_%d", i))
			c.LookupByResponseID(fmt.Sprintf("resp_%d", i))
		}(i)
	}

	wg.Wait()
}

func TestFunctionCallCache_GetSingleton(t *testing.T) {
	a := GetFunctionCallCache()
	b := GetFunctionCallCache()
	if a != b {
		t.Error("expected same singleton instance")
	}
}

func TestFunctionCallCache_ReStoreResponse(t *testing.T) {
	c := NewFunctionCallCache(10)

	c.Store("resp_1", []CachedFunctionCall{
		{CallID: "c1", Name: "old"},
	})
	c.Store("resp_1", []CachedFunctionCall{
		{CallID: "c2", Name: "new"},
	})

	// Old call should be gone.
	if got := c.LookupByCallID("c1"); got != nil {
		t.Error("c1 should have been removed on re-store")
	}
	// New call should be present.
	got := c.LookupByCallID("c2")
	if got == nil || got.Name != "new" {
		t.Errorf("c2 should be present with name=new, got %+v", got)
	}
}

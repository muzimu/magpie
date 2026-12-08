package plugin

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// heavyFor sets the host's memory bound for one test (heavyMB and its
// timing), checked every 20ms from the host's start.
func heavyFor(t *testing.T, mb int) {
	t.Helper()
	was, after, every := heavyMB, heavyAfter, heavyEvery
	heavyMB, heavyAfter, heavyEvery = mb, 0, 20*time.Millisecond
	t.Cleanup(func() { heavyMB, heavyAfter, heavyEvery = was, after, every })
}

func currentHost() *host {
	hostMu.Lock()
	defer hostMu.Unlock()
	return current
}

// A host holding more than heavyMB after a full collection is replaced:
// it ends, and the next call is answered by a new host. A host that grew
// with what its plugins kept was otherwise left to grow until the system
// killed it (783 MiB after 2h25m, OOM-killed on a small Linux server).
// Any host holds more than 1 MiB.
func TestHeavyHostIsReplaced(t *testing.T) {
	heavyFor(t, 1) // restored after sandbox's Settle has ended the hosts
	sandbox(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("testdata/fake/index.js")
	if _, err := Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	was := recycles.Load()
	if _, err := Providers(ctx); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(30 * time.Second)
	for recycles.Load() == was {
		if time.Now().After(until) {
			t.Fatal("a host past its memory bound was not replaced 30s on")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// the one replaced ends, and a new host answers (replaced in its turn,
	// past the bound too)
	until = time.Now().Add(30 * time.Second)
	for {
		hostMu.Lock()
		n := len(retiring)
		hostMu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(until) {
			t.Fatal("the replaced host was still finishing its calls 30s on")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := Call(ctx, "providers", map[string]any{}, nil); err != nil {
		t.Fatalf("a call after the heavy host was replaced: %v", err)
	}
}

// A host under the bound is left alone, however often it checks.
func TestLightHostIsKept(t *testing.T) {
	heavyFor(t, 1<<20)
	sandbox(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("testdata/fake/index.js")
	if _, err := Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	was := recycles.Load()
	if _, err := Providers(ctx); err != nil {
		t.Fatal(err)
	}
	h := currentHost()
	if h == nil {
		t.Fatal("no host")
	}
	// fifty checks
	time.Sleep(time.Second)
	if recycles.Load() != was || currentHost() != h || !h.alive() {
		t.Fatal("a host under its memory bound was replaced")
	}
}

// The host's bound fits the memory the group may use: in a 512 MiB
// container heavyMB alone was the whole container, so the kernel ended a
// growing host, and magpie with it, before magpie replaced it.
//
// The bound is the room the group can still afford the host, so it is
// held to what is left of the group's limit, not to one number: a group
// that uses most of its limit has little room left for the host.
func TestHeavyBoundFitsTheContainer(t *testing.T) {
	was := heavyMemLimit
	t.Cleanup(func() { heavyMemLimit = was })
	for _, c := range []struct {
		limit int64
		want  int
	}{
		{0, heavyMB},
		{200 << 20, heavyFloorMB},
		{512 << 20, 512 - 128},
		{768 << 20, 768 - 128},
		{1 << 30, heavyMB},
		{16 << 30, heavyMB},
	} {
		heavyMemLimit = func() (int64, string) { return c.limit, "test" }
		got := heavyBound()
		if got > c.want {
			t.Errorf("limit %d MiB: bound %d MiB, over %d MiB", c.limit>>20, got, c.want)
		}
	}
}

// A group with less memory than the reserve magpie keeps for itself
// leaves the host no room at all: the host holds part of what the group
// cannot afford, and magpie replaces it before the kernel's OOM killer
// ends the group, magpie itself among it.
func TestHeavyBoundLeavesNoRoomInASmallGroup(t *testing.T) {
	was := heavyMemLimit
	t.Cleanup(func() { heavyMemLimit = was })
	heavyMemLimit = func() (int64, string) { return 64 << 20, "test" }
	if got := heavyBound(); got != 0 {
		t.Fatalf("bound %d MiB, want 0: a group of 64 MiB can afford the host nothing", got)
	}
}

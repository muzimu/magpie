package proc

import (
	"os"
	"path/filepath"
	"testing"
)

// fakeCgroup writes a cgroup tree under a temporary folder: the group
// magpie is in, and the memory.stat of that group.
func fakeCgroup(t *testing.T, cgroup, stat string, lines map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "proc/self"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proc/self/cgroup"), []byte(cgroup), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range lines {
		path := filepath.Join(root, "sys/fs/cgroup", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// The group's own anonymous memory is what it holds: the page cache is
// left out, since the kernel reclaims it before it kills anything.
func TestMemUsageReadsTheGroupsAnonymousMemory(t *testing.T) {
	root := fakeCgroup(t, "0::/\n", "", map[string]string{
		"memory.stat": "anon 1048576\nfile 2097152\nkernel 4096\n",
	})
	got, ok := MemUsageAt("linux", root)
	if !ok || got != 1048576 {
		t.Fatalf("MemUsageAt = %d, %v; want 1048576, true", got, ok)
	}
}

// The group magpie is in, and only it: a parent's memory is not this
// group's.
func TestMemUsageReadsTheGroupsOwnCgroup(t *testing.T) {
	root := fakeCgroup(t, "0::/user.slice/session-3.scope\n", "", map[string]string{
		"user.slice/session-3.scope/memory.stat": "anon 4096\n",
		"user.slice/memory.stat":                 "anon 999999999\n",
	})
	got, ok := MemUsageAt("linux", root)
	if !ok || got != 4096 {
		t.Fatalf("MemUsageAt = %d, %v; want 4096, true", got, ok)
	}
}

// A group with no memory.stat is a group whose use is not known: 0 and
// false, so a bound read from it is not read as a small one.
func TestMemUsageWithoutAStatFileIsUnknown(t *testing.T) {
	root := fakeCgroup(t, "0::/\n", "", nil)
	got, ok := MemUsageAt("linux", root)
	if ok || got != 0 {
		t.Fatalf("MemUsageAt = %d, %v; want 0, false", got, ok)
	}
}

// A system that has no cgroups says nothing about its use: 0 and false,
// so a bound read from it is not read as a small one.
func TestMemUsageOffLinuxIsUnknown(t *testing.T) {
	root := fakeCgroup(t, "0::/\n", "", map[string]string{
		"memory.stat": "anon 1048576\n",
	})
	got, ok := MemUsageAt("windows", root)
	if ok || got != 0 {
		t.Fatalf("MemUsageAt = %d, %v; want 0, false", got, ok)
	}
}

// v1 names the memory controller's group, and the anonymous memory of it
// is its rss.
func TestMemUsageReadsV1sRSS(t *testing.T) {
	root := fakeCgroup(t, "5:memory:/docker/abc\n", "", map[string]string{
		"memory/docker/abc/memory.stat": "rss 8192\ncache 4096\n",
	})
	got, ok := MemUsageAt("linux", root)
	if !ok || got != 8192 {
		t.Fatalf("MemUsageAt = %d, %v; want 8192, true", got, ok)
	}
}

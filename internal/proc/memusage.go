package proc

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// MemUsage is the memory the group magpie's processes share holds
// resident, in bytes: on Linux the anonymous memory of the cgroup magpie
// is in (memory.stat's anon; v1: rss), 0 and false where the system
// doesn't say. The page cache is left out: the kernel reclaims it before
// it kills anything, so it is not what a memory bound is about. It is
// read each time.
func MemUsage() (int64, bool) { return MemUsageAt(runtime.GOOS, "/") }

// MemUsageAt is MemUsage for goos with its files under root, for tests.
func MemUsageAt(goos, root string) (int64, bool) {
	if goos != "linux" {
		return 0, false
	}
	b, err := os.ReadFile(filepath.Join(root, "proc/self/cgroup"))
	if err != nil {
		return 0, false
	}
	cgroups := filepath.Join(root, "sys/fs/cgroup")
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		switch {
		case parts[0] == "0" && parts[1] == "":
			// v2: the group magpie is in, and only it: a parent's
			// memory is not this group's.
			dir := path.Clean("/" + parts[2])
			if n, ok := readStat(filepath.Join(cgroups, dir, "memory.stat"), "anon"); ok {
				return n, true
			}
		case strings.Contains(parts[1], "memory"):
			// v1: the memory controller's group
			for _, dir := range []string{filepath.Join(cgroups, "memory", parts[2]), filepath.Join(cgroups, "memory")} {
				if n, ok := readStat(filepath.Join(dir, "memory.stat"), "rss"); ok {
					return n, true
				}
			}
		}
	}
	return 0, false
}

// readStat is a cgroup memory.stat line's bytes, the one named key; a
// file not there, not read, or without that key is none.
func readStat(path, key string) (int64, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != key {
			continue
		}
		n, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil || n < 0 {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

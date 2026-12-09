// Copyright 2026 The Agent Substrate Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build linux

package objectstorage

import (
	"math"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const cgroupV1UnlimitedThreshold int64 = 1 << 60

type memoryPaths struct {
	procCgroup  string
	cgroupRoot  string
	procMemInfo string
}

func detectMemoryLimits() (cgroupLimit, hostMem int64) {
	return readMemoryLimits(memoryPaths{
		procCgroup:  "/proc/self/cgroup",
		cgroupRoot:  "/sys/fs/cgroup",
		procMemInfo: "/proc/meminfo",
	})
}

func readMemoryLimits(paths memoryPaths) (cgroupLimit, hostMem int64) {
	hostMem = readMemTotal(paths.procMemInfo)
	if paths.cgroupRoot == "" {
		return 0, hostMem
	}

	var procCgroup string
	if paths.procCgroup != "" {
		if b, err := os.ReadFile(paths.procCgroup); err == nil {
			procCgroup = string(b)
		}
	}

	v2Path := parseCgroupV2Path(procCgroup)
	if limit := readCgroupLimit(paths.cgroupRoot, v2Path, "memory.max", 0); limit > 0 {
		return limit, hostMem
	}

	v1MaxValid := cgroupV1UnlimitedThreshold
	if hostMem > 0 && hostMem < v1MaxValid {
		v1MaxValid = hostMem
	}
	v1Path := parseCgroupV1MemoryPath(procCgroup)
	if limit := readCgroupLimit(filepath.Join(paths.cgroupRoot, "memory"), v1Path, "memory.limit_in_bytes", v1MaxValid); limit > 0 {
		return limit, hostMem
	}
	return 0, hostMem
}

// readCgroupLimit walks from relPath up toward root, reading filename at each
// level, and returns the smallest positive integer strictly less than maxValid
// (when maxValid > 0). When the host cgroup hierarchy is visible under root,
// it stops before shared Kubernetes node/QoS slices and the host root so a
// pod without a memory limit does not inherit NodeAllocatable as its own
// limit. When relPath is "/" (private cgroup namespace or unreadable
// /proc/self/cgroup) or root/relPath does not exist (bind-mounted container
// cgroup), it probes root/filename directly.
func readCgroupLimit(root, relPath, filename string, maxValid int64) int64 {
	cleanRel := path.Clean("/" + relPath)
	if cleanRel == "/" {
		return readValidCgroupLimit(filepath.Join(root, filename), maxValid)
	}
	leafDir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(cleanRel, "/")))
	if info, err := os.Stat(leafDir); err != nil || !info.IsDir() {
		return readValidCgroupLimit(filepath.Join(root, filename), maxValid)
	}
	var minLimit int64
	for cur := cleanRel; cur != "/" && !isSharedKubernetesCgroup(cur); cur = path.Dir(cur) {
		dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(cur, "/")))
		if limit := readValidCgroupLimit(filepath.Join(dir, filename), maxValid); limit > 0 {
			if minLimit == 0 || limit < minLimit {
				minLimit = limit
			}
		}
	}
	return minLimit
}

func isSharedKubernetesCgroup(cgPath string) bool {
	switch path.Base(cgPath) {
	case "kubepods", "kubepods.slice",
		"kubepods-burstable.slice", "kubepods-besteffort.slice",
		"burstable", "besteffort":
		return true
	default:
		return false
	}
}

func readValidCgroupLimit(filePath string, maxValid int64) int64 {
	limit, ok := readPositiveInt64(filePath)
	if !ok {
		return 0
	}
	if maxValid > 0 && limit >= maxValid {
		return 0
	}
	return limit
}

func parseCgroupV2Path(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if p, ok := strings.CutPrefix(line, "0::"); ok {
			return p
		}
	}
	return ""
}

func parseCgroupV1MemoryPath(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 || parts[0] == "0" {
			continue
		}
		for _, ctrl := range strings.Split(parts[1], ",") {
			if ctrl == "memory" {
				return parts[2]
			}
		}
	}
	return ""
}

func readPositiveInt64(filePath string) (int64, bool) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return 0, false
	}
	raw := strings.TrimSpace(string(b))
	if raw == "" || raw == "max" {
		return 0, false
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func readMemTotal(memInfoPath string) int64 {
	if memInfoPath == "" {
		return 0
	}
	b, err := os.ReadFile(memInfoPath)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		rest, ok := strings.CutPrefix(line, "MemTotal:")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return 0
		}
		if len(fields) >= 2 && !strings.EqualFold(fields[1], "kB") {
			return 0
		}
		kb, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || kb <= 0 || kb > math.MaxInt64/1024 {
			return 0
		}
		return kb * 1024
	}
	return 0
}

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
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestReadMemoryLimits(t *testing.T) {
	const (
		MiB = int64(1 << 20)
		GiB = int64(1 << 30)
	)
	memInfoGiB := func(gib int64) string {
		return fmt.Sprintf("MemTotal:       %d kB\nMemFree:        1024 kB\n", gib*(GiB/1024))
	}

	for _, tc := range []struct {
		name         string
		procCgroup   string
		writeCgroup  bool
		memInfo      string
		writeMem     bool
		cgroupFiles  map[string]string
		outsideFiles map[string]string
		wantBudget   int64
	}{
		{
			name:        "cgroup_v2_finite_limit",
			procCgroup:  "0::/kubepods/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods/pod1/container1/memory.max": fmt.Sprintf("%d\n", 4*GiB),
				"kubepods/pod1/memory.max":            "max\n",
				"memory.max":                          "max\n",
			},
			wantBudget: 2 * GiB,
		},
		{
			name:        "cgroup_v2_nested_smallest_ancestor_wins",
			procCgroup:  "0::/kubepods/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods/pod1/container1/memory.max": fmt.Sprintf("%d\n", 12*GiB),
				"kubepods/pod1/memory.max":            fmt.Sprintf("%d\n", 6*GiB),
				"kubepods/memory.max":                 fmt.Sprintf("%d\n", 2*GiB),
				"memory.max":                          fmt.Sprintf("%d\n", 1*GiB),
			},
			wantBudget: 3 * GiB,
		},
		{
			name:        "cgroup_v2_ignores_kubepods_node_allocatable",
			procCgroup:  "0::/kubepods/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods/pod1/container1/memory.max": "max\n",
				"kubepods/pod1/memory.max":            "max\n",
				"kubepods/memory.max":                 fmt.Sprintf("%d\n", 60*GiB),
				"memory.max":                          fmt.Sprintf("%d\n", 60*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:        "cgroup_v2_ignores_kubepods_slice_node_allocatable",
			procCgroup:  "0::/kubepods.slice/kubepods-pod1.slice/cri-containerd-c1.scope\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods.slice/kubepods-pod1.slice/cri-containerd-c1.scope/memory.max": "max\n",
				"kubepods.slice/kubepods-pod1.slice/memory.max":                         "max\n",
				"kubepods.slice/memory.max":                                             fmt.Sprintf("%d\n", 60*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:        "cgroup_v2_ignores_kubepods_burstable_slice_node_allocatable",
			procCgroup:  "0::/kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod1.slice/cri-containerd-c1.scope\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod1.slice/cri-containerd-c1.scope/memory.max": "max\n",
				"kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod1.slice/memory.max":                         "max\n",
				"kubepods.slice/kubepods-burstable.slice/memory.max":                                                       fmt.Sprintf("%d\n", 56*GiB),
				"kubepods.slice/memory.max": fmt.Sprintf("%d\n", 60*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:        "cgroup_v2_ignores_cgroupfs_burstable_node_allocatable",
			procCgroup:  "0::/kubepods/burstable/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods/burstable/pod1/container1/memory.max": "max\n",
				"kubepods/burstable/pod1/memory.max":            "max\n",
				"kubepods/burstable/memory.max":                 fmt.Sprintf("%d\n", 56*GiB),
				"kubepods/memory.max":                           fmt.Sprintf("%d\n", 60*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:     "cgroup_v2_root_fallback_without_proc_cgroup",
			memInfo:  memInfoGiB(128),
			writeMem: true,
			cgroupFiles: map[string]string{
				"memory.max": fmt.Sprintf("%d\n", 4*GiB),
			},
			wantBudget: 2 * GiB,
		},
		{
			name:        "cgroup_v2_max_falls_back_to_host_meminfo_32GiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(32),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": "max\n",
			},
			wantBudget: 2 * GiB,
		},
		{
			name:        "cgroup_v2_max_falls_back_to_host_meminfo_128GiB",
			procCgroup:  "0::/kubepods/pod1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"kubepods/pod1/memory.max": "max\n",
				"kubepods/memory.max":      "max\n",
				"memory.max":               "max\n",
			},
			wantBudget: 8 * GiB,
		},
		{
			name:        "cgroup_v2_max_host_384GiB_clamps_to_16GiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(384),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": "max\n",
			},
			wantBudget: 16 * GiB,
		},
		{
			name:        "cgroup_v2_max_host_8GiB_clamps_to_512MiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(8),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": "max\n",
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "cgroup_v2_small_limit_clamps_to_512MiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": fmt.Sprintf("%d\n", 512*MiB),
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "cgroup_v2_large_limit_clamps_to_16GiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": fmt.Sprintf("%d\n", 64*GiB),
			},
			wantBudget: 16 * GiB,
		},
		{
			name:        "cgroup_v1_finite_limit",
			procCgroup:  "5:cpu,memory:/kubepods/pod1\n2:devices:/kubepods/pod1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory/kubepods/pod1/memory.limit_in_bytes": fmt.Sprintf("%d\n", 8*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:        "cgroup_v1_unlimited_sentinel_falls_back_to_host_mem",
			procCgroup:  "4:memory:/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory/memory.limit_in_bytes": "9223372036854771712\n",
			},
			wantBudget: 8 * GiB,
		},
		{
			name:        "cgroup_v1_unlimited_sentinel_without_host_mem_falls_back_to_512MiB",
			procCgroup:  "4:memory:/\n",
			writeCgroup: true,
			cgroupFiles: map[string]string{
				"memory/memory.limit_in_bytes": "9223372036854771712\n",
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "cgroup_v1_limit_equal_host_mem_falls_back_to_host_mem",
			procCgroup:  "4:memory:/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory/memory.limit_in_bytes": fmt.Sprintf("%d\n", 64*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:        "cgroup_v1_nested_leaf_sentinel_parent_finite",
			procCgroup:  "4:memory:/kubepods/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory/kubepods/pod1/container1/memory.limit_in_bytes": "9223372036854771712\n",
				"memory/kubepods/pod1/memory.limit_in_bytes":            fmt.Sprintf("%d\n", 10*GiB),
			},
			wantBudget: 5 * GiB,
		},
		{
			name:        "cgroup_v1_bind_mounted_container_root_fallback",
			procCgroup:  "4:memory:/kubepods/burstable/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory/memory.limit_in_bytes": fmt.Sprintf("%d\n", 4*GiB),
			},
			wantBudget: 2 * GiB,
		},
		{
			name:        "cgroup_v1_host_mounted_ignores_kubepods_burstable",
			procCgroup:  "4:memory:/kubepods/burstable/pod1/container1\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory/kubepods/burstable/pod1/container1/memory.limit_in_bytes": "9223372036854771712\n",
				"memory/kubepods/burstable/pod1/memory.limit_in_bytes":            "9223372036854771712\n",
				"memory/kubepods/burstable/memory.limit_in_bytes":                 fmt.Sprintf("%d\n", 56*GiB),
				"memory/kubepods/memory.limit_in_bytes":                           fmt.Sprintf("%d\n", 60*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:     "cgroup_v1_root_fallback_without_proc_cgroup",
			memInfo:  memInfoGiB(128),
			writeMem: true,
			cgroupFiles: map[string]string{
				"memory/memory.limit_in_bytes": fmt.Sprintf("%d\n", 4*GiB),
			},
			wantBudget: 2 * GiB,
		},
		{
			name:       "missing_files_fall_back_to_512MiB",
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "corrupt_files_fall_back_to_512MiB",
			procCgroup:  "0::/broken\n",
			writeCgroup: true,
			memInfo:     "MemTotal: notanumber kB\n",
			writeMem:    true,
			cgroupFiles: map[string]string{
				"broken/memory.max":            "garbage\n",
				"memory.max":                   "-42\n",
				"memory/memory.limit_in_bytes": "0\n",
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "corrupt_meminfo_unit_falls_back_to_512MiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     "MemTotal: 134217728 MB\n",
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": "max\n",
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "cgroup_v2_finite_limit_without_meminfo",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			cgroupFiles: map[string]string{
				"memory.max": fmt.Sprintf("%d\n", 4*GiB),
			},
			wantBudget: 2 * GiB,
		},
		{
			name:        "cgroup_v2_limit_equal_host_mem_falls_back_to_host_mem",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(64),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": fmt.Sprintf("%d\n", 64*GiB),
			},
			wantBudget: 4 * GiB,
		},
		{
			name:        "cgroup_v1_threshold_boundary_ignored",
			procCgroup:  "4:memory:/\n",
			writeCgroup: true,
			cgroupFiles: map[string]string{
				"memory/memory.limit_in_bytes": fmt.Sprintf("%d\n", cgroupV1UnlimitedThreshold),
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "meminfo_overflow_falls_back_to_512MiB",
			procCgroup:  "0::/\n",
			writeCgroup: true,
			memInfo:     "MemTotal: 9223372036854775807 kB\n",
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": "max\n",
			},
			wantBudget: DefaultUploadMemory,
		},
		{
			name:        "dotdot_cgroup_path_clamped_to_root",
			procCgroup:  "0::/../escape\n",
			writeCgroup: true,
			memInfo:     memInfoGiB(128),
			writeMem:    true,
			cgroupFiles: map[string]string{
				"memory.max": fmt.Sprintf("%d\n", 4*GiB),
			},
			outsideFiles: map[string]string{
				"escape/memory.max": fmt.Sprintf("%d\n", 1*GiB),
			},
			wantBudget: 2 * GiB,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			cgroupRoot := filepath.Join(tmp, "cgroup")
			if err := os.MkdirAll(cgroupRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			for rel, content := range tc.cgroupFiles {
				full := filepath.Join(cgroupRoot, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for rel, content := range tc.outsideFiles {
				full := filepath.Join(tmp, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			procCgroupPath := filepath.Join(tmp, "proc_self_cgroup")
			if tc.writeCgroup {
				if err := os.WriteFile(procCgroupPath, []byte(tc.procCgroup), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			procMemInfoPath := filepath.Join(tmp, "proc_meminfo")
			if tc.writeMem {
				if err := os.WriteFile(procMemInfoPath, []byte(tc.memInfo), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			cgroupLimit, hostMem := readMemoryLimits(memoryPaths{
				procCgroup:  procCgroupPath,
				cgroupRoot:  cgroupRoot,
				procMemInfo: procMemInfoPath,
			})
			got := scaleDefaultUploadMemory(cgroupLimit, hostMem)
			if got != tc.wantBudget {
				t.Errorf("budget = %d (cgroupLimit=%d, hostMem=%d), want %d", got, cgroupLimit, hostMem, tc.wantBudget)
			}
		})
	}
}

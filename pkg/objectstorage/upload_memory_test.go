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

package objectstorage

import (
	"runtime"
	"testing"
)

func TestScaleDefaultUploadMemory(t *testing.T) {
	const (
		MiB = int64(1 << 20)
		GiB = int64(1 << 30)
	)
	for _, tc := range []struct {
		name        string
		cgroupLimit int64
		hostMem     int64
		want        int64
	}{
		{"neither_available", 0, 0, DefaultUploadMemory},
		{"negative_inputs", -1, -1, DefaultUploadMemory},
		{"cgroup_half", 4 * GiB, 128 * GiB, 2 * GiB},
		{"cgroup_clamped_low", 512 * MiB, 128 * GiB, DefaultUploadMemory},
		{"cgroup_exact_low", 1 * GiB, 128 * GiB, DefaultUploadMemory},
		{"cgroup_exact_high", 32 * GiB, 128 * GiB, 16 * GiB},
		{"cgroup_clamped_high", 64 * GiB, 128 * GiB, 16 * GiB},
		{"cgroup_without_host_mem", 6 * GiB, 0, 3 * GiB},
		{"cgroup_equal_host_uses_host_fraction", 128 * GiB, 128 * GiB, 8 * GiB},
		{"cgroup_above_host_uses_host_fraction", 256 * GiB, 128 * GiB, 8 * GiB},
		{"host_4GiB_clamped_low", 0, 4 * GiB, DefaultUploadMemory},
		{"host_8GiB", 0, 8 * GiB, DefaultUploadMemory},
		{"host_32GiB", 0, 32 * GiB, 2 * GiB},
		{"host_128GiB", 0, 128 * GiB, 8 * GiB},
		{"host_256GiB", 0, 256 * GiB, 16 * GiB},
		{"host_384GiB_clamped_high", 0, 384 * GiB, 16 * GiB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := scaleDefaultUploadMemory(tc.cgroupLimit, tc.hostMem)
			if got != tc.want {
				t.Errorf("scaleDefaultUploadMemory(%d, %d) = %d, want %d", tc.cgroupLimit, tc.hostMem, got, tc.want)
			}
		})
	}
}

func TestResolveDefaultUploadMemoryBounds(t *testing.T) {
	got := ResolveDefaultUploadMemory()
	if runtime.GOOS != "linux" {
		if got != DefaultUploadMemory {
			t.Fatalf("ResolveDefaultUploadMemory() = %d on %s, want %d", got, runtime.GOOS, DefaultUploadMemory)
		}
		return
	}
	if got < DefaultUploadMemory || got > maxDefaultUploadMemory {
		t.Fatalf("ResolveDefaultUploadMemory() = %d, want within [%d, %d]", got, DefaultUploadMemory, maxDefaultUploadMemory)
	}
}

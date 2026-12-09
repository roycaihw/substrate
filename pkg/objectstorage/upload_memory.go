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

const maxDefaultUploadMemory int64 = 16 << 30

// ResolveDefaultUploadMemory returns the default upload memory reservation
// budget, scaled from available container or host memory and clamped to
// [DefaultUploadMemory, 16 GiB].
func ResolveDefaultUploadMemory() int64 {
	cgroupLimit, hostMem := detectMemoryLimits()
	return scaleDefaultUploadMemory(cgroupLimit, hostMem)
}

func scaleDefaultUploadMemory(cgroupLimit, hostMem int64) int64 {
	var budget int64
	switch {
	case cgroupLimit > 0 && (hostMem <= 0 || cgroupLimit < hostMem):
		budget = cgroupLimit / 2
	case hostMem > 0:
		budget = hostMem / 16
	default:
		return DefaultUploadMemory
	}
	return min(max(budget, DefaultUploadMemory), maxDefaultUploadMemory)
}

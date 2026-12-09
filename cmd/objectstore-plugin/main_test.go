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

package main

import (
	"testing"

	"github.com/spf13/pflag"
)

func TestParseCapacity(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
	}{
		{"8Gi", 8 << 30},
		{"512Mi", 512 << 20},
		{"1000", 1000},
	} {
		got, err := parseCapacity(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("parseCapacity(%q) = %d, %v; want %d", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"", "0", "-1Gi", "0.5", "1m", "lots"} {
		if got, err := parseCapacity(in); err == nil {
			t.Errorf("parseCapacity(%q) = %d, want an error", in, got)
		}
	}
}

func TestResolveUploadMemoryBudget(t *testing.T) {
	const autoBudget int64 = 8 << 30

	for _, tc := range []struct {
		name           string
		args           []string
		want           int64
		wantErr        bool
		wantAutoCalled bool
	}{
		{
			name:           "omitted_uses_adaptive_default",
			args:           nil,
			want:           autoBudget,
			wantAutoCalled: true,
		},
		{
			name: "explicit_512Mi_overrides_adaptive_default",
			args: []string{"--upload-memory-budget=512Mi"},
			want: 512 << 20,
		},
		{
			name: "explicit_2Gi",
			args: []string{"--upload-memory-budget=2Gi"},
			want: 2 << 30,
		},
		{
			name:    "explicit_empty_rejected",
			args:    []string{"--upload-memory-budget="},
			wantErr: true,
		},
		{
			name:    "explicit_zero_rejected",
			args:    []string{"--upload-memory-budget=0"},
			wantErr: true,
		},
		{
			name:    "explicit_negative_rejected",
			args:    []string{"--upload-memory-budget=-1Gi"},
			wantErr: true,
		},
		{
			name:    "explicit_fractional_rejected",
			args:    []string{"--upload-memory-budget=0.5"},
			wantErr: true,
		},
		{
			name:    "explicit_invalid_rejected",
			args:    []string{"--upload-memory-budget=lots"},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flags := pflag.NewFlagSet("node", pflag.ContinueOnError)
			raw := flags.String(uploadMemoryBudgetFlag, "", "")
			if err := flags.Parse(tc.args); err != nil {
				t.Fatalf("flags.Parse(%v) unexpected error: %v", tc.args, err)
			}
			autoCalled := false
			got, err := resolveUploadMemoryBudget(flags, *raw, func() int64 {
				autoCalled = true
				return autoBudget
			})
			if tc.wantErr {
				if err == nil {
					t.Errorf("resolveUploadMemoryBudget(%v) = %d, want error", tc.args, got)
				}
				if autoCalled {
					t.Errorf("resolveUploadMemoryBudget(%v) called auto default on explicit flag", tc.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveUploadMemoryBudget(%v) unexpected error: %v", tc.args, err)
			}
			if got != tc.want {
				t.Errorf("resolveUploadMemoryBudget(%v) = %d, want %d", tc.args, got, tc.want)
			}
			if autoCalled != tc.wantAutoCalled {
				t.Errorf("resolveUploadMemoryBudget(%v) autoCalled = %v, want %v", tc.args, autoCalled, tc.wantAutoCalled)
			}
		})
	}
}

// Copyright 2026 Paul Snow
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package dtrules

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestEngineBundlesTZData: the engine package itself (not its tests) links
// time/tzdata, so every binary built on it resolves IANA zone names even on
// a host with no zone database (#1342).
//
// This is checked through the build graph rather than by hiding the host
// database: time.LoadLocation reads /usr/share/zoneinfo after $ZONEINFO, so
// pointing ZONEINFO at an empty directory does not make the host database
// go away, and a test cannot unmount it.
func TestEngineBundlesTZData(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not on PATH")
	}
	out, err := exec.Command(goTool, "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	deps := strings.Fields(string(out))
	if !slices.Contains(deps, "time/tzdata") {
		t.Fatal("pkg/dtrules does not import time/tzdata: zone names resolve only where the host has a zone database")
	}
}

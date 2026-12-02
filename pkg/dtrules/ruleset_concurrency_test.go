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

package dtrules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules"
	"github.com/DTRules/DTRules/pkg/dtrules/mapping"
	"github.com/DTRules/DTRules/pkg/dtrules/session"
)

// A loaded rule set is immutable and shareable (SPEC §2.11, README). Its
// first execution used to convert every executable array it touched to a
// cached "code" form, writing to the shared rule set: eight goroutines on a
// cold rule set raced 28 times under -race and nil-panicked in plain runs
// (#1340). This holds the claim: one cold rule set, many goroutines, each
// with its own session, all executing for the first time together.
//
// It is only a proof under -race (`go test -race -run
// TestSharedRuleSetConcurrentFirstExecution ./pkg/dtrules/`); without it the
// test still catches the panics and any disagreement between goroutines.
func TestSharedRuleSetConcurrentFirstExecution(t *testing.T) {
	cwd, _ := os.Getwd()
	sampleDir := filepath.Join(cwd, "..", "..", "sampleprojects", "TaxReturn")
	xmlDir := filepath.Join(sampleDir, "xml")
	if _, err := os.Stat(xmlDir); err != nil {
		t.Skip("TaxReturn sample not present")
	}
	root := filepath.Join(sampleDir, "testfiles", "TestScenarios")
	scenarios := []string{
		filepath.Join(root, "Level1_Simple", "TestCase_L1_01_Single_W2_Standard.xml"),
		filepath.Join(root, "Level1_Simple", "TestCase_L1_04_HOH_W2_One_Child.xml"),
		filepath.Join(root, "Military", "TestCase_Military_07_Military_Retirement_State_Exemption.xml"),
		filepath.Join(root, "MultiState", "TestCase_MultiState_20_FL_VA_Military_Nonresident.xml"),
	}

	// Cold: nothing has executed against this rule set yet.
	rs := session.NewRuleSet("TaxReturn")
	if err := rs.LoadFromDirectory(xmlDir); err != nil {
		t.Fatalf("load: %v", err)
	}

	const workers = 8
	results := make([][]string, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					results[w] = []string{fmt.Sprintf("panic: %v", r)}
				}
			}()
			<-start
			out := make([]string, len(scenarios))
			// Every worker starts on the same scenario so first executions
			// overlap, then rotates through the rest.
			for i := range scenarios {
				out[i] = runScenarioOutcome(rs, xmlDir, scenarios[(i+w/2)%len(scenarios)])
			}
			results[w] = out
		}(w)
	}
	close(start)
	wg.Wait()

	// Each worker ran the same scenarios in a rotated order; put them back
	// in scenario order and require every worker to agree.
	want := make(map[string]string)
	for w, out := range results {
		if len(out) != len(scenarios) {
			t.Fatalf("worker %d: %v", w, out)
		}
		for i, got := range out {
			name := filepath.Base(scenarios[(i+w/2)%len(scenarios)])
			if prev, ok := want[name]; !ok {
				want[name] = got
			} else if prev != got {
				t.Errorf("%s: worker %d got %q, another worker got %q", name, w, got, prev)
			}
		}
	}
	for name, outcome := range want {
		if outcome != "ok" {
			t.Errorf("%s: %s", name, outcome)
		}
	}
}

// runScenarioOutcome runs one scenario in a fresh session of rs and returns
// "ok" or what went wrong.
func runScenarioOutcome(rs *session.RuleSet, xmlDir, path string) string {
	sess, err := rs.NewSession()
	if err != nil {
		return "session: " + err.Error()
	}
	m := mapping.NewMapping(sess)
	mf, err := os.Open(filepath.Join(xmlDir, "TaxReturn_map.xml"))
	if err != nil {
		return "map: " + err.Error()
	}
	defer mf.Close()
	if err := m.LoadMapping(mf); err != nil {
		return "map: " + err.Error()
	}
	if err := m.Initialize(); err != nil {
		return "init: " + err.Error()
	}
	f, err := os.Open(path)
	if err != nil {
		return "data: " + err.Error()
	}
	defer f.Close()
	if err := m.LoadData(f); err != nil {
		return "data: " + err.Error()
	}
	state := sess.GetState()
	dt, err := sess.GetEntityFactory().GetDecisionTable(dtrules.GetRName("Compute_Tax_Return"))
	if err != nil || dt == nil {
		return fmt.Sprintf("table: %v", err)
	}
	if err := dt.Execute(state); err != nil {
		return "execute: " + err.Error()
	}
	if auditHasFailure(state) {
		return "audit FAIL"
	}
	return "ok"
}

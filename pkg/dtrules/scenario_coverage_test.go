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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules"
	"github.com/DTRules/DTRules/pkg/dtrules/mapping"
	"github.com/DTRules/DTRules/pkg/dtrules/session"
)

// TaxReturn ships 505 scenarios and its tests name 25 of them. The other 480
// are data nothing reads, and a scenario nothing runs can hold any figures at
// all: TestCase_Credits_03_MFS_Standard asserted a $15,000 standard deduction
// and the $45,000 taxable income that follows from it, both wrong, and nothing
// noticed because nothing executed it (#1140).
//
// Running all 505 as ordinary tests would fail 312 of them today, which is a
// wall rather than a signal. So this is a ratchet: it runs every scenario and
// holds the line on how many come out clean. The floor can only be raised.
//
// A scenario is "clean" when it loads, executes, and the rules' own
// Validate_Summary writes no FAIL line — the rule set validates itself, and
// this listens to it.
const (
	// #1317: Validate_State_Tax now checks expected_state_tax, and the 24
	// CO, MN, MO, NY, OH, UT, VA and WI scenarios that carry one fail it:
	// those tables are placeholders (the top rate on AGI less a deduction),
	// not the state's form. The scenarios are reconciled to the forms; the
	// count comes back as #1200 rebuilds each state. 362 before this check.
	// #1201 adds seven MultiState scenarios (13-19), all clean: 338 + 7.
	// #1330 maps military_retirement_pay and applies each state's 2025
	// subtraction: the IL, CO, GA, ID, KY, NM and two UT military-retirement
	// scenarios come clean, and the six MultiState CO and UT scenarios with
	// them, because CO_Tax now starts from federal taxable income and ut_tax
	// takes Utah's credits: 345 + 14. The #1334 review adds MultiState 20 and
	// 21 (Florida residents with Virginia and Georgia wages and a military
	// pension), both clean: 359 + 2.
	// #1335 puts only the Pub. 915 taxable part of Social Security in AGI and
	// takes the senior deduction after AGI with its 6% phase-out; #1336 works
	// Military_07 from its inputs. Clean: Military_07, OBBBA_11, ID_02,
	// ME_Senior, Retirement_07/08/09. OBBBA_06 now states its lawful AGI and
	// fails it until #1345 takes the tips deduction after AGI: 361 + 7 - 1.
	// #1345 takes the tips and overtime deductions after AGI too (Form 1040
	// line 13b). OBBBA_01, 02 and 04, which stated AGI net of the deductions,
	// are worked again from their inputs and stay clean; OBBBA_06 and 10
	// come clean: 367 + 2.
	scenariosCleanFloor = 369
	scenariosRunFloor   = 525
)

func TestTaxReturnScenarioCoverage(t *testing.T) {
	// Runs under -short too, so CI holds the floor (#1322). The skip that
	// was here dated from when the corpus took 35s at GOMAXPROCS=2 (#1133,
	// #870); on 2026-10-22 it took 0.5s at GOMAXPROCS=2 and at 8.
	cwd, _ := os.Getwd()
	sampleDir := filepath.Join(cwd, "..", "..", "sampleprojects", "TaxReturn")
	xmlDir := filepath.Join(sampleDir, "xml")
	if _, err := os.Stat(xmlDir); err != nil {
		t.Skip("TaxReturn sample not present")
	}

	rs := session.NewRuleSet("TaxReturn")
	if err := rs.LoadFromDirectory(xmlDir); err != nil {
		t.Fatalf("load: %v", err)
	}

	var total, ran, clean int
	root := filepath.Join(sampleDir, "testfiles", "TestScenarios")
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".xml") {
			return nil
		}
		total++
		if runScenarioCleanly(t, rs, xmlDir, p, &ran) {
			clean++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}

	t.Logf("scenarios=%d executed=%d clean=%d", total, ran, clean)

	if ran < scenariosRunFloor {
		t.Errorf("only %d of %d scenarios load and execute, floor is %d — "+
			"a scenario that stopped loading is a regression",
			ran, total, scenariosRunFloor)
	}
	if clean < scenariosCleanFloor {
		t.Errorf("%d scenarios validate cleanly, floor is %d — "+
			"a scenario whose figures stopped agreeing with the rules is a regression. "+
			"If the rules changed on purpose, the scenario's expected values change with them",
			clean, scenariosCleanFloor)
	}
	if clean > scenariosCleanFloor {
		t.Logf("clean count %d is above the floor of %d — raise scenariosCleanFloor to hold the gain",
			clean, scenariosCleanFloor)
	}
}

// runScenarioCleanly executes one scenario and reports whether the rules'
// self-validation stayed quiet.
func runScenarioCleanly(t *testing.T, rs *session.RuleSet, xmlDir, path string, ran *int) bool {
	t.Helper()
	sess, err := rs.NewSession()
	if err != nil {
		return false
	}
	m := mapping.NewMapping(sess)
	mf, err := os.Open(filepath.Join(xmlDir, "TaxReturn_map.xml"))
	if err != nil {
		return false
	}
	defer mf.Close()
	if m.LoadMapping(mf) != nil || m.Initialize() != nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if m.LoadData(f) != nil {
		return false
	}
	*ran++

	state := sess.GetState()
	dt, err := sess.GetEntityFactory().GetDecisionTable(dtrules.GetRName("Compute_Tax_Return"))
	if err != nil || dt == nil {
		return false
	}
	if dt.Execute(state) != nil {
		return false
	}
	return !auditHasFailure(state)
}

// auditHasFailure reports whether the rules wrote a FAIL line about their own
// figures. Validate_Summary compares computed values against the scenario's
// expectations and says so; nothing used to listen (#1000).
func auditHasFailure(state dtrules.State) bool {
	for i := 0; i < state.EntityDepth(); i++ {
		e, _ := state.EntityFetch(i)
		if e == nil || e.GetName().StringValue() != "job" {
			continue
		}
		v, _ := e.Get(dtrules.GetRName("audit_trail"))
		if v == nil {
			continue
		}
		arr, err := v.ArrayValue()
		if err != nil {
			continue
		}
		for _, line := range arr {
			if strings.HasPrefix(strings.TrimSpace(line.StringValue()), "FAIL:") {
				return true
			}
		}
	}
	return false
}

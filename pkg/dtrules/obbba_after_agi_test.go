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
	"math"
	"testing"
)

// TestOBBBADeductionsAfterAGI holds the no-tax-on-tips and no-tax-on-overtime
// deductions to 2025 Schedule 1-A Parts II and III (#1345): they are taken
// after AGI, on Form 1040 line 13b, so AGI (line 11) carries the whole of the
// tips and overtime, and taxable income is AGI less the standard deduction
// and the Schedule 1-A deductions. Every case is under the $150,000
// ($300,000 joint) MAGI threshold, so no phase-out applies.
func TestOBBBADeductionsAfterAGI(t *testing.T) {
	rs, xmlDir := loadTaxReturn(t)
	cases := []struct {
		name                   string
		status                 string
		wages, tips, overtime  float64
		ss                     float64
		tipsDed, otDed, stdDed float64
		taxSS                  float64
	}{
		// 30,000 + 35,000 = 65,000; tips capped at 25,000.
		{name: "single_tips_capped", status: "Single", wages: 30000, tips: 35000,
			tipsDed: 25000, stdDed: 15750},
		// 97,000 + 18,000 = 115,000; overtime under the 25,000 joint cap.
		{name: "mfj_overtime", status: "MFJ", wages: 97000, overtime: 18000,
			otDed: 18000, stdDed: 31500},
		// 76,000 + 22,000 = 98,000; overtime capped at 12,500 single.
		{name: "single_overtime_capped", status: "Single", wages: 76000, overtime: 22000,
			otDed: 12500, stdDed: 15750},
		// 35,000 + 45,000 + 8,000 = 88,000; both deductions.
		{name: "single_tips_and_overtime", status: "Single", wages: 35000, tips: 45000, overtime: 8000,
			tipsDed: 25000, otDed: 8000, stdDed: 15750},
		// Tips count in the Pub. 915 provisional income, because they are in
		// AGI: line 8 = 20,000 + 10,000 + 10,000 = 40,000; line 10 = 15,000;
		// line 12 = 6,000; line 15 = 4,500; line 16 = 5,100; taxable 9,600.
		// Had the tips deduction reduced AGI, line 8 would be 30,000 and
		// taxable benefits 2,500.
		{name: "single_tips_in_provisional_income", status: "Single", wages: 20000, tips: 10000, ss: 20000,
			tipsDed: 10000, stdDed: 15750, taxSS: 9600},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			job := fmt.Sprintf("<job><id>OB</id><tax_year>2025</tax_year><filing_status>%s</filing_status>"+
				"<state>FL</state><taxpayers><taxpayer id=\"1\"><id>1</id><is_primary>true</is_primary>"+
				"<w2_wages>%.2f</w2_wages><tip_income>%.2f</tip_income><overtime_income>%.2f</overtime_income>"+
				"<social_security_income>%.2f</social_security_income><is_senior>false</is_senior>"+
				"</taxpayer></taxpayers></job>", c.status, c.wages, c.tips, c.overtime, c.ss)
			state := runScenarioForStateTaxCheck(t, rs, xmlDir, []byte(job))
			get := func(f string) float64 {
				v, ok := resultDouble(state, f)
				if !ok {
					t.Fatalf("no result.%s", f)
				}
				return v
			}
			check := func(f string, want float64) {
				if got := get(f); math.Abs(got-want) > 0.005 {
					t.Errorf("result.%s = %.2f, want %.2f", f, got, want)
				}
			}
			agi := c.wages + c.tips + c.overtime + c.taxSS
			check("agi", agi)
			check("total_adjustments", 0)
			check("taxable_social_security", c.taxSS)
			check("tips_deduction", c.tipsDed)
			check("overtime_deduction", c.otDed)
			check("total_obbba_deductions", c.tipsDed+c.otDed)
			check("standard_deduction", c.stdDed)
			check("taxable_income", math.Max(agi-c.stdDed-c.tipsDed-c.otDed, 0))
		})
	}
}

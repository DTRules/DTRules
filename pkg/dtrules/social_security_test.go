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
	"strings"
	"testing"
)

// ssReturn builds a minimal 2025 TaxReturn job: wages and military retired
// pay on the taxpayer, and Social Security either on the taxpayer
// (social_security_income) or as an income entity of type social_security.
type ssReturn struct {
	status   string
	wages    float64
	military float64
	ss       float64
	ssEntity bool // benefits as an income entity rather than the taxpayer field
	seniors  int  // taxpayers flagged is_senior (a second taxpayer is added when 2)
}

func (r ssReturn) xml() []byte {
	var b strings.Builder
	b.WriteString("<job><id>SS</id><tax_year>2025</tax_year><filing_status>" + r.status +
		"</filing_status><state>FL</state><taxpayers>")
	b.WriteString(fmt.Sprintf(`<taxpayer id="1"><id>1</id><is_primary>true</is_primary>`+
		`<w2_wages>%.2f</w2_wages><military_retirement_pay>%.2f</military_retirement_pay>`+
		`<is_senior>%t</is_senior>`, r.wages, r.military, r.seniors >= 1))
	if !r.ssEntity {
		b.WriteString(fmt.Sprintf("<social_security_income>%.2f</social_security_income>", r.ss))
	}
	b.WriteString("</taxpayer>")
	if r.seniors == 2 {
		b.WriteString(`<taxpayer id="2"><id>2</id><is_primary>false</is_primary><is_senior>true</is_senior></taxpayer>`)
	}
	b.WriteString("</taxpayers><incomes>")
	if r.ssEntity {
		b.WriteString(fmt.Sprintf(`<income id="1"><id>1</id><taxpayer_id>1</taxpayer_id>`+
			`<type>social_security</type><gross_amount>%.2f</gross_amount></income>`, r.ss))
	}
	b.WriteString("</incomes></job>")
	return []byte(b.String())
}

// TestSocialSecurityTaxablePartOnly holds the federal pass to Form 1040 line
// 6b (#1335): AGI carries the part of the benefits the Pub. 915 Worksheet 1
// makes taxable, never the whole benefit, and benefits stated as an income
// entity of type social_security are treated exactly as the taxpayer field
// (not summed into other income). Each case's figure is worked from the
// worksheet in its comment; none involves a senior, so the senior deduction
// stays out of AGI and taxable income alike.
func TestSocialSecurityTaxablePartOnly(t *testing.T) {
	rs, xmlDir := loadTaxReturn(t)
	cases := []struct {
		name               string
		r                  ssReturn
		provisional, taxSS float64
	}{
		// #1335's example. Line 8 = 30,000 + 10,000 = 40,000; line 10 = 15,000;
		// line 12 = 6,000; line 15 = min(10,000, 4,500) = 4,500; line 16 = 5,100;
		// line 17 = 9,600; line 18 = 17,000. AGI 30,000 + 9,600 = 39,600.
		{"single_issue_example", ssReturn{status: "Single", military: 30000, ss: 20000}, 40000, 9600},
		// Line 8 = 10,000 + 6,000 = 16,000, under the $25,000 base: nothing taxable.
		{"single_below_base", ssReturn{status: "Single", wages: 10000, ss: 12000}, 16000, 0},
		// Line 8 = 30,000; line 10 = 5,000; line 12 = 0; line 15 = min(10,000, 2,500).
		{"single_first_tier", ssReturn{status: "Single", wages: 20000, ss: 20000}, 30000, 2500},
		// Line 8 = 45,000; line 10 = 13,000; line 13 = 12,000; line 15 = 6,000;
		// line 12 = 1,000, line 16 = 850; line 17 = 6,850 under the 25,500 cap.
		{"mfj_second_tier", ssReturn{status: "MFJ", wages: 30000, ss: 30000}, 45000, 6850},
		// Line 8 = 115,000; line 17 = 6,000 + 85% x 71,000 = 66,350; capped at
		// 85% of the benefits, 25,500.
		{"mfj_capped_at_85_percent", ssReturn{status: "MFJ", wages: 100000, ss: 30000}, 115000, 25500},
	}
	for _, c := range cases {
		for _, entity := range []bool{false, true} {
			r := c.r
			r.ssEntity = entity
			name := c.name + "/taxpayer_field"
			if entity {
				name = c.name + "/income_entity"
			}
			t.Run(name, func(t *testing.T) {
				state := runScenarioForStateTaxCheck(t, rs, xmlDir, r.xml())
				want := map[string]float64{
					"total_social_security":   r.ss,
					"provisional_income":      c.provisional,
					"taxable_social_security": c.taxSS,
					"agi":                     r.wages + r.military + c.taxSS,
					"total_other_income":      0,
					"senior_deduction":        0,
				}
				for field, w := range want {
					got, ok := resultDouble(state, field)
					if !ok {
						t.Fatalf("no result.%s", field)
					}
					if math.Abs(got-w) > 0.005 {
						t.Errorf("result.%s = %.2f, want %.2f", field, got, w)
					}
				}
			})
		}
	}
}

// TestSeniorDeductionAfterAGI holds the OBBBA senior deduction to 2025
// Schedule 1-A Part V (#1335): $6,000 per taxpayer 65 or older, each reduced
// by 6% of MAGI over $75,000 ($150,000 joint), none on a separate return, and
// taken on Form 1040 line 13b after AGI. AGI is never reduced by it.
func TestSeniorDeductionAfterAGI(t *testing.T) {
	rs, xmlDir := loadTaxReturn(t)
	cases := []struct {
		name          string
		r             ssReturn
		senior, stdDd float64
	}{
		// 6,000 - 6% x (100,000 - 75,000) = 4,500. Standard 15,750 + 2,000.
		{"single_partly_phased_out", ssReturn{status: "Single", wages: 100000, seniors: 1}, 4500, 17750},
		// 6% x 100,000 = 6,000: nothing left.
		{"single_fully_phased_out", ssReturn{status: "Single", wages: 175000, seniors: 1}, 0, 17750},
		// Under the threshold: the whole 6,000.
		{"single_under_threshold", ssReturn{status: "Single", wages: 50000, seniors: 1}, 6000, 17750},
		// Each 6,000 less 6% x 10,000 = 5,400; two seniors. Standard 31,500 + 2 x 1,600.
		{"mfj_two_seniors_phased", ssReturn{status: "MFJ", wages: 160000, seniors: 2}, 10800, 34700},
		// A married taxpayer must file jointly to take it.
		{"mfs_none", ssReturn{status: "MFS", wages: 50000, seniors: 1}, 0, -1},
		// The MAGI includes taxable Social Security: 70,000 wages + 85% x 20,000
		// (line 8 = 80,000, line 17 = 4,500 + 85% x 46,000 = 43,600, capped at
		// 17,000) = 87,000; 6,000 - 6% x 12,000 = 5,280.
		{"single_magi_includes_taxable_ss", ssReturn{status: "Single", wages: 70000, ss: 20000, seniors: 1}, 5280, 17750},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := runScenarioForStateTaxCheck(t, rs, xmlDir, c.r.xml())
			get := func(f string) float64 {
				v, ok := resultDouble(state, f)
				if !ok {
					t.Fatalf("no result.%s", f)
				}
				return v
			}
			senior, agi, taxSS := get("senior_deduction"), get("agi"), get("taxable_social_security")
			if math.Abs(senior-c.senior) > 0.005 {
				t.Errorf("senior_deduction = %.2f, want %.2f", senior, c.senior)
			}
			if want := c.r.wages + c.r.military + taxSS; math.Abs(agi-want) > 0.005 {
				t.Errorf("agi = %.2f, want %.2f: the senior deduction must not reduce AGI", agi, want)
			}
			if c.stdDd < 0 {
				return
			}
			if std := get("standard_deduction"); math.Abs(std-c.stdDd) > 0.005 {
				t.Fatalf("standard_deduction = %.2f, want %.2f", std, c.stdDd)
			}
			want := math.Max(agi-c.stdDd-c.senior, 0)
			if ti := get("taxable_income"); math.Abs(ti-want) > 0.005 {
				t.Errorf("taxable_income = %.2f, want %.2f (AGI less the standard and senior deductions)", ti, want)
			}
		})
	}
}

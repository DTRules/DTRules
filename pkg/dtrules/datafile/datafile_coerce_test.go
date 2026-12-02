// Copyright 2024 Paul Snow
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

package datafile

import (
	"strings"
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules"
	"github.com/DTRules/DTRules/pkg/dtrules/entity"
	"github.com/DTRules/DTRules/pkg/dtrules/session"
)

// A payment entity whose fixed field has a non-zero default, so a dropped
// value is visible as the default rather than as a plausible zero (#1337).
const coerceEDD = `<?xml version="1.0" encoding="UTF-8"?>
<entity_data_dictionary version="2">
  <entity name="payment" access="rw">
    <field name="amount" type="fixed" access="rw" default_value="7.5fp"></field>
    <field name="count" type="integer" access="rw" default_value="3"></field>
    <field name="due" type="date" access="rw"></field>
    <field name="memo" type="string" access="rw" default_value="none"></field>
  </entity>
</entity_data_dictionary>`

func coerceRS(t *testing.T) *session.RuleSet {
	t.Helper()
	rs := session.NewRuleSet("datafile-coerce-test")
	if err := rs.LoadEDD(strings.NewReader(coerceEDD)); err != nil {
		t.Fatalf("LoadEDD: %v", err)
	}
	return rs
}

func loadPayment(t *testing.T, body string) (*entity.REntity, error) {
	t.Helper()
	rs := coerceRS(t)
	doc := `<?xml version="1.0"?><dtrules-data><payment>` + body + `</payment></dtrules-data>`
	err := Read(strings.NewReader(doc), func(n string) *entity.REntity { return ref(rs, n) }, nil, Authoritative)
	return ref(rs, "payment"), err
}

func field(t *testing.T, e *entity.REntity, name string) dtrules.Object {
	t.Helper()
	v, err := e.Get(dtrules.GetRName(name))
	if err != nil {
		t.Fatalf("Get %s: %v", name, err)
	}
	return v
}

func TestDatafile_FixedValueLoads(t *testing.T) {
	p, err := loadPayment(t, `<amount>1500.25</amount>`)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	v := field(t, p, "amount")
	f, ok := v.(*dtrules.RFixed)
	if !ok {
		t.Fatalf("amount is %T, want *RFixed", v)
	}
	want, _ := dtrules.GetRFixedFromString("1500.25")
	if c, _ := f.Compare(want); c != 0 {
		t.Errorf("amount = %s, want 1500.25 (default 7.5 means the value was dropped)", f.StringValue())
	}
}

func TestDatafile_FixedForms(t *testing.T) {
	for _, in := range []string{"1500.25fp", "1500.250000000", "+1500.25", " 1500.25 "} {
		p, err := loadPayment(t, `<amount>`+in+`</amount>`)
		if err != nil {
			t.Errorf("%q: Read: %v", in, err)
			continue
		}
		if got := field(t, p, "amount").StringValue(); !strings.HasPrefix(got, "1500.25") {
			t.Errorf("%q: amount = %s, want 1500.25", in, got)
		}
	}
}

func TestDatafile_UncoercibleValueFailsLoad(t *testing.T) {
	cases := []struct{ name, body, field string }{
		{"fixed not a number", `<amount>12abc</amount>`, "payment.amount"},
		{"fixed off the 10^-8 grid", `<amount>0.000000001</amount>`, "payment.amount"},
		{"integer not a number", `<count>three</count>`, "payment.count"},
		{"date not a date", `<due>next tuesday</due>`, "payment.due"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadPayment(t, c.body)
			if err == nil {
				t.Fatal("load succeeded; want it to fail rather than keep the default")
			}
			if !strings.Contains(err.Error(), c.field) {
				t.Errorf("error %q does not name %s", err, c.field)
			}
		})
	}
}

func TestDatafile_EmptyElementKeepsDefault(t *testing.T) {
	p, err := loadPayment(t, `<amount></amount><count/><memo></memo>`)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := field(t, p, "amount").StringValue(); !strings.HasPrefix(got, "7.5") {
		t.Errorf("amount = %s, want the 7.5 default", got)
	}
	if got := field(t, p, "count").StringValue(); got != "3" {
		t.Errorf("count = %s, want the 3 default", got)
	}
	// A string field's empty element is a value: the empty string.
	if got := field(t, p, "memo").StringValue(); got != "" {
		t.Errorf("memo = %q, want empty", got)
	}
}

// Write then Read must give back what was written, fixed and date included.
func TestDatafile_FixedAndDateRoundTrip(t *testing.T) {
	src := coerceRS(t)
	p := ref(src, "payment")
	amt, _ := dtrules.GetRFixedFromString("1500.25")
	if err := p.Put(dtrules.GetRName("amount"), amt); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"2025-04-15", "2025-04-15T13:45:00Z"} {
		p2, err := loadPayment(t, `<due>`+d+`</due>`)
		if err != nil {
			t.Fatalf("Read due=%s: %v", d, err)
		}
		if err := p.Put(dtrules.GetRName("due"), field(t, p2, "due")); err != nil {
			t.Fatal(err)
		}
		var buf strings.Builder
		if err := Write(&buf, []*entity.REntity{p}); err != nil {
			t.Fatalf("Write: %v", err)
		}
		dst := coerceRS(t)
		if err := Read(strings.NewReader(buf.String()), func(n string) *entity.REntity { return ref(dst, n) }, nil, Authoritative); err != nil {
			t.Fatalf("Read back: %v\n%s", err, buf.String())
		}
		dp := ref(dst, "payment")
		if got, want := field(t, dp, "amount").StringValue(), amt.StringValue(); got != want {
			t.Errorf("amount round-trip = %s, want %s", got, want)
		}
		if got := field(t, dp, "due").StringValue(); got != d {
			t.Errorf("due round-trip = %s, want %s", got, d)
		}
	}
}

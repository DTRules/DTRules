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

package el

import "testing"

// The postfix null tests bind tighter than `and`, `or` and `not` (#1338).
//
// `bexpr ISNULL` was listed after `bexpr OR bexpr` in EL.g4, and in ANTLR's
// left-recursion rewrite a later alternative is a lower precedence level. So
// `a is null or b is null` parsed as `(a is null or b) is null`: the second
// `isnull` was applied to the result of the `or`, and a missing-fact guard
// failed open when the first value was null. With parentheses it was right,
// which is what each unparenthesised case here is compared against.
func TestNullTestsBindTighterThanAndOrNot(t *testing.T) {
	cases := []struct{ src, want string }{
		// or
		{"m.a is null or m.b is null",
			"m.a isnull { pop m.b isnull } over not if"},
		{"(m.a is null) or (m.b is null)",
			"m.a isnull { pop m.b isnull } over not if"},
		{"m.a is not null or m.b is not null",
			"m.a isnull not { pop m.b isnull not } over not if"},
		{"(m.a is not null) or (m.b is not null)",
			"m.a isnull not { pop m.b isnull not } over not if"},
		{"m.a is null or m.b is not null",
			"m.a isnull { pop m.b isnull not } over not if"},

		// and
		{"m.a is null and m.b is null",
			"m.a isnull { pop m.b isnull } over if"},
		{"(m.a is null) and (m.b is null)",
			"m.a isnull { pop m.b isnull } over if"},
		{"m.a is not null and m.b is not null",
			"m.a isnull not { pop m.b isnull not } over if"},
		{"(m.a is not null) and (m.b is not null)",
			"m.a isnull not { pop m.b isnull not } over if"},

		// chains of three and four, left-associative
		{"m.a is null or m.b is null or m.c is null",
			"m.a isnull { pop m.b isnull } over not if { pop m.c isnull } over not if"},
		{"(m.a is null) or (m.b is null) or (m.c is null)",
			"m.a isnull { pop m.b isnull } over not if { pop m.c isnull } over not if"},
		{"m.a is null or m.b is null or m.c is null or m.d is null",
			"m.a isnull { pop m.b isnull } over not if { pop m.c isnull } over not if { pop m.d isnull } over not if"},
		{"(m.a is null) or (m.b is null) or (m.c is null) or (m.d is null)",
			"m.a isnull { pop m.b isnull } over not if { pop m.c isnull } over not if { pop m.d isnull } over not if"},
		{"m.a is not null and m.b is not null and m.c is not null and m.d is not null",
			"m.a isnull not { pop m.b isnull not } over if { pop m.c isnull not } over if { pop m.d isnull not } over if"},

		// mixed: and still binds tighter than or
		{"m.a is null and m.b is null or m.c is null",
			"m.a isnull { pop m.b isnull } over if { pop m.c isnull } over not if"},
		{"m.a is null or m.b is null and m.c is null",
			"m.a isnull { pop m.b isnull { pop m.c isnull } over if } over not if"},
		{"m.a is not null and m.b is null or m.c is not null and m.d is null",
			"m.a isnull not { pop m.b isnull } over if { pop m.c isnull not { pop m.d isnull } over if } over not if"},

		// not applies to the null test, not to the value
		{"not m.a is null", "m.a isnull not"},
		{"not (m.a is null)", "m.a isnull not"},
	}
	for _, typ := range []string{"", "integer", "double", "string", "date", "entity"} {
		syms := map[string]string{}
		if typ != "" {
			for _, n := range []string{"m.a", "m.b", "m.c", "m.d"} {
				syms[n] = typ
			}
		}
		for _, tc := range cases {
			c := NewCompiler()
			c.SetSymbols(syms)
			got, err := c.CompileCondition(tc.src)
			if err != nil {
				t.Errorf("[%s] %s: %v", typ, tc.src, err)
				continue
			}
			if got != tc.want {
				t.Errorf("[%s] %s\n  got  %s\n  want %s", typ, tc.src, got, tc.want)
			}
		}
	}
}

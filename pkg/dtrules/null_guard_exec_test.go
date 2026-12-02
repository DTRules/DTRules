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
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules"
	"github.com/DTRules/DTRules/pkg/dtrules/compiler/el"
	"github.com/DTRules/DTRules/pkg/dtrules/entity"
	"github.com/DTRules/DTRules/pkg/dtrules/interpreter"
	"github.com/DTRules/DTRules/pkg/dtrules/session"
)

// TestMissingFactGuardFiresWhenFirstOperandIsNull (#1338): the natural
// missing-fact guard `a is null or b is null`, written without parentheses,
// is true when a is null. It compiled to `a isnull { pop b } over not if
// isnull`, which applied the second null test to the `or`'s result: with a
// null, the `or` yielded true and `true isnull` is false, so the guard failed
// open. The EL is compiled and executed against an entity.
func TestMissingFactGuardFiresWhenFirstOperandIsNull(t *testing.T) {
	rs := session.NewRuleSet("nullguard")
	sess, err := rs.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	ef := sess.GetEntityFactory().(*entity.Factory)

	msgName := dtrules.GetRName("msg")
	ref, err := ef.FindCreateRefEntity(true, msgName)
	if err != nil {
		t.Fatal(err)
	}
	ref.AddAttribute(dtrules.GetRName("amount"), "", dtrules.GetRNull(), true, true, dtrules.TypeInteger, "", "", "", "")
	ref.AddAttribute(dtrules.GetRName("signer"), "", dtrules.GetRNull(), true, true, dtrules.TypeString, "", "", "", "")
	msg, err := ef.CreateEntity(sess, msgName)
	if err != nil {
		t.Fatal(err)
	}

	state := sess.GetState().(*interpreter.DTState)
	elc := el.NewCompiler()
	elc.SetSymbols(map[string]string{"msg.amount": "integer", "msg.signer": "string"})

	condition := func(src string) bool {
		t.Helper()
		pf, err := elc.CompileCondition(src)
		if err != nil {
			t.Fatalf("%q compile: %v", src, err)
		}
		obj, err := sess.Compile(pf)
		if err != nil {
			t.Fatalf("assemble %q: %v", pf, err)
		}
		state.EntityPush(msg)
		defer state.EntityPop()
		if err := obj.Execute(state); err != nil {
			t.Fatalf("execute %q (%s): %v", src, pf, err)
		}
		v, err := state.DataPop()
		if err != nil {
			t.Fatalf("%q left nothing on the data stack: %v", src, err)
		}
		got, err := v.BooleanValue()
		if err != nil {
			t.Fatalf("%q (%s) left %v, not a boolean: %v", src, pf, v, err)
		}
		return got
	}

	guards := []string{
		"msg.amount is null or msg.signer is null",
		"(msg.amount is null) or (msg.signer is null)",
	}
	set := func(name string, v dtrules.Object) {
		if err := msg.Put(dtrules.GetRName(name), v); err != nil {
			t.Fatal(err)
		}
	}

	// amount absent, signer present: the guard must fire.
	set("amount", dtrules.GetRNull())
	set("signer", dtrules.NewRString("alice"))
	for _, g := range guards {
		if !condition(g) {
			t.Errorf("amount null, signer set: %s -> false, want true", g)
		}
	}
	if condition("msg.amount is not null and msg.signer is not null") {
		t.Errorf("amount null: `msg.amount is not null and msg.signer is not null` -> true, want false")
	}

	// both present: the guard must not fire.
	set("amount", dtrules.GetRIntegerValue(10))
	for _, g := range guards {
		if condition(g) {
			t.Errorf("both set: %s -> true, want false", g)
		}
	}
	if !condition("msg.amount is not null and msg.signer is not null") {
		t.Errorf("both set: `msg.amount is not null and msg.signer is not null` -> false, want true")
	}
}

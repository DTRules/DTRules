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

package operators_test

import (
	"math/rand"
	"slices"
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules"
	"github.com/DTRules/DTRules/pkg/dtrules/interpreter"
	"github.com/DTRules/DTRules/pkg/dtrules/operators"
	"github.com/DTRules/DTRules/pkg/dtrules/session"
)

// randomizeOrder runs `randomize` on the integers 0..n-1 in a fresh session
// whose state is seeded with seed, and returns the resulting order.
func randomizeOrder(t *testing.T, seed int64, n int) []int {
	t.Helper()
	sess, err := session.NewRuleSet("randomizetest").NewSession()
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	state := sess.GetState().(*interpreter.DTState)
	state.Seed = seed
	state.Rand = rand.New(rand.NewSource(seed))

	arr, err := dtrules.NewArray(sess, true, false)
	if err != nil {
		t.Fatalf("NewArray: %v", err)
	}
	for i := 0; i < n; i++ {
		arr.Add(dtrules.GetRIntegerValueFromInt(i))
	}
	if err := state.DataPush(arr); err != nil {
		t.Fatalf("DataPush: %v", err)
	}
	op, ok := operators.Get(dtrules.GetRName("randomize"))
	if !ok {
		t.Fatal("randomize operator not registered")
	}
	if err := op.Execute(state); err != nil {
		t.Fatalf("randomize: %v", err)
	}

	order := make([]int, 0, n)
	for _, e := range arr.GetIterator() {
		v, err := e.IntValue()
		if err != nil {
			t.Fatalf("IntValue: %v", err)
		}
		order = append(order, v)
	}
	return order
}

// TestRandomizeUsesSessionSeed: `randomize` draws from the state's seeded
// generator, so the same seed gives the same order and a different seed a
// different one (#1341).
func TestRandomizeUsesSessionSeed(t *testing.T) {
	const n = 50
	a := randomizeOrder(t, 42, n)
	b := randomizeOrder(t, 42, n)
	if !slices.Equal(a, b) {
		t.Fatalf("same seed gave different orders:\n%v\n%v", a, b)
	}
	c := randomizeOrder(t, 43, n)
	if slices.Equal(a, c) {
		t.Fatalf("different seeds gave the same order: %v", a)
	}

	sorted := slices.Clone(a)
	slices.Sort(sorted)
	for i, v := range sorted {
		if v != i {
			t.Fatalf("randomize lost or duplicated elements: %v", a)
		}
	}
}

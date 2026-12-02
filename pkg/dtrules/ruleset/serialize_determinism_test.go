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

package ruleset

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules"
)

// TestSerializeIsDeterministic: serialising the same ruleset repeatedly
// gives the same bytes, so a hash of the output identifies the ruleset
// (#1343). With tables and metadata written in map order, 20 runs over 16
// keys each differ almost surely.
func TestSerializeIsDeterministic(t *testing.T) {
	rs := NewCompiledRuleSet("determinism")
	rs.Version = "1.0"
	for i := 0; i < 16; i++ {
		table := NewCompiledTable(fmt.Sprintf("Table_%02d", i), TableTypeBalanced)
		bc := dtrules.NewBytecodeChunk()
		bc.EmitPushConstant(dtrules.NewValueInteger(int64(i)))
		table.Actions = append(table.Actions, bc)
		rs.AddTable(table)
		rs.Metadata[fmt.Sprintf("key_%02d", i)] = fmt.Sprintf("value_%02d", i)
	}

	var first bytes.Buffer
	if err := rs.Serialize(&first); err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	for run := 1; run < 20; run++ {
		var buf bytes.Buffer
		if err := rs.Serialize(&buf); err != nil {
			t.Fatalf("Serialize run %d: %v", run, err)
		}
		if !bytes.Equal(first.Bytes(), buf.Bytes()) {
			t.Fatalf("run %d serialised different bytes from run 0", run)
		}
	}

	// The deterministic output still round-trips.
	back, err := Deserialize(bytes.NewReader(first.Bytes()))
	if err != nil {
		t.Fatalf("Deserialize: %v", err)
	}
	if !slices.Equal(back.TableNames(), rs.TableNames()) {
		t.Fatalf("tables after round trip = %v, want %v", back.TableNames(), rs.TableNames())
	}
	if len(back.Metadata) != len(rs.Metadata) {
		t.Fatalf("metadata after round trip has %d keys, want %d", len(back.Metadata), len(rs.Metadata))
	}
}

// TestTableNamesSorted: TableNames lists the tables in name order.
func TestTableNamesSorted(t *testing.T) {
	rs := NewCompiledRuleSet("names")
	for _, n := range []string{"Zeta", "Alpha", "Mid"} {
		rs.AddTable(NewCompiledTable(n, TableTypeBalanced))
	}
	if got, want := rs.TableNames(), []string{"Alpha", "Mid", "Zeta"}; !slices.Equal(got, want) {
		t.Fatalf("TableNames = %v, want %v", got, want)
	}
}

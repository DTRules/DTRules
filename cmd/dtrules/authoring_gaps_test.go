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

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/DTRules/DTRules/pkg/dtrules/authoring"
)

// TestEDDSchemaEnumeratesEveryFieldType: the schema `dtrules edd schema`
// emits must list every type the authoring API accepts. It omitted `fixed`,
// so an agent that trusted the schema could not declare a fixed-point fact
// the API would have taken (#1344).
func TestEDDSchemaEnumeratesEveryFieldType(t *testing.T) {
	var schema struct {
		Properties struct {
			Entities struct {
				Items struct {
					Properties struct {
						Fields struct {
							Items struct {
								Properties struct {
									Type struct {
										Enum []string `json:"enum"`
									} `json:"type"`
								} `json:"properties"`
							} `json:"items"`
						} `json:"fields"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"entities"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(eddSchemaJSON), &schema); err != nil {
		t.Fatalf("edd schema is not JSON: %v", err)
	}
	got := append([]string(nil), schema.Properties.Entities.Items.Properties.Fields.Items.Properties.Type.Enum...)
	sort.Strings(got)
	want := authoring.FieldTypes()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("edd schema field type enum = %v, authoring API accepts %v", got, want)
	}
}

// newScratchProject is an empty project with one EDD entity, authored
// through `edd put` so that its workbook exists and verify starts clean.
func newScratchProject(t *testing.T) string {
	t.Helper()
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "xml"), 0o755); err != nil {
		t.Fatal(err)
	}
	const edd = `{"entities":[{"name":"claim","fields":[
	  {"name":"amount","type":"fixed","default":"1.50"},
	  {"name":"note","type":"string","default":"hi"}]}]}`
	if _, stderr, exit := runEDDCmd(t, project, []string{"put"}, edd); exit != 0 {
		t.Fatalf("edd put failed (%d): %s", exit, stderr)
	}
	return project
}

func fieldDefault(t *testing.T, project, name string) (string, bool) {
	t.Helper()
	stdout, stderr, exit := runEDDCmd(t, project, []string{"get"}, "")
	if exit != 0 {
		t.Fatalf("edd get failed (%d): %s", exit, stderr)
	}
	var got EDDJSON
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	for _, ent := range got.Entities {
		for _, f := range ent.Fields {
			if strings.EqualFold(f.Name, name) {
				return f.Default, true
			}
		}
	}
	return "", false
}

// TestEDDPatchNullDefaultClearsIt: update-field with "default": null removes
// the default, in the XML and the workbook in one operation, so a fact nobody
// supplies loads as null. Leaving "default" out, or sending "", still keeps
// it. Before #1344 null decoded as "" and the patch reported success while
// changing nothing.
func TestEDDPatchNullDefaultClearsIt(t *testing.T) {
	project := newScratchProject(t)

	for _, keep := range []string{
		`{"op":"update-field","entity":"claim","field":{"name":"amount","comment":"kept"}}`,
		`{"op":"update-field","entity":"claim","field":{"name":"amount","default":""}}`,
	} {
		if _, stderr, exit := runEDDCmd(t, project, []string{"patch"}, keep); exit != 0 {
			t.Fatalf("edd patch failed (%d): %s", exit, stderr)
		}
		if d, _ := fieldDefault(t, project, "amount"); d != "1.50" {
			t.Fatalf("%s changed the default to %q; it must keep 1.50", keep, d)
		}
	}

	clear := `{"op":"update-field","entity":"claim","field":{"name":"amount","default":null}}`
	if _, stderr, exit := runEDDCmd(t, project, []string{"patch"}, clear); exit != 0 {
		t.Fatalf("edd patch failed (%d): %s", exit, stderr)
	}
	if d, ok := fieldDefault(t, project, "amount"); !ok || d != "" {
		t.Errorf("after default:null, amount default = %q (found %v), want none", d, ok)
	}
	if d, _ := fieldDefault(t, project, "note"); d != "hi" {
		t.Errorf("clearing amount's default disturbed note's: %q", d)
	}
	data, err := os.ReadFile(filepath.Join(project, "xml", "project_edd.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "1.50") {
		t.Errorf("the EDD XML still carries the cleared default:\n%s", data)
	}

	// verify rebuilds the XML from the workbook: it passes only if the
	// workbook lost the default too.
	var code int
	stderr := captureStderr(t, func() { code = NewCLI().runVerify([]string{project}) })
	if code != 0 {
		t.Errorf("verify failed after clearing a default (exit %d):\n%s", code, stderr)
	}
}

// TestVerifyNamesTheRuleAHandWrittenMappingBreaks: a mapping written by hand
// is refused by verify by design -- rule XML is generated -- but the refusal
// must say which rule it breaks and how to mend it (#1344). With no workbook
// behind it the provenance check says so; with one, a hand-reformatted file
// that means the same thing fails the build check, which said only "content
// differs from build output".
func TestVerifyNamesTheRuleAHandWrittenMappingBreaks(t *testing.T) {
	project := newScratchProject(t)
	var so, se bytes.Buffer
	ctx := &tableCmdCtx{
		stdin:       strings.NewReader(`{"entities":[{"name":"claim","number":"1"}],"initialization":["claim"],"attributes":[{"tag":"amount","enclosure":"claim","type":"fixed"}]}`),
		stdout:      &so,
		stderr:      &se,
		projectPath: project,
	}
	if exit := ctx.mapPut("claims_map.xml"); exit != 0 {
		t.Fatalf("map put failed (%d): %s", exit, se.String())
	}

	// The same mapping, as a person would type it.
	const handWritten = `<?xml version="1.0" encoding="UTF-8"?>
<mapping>
  <XMLtoEDD>
    <map>
      <setattribute tag="amount" RAttribute="amount" enclosure="claim" type="fixed"/>
    </map>
    <entities>
      <entity name="claim" number="1"/>
    </entities>
    <initialization>
      <initialentity entity="claim" epush="true"/>
    </initialization>
  </XMLtoEDD>
</mapping>
`
	if err := os.WriteFile(filepath.Join(project, "xml", "claims_map.xml"), []byte(handWritten), 0o644); err != nil {
		t.Fatal(err)
	}
	var code int
	stderr := captureStderr(t, func() { code = NewCLI().runVerify([]string{project}) })
	if code == 0 {
		t.Fatalf("verify accepted a hand-written mapping")
	}
	for _, want := range []string{"claims_map.xml", "generated from its workbook", "dtrules build", "`map`"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("verify's refusal does not say %q:\n%s", want, stderr)
		}
	}

	// No workbook at all: the provenance check names the fix.
	if err := os.Remove(filepath.Join(project, "excel", "claims_map.xlsx")); err != nil {
		t.Fatal(err)
	}
	stderr = captureStderr(t, func() { code = NewCLI().runVerify([]string{project}) })
	if code == 0 {
		t.Fatalf("verify accepted a mapping no workbook produces")
	}
	for _, want := range []string{"[provenance]", "claims_map.xml", "no workbook produces this file", "`map`"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("verify's refusal does not say %q:\n%s", want, stderr)
		}
	}
}

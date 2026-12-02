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

package main

// Patch ops are a flat discriminated union keyed on "op". Each op carries
// the arguments it needs as optional siblings; fields for other ops stay at
// their zero value. This keeps the JSON shape trivial for AI callers and
// cheap to unmarshal.

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DTRules/DTRules/pkg/dtrules/authoring"
)

// tablePatch is the wire shape for `dtrules table patch`.
type tablePatch struct {
	Op string `json:"op"`

	// shared
	Column          int    `json:"column,omitempty"`
	ConditionNumber int    `json:"condition_number,omitempty"`
	ActionNumber    int    `json:"action_number,omitempty"`
	Index           int    `json:"index,omitempty"` // 1-based, like action_number (#1297)
	Value           string `json:"value,omitempty"`
	On              bool   `json:"on,omitempty"`
	Name            string `json:"name,omitempty"`
	Number          int    `json:"number,omitempty"`
	Policy          string `json:"policy,omitempty"`
	// DSL and Comment are pointers so a patch can tell "omitted" from
	// "explicitly empty". update-* ops keep the existing value when the field
	// is omitted -- that is what patch means -- and blank it only when the
	// caller writes "dsl": "" in so many words. A mis-shaped payload used to
	// decode every top-level field as its zero value and half-apply an empty
	// row while reporting `patched` (#1144).
	DSL         *string `json:"dsl,omitempty"`
	Comment     *string `json:"comment,omitempty"`
	Description string  `json:"description,omitempty"`
	File        string  `json:"file,omitempty"`
	Range       string  `json:"range,omitempty"`
	Reason      string  `json:"reason,omitempty"`

	// column ops
	Conditions map[string]string `json:"conditions,omitempty"`
	Actions    []int             `json:"actions,omitempty"`

	// add/update-condition whole-row
	Columns map[string]string `json:"columns,omitempty"` // for condition
	// add/update-action whole-row
	ActionColumns map[string]bool `json:"action_columns,omitempty"`
}

// strOr returns the patch field when present, otherwise the existing value.
func strOr(p *string, existing string) string {
	if p != nil {
		return *p
	}
	return existing
}

// slotIndex converts the 1-based `index` of the patch API into the slice
// index the authoring methods take. It is 1-based for the same reason
// `action_number` and `condition_number` are: one numbering for the whole
// payload (#1297). Zero is refused rather than silently meaning the first
// slot, because `index` is `omitempty` — a payload that forgot the field and
// one that asked for slot 0 arrive identically, and the old 0-based reading
// turned a 1-based caller into a silent overwrite of the *next* row.
func slotIndex(index int, op string) (int, error) {
	if index < 1 {
		return 0, fmt.Errorf("%s requires index (1-based: the first initial action or context is 1, not 0)", op)
	}
	return index - 1, nil
}

// reqStr returns the field or an error naming the op that requires it.
func reqStr(p *string, op string) (string, error) {
	if p == nil {
		return "", fmt.Errorf("%s requires \"dsl\"", op)
	}
	return *p, nil
}

func (p *tablePatch) hint() string {
	return "see `dtrules table schema --patch` for the argument shape of each op"
}

// apply runs the requested patch op against t (proj is needed for the
// project-scoped ops set-file and set-range).
func (p *tablePatch) apply(proj *authoring.Project, t *authoring.Table) error {
	switch p.Op {
	case "set-file":
		if p.File == "" {
			return fmt.Errorf("set-file requires \"file\"")
		}
		if strings.TrimSpace(p.Reason) == "" {
			return fmt.Errorf("set-file requires \"reason\"")
		}
		if err := ensureFile(proj, p.File, p.Range, p.Reason); err != nil {
			return err
		}
		return proj.MoveTable(t.Name, p.File, p.Reason)

	case "set-range":
		file := p.File
		if file == "" {
			file = proj.FileOf(t.Name)
		}
		lo, hi, err := parseRange(p.Range)
		if err != nil {
			return err
		}
		return proj.SetFileRange(file, lo, hi, p.Reason)

	case "set-name":
		if p.Name == "" {
			return fmt.Errorf("set-name requires a non-empty \"name\"")
		}
		// Through the project, not the view: a bare `t.Name = ...` mutates a
		// throwaway view and never reaches the XML — set-name used to be a
		// silent no-op that reported "patched".
		if err := proj.RenameTable(t.Name, p.Name); err != nil {
			return err
		}
		t.Name = p.Name
		return nil

	case "set-policy":
		t.Policy = p.Policy
		return nil

	case "set-number":
		if p.Number < 1 {
			return fmt.Errorf("set-number requires \"number\" >= 1")
		}
		return t.SetNumber(p.Number)

	case "set-condition-cell":
		return setConditionCell(t, p.ConditionNumber, p.Column, p.Value)

	case "set-action-cell":
		return setActionCell(t, p.ActionNumber, p.Column, p.On)

	case "add-column":
		conds, err := stringMapToIntString(p.Conditions)
		if err != nil {
			return err
		}
		// Reported back: the new column is not always the last one (#1221).
		col, err := t.InsertColumn(conds, p.Actions)
		p.Column = col
		return err

	case "update-column":
		if p.Column < 1 {
			return fmt.Errorf("update-column requires column >= 1")
		}
		conds, err := stringMapToIntString(p.Conditions)
		if err != nil {
			return err
		}
		return t.UpdateColumn(p.Column, conds, p.Actions)

	case "delete-column":
		if p.Column < 1 {
			return fmt.Errorf("delete-column requires column >= 1")
		}
		return t.DeleteColumn(p.Column)

	case "add-condition":
		cols, err := stringMapToIntString(p.Columns)
		if err != nil {
			return err
		}
		dsl, err := reqStr(p.DSL, "add-condition")
		if err != nil {
			return err
		}
		return t.AddCondition(authoring.Condition{
			Number:  p.ConditionNumber,
			Comment: strOr(p.Comment, ""),
			DSL:     dsl,
			Columns: cols,
		})

	case "update-condition":
		if p.ConditionNumber == 0 {
			return fmt.Errorf("update-condition requires condition_number")
		}
		existing, err := findCondition(t, p.ConditionNumber)
		if err != nil {
			return err
		}
		// Patch semantics: omitted fields keep their values. A mis-shaped
		// payload used to zero every field and report `patched` (#1144).
		cols := existing.Columns
		if p.Columns != nil {
			if cols, err = stringMapToIntString(p.Columns); err != nil {
				return err
			}
		}
		return t.UpdateCondition(p.ConditionNumber, authoring.Condition{
			Comment: strOr(p.Comment, existing.Comment),
			DSL:     strOr(p.DSL, existing.DSL),
			Columns: cols,
		})

	case "update-condition-dsl":
		if p.ConditionNumber == 0 {
			return fmt.Errorf("update-condition-dsl requires condition_number")
		}
		existing, err := findCondition(t, p.ConditionNumber)
		if err != nil {
			return err
		}
		dsl, err := reqStr(p.DSL, "update-condition-dsl")
		if err != nil {
			return err
		}
		return t.UpdateCondition(p.ConditionNumber, authoring.Condition{
			Comment: existing.Comment,
			DSL:     dsl,
			Columns: existing.Columns,
		})

	case "delete-condition":
		if p.ConditionNumber == 0 {
			return fmt.Errorf("delete-condition requires condition_number")
		}
		return t.DeleteCondition(p.ConditionNumber)

	case "add-action":
		cols, err := stringMapToIntBool(p.ActionColumns)
		if err != nil {
			return err
		}
		dsl, err := reqStr(p.DSL, "add-action")
		if err != nil {
			return err
		}
		return t.AddAction(authoring.Action{
			Number:  p.ActionNumber,
			Comment: strOr(p.Comment, ""),
			DSL:     dsl,
			Columns: cols,
		})

	case "update-action":
		if p.ActionNumber == 0 {
			return fmt.Errorf("update-action requires action_number")
		}
		existing, err := findAction(t, p.ActionNumber)
		if err != nil {
			return err
		}
		// Patch semantics: omitted fields keep their values (#1144).
		cols := existing.Columns
		if p.ActionColumns != nil {
			if cols, err = stringMapToIntBool(p.ActionColumns); err != nil {
				return err
			}
		}
		return t.UpdateAction(p.ActionNumber, authoring.Action{
			Comment: strOr(p.Comment, existing.Comment),
			DSL:     strOr(p.DSL, existing.DSL),
			Columns: cols,
		})

	case "update-action-dsl":
		if p.ActionNumber == 0 {
			return fmt.Errorf("update-action-dsl requires action_number")
		}
		existing, err := findAction(t, p.ActionNumber)
		if err != nil {
			return err
		}
		dsl, err := reqStr(p.DSL, "update-action-dsl")
		if err != nil {
			return err
		}
		return t.UpdateAction(p.ActionNumber, authoring.Action{
			Comment: existing.Comment,
			DSL:     dsl,
			Columns: existing.Columns,
		})

	case "delete-action":
		if p.ActionNumber == 0 {
			return fmt.Errorf("delete-action requires action_number")
		}
		return t.DeleteAction(p.ActionNumber)

	case "add-initial-action":
		dsl, err := reqStr(p.DSL, "add-initial-action")
		if err != nil {
			return err
		}
		return t.AddInitialAction(authoring.InitialAction{DSL: dsl})

	case "update-initial-action":
		dsl, err := reqStr(p.DSL, "update-initial-action")
		if err != nil {
			return err
		}
		idx, err := slotIndex(p.Index, "update-initial-action")
		if err != nil {
			return err
		}
		return t.UpdateInitialAction(idx, authoring.InitialAction{DSL: dsl})

	case "delete-initial-action":
		idx, err := slotIndex(p.Index, "delete-initial-action")
		if err != nil {
			return err
		}
		return t.DeleteInitialAction(idx)

	case "add-context":
		dsl, err := reqStr(p.DSL, "add-context")
		if err != nil {
			return err
		}
		return t.AddContext(authoring.Context{DSL: dsl})

	case "update-context":
		dsl, err := reqStr(p.DSL, "update-context")
		if err != nil {
			return err
		}
		idx, err := slotIndex(p.Index, "update-context")
		if err != nil {
			return err
		}
		return t.UpdateContext(idx, authoring.Context{DSL: dsl})

	case "delete-context":
		idx, err := slotIndex(p.Index, "delete-context")
		if err != nil {
			return err
		}
		return t.DeleteContext(idx)

	case "set-policy-statement":
		if p.Column < 1 {
			return fmt.Errorf("set-policy-statement requires \"column\" >= 1")
		}
		return t.SetPolicyStatement(p.Column, p.Description)

	case "delete-policy-statement":
		if p.Column < 1 {
			return fmt.Errorf("delete-policy-statement requires \"column\" >= 1")
		}
		return t.DeletePolicyStatement(p.Column)

	default:
		return fmt.Errorf("unknown op %q (see `dtrules table schema --patch`)", p.Op)
	}
}

// setConditionCell uses UpdateCondition to flip a single cell — that exercises
// the SDK's EL validation path, which is what we want.
func setConditionCell(t *authoring.Table, num, col int, value string) error {
	if num == 0 {
		return fmt.Errorf("set-condition-cell requires condition_number")
	}
	if col < 1 {
		return fmt.Errorf("set-condition-cell requires column >= 1")
	}
	// '*' is one of the four. Refusing it here was how the otherwise column
	// became unauthorable: the only entry point that could add one cell at a
	// time said it did not exist. Where a '*' may stand is UpdateCondition's
	// question — it applies the engine's rule and refuses before anything is
	// written (#1215).
	if value != "Y" && value != "N" && value != "-" && value != "*" {
		return fmt.Errorf("value must be one of Y, N, -, * (%s)", authoring.OtherwiseRule)
	}
	existing, err := findCondition(t, num)
	if err != nil {
		return err
	}
	// Clone the column map so mutation stays local until UpdateCondition commits.
	newCols := make(map[int]string, len(existing.Columns)+1)
	for k, v := range existing.Columns {
		newCols[k] = v
	}
	newCols[col] = value
	return t.UpdateCondition(num, authoring.Condition{
		Comment: existing.Comment,
		DSL:     existing.DSL,
		Columns: newCols,
	})
}

func setActionCell(t *authoring.Table, num, col int, on bool) error {
	if num == 0 {
		return fmt.Errorf("set-action-cell requires action_number")
	}
	if col < 1 {
		return fmt.Errorf("set-action-cell requires column >= 1")
	}
	existing, err := findAction(t, num)
	if err != nil {
		return err
	}
	newCols := make(map[int]bool, len(existing.Columns)+1)
	for k, v := range existing.Columns {
		newCols[k] = v
	}
	newCols[col] = on
	return t.UpdateAction(num, authoring.Action{
		Comment: existing.Comment,
		DSL:     existing.DSL,
		Columns: newCols,
	})
}

func findCondition(t *authoring.Table, num int) (authoring.Condition, error) {
	for _, c := range t.Conditions {
		if c.Number == num {
			return c, nil
		}
	}
	return authoring.Condition{}, fmt.Errorf("condition number %d not found", num)
}

func findAction(t *authoring.Table, num int) (authoring.Action, error) {
	for _, a := range t.Actions {
		if a.Number == num {
			return a, nil
		}
	}
	return authoring.Action{}, fmt.Errorf("action number %d not found", num)
}

// --- EDD patch ---

// eddPatchOp is the wire shape for `dtrules edd patch`.
type eddPatchOp struct {
	Op string `json:"op"`

	Entity  string         `json:"entity,omitempty"`
	Field   *AttributeJSON `json:"field,omitempty"`
	Name    string         `json:"name,omitempty"`
	Comment string         `json:"comment,omitempty"`

	// clearDefault records that the op carried "default": null in its
	// field. A missing "default" leaves the default as it is and a string
	// replaces it; only an explicit null removes it (#1344). AttributeJSON
	// decodes both absent and null as "", so the raw field is read for it.
	clearDefault bool
}

// UnmarshalJSON decodes the op and notes whether field.default was an
// explicit null.
func (p *eddPatchOp) UnmarshalJSON(data []byte) error {
	type plain eddPatchOp
	if err := json.Unmarshal(data, (*plain)(p)); err != nil {
		return err
	}
	var raw struct {
		Field map[string]json.RawMessage `json:"field"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if v, ok := raw.Field["default"]; ok && strings.TrimSpace(string(v)) == "null" {
		p.clearDefault = true
	}
	return nil
}

func (p *eddPatchOp) hint() string {
	return "see `dtrules edd schema --patch` for the argument shape of each op"
}

func (p *eddPatchOp) apply(e *authoring.EDD) error {
	switch p.Op {
	case "add-entity":
		if p.Entity == "" {
			return fmt.Errorf("add-entity requires \"entity\"")
		}
		_, err := e.AddEntity(p.Entity)
		return err

	case "delete-entity":
		if p.Entity == "" {
			return fmt.Errorf("delete-entity requires \"entity\"")
		}
		return e.DeleteEntity(p.Entity)

	case "add-field":
		if p.Entity == "" || p.Field == nil {
			return fmt.Errorf("add-field requires \"entity\" and \"field\"")
		}
		ent := e.Entity(p.Entity)
		if ent == nil {
			return fmt.Errorf("entity %q not found", p.Entity)
		}
		return ent.AddAttribute(attributeFromJSON(*p.Field))

	case "update-field":
		if p.Entity == "" || p.Field == nil || p.Field.Name == "" {
			return fmt.Errorf("update-field requires \"entity\" and \"field.name\"")
		}
		ent := e.Entity(p.Entity)
		if ent == nil {
			return fmt.Errorf("entity %q not found", p.Entity)
		}
		attr := attributeFromJSON(*p.Field)
		attr.ClearDefault = p.clearDefault
		return ent.UpdateAttribute(p.Field.Name, attr)

	case "delete-field":
		if p.Entity == "" || p.Name == "" {
			return fmt.Errorf("delete-field requires \"entity\" and \"name\"")
		}
		ent := e.Entity(p.Entity)
		if ent == nil {
			return fmt.Errorf("entity %q not found", p.Entity)
		}
		return ent.DeleteAttribute(p.Name)

	case "set-comment":
		// Comment on a specific attribute; preserves all other fields.
		if p.Entity == "" || p.Name == "" {
			return fmt.Errorf("set-comment requires \"entity\" and \"name\"")
		}
		ent := e.Entity(p.Entity)
		if ent == nil {
			return fmt.Errorf("entity %q not found", p.Entity)
		}
		return ent.UpdateAttribute(p.Name, authoring.Attribute{Comment: p.Comment})

	default:
		return fmt.Errorf("unknown op %q (see `dtrules edd schema --patch`)", p.Op)
	}
}

func attributeFromJSON(a AttributeJSON) authoring.Attribute {
	attr := authoring.Attribute{
		Name:            a.Name,
		Type:            a.Type,
		Subtype:         a.Subtype,
		Default:         a.Default,
		Access:          a.Access,
		Input:           a.Input,
		Comment:         a.Comment,
		Collect:         a.Collect,
		QuestionText:    a.QuestionText,
		QuestionType:    a.QuestionType,
		QuestionRefLow:  a.QuestionRefLow,
		QuestionRefHigh: a.QuestionRefHigh,
		QuestionUnits:   a.QuestionUnits,
		AllowedValues:   a.AllowedValues,
		MaxLength:       a.MaxLength,
		MaxWords:        a.MaxWords,
	}
	for _, o := range a.Options {
		attr.Options = append(attr.Options, authoring.Option{Value: o.Value, Label: o.Label})
	}
	return attr
}

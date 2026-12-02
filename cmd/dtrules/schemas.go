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

// JSON Schemas (hand-written, draft-07) describing the DTO shapes and patch
// op unions exposed by `dtrules table` and `dtrules edd`. Emitted verbatim
// by the `schema` subcommand — keep these in sync with table_json.go /
// table_patch.go when fields change.

const tableSchemaJSON = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "DTRulesTable",
  "type": "object",
  "required": ["name"],
  "properties": {
    "name":   {"type": "string"},
    "number": {"type": "integer", "minimum": 1, "description": "TABLE_NUMBER for load/sheet ordering; omit to auto-assign within the file's range"},
    "file":   {"type": "string", "description": "DT file (relative to xml/, _dt.xml auto-suffixed) the table lives in; required when creating a table"},
    "workbook": {"type": "string", "description": "Excel file (xls_file) the table belongs in, deciding which workbook an export writes it to; omit to leave it where it is"},
    "policy": {"type": "string", "enum": ["FIRST", "ALL", "NONE", ""]},
    "contexts": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["dsl"],
        "properties": {"dsl": {"type": "string"}}
      }
    },
    "initial_actions": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["dsl"],
        "properties": {"dsl": {"type": "string"}}
      }
    },
    "conditions": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["number", "dsl"],
        "properties": {
          "number":  {"type": "integer", "minimum": 1},
          "comment": {"type": "string"},
          "dsl":     {"type": "string"},
          "columns": {
            "type": "object",
            "description": "map of column number (stringified) to Y/N/- (or * for the otherwise column: last column only, and only when that column has no Y or N)",
            "additionalProperties": {"type": "string", "enum": ["Y", "N", "-", "*"]}
          }
        }
      }
    },
    "actions": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["number", "dsl"],
        "properties": {
          "number":  {"type": "integer", "minimum": 1},
          "comment": {"type": "string"},
          "dsl":     {"type": "string"},
          "columns": {
            "type": "object",
            "description": "map of column number (stringified) to bool (true = action fires on this column)",
            "additionalProperties": {"type": "boolean"}
          }
        }
      }
    },
    "policy_statements": {
      "type": "array",
      "description": "what each column reports when it fires",
      "items": {
        "type": "object",
        "required": ["column", "description"],
        "properties": {
          "column":      {"type": "integer", "minimum": 1},
          "description": {"type": "string", "description": "template text; {expr} substitutes a runtime value"}
        }
      }
    }
  }
}
`

const tablePatchSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "DTRulesTablePatchOp",
  "type": "object",
  "required": ["op"],
  "properties": {
    "op": {
      "type": "string",
      "enum": [
        "set-name",
        "set-number",
        "set-file",
        "set-range",
        "set-policy",
        "set-condition-cell",
        "set-action-cell",
        "add-column",
        "update-column",
        "delete-column",
        "add-condition",
        "update-condition",
        "update-condition-dsl",
        "delete-condition",
        "add-action",
        "update-action",
        "update-action-dsl",
        "delete-action",
        "add-initial-action",
        "update-initial-action",
        "delete-initial-action",
        "add-context",
        "update-context",
        "delete-context",
        "set-policy-statement",
        "delete-policy-statement"
      ]
    },
    "column":           {"type": "integer", "minimum": 1},
    "condition_number": {"type": "integer", "minimum": 1},
    "action_number":    {"type": "integer", "minimum": 1},
    "index":            {"type": "integer", "minimum": 1, "description": "1-based, like action_number: the first initial action or context is 1 (#1297)"},
    "value":            {"type": "string", "enum": ["Y", "N", "-", "*"]},
    "on":               {"type": "boolean"},
    "name":             {"type": "string"},
    "number":           {"type": "integer", "minimum": 1},
    "file":             {"type": "string", "description": "set-file: target DT file (move); set-range: file to resize"},
    "range":            {"type": "string", "description": "LO-HI, e.g. 3000-3500 (set-range; set-file when target file is new)"},
    "reason":           {"type": "string", "description": "required for set-file / set-range; recorded in authoring-notes.md"},
    "policy":           {"type": "string"},
    "dsl":              {"type": "string"},
    "comment":          {"type": "string"},
    "description":      {"type": "string", "description": "set-policy-statement: template text; {expr} substitutes a runtime value"},
    "conditions": {
      "type": "object",
      "description": "add-column / update-column: condition-number (stringified) to Y/N/- (or * for the otherwise column: last column only, and only when that column has no Y or N)",
      "additionalProperties": {"type": "string", "enum": ["Y", "N", "-", "*"]}
    },
    "actions": {
      "type": "array",
      "description": "add-column / update-column: list of action numbers that fire on this column",
      "items": {"type": "integer"}
    },
    "columns": {
      "type": "object",
      "description": "add-condition / update-condition: map of column number (stringified) to Y/N/- (or * for the otherwise column: last column only, and only when that column has no Y or N)",
      "additionalProperties": {"type": "string", "enum": ["Y", "N", "-", "*"]}
    },
    "action_columns": {
      "type": "object",
      "description": "add-action / update-action: map of column number (stringified) to bool",
      "additionalProperties": {"type": "boolean"}
    }
  }
}
`

const eddSchemaJSON = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "DTRulesEDD",
  "type": "object",
  "required": ["entities"],
  "properties": {
    "entities": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["name"],
        "properties": {
          "name": {"type": "string"},
          "comment": {"type": "string", "description": "the entity's own comment; travels in the Description cell of its header row on the EDD sheet (#1306)"},
          "fields": {
            "type": "array",
            "items": {
              "type": "object",
              "required": ["name", "type"],
              "properties": {
                "name":    {"type": "string"},
                "type":    {"type": "string", "enum": ["string", "integer", "long", "double", "boolean", "date", "bigint", "fixed", "array", "entity"]},
                "subtype": {"type": "string"},
                "default": {"type": "string"},
                "access":  {"type": "string", "enum": ["r", "w", "rw", ""]},
                "input":   {"type": "string"},
                "comment": {"type": "string"},
                "collect":       {"type": "string", "enum": ["true", "false", ""], "description": "ask the user for this field rather than use its default (#850); requires a writable field"},
                "question_text": {"type": "string"},
                "question_type": {"type": "string", "enum": ["multiple_choice", "ascii", "number", "date", ""]},
                "options": {
                  "type": "array",
                  "description": "choices for a multiple_choice question",
                  "items": {
                    "type": "object",
                    "required": ["value"],
                    "properties": {
                      "value": {"type": "string"},
                      "label": {"type": "string"}
                    }
                  }
                },
                "question_ref_low": {"type": "string", "description": "reference range low bound for a number question (lab-report style, #850); guidance only, never rejected"},
                "question_ref_high": {"type": "string", "description": "reference range high bound for a number question"},
                "question_units": {"type": "string", "description": "unit label for a number question (e.g. mg/dL)"},
                "allowed_values": {
                  "type": "array",
                  "description": "closed vocabulary for a string or integer field (#1209); matched case-insensitively like every EL name, written back in the authored spelling",
                  "items": {"type": "string"}
                },
                "max_length": {"type": "string", "description": "longest value a string field may hold, in characters (#1209); omitted or \"0\" means no limit"},
                "max_words": {"type": "string", "description": "most whitespace-separated words a string field may hold (#1209); omitted or \"0\" means no limit"}
              }
            }
          }
        }
      }
    }
  }
}
`

const eddPatchSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "DTRulesEDDPatchOp",
  "type": "object",
  "required": ["op"],
  "properties": {
    "op": {
      "type": "string",
      "enum": [
        "add-entity",
        "delete-entity",
        "add-field",
        "update-field",
        "delete-field",
        "set-comment"
      ]
    },
    "entity":  {"type": "string"},
    "name":    {"type": "string"},
    "comment": {"type": "string"},
    "field": {
      "type": "object",
      "required": ["name"],
      "properties": {
        "name":    {"type": "string"},
        "type":    {"type": "string"},
        "subtype": {"type": "string"},
        "default": {"type": ["string", "null"], "description": "update-field: omit to keep the existing default, null to remove it so a fact nobody supplies loads as null (#1344)"},
        "access":  {"type": "string"},
        "input":   {"type": "string"},
        "comment": {"type": "string"},
        "allowed_values": {"type": "array", "items": {"type": "string"}, "description": "closed vocabulary (#1209); omit to keep the existing one, [] to clear it"},
        "max_length": {"type": "string", "description": "character limit for a string field (#1209); omit to keep, \"0\" to clear"},
        "max_words": {"type": "string", "description": "word limit for a string field (#1209); omit to keep, \"0\" to clear"}
      }
    }
  }
}
`

// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

func TestCanonicalizeEnumArguments(t *testing.T) {
	t.Parallel()

	t.Run("lowercase_canonicalizes_to_uppercase_on_list_security_findings", func(t *testing.T) {
		t.Parallel()
		engine := testEngine()
		orig := map[string]any{"severity": "critical", "status": "active", "limit": 10}
		var dispatched map[string]any
		out := engine.Call(context.Background(), Request{Dispatch: func(_ context.Context, _ string, args map[string]any) (any, error) {
			dispatched = args
			return map[string]any{"ok": true}, nil
		}}, map[string]any{"name": "list_security_findings", "arguments": orig})
		if !out.Dispatched {
			t.Fatalf("Call(list_security_findings) Dispatched = false: %+v", out.Result)
		}
		if dispatched["severity"] != "CRITICAL" {
			t.Errorf("dispatched severity = %v, want CRITICAL", dispatched["severity"])
		}
		if dispatched["status"] != "ACTIVE" {
			t.Errorf("dispatched status = %v, want ACTIVE", dispatched["status"])
		}
		// Original caller map must not be mutated in place.
		if orig["severity"] != "critical" {
			t.Errorf("caller map mutated in place: orig[severity] = %v", orig["severity"])
		}
	})

	t.Run("uppercase_canonicalizes_to_lowercase_on_toxic_combinations", func(t *testing.T) {
		t.Parallel()
		engine := testEngine()
		var dispatched map[string]any
		out := engine.Call(context.Background(), Request{Dispatch: func(_ context.Context, _ string, args map[string]any) (any, error) {
			dispatched = args
			return map[string]any{"ok": true}, nil
		}}, map[string]any{"name": "list_toxic_exposure_combinations", "arguments": map[string]any{"severity": "CRITICAL"}})
		if !out.Dispatched {
			t.Fatalf("Call(list_toxic_exposure_combinations) Dispatched = false: %+v", out.Result)
		}
		if dispatched["severity"] != "critical" {
			t.Errorf("dispatched severity = %v, want critical", dispatched["severity"])
		}
	})

	t.Run("nested_and_array_enums_canonicalize", func(t *testing.T) {
		t.Parallel()
		schema := validateFixtureSchema()
		orig := map[string]any{
			"repo_id": "r1",
			"types":   []any{"calls", "Imports"},
			"handles": []any{map[string]any{"kind": "FILE", "start_line": 1}},
		}
		canon := CanonicalizeEnumArguments(schema, orig)
		if errs := ValidateArguments(schema, canon); len(errs) != 0 {
			t.Fatalf("ValidateArguments(canon) = %v, want valid", errs)
		}
		typesSlice, ok := canon["types"].([]any)
		if !ok || typesSlice[0] != "CALLS" || typesSlice[1] != "IMPORTS" {
			t.Errorf("canon types = %#v, want [CALLS IMPORTS]", canon["types"])
		}
		handlesSlice, ok := canon["handles"].([]any)
		if !ok {
			t.Fatalf("canon handles = %T, want []any", canon["handles"])
		}
		firstHandle, ok := handlesSlice[0].(map[string]any)
		if !ok || firstHandle["kind"] != "file" {
			t.Errorf("canon handles[0].kind = %#v, want file", firstHandle["kind"])
		}
	})

	t.Run("ambiguous_case_enum_is_not_guessed_and_rejected", func(t *testing.T) {
		t.Parallel()
		schema := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"mode": map[string]any{
					"type": "string",
					"enum": []string{"Read", "read"},
				},
			},
		}
		canon := CanonicalizeEnumArguments(schema, map[string]any{"mode": "READ"})
		if canon["mode"] != "READ" {
			t.Fatalf("ambiguous enum was guessed to %v, want untouched READ", canon["mode"])
		}
		errs := ValidateArguments(schema, canon)
		if len(errs) != 1 || errs[0].Keyword != "enum" {
			t.Fatalf("ValidateArguments(ambiguous) = %+v, want enum error", errs)
		}
	})

	t.Run("prepare_direct_call_canonicalizes_before_dispatch", func(t *testing.T) {
		t.Parallel()
		canon, invalid := PrepareDirectCall(registry.Definitions(), "list_security_findings", map[string]any{"severity": "high"})
		if invalid != nil {
			t.Fatalf("PrepareDirectCall rejected case-variant enum: %+v", invalid)
		}
		if canon["severity"] != "HIGH" {
			t.Errorf("PrepareDirectCall severity = %v, want HIGH", canon["severity"])
		}
	})
}

func TestInvalidArgumentsIncludesInlineFailingFieldSchemasAndBoundedExample(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)}, map[string]any{
		"name":      "list_security_findings",
		"arguments": map[string]any{"severity": "EXTREME", "limit": 999},
	})
	if out.Dispatched {
		t.Fatal("Call() dispatched invalid arguments, want refusal")
	}
	raw, err := json.Marshal(out.Result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	if len(raw) >= 4096 {
		t.Fatalf("invalid arguments response = %d bytes, want bounded < 4096", len(raw))
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	errObj, ok := decoded["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error object: %v", decoded)
	}
	details, ok := errObj["details"].(map[string]any)
	if !ok {
		t.Fatalf("missing details object: %v", errObj)
	}
	failingSchemas, ok := details["failing_field_schemas"].(map[string]any)
	if !ok {
		t.Fatalf("missing failing_field_schemas in details: %v", details)
	}
	sevSchema, ok := failingSchemas["severity"].(map[string]any)
	if !ok {
		t.Fatalf("missing severity schema in failing_field_schemas: %v", failingSchemas)
	}
	if sevSchema["type"] != "string" {
		t.Errorf("severity schema type = %v, want string", sevSchema["type"])
	}
	if _, hasEnum := sevSchema["enum"]; !hasEnum {
		t.Errorf("severity schema missing enum: %v", sevSchema)
	}
	if _, hasDesc := sevSchema["description"]; !hasDesc {
		t.Errorf("severity schema missing description: %v", sevSchema)
	}
	limitSchema, ok := failingSchemas["limit"].(map[string]any)
	if !ok {
		t.Fatalf("missing limit schema in failing_field_schemas: %v", failingSchemas)
	}
	if limitSchema["maximum"] != float64(200) {
		t.Errorf("limit schema maximum = %v, want 200", limitSchema["maximum"])
	}
	if _, hasUnrelated := failingSchemas["account_id"]; hasUnrelated {
		t.Errorf("failing_field_schemas echoed unrelated property account_id: %v", failingSchemas)
	}
	example, ok := details["example"].(map[string]any)
	if !ok || len(example) == 0 {
		t.Fatalf("missing non-empty inline example in details: %v", details)
	}
}

func TestFindToolExactNameLookup(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	engine := NewEngine(Config{Registry: tools})

	t.Run("exact_name_returns_full_schema_and_example_without_ranker", func(t *testing.T) {
		t.Parallel()
		res := engine.Find(context.Background(), Request{Visible: tools}, map[string]any{
			"name": "list_security_findings",
		})
		if res.IsError {
			raw, marshalErr := json.Marshal(res.StructuredContent)
			if marshalErr != nil {
				t.Fatalf("marshal error result: %v", marshalErr)
			}
			t.Fatalf("Find(name=list_security_findings) isError=true: %s", raw)
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		cands, ok := body["candidates"].([]any)
		if !ok || len(cands) != 1 {
			t.Fatalf("candidates = %v, want exactly 1 candidate", body["candidates"])
		}
		cand, ok := cands[0].(map[string]any)
		if !ok {
			t.Fatalf("candidate = %T, want object", cands[0])
		}
		if cand["name"] != "list_security_findings" {
			t.Errorf("candidate name = %v, want list_security_findings", cand["name"])
		}
		schema, ok := cand["inputSchema"].(map[string]any)
		if !ok || schema["properties"] == nil {
			t.Errorf("candidate missing full inputSchema: %v", cand["inputSchema"])
		}
		if cand["example"] == nil {
			t.Errorf("candidate missing example: %v", cand)
		}
	})

	t.Run("unknown_name_returns_suggestions", func(t *testing.T) {
		t.Parallel()
		res := engine.Find(context.Background(), Request{Visible: tools}, map[string]any{
			"name": "list_security_finding",
		})
		if !res.IsError {
			t.Fatal("Find(unknown name) isError = false, want true")
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if !strings.Contains(string(raw), "mcp_router_unknown_tool") || !strings.Contains(string(raw), "list_security_findings") {
			t.Errorf("Find(unknown name) = %s, want mcp_router_unknown_tool suggesting list_security_findings", raw)
		}
	})

	t.Run("hidden_and_refused_names_are_never_leaked", func(t *testing.T) {
		t.Parallel()
		visible := tools[:1]
		for _, blocked := range []string{"list_security_findings", "ask", "find_tool", "call_tool"} {
			res := engine.Find(context.Background(), Request{Visible: visible}, map[string]any{
				"name": blocked,
			})
			if !res.IsError {
				t.Errorf("Find(blocked=%q) isError = false, want refusal", blocked)
			}
			raw, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if strings.Contains(string(raw), `"inputSchema"`) {
				t.Errorf("Find(blocked=%q) leaked inputSchema: %s", blocked, raw)
			}
		}
	})

	t.Run("overlong_name_rejected", func(t *testing.T) {
		t.Parallel()
		longName := strings.Repeat("x", MaxToolNameBytes+1)
		res := engine.Find(context.Background(), Request{Visible: tools}, map[string]any{
			"name": longName,
		})
		if !res.IsError {
			t.Fatal("Find(overlong name) isError = false, want true")
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || strings.Contains(string(raw), longName) {
			t.Errorf("Find(overlong name) = %s, want invalid_arguments without echoing overlong name", raw)
		}
	})
}

func TestErrorRecoveryAndCanonicalizeEdgeCases(t *testing.T) {
	t.Parallel()

	// CanonicalizeEnumArguments edge cases: nil args, non-map schema, additionalProperties schema, non-string enum.
	if got := CanonicalizeEnumArguments(validateFixtureSchema(), nil); got != nil {
		t.Errorf("CanonicalizeEnumArguments(nil) = %v, want nil", got)
	}
	orig := map[string]any{"k": "v"}
	if got := CanonicalizeEnumArguments("not-a-schema", orig); got["k"] != "v" {
		t.Errorf("CanonicalizeEnumArguments(non-map) = %v, want untouched", got)
	}
	extraEnumSchema := map[string]any{
		"type": "object",
		"additionalProperties": map[string]any{
			"type": "string",
			"enum": []any{123, "ALLOW", "DENY"},
		},
	}
	canonExtra := CanonicalizeEnumArguments(extraEnumSchema, map[string]any{"rule": "allow"})
	if canonExtra["rule"] != "ALLOW" {
		t.Errorf("additionalProperties enum canonicalization = %v, want ALLOW", canonExtra["rule"])
	}

	// resolveFieldSchema & compactFieldSchema: nested array/object paths, additionalProperties, long descriptions, >20 enum cap.
	longEnums := make([]any, 0, 25)
	for i := range 25 {
		longEnums = append(longEnums, "val_"+strings.Repeat("x", i))
	}
	richSchema := map[string]any{
		"type":     "object",
		"required": []any{"since", "count", "ratio", "flag", "tags", "meta", "padded"},
		"properties": map[string]any{
			"since":  map[string]any{"type": "string", "format": "date-time", "description": strings.Repeat("é", 200)},
			"count":  map[string]any{"type": "integer", "minimum": 5},
			"ratio":  map[string]any{"type": "number", "minimum": 0.25},
			"flag":   map[string]any{"type": "boolean"},
			"tags":   map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": longEnums}},
			"meta":   map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
			"padded": map[string]any{"type": "string", "minLength": 12},
		},
	}
	errs := []FieldError{
		{Path: "since", Keyword: "format", Message: "bad"},
		{Path: "tags[0]", Keyword: "enum", Message: "bad"},
		{Path: "meta.custom", Keyword: "type", Message: "bad"},
		{Path: "unknown_nested.x", Keyword: "type", Message: "bad"},
	}
	failing := buildFailingFieldSchemas(richSchema, errs)
	sinceSchema, ok := failing["since"].(map[string]any)
	if !ok {
		t.Fatalf("missing since schema: %v", failing)
	}
	desc, ok := sinceSchema["description"].(string)
	if !ok || len(desc) > maxFieldDescriptionBytes || !strings.HasSuffix(desc, "...") {
		t.Errorf("bounded description = len %d (%q), want <= %d with ...", len(desc), desc, maxFieldDescriptionBytes)
	}
	tagItemSchema, ok := failing["tags[0]"].(map[string]any)
	if !ok {
		t.Fatalf("missing tags[0] schema: %v", failing)
	}
	tagEnum, ok := tagItemSchema["enum"].([]any)
	if !ok || len(tagEnum) != maxEnumItemsEchoed {
		t.Errorf("capped enum len = %d, want %d", len(tagEnum), maxEnumItemsEchoed)
	}
	if _, hasMetaCustom := failing["meta.custom"]; !hasMetaCustom {
		t.Errorf("missing additionalProperties resolved schema for meta.custom: %v", failing)
	}

	// buildBoundedExample synthesizes valid samples across all scalar/container types.
	ex := buildBoundedExample("unlisted_test_tool", richSchema, errs)
	if ex["since"] != "2026-01-02T15:04:05Z" || ex["count"] != int64(5) || ex["ratio"] != 0.25 || ex["flag"] != false {
		t.Errorf("synthesized example = %#v", ex)
	}
	if padded, ok := ex["padded"].(string); !ok || len(padded) < 12 {
		t.Errorf("minLength sample = %#v, want >= 12 chars", ex["padded"])
	}
	if topLevelFieldName("handles[0].kind") != "handles" || topLevelFieldName("types[1]") != "types" || topLevelFieldName("") != "" {
		t.Errorf("topLevelFieldName unexpected result")
	}
}

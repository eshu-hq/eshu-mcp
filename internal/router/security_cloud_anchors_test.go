// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

func mustMarshalStructured(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal structured content: %v", err)
	}
	return raw
}

func TestFindAcceptsSecurityCloudAnchors(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	engine := router.NewEngine(router.Config{
		Registry: tools,
		Ranker:   rank.New(tools, registry.RouterCatalog()),
	})

	cases := []struct {
		name          string
		intent        string
		anchorKey     string
		anchorVal     string
		acceptedProps []string
	}{
		{
			name:          "cve_id",
			intent:        "find vulnerability impact and advisory evidence",
			anchorKey:     "cve_id",
			anchorVal:     "CVE-2024-3094",
			acceptedProps: []string{"cve_id", "advisory_id"},
		},
		{
			name:          "account_id",
			intent:        "list cloud resources and security findings",
			anchorKey:     "account_id",
			anchorVal:     "123456789012",
			acceptedProps: []string{"account_id", "account"},
		},
		{
			name:          "arn",
			intent:        "investigate host blast radius and iac status",
			anchorKey:     "arn",
			anchorVal:     "arn:aws:ec2:us-east-1:123456789012:instance/i-0123456789abcdef0",
			acceptedProps: []string{"arn", "resource"},
		},
		{
			name:          "instance_id",
			intent:        "investigate ec2 host blast radius",
			anchorKey:     "instance_id",
			anchorVal:     "i-0123456789abcdef0",
			acceptedProps: []string{"instance_id", "resource"},
		},
		{
			name:          "package_id",
			intent:        "list package registry dependencies and vulnerabilities",
			anchorKey:     "package_id",
			anchorVal:     "pkg:npm/example-pkg",
			acceptedProps: []string{"package_id", "package"},
		},
		{
			name:          "image_digest",
			intent:        "list container image identities and sbom attachments",
			anchorKey:     "image_digest",
			anchorVal:     "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			acceptedProps: []string{"image_digest", "subject_digest", "digest", "source_digest", "artifact_digest"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := engine.Find(context.Background(), router.Request{Visible: tools}, map[string]any{
				"intent":  tc.intent,
				"anchors": map[string]any{tc.anchorKey: tc.anchorVal},
				"limit":   5,
			})
			if result.IsError {
				raw := mustMarshalStructured(t, result.StructuredContent)
				t.Fatalf("Find(%s) returned error: %s", tc.name, raw)
			}

			body := findBody(t, result)
			rawCands, ok := body["candidates"].([]any)
			if !ok || len(rawCands) == 0 {
				t.Fatalf("Find(%s) returned no candidates: %v", tc.name, body)
			}
			first, ok := rawCands[0].(map[string]any)
			if !ok {
				t.Fatalf("first candidate = %T, want map", rawCands[0])
			}
			example, ok := first["example"].(map[string]any)
			if !ok {
				t.Fatalf("first candidate %q missing example object: %v", first["name"], first)
			}
			var matchedProp string
			for _, prop := range tc.acceptedProps {
				if val, exists := example[prop]; exists && val == tc.anchorVal {
					matchedProp = prop
					break
				}
			}
			if matchedProp == "" {
				t.Errorf("Find(%s) top candidate %q example = %v, want one of %v set to %q",
					tc.name, first["name"], example, tc.acceptedProps, tc.anchorVal)
			}
		})
	}
}

func TestFindBoundsAndRejectsInvalidSecurityCloudAnchors(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	engine := router.NewEngine(router.Config{
		Registry: tools,
		Ranker:   rank.New(tools, registry.RouterCatalog()),
	})

	newAnchors := []string{"cve_id", "account_id", "arn", "instance_id", "package_id", "image_digest"}

	for _, key := range newAnchors {
		t.Run("oversize/"+key, func(t *testing.T) {
			t.Parallel()

			res := engine.Find(context.Background(), router.Request{Visible: tools}, map[string]any{
				"intent":  "list security findings",
				"anchors": map[string]any{key: strings.Repeat("a", router.MaxAnchorValueBytes+1)},
			})
			if !res.IsError {
				t.Fatalf("Find(oversize %s) isError = false, want true", key)
			}
			raw := mustMarshalStructured(t, res.StructuredContent)
			if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || !strings.Contains(string(raw), "anchors."+key) {
				t.Fatalf("Find(oversize %s) = %s, want invalid arguments for anchors.%s", key, raw, key)
			}
		})

		t.Run("max_exact/"+key, func(t *testing.T) {
			t.Parallel()

			res := engine.Find(context.Background(), router.Request{Visible: tools}, map[string]any{
				"intent":  "list security findings",
				"anchors": map[string]any{key: strings.Repeat("a", router.MaxAnchorValueBytes)},
			})
			if res.IsError {
				raw := mustMarshalStructured(t, res.StructuredContent)
				t.Fatalf("Find(max exact %s) returned error: %s", key, raw)
			}
		})

		t.Run("wrong_type/"+key, func(t *testing.T) {
			t.Parallel()

			res := engine.Find(context.Background(), router.Request{Visible: tools}, map[string]any{
				"intent":  "list security findings",
				"anchors": map[string]any{key: 12345},
			})
			if !res.IsError {
				t.Fatalf("Find(wrong type %s) isError = false, want true", key)
			}
			raw := mustMarshalStructured(t, res.StructuredContent)
			if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || !strings.Contains(string(raw), "anchors."+key) {
				t.Fatalf("Find(wrong type %s) = %s, want invalid arguments for anchors.%s", key, raw, key)
			}
		})
	}

	t.Run("unknown_anchor_rejected", func(t *testing.T) {
		t.Parallel()

		res := engine.Find(context.Background(), router.Request{Visible: tools}, map[string]any{
			"intent":  "list security findings",
			"anchors": map[string]any{"not_a_real_anchor": "val"},
		})
		if !res.IsError {
			t.Fatal("Find(unknown anchor) isError = false, want true")
		}
		raw := mustMarshalStructured(t, res.StructuredContent)
		if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || !strings.Contains(string(raw), "anchors.not_a_real_anchor") {
			t.Fatalf("Find(unknown anchor) = %s, want invalid arguments naming anchors.not_a_real_anchor", raw)
		}
	})
}

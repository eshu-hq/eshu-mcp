// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package rank

import (
	"context"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
)

func TestRankSecurityCloudAnchorsPreferAndEchoExample(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		anchors      router.Anchors
		matchingProp string
		wantVal      string
	}{
		{"cve_id/primary", router.Anchors{CVEID: "CVE-2024-3094"}, "cve_id", "CVE-2024-3094"},
		{"cve_id/alias_advisory_id", router.Anchors{CVEID: "CVE-2024-3094"}, "advisory_id", "CVE-2024-3094"},
		{"account_id/primary", router.Anchors{AccountID: "123456789012"}, "account_id", "123456789012"},
		{"account_id/alias_account", router.Anchors{AccountID: "123456789012"}, "account", "123456789012"},
		{"arn/primary", router.Anchors{ARN: "arn:aws:ec2:us-east-1:123456789012:instance/i-1"}, "arn", "arn:aws:ec2:us-east-1:123456789012:instance/i-1"},
		{"arn/alias_resource", router.Anchors{ARN: "arn:aws:ec2:us-east-1:123456789012:instance/i-1"}, "resource", "arn:aws:ec2:us-east-1:123456789012:instance/i-1"},
		{"instance_id/primary", router.Anchors{InstanceID: "i-0123456789abcdef0"}, "instance_id", "i-0123456789abcdef0"},
		{"instance_id/alias_resource", router.Anchors{InstanceID: "i-0123456789abcdef0"}, "resource", "i-0123456789abcdef0"},
		{"package_id/primary", router.Anchors{PackageID: "pkg:npm/example"}, "package_id", "pkg:npm/example"},
		{"package_id/alias_package", router.Anchors{PackageID: "pkg:npm/example"}, "package", "pkg:npm/example"},
		{"image_digest/primary", router.Anchors{ImageDigest: "sha256:abcd"}, "image_digest", "sha256:abcd"},
		{"image_digest/subject_digest", router.Anchors{ImageDigest: "sha256:abcd"}, "subject_digest", "sha256:abcd"},
		{"image_digest/digest", router.Anchors{ImageDigest: "sha256:abcd"}, "digest", "sha256:abcd"},
		{"image_digest/source_digest", router.Anchors{ImageDigest: "sha256:abcd"}, "source_digest", "sha256:abcd"},
		{"image_digest/artifact_digest", router.Anchors{ImageDigest: "sha256:abcd"}, "artifact_digest", "sha256:abcd"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// gamma_a sorts ahead of gamma_z by name; anchor must lift gamma_z first.
			tools := []registry.ToolDefinition{
				def("gamma_a", "Locates the zebra.", "name"),
				def("gamma_z", "Locates the zebra.", tc.matchingProp),
			}
			got := rankWith(t, tools, router.Query{
				Intent:  "zebra",
				Anchors: tc.anchors,
				Limit:   5,
			})
			if len(got) == 0 || got[0].Name != "gamma_z" {
				t.Fatalf("top = %v, want gamma_z first", names(got))
			}
			if got[0].Example[tc.matchingProp] != tc.wantVal {
				t.Errorf("Example[%q] = %#v, want %q", tc.matchingProp, got[0].Example[tc.matchingProp], tc.wantVal)
			}

			// Anchors must NEVER fabricate a match when BM25 score is zero.
			noMatch := rankWith(t, tools, router.Query{
				Intent:  "quasar",
				Anchors: tc.anchors,
				Limit:   5,
			})
			if len(noMatch) != 0 {
				t.Fatalf("no-match intent returned %v, want none", names(noMatch))
			}
		})
	}
}

func TestRankAnchorMatchesAtMostOncePerTool(t *testing.T) {
	t.Parallel()

	// A tool declaring both primary and alias properties must get the same
	// single boost as a tool declaring only one, and example populates only the
	// first matching property.
	tools := []registry.ToolDefinition{
		def("alpha_single", "Locates the zebra.", "subject_digest"),
		def("beta_both", "Locates the zebra.", "subject_digest", "digest"),
	}
	got := rankWith(t, tools, router.Query{
		Intent:  "zebra",
		Anchors: router.Anchors{ImageDigest: "sha256:deadbeef"},
		Limit:   5,
	})
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if got[0].Name != "alpha_single" {
		t.Fatalf("order = %v, want alpha_single first (beta_both must not be double-boosted)", names(got))
	}
	if got[0].Score != got[1].Score {
		t.Fatalf("scores = %v vs %v, want equal (no double boost)", got[0].Score, got[1].Score)
	}
	if got[1].Example["subject_digest"] != "sha256:deadbeef" {
		t.Errorf("beta_both Example[subject_digest] = %v, want sha256:deadbeef", got[1].Example["subject_digest"])
	}
	if _, dup := got[1].Example["digest"]; dup {
		t.Errorf("beta_both Example duplicated image_digest into alias digest: %v", got[1].Example)
	}
}

func TestRankSharedAliasPropertyBoostsAtMostOnce(t *testing.T) {
	t.Parallel()

	// Both ARN and InstanceID alias to "resource". When both anchors are
	// supplied, a tool exposing only "resource" must be boosted once (and its
	// example must keep the higher-priority ARN via example.go's collision
	// guard), so a tool accepting both distinct properties ("arn" and
	// "instance_id") strictly outranks it despite sorting later by name.
	const (
		wantARN        = "arn:aws:ec2:us-east-1:123456789012:instance/i-0123456789abcdef0"
		wantInstanceID = "i-0123456789abcdef0"
	)
	tools := []registry.ToolDefinition{
		def("alpha_resource", "Locates the zebra.", "resource"),
		def("beta_distinct", "Locates the zebra.", "arn", "instance_id"),
	}
	got := rankWith(t, tools, router.Query{
		Intent: "zebra",
		Anchors: router.Anchors{
			ARN:        wantARN,
			InstanceID: wantInstanceID,
		},
		Limit: 5,
	})
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if got[0].Name != "beta_distinct" {
		t.Fatalf("order = %v (scores %v vs %v), want beta_distinct strictly ahead of alpha_resource",
			names(got), got[0].Score, got[1].Score)
	}
	if got[0].Score <= got[1].Score {
		t.Fatalf("beta_distinct score = %v, alpha_resource score = %v; want strictly greater", got[0].Score, got[1].Score)
	}
	if got[0].Example["arn"] != wantARN || got[0].Example["instance_id"] != wantInstanceID {
		t.Errorf("beta_distinct Example = %v, want arn=%q and instance_id=%q", got[0].Example, wantARN, wantInstanceID)
	}
	if got[1].Example["resource"] != wantARN {
		t.Errorf("alpha_resource Example[resource] = %#v, want ARN %q (first-writer wins collision guard)", got[1].Example["resource"], wantARN)
	}
}

func TestRankRealRegistrySecurityCloudAnchorsRankMatchingFirst(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := New(tools, registry.RouterCatalog())

	cases := []struct {
		name      string
		intent    string
		anchors   router.Anchors
		wantProps []string
	}{
		{
			name:      "cve_id",
			intent:    "investigate vulnerability",
			anchors:   router.Anchors{CVEID: "CVE-2024-3094"},
			wantProps: []string{"cve_id", "advisory_id"},
		},
		{
			name:      "account_id",
			intent:    "list resources",
			anchors:   router.Anchors{AccountID: "123456789012"},
			wantProps: []string{"account_id", "account"},
		},
		{
			name:      "arn",
			intent:    "investigate blast radius",
			anchors:   router.Anchors{ARN: "arn:aws:ec2:us-east-1:123456789012:instance/i-01"},
			wantProps: []string{"arn", "resource"},
		},
		{
			name:      "instance_id",
			intent:    "investigate blast radius",
			anchors:   router.Anchors{InstanceID: "i-0123456789abcdef0"},
			wantProps: []string{"instance_id", "resource"},
		},
		{
			name:      "package_id",
			intent:    "package dependencies",
			anchors:   router.Anchors{PackageID: "pkg:npm/lodash"},
			wantProps: []string{"package_id", "package"},
		},
		{
			name:      "image_digest",
			intent:    "container image sbom",
			anchors:   router.Anchors{ImageDigest: "sha256:0123456789abcdef"},
			wantProps: []string{"image_digest", "subject_digest", "digest", "source_digest", "artifact_digest"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{
				Intent:  tc.intent,
				Anchors: tc.anchors,
				Limit:   5,
			}, tools, allowAll)
			if err != nil {
				t.Fatalf("Rank: %v", err)
			}
			if len(got) == 0 {
				t.Fatalf("Rank(%s) returned 0 candidates", tc.name)
			}
			top := got[0]
			schema, ok := top.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("Rank(%s) top candidate %q schema = %T, want map[string]any", tc.name, top.Name, top.InputSchema)
			}
			props := propertySchemas(schema)
			matched := false
			for _, p := range tc.wantProps {
				if _, ok := props[p]; ok {
					matched = true
					break
				}
			}
			if !matched {
				t.Errorf("Rank(%s) top candidate = %q (all=%v), does not accept any of %v",
					tc.name, top.Name, names(got), tc.wantProps)
			}
		})
	}
}

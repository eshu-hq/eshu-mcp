// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// goldenQuery is one pinned ranking: the catalog-free top-5, plus the
// seeded top-5 from the part-C reseed.
type goldenQuery struct {
	Intent          string   `json:"intent"`
	Limit           int      `json:"limit"`
	CatalogFreeTop5 []string `json:"catalog_free_top5"`
	SeededTop5      []string `json:"seeded_top5"`
}

type goldenDoc struct {
	ContractVersion string        `json:"contract_version"`
	Queries         []goldenQuery `json:"queries"`
}

func loadGoldens(t *testing.T) goldenDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "catalog_seeding_goldens.json"))
	if err != nil {
		t.Fatalf("read goldens fixture: %v", err)
	}
	var doc goldenDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode goldens fixture: %v", err)
	}
	if doc.ContractVersion != "v1" {
		t.Fatalf("goldens contract_version = %q, want v1", doc.ContractVersion)
	}
	return doc
}

// TestCatalogSeedingGoldensSeeded pins the part-C seeded ranking for the
// report intents (ownership/leads discovery) and the core-router sanity
// set. A change here means the ranker or the seeded catalog moved —
// intended only with a reseed, which re-fills seeded_top5 from the new
// seed facts.
func TestCatalogSeedingGoldensSeeded(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	if len(tools) == 0 {
		t.Fatal("embedded registry is empty")
	}
	entries := registry.RouterCatalog()
	if len(entries) == 0 {
		t.Fatal("embedded router_catalog is empty")
	}
	r := rank.New(tools, entries)
	doc := loadGoldens(t)
	if len(doc.Queries) == 0 {
		t.Fatal("goldens fixture holds no queries")
	}
	allow := func(string) bool { return true }
	for _, q := range doc.Queries {
		if len(q.SeededTop5) == 0 {
			t.Fatalf("intent %q: goldens fixture has no seeded_top5", q.Intent)
		}
		got, err := r.Rank(context.Background(), router.Query{Intent: q.Intent, Limit: q.Limit}, tools, allow)
		if err != nil {
			t.Fatalf("Rank %q: %v", q.Intent, err)
		}
		top := make([]string, 0, len(got))
		for _, c := range got {
			top = append(top, c.Name)
		}
		if len(top) != len(q.SeededTop5) {
			t.Fatalf("intent %q: top = %v, want %v", q.Intent, top, q.SeededTop5)
		}
		for i := range top {
			if top[i] != q.SeededTop5[i] {
				t.Fatalf("intent %q: top = %v, want %v", q.Intent, top, q.SeededTop5)
			}
		}
	}
}

// TestCatalogSeedingGoldensCatalogFree pins the catalog-free ranking for
// the report intents (ownership/leads discovery) and the core-router sanity
// set: the nil-entries fallback path. A change here means the ranker moved
// under the current contract — intended only with a reseed.
func TestCatalogSeedingGoldensCatalogFree(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	if len(tools) == 0 {
		t.Fatal("embedded registry is empty")
	}
	r := rank.New(tools, nil)
	doc := loadGoldens(t)
	if len(doc.Queries) == 0 {
		t.Fatal("goldens fixture holds no queries")
	}
	allow := func(string) bool { return true }
	for _, q := range doc.Queries {
		got, err := r.Rank(context.Background(), router.Query{Intent: q.Intent, Limit: q.Limit}, tools, allow)
		if err != nil {
			t.Fatalf("Rank %q: %v", q.Intent, err)
		}
		top := make([]string, 0, len(got))
		for _, c := range got {
			top = append(top, c.Name)
		}
		if len(top) != len(q.CatalogFreeTop5) {
			t.Fatalf("intent %q: top = %v, want %v", q.Intent, top, q.CatalogFreeTop5)
		}
		for i := range top {
			if top[i] != q.CatalogFreeTop5[i] {
				t.Fatalf("intent %q: top = %v, want %v", q.Intent, top, q.CatalogFreeTop5)
			}
		}
	}
}

// TestFindToolDiscoversCloudAndIaCResources proves the seeded router_catalog
// ranks list_cloud_resources, count_cloud_resources, and list_iac_resources
// into the top results for their cloud/IaC discovery intents.
func TestFindToolDiscoversCloudAndIaCResources(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []struct {
		intent   string
		wantTool string
	}{
		{intent: "list ec2 instances rds databases s3 buckets", wantTool: "list_cloud_resources"},
		{intent: "count cloud resources grouped by management origin", wantTool: "count_cloud_resources"},
		{intent: "list terraform state resources and backends", wantTool: "list_iac_resources"},
	}

	for _, tc := range cases {
		t.Run(tc.wantTool, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", tc.intent, err)
			}
			for _, cand := range got {
				if cand.Name == tc.wantTool {
					return
				}
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want %q included", tc.intent, names, tc.wantTool)
		})
	}
}

// TestFindToolDiscoversDNSAndTerraformCatalog proves the seeded router_catalog
// ranks list_dns_records, list_terraform_providers, and list_terraform_modules
// into the top results for their DNS and Terraform catalog discovery intents.
func TestFindToolDiscoversDNSAndTerraformCatalog(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []struct {
		intent   string
		wantTool string
	}{
		{intent: "route53 hosted zone dns records", wantTool: "list_dns_records"},
		{intent: "which repos use aws terraform provider below 5", wantTool: "list_terraform_providers"},
		{intent: "which repos consume terraform module versions", wantTool: "list_terraform_modules"},
	}

	for _, tc := range cases {
		t.Run(tc.wantTool, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", tc.intent, err)
			}
			for _, cand := range got {
				if cand.Name == tc.wantTool {
					return
				}
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want %q included", tc.intent, names, tc.wantTool)
		})
	}
}

// TestFindToolDiscoversTraceRepoToInfrastructure proves the seeded
// router_catalog ranks trace_repo_to_infrastructure into the top results for
// its repository deployed-infrastructure discovery intents.
func TestFindToolDiscoversTraceRepoToInfrastructure(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []string{
		"deployed infrastructure for repo",
		"what cloud resources does this repo deploy",
		"trace repo to cloud resources and dns",
		"terraform state cloud resources for repo",
	}

	for _, intent := range cases {
		t.Run(intent, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", intent, err)
			}
			for _, cand := range got {
				if cand.Name == "trace_repo_to_infrastructure" {
					return
				}
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want %q included", intent, names, "trace_repo_to_infrastructure")
		})
	}
}

// TestFindToolDiscoversDeploymentConfigInventory proves the seeded
// router_catalog ranks list_deployment_config_inventory into the top results
// for its deployment-config discovery intents.
func TestFindToolDiscoversDeploymentConfigInventory(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []string{
		"list datasources in deployment config",
		"find jndi resources across services",
		"servlet declarations in web xml",
		"secret references in java properties and jinja2 templates",
	}

	for _, intent := range cases {
		t.Run(intent, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", intent, err)
			}
			for _, cand := range got {
				if cand.Name == "list_deployment_config_inventory" {
					return
				}
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want %q included", intent, names, "list_deployment_config_inventory")
		})
	}
}

// TestFindToolDiscoversToxicCombinationsAndHostBlastRadius proves the seeded
// router_catalog ranks list_toxic_exposure_combinations and
// investigate_host_blast_radius into the top results for their intents.
func TestFindToolDiscoversToxicCombinationsAndHostBlastRadius(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []struct {
		intent   string
		wantTool string
	}{
		{intent: "toxic exposure combinations", wantTool: "list_toxic_exposure_combinations"},
		{intent: "ec2 internet exposed imds wildcard findings", wantTool: "list_toxic_exposure_combinations"},
		{intent: "host security risk findings", wantTool: "list_toxic_exposure_combinations"},
		{intent: "toxic combination attack paths", wantTool: "list_toxic_exposure_combinations"},
		{intent: "host blast radius dossier", wantTool: "investigate_host_blast_radius"},
		{intent: "ec2 host security triage", wantTool: "investigate_host_blast_radius"},
		{intent: "iam escalation and lateral reachability for instance", wantTool: "investigate_host_blast_radius"},
		{intent: "forensic log locations for ec2 host", wantTool: "investigate_host_blast_radius"},
	}

	for _, tc := range cases {
		t.Run(tc.intent, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", tc.intent, err)
			}
			for _, cand := range got {
				if cand.Name == tc.wantTool {
					return
				}
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want %q included", tc.intent, names, tc.wantTool)
		})
	}
}

// TestFindToolDiscoversSecurityFindings proves the seeded router_catalog ranks
// list_security_findings into the top results for its cloud security finding
// intents.
func TestFindToolDiscoversSecurityFindings(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	intents := []string{
		"list cloud security findings",
		"guardduty securityhub inspector2 config findings",
		"active cloud security threats and vulnerabilities",
		"security findings affecting aws resource or account",
	}

	for _, intent := range intents {
		t.Run(intent, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", intent, err)
			}
			for _, cand := range got {
				if cand.Name == "list_security_findings" {
					return
				}
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want list_security_findings included", intent, names)
		})
	}
}

// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedShapesCanonicalPublisherContract(t *testing.T) {
	t.Parallel()

	path := filepath.Join("contracts", "shared-shapes", "v1", "SHARED_SHAPES.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc := string(raw)

	for _, want := range []string{
		"[`eshu-sdk`](https://github.com/eshu-hq/eshu-sdk) is the single canonical",
		"`eshu-mcp` consumes",
		"does **not** republish or vendor them",
		"`eshu-sdk` wins",
		"`eshu-sdk/wirecontract`",
		"`eshu-sdk/runtimecontract`",
		"`application/eshu.envelope+json`",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%s missing canonical publisher clause %q", path, want)
		}
	}

	for _, forbidden := range []string{
		"e4c385f4",
		"e4c385f493494ed9d6c7f192b04ce0255361f621",
		"Publisher is this repository",
		"This repository publishes that contract",
	} {
		if strings.Contains(doc, forbidden) {
			t.Errorf("%s still contains legacy publisher claim %q", path, forbidden)
		}
	}
}

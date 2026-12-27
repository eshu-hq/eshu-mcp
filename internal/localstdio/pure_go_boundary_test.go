// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPureGoBoundaryNoCGONoCoreInternalImports(t *testing.T) {
	t.Parallel()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))

	cmd := exec.Command("go", "list", "-deps", "-json", "./...")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CGO_ENABLED=0 go list -deps -json ./... failed: %v\n%s", err, string(out))
	}

	type pkgInfo struct {
		ImportPath string   `json:"ImportPath"`
		CgoFiles   []string `json:"CgoFiles"`
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var info pkgInfo
		if err := dec.Decode(&info); err != nil {
			t.Fatalf("decode go list pkg: %v", err)
		}
		if len(info.CgoFiles) > 0 {
			t.Errorf("package %q has CgoFiles=%v under CGO_ENABLED=0", info.ImportPath, info.CgoFiles)
		}
		if info.ImportPath == "runtime/cgo" {
			t.Error("dependency graph pulled in runtime/cgo")
		}
		if strings.Contains(info.ImportPath, "github.com/eshu-hq/eshu/go/internal") {
			t.Errorf("forbidden core internal import %q", info.ImportPath)
		}
	}
}

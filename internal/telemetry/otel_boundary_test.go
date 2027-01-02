// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package telemetry

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const (
	otelExportersImport = "go.opentelemetry.io/otel/exporters"
	otelSDKMetricImport = "go.opentelemetry.io/otel/sdk/metric"
	otelSDKTraceImport  = "go.opentelemetry.io/otel/sdk/trace"
)

// TestOTELSDKBoundaryNoDirectExportersOrProviderConstruction enforces that
// non-test packages in eshu-mcp route OpenTelemetry SDK and exporter wiring
// exclusively through github.com/eshu-hq/eshu-sdk/otel.
func TestOTELSDKBoundaryNoDirectExportersOrProviderConstruction(t *testing.T) {
	t.Parallel()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(file)))

	var (
		scanned    int
		sawMain    bool
		sawTelem   bool
		violations []string
	)
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		scanned++
		if rel == "cmd/eshu-mcp/main.go" {
			sawMain = true
		}
		if rel == "internal/telemetry/telemetry.go" {
			sawTelem = true
		}
		fileViolations, err := checkOTELBoundarySource(rel, src)
		if err != nil {
			return err
		}
		violations = append(violations, fileViolations...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo for OTEL boundary check: %v", err)
	}
	if scanned == 0 || !sawMain || !sawTelem {
		t.Fatalf("incomplete OTEL boundary scan: scanned=%d sawMain=%v sawTelem=%v", scanned, sawMain, sawTelem)
	}
	for _, v := range violations {
		t.Error(v)
	}
}

// TestOTELSDKBoundaryDetectsForbiddenImportsAndConstructors verifies the
// boundary checker catches direct exporter imports and custom provider
// construction (including aliased and dot imports) while allowing eshu-sdk/otel
// and OTEL API imports.
func TestOTELSDKBoundaryDetectsForbiddenImportsAndConstructors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		src       string
		wantMatch string
	}{
		{
			name: "allowed_sdk_and_api_imports",
			src: `package sample
import (
	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)
var _ = sdkotel.DefaultGoMemLimitMetricName
var _ metric.MeterProvider
var _ trace.TracerProvider
`,
			wantMatch: "",
		},
		{
			name: "forbidden_prometheus_exporter_import",
			src: `package sample
import _ "go.opentelemetry.io/otel/exporters/prometheus"
`,
			wantMatch: "forbidden OTEL exporter import",
		},
		{
			name: "forbidden_otlp_exporter_import",
			src: `package sample
import _ "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
`,
			wantMatch: "forbidden OTEL exporter import",
		},
		{
			name: "forbidden_sdkmetric_NewMeterProvider",
			src: `package sample
import sdkmetric "go.opentelemetry.io/otel/sdk/metric"
func f() { _ = sdkmetric.NewMeterProvider() }
`,
			wantMatch: "sdkmetric.NewMeterProvider",
		},
		{
			name: "forbidden_default_alias_NewTracerProvider",
			src: `package sample
import "go.opentelemetry.io/otel/sdk/trace"
func f() { _ = trace.NewTracerProvider() }
`,
			wantMatch: "sdktrace.NewTracerProvider",
		},
		{
			name: "forbidden_dot_import_NewMeterProvider",
			src: `package sample
import . "go.opentelemetry.io/otel/sdk/metric"
func f() { _ = NewMeterProvider() }
`,
			wantMatch: "sdkmetric.NewMeterProvider",
		},
		{
			name: "forbidden_dot_import_parenthesized_NewMeterProvider",
			src: `package sample
import . "go.opentelemetry.io/otel/sdk/metric"
func f() { _ = (NewMeterProvider)() }
`,
			wantMatch: "sdkmetric.NewMeterProvider",
		},
		{
			name: "forbidden_dot_import_non_call_NewMeterProvider",
			src: `package sample
import . "go.opentelemetry.io/otel/sdk/metric"
var fn = NewMeterProvider
`,
			wantMatch: "sdkmetric.NewMeterProvider",
		},
		{
			name: "forbidden_dot_import_non_call_NewTracerProvider",
			src: `package sample
import . "go.opentelemetry.io/otel/sdk/trace"
var fn = NewTracerProvider
`,
			wantMatch: "sdktrace.NewTracerProvider",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			violations, err := checkOTELBoundarySource(tc.name+".go", []byte(tc.src))
			if err != nil {
				t.Fatalf("checkOTELBoundarySource: %v", err)
			}
			if tc.wantMatch == "" {
				if len(violations) != 0 {
					t.Fatalf("got unexpected violations: %v", violations)
				}
				return
			}
			found := false
			for _, v := range violations {
				if strings.Contains(v, tc.wantMatch) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("violations = %v, want match %q", violations, tc.wantMatch)
			}
		})
	}
}

func checkOTELBoundarySource(filename string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}

	var (
		violations   []string
		metricIdents = make(map[string]bool)
		traceIdents  = make(map[string]bool)
		dotMetric    bool
		dotTrace     bool
	)

	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		pos := fset.Position(imp.Pos())
		if importPath == otelExportersImport || strings.HasPrefix(importPath, otelExportersImport+"/") {
			violations = append(violations, fmt.Sprintf("%s:%d: forbidden OTEL exporter import %q (route through github.com/eshu-hq/eshu-sdk/otel)", pos.Filename, pos.Line, importPath))
		}
		switch importPath {
		case otelSDKMetricImport:
			alias := "metric"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			switch alias {
			case "_":
			case ".":
				dotMetric = true
			default:
				metricIdents[alias] = true
			}
		case otelSDKTraceImport:
			alias := "trace"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			switch alias {
			case "_":
			case ".":
				dotTrace = true
			default:
				traceIdents[alias] = true
			}
		}
	}

	if len(metricIdents) == 0 && len(traceIdents) == 0 && !dotMetric && !dotTrace {
		return violations, nil
	}

	var inspect func(ast.Node) bool
	inspect = func(n ast.Node) bool {
		switch expr := n.(type) {
		case *ast.SelectorExpr:
			if ident, ok := expr.X.(*ast.Ident); ok {
				pos := fset.Position(expr.Pos())
				if metricIdents[ident.Name] && expr.Sel.Name == "NewMeterProvider" {
					violations = append(violations, fmt.Sprintf("%s:%d: forbidden sdkmetric.NewMeterProvider construction outside github.com/eshu-hq/eshu-sdk/otel", pos.Filename, pos.Line))
				}
				if traceIdents[ident.Name] && expr.Sel.Name == "NewTracerProvider" {
					violations = append(violations, fmt.Sprintf("%s:%d: forbidden sdktrace.NewTracerProvider construction outside github.com/eshu-hq/eshu-sdk/otel", pos.Filename, pos.Line))
				}
				return false
			}
			// Walk expr.X with the same checker (catches chained calls such as
			// sdkmetric.NewMeterProvider().Meter("x") and (NewMeterProvider)().Meter("x"))
			// while skipping expr.Sel so dot imports do not false-match field/method names.
			ast.Inspect(expr.X, inspect)
			return false
		case *ast.Ident:
			pos := fset.Position(expr.Pos())
			if dotMetric && expr.Name == "NewMeterProvider" {
				violations = append(violations, fmt.Sprintf("%s:%d: forbidden sdkmetric.NewMeterProvider construction outside github.com/eshu-hq/eshu-sdk/otel", pos.Filename, pos.Line))
			}
			if dotTrace && expr.Name == "NewTracerProvider" {
				violations = append(violations, fmt.Sprintf("%s:%d: forbidden sdktrace.NewTracerProvider construction outside github.com/eshu-hq/eshu-sdk/otel", pos.Filename, pos.Line))
			}
		}
		return true
	}
	ast.Inspect(file, inspect)

	return violations, nil
}

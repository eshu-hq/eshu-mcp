// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed contracts/tool-registry/v1/tool_definitions.json
var definitionsJSON []byte

// ToolAnnotations describes behavioral hints for an MCP tool per the MCP
// specification. Every Eshu MCP tool is strictly read-only, non-destructive,
// idempotent, and closed-world over the indexed context graph.
//
// Fields deliberately omit `omitempty` so `false` values for destructiveHint
// and openWorldHint are emitted explicitly on the wire.
type ToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

// ReadOnlyAnnotations returns a fresh copy of the canonical read-only tool
// annotations attached to every served Eshu MCP tool.
func ReadOnlyAnnotations() *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    true,
		DestructiveHint: false,
		IdempotentHint:  true,
		OpenWorldHint:   false,
	}
}

func cloneAnnotations(a *ToolAnnotations) *ToolAnnotations {
	if a == nil {
		return ReadOnlyAnnotations()
	}
	cp := *a
	return &cp
}

// ToolDefinition is one served tool: the name, description, and input
// schema tools/list advertises, seeded verbatim from the source census and
// then deliberately diverged by eshu-hq/eshu-mcp#61 where a handler
// unconditionally requires an argument the source schema omits (the schema
// gains the requirement so call_tool answers mcp_router_invalid_arguments)
// or where the requirement is an anyOf selector group the schema cannot
// express (the description states the selector instead).
type ToolDefinition struct {
	Name         string           `json:"name"`
	Title        string           `json:"title,omitempty"`
	Description  string           `json:"description"`
	InputSchema  any              `json:"inputSchema"`
	OutputSchema map[string]any   `json:"outputSchema,omitempty"`
	Annotations  *ToolAnnotations `json:"annotations,omitempty"`
}

type definitionsSourceBounds struct {
	ContentSearchMaxOffset int      `json:"content_search_max_offset"`
	EnvelopeMIME           string   `json:"envelope_mime"`
	ProtocolVersions       []string `json:"protocol_versions"`
}

// CatalogEntry is one tool's seeded catalog row: the cost class find_tool
// reports, whether the tool is the preferred member of its family, and the
// curated intent phrases the ranker scores above description text. It
// mirrors the in-tree ask-catalog Entry for the fields the router needs;
// the satellite cannot import internal/ask/catalog, so the shape is
// re-declared here and filled from the router_catalog contract section.
type CatalogEntry struct {
	Cost      string   `json:"cost"`
	Canonical bool     `json:"canonical"`
	Intents   []string `json:"intents"`
}

type definitionsDoc struct {
	Source struct {
		Bounds definitionsSourceBounds `json:"bounds"`
	} `json:"source"`
	RegistryTools []ToolDefinition          `json:"registry_tools"`
	RouterTools   []ToolDefinition          `json:"router_tools"`
	Examples      map[string]map[string]any `json:"examples"`
	CoreRouter    []string                  `json:"core_router_names"`
	Hidden        []string                  `json:"production_hidden"`
	// RouterCatalog holds the seeded cost/canonical/intents rows keyed by
	// tool name. Contracts predating the section decode a nil map, which
	// the ranker treats as catalog-free (today's behavior). A malformed
	// section fails the shared decode above, like any corrupt contract.
	RouterCatalog map[string]CatalogEntry `json:"router_catalog"`
}

var (
	definitionsOnce sync.Once
	definitions     definitionsDoc
	definitionsErr  error
)

func loadDefinitions() (definitionsDoc, error) {
	definitionsOnce.Do(func() {
		var decoded definitionsDoc
		if err := json.Unmarshal(definitionsJSON, &decoded); err != nil {
			definitionsErr = fmt.Errorf("registry: decode embedded tool_definitions.json: %w", err)
			return
		}
		definitions = decoded
	})
	return definitions, definitionsErr
}

// Definitions reports the served registry tools in contract registration
// order. The returned slice is a copy; mutating it cannot change the served
// registry.
func Definitions() []ToolDefinition {
	doc, err := loadDefinitions()
	if err != nil {
		return nil
	}
	out := make([]ToolDefinition, len(doc.RegistryTools))
	for i, tool := range doc.RegistryTools {
		tool.Annotations = cloneAnnotations(tool.Annotations)
		out[i] = tool
	}
	return out
}

// Definition returns the served definition of the named registry tool.
func Definition(name string) (ToolDefinition, bool) {
	doc, err := loadDefinitions()
	if err != nil {
		return ToolDefinition{}, false
	}
	for _, tool := range doc.RegistryTools {
		if tool.Name == name {
			tool.Annotations = cloneAnnotations(tool.Annotations)
			return tool, true
		}
	}
	return ToolDefinition{}, false
}

// RouterTools returns the find_tool and call_tool definitions tools/list
// serves on the router surfaces, in serve order.
func RouterTools() []ToolDefinition {
	doc, err := loadDefinitions()
	if err != nil {
		return nil
	}
	out := make([]ToolDefinition, len(doc.RouterTools))
	for i, tool := range doc.RouterTools {
		tool.Annotations = cloneAnnotations(tool.Annotations)
		out[i] = tool
	}
	return out
}

// RouterCatalog reports the seeded catalog rows keyed by tool name, for
// the ranker to score intents and report cost and canonical marks. A
// contract predating the router_catalog section — or a load failure —
// yields nil, and the ranker treats nil as catalog-free, today's exact
// behavior. The returned map and intent slices are copies; mutating them
// cannot change the served registry.
func RouterCatalog() map[string]CatalogEntry {
	doc, err := loadDefinitions()
	if err != nil {
		return nil
	}
	if len(doc.RouterCatalog) == 0 {
		return nil
	}
	out := make(map[string]CatalogEntry, len(doc.RouterCatalog))
	for name, entry := range doc.RouterCatalog {
		out[name] = CatalogEntry{
			Cost:      entry.Cost,
			Canonical: entry.Canonical,
			Intents:   append([]string(nil), entry.Intents...),
		}
	}
	return out
}

// Example returns a copy of the curated example arguments handed back for a
// registered tool: the required-only ExampleArguments, plus the first
// optional property (in name order) that lets the route resolve when the
// tool needs one of several selectors its schema cannot mark required.
func Example(name string) (map[string]any, bool) {
	doc, err := loadDefinitions()
	if err != nil {
		return nil, false
	}
	example, ok := doc.Examples[name]
	if !ok {
		return nil, false
	}
	out := make(map[string]any, len(example))
	for key, value := range example {
		out[key] = value
	}
	return out, true
}

// RequiredArguments returns the schema-required argument names of a tool in
// schema order, for the empty-path-segment refusal.
func RequiredArguments(tool string) []string {
	definition, ok := Definition(tool)
	if !ok {
		return nil
	}
	schema, ok := definition.InputSchema.(map[string]any)
	if !ok {
		return nil
	}
	raw, ok := schema["required"].([]any)
	if !ok {
		return nil
	}
	var names []string
	for _, value := range raw {
		if name, ok := value.(string); ok {
			names = append(names, name)
		}
	}
	return names
}

// CoreRouterNames returns the core high-traffic tool set the core_router
// surface advertises beside find_tool and call_tool, in serve order.
func CoreRouterNames() []string {
	doc, err := loadDefinitions()
	if err != nil {
		return nil
	}
	out := make([]string, len(doc.CoreRouter))
	copy(out, doc.CoreRouter)
	return out
}

// SourceBounds reports versioned source facts the dispatch bounds depend
// on: the content-search max offset for budget paging, the envelope MIME,
// and the negotiated MCP protocol versions.
func SourceBounds() (maxOffset int, mime string, protocols []string) {
	doc, err := loadDefinitions()
	if err != nil {
		return 0, "", nil
	}
	bounds := doc.Source.Bounds
	out := make([]string, len(bounds.ProtocolVersions))
	copy(out, bounds.ProtocolVersions)
	return bounds.ContentSearchMaxOffset, bounds.EnvelopeMIME, out
}

// ProductionHidden reports the tools the production query profile hides
// from tools/list. Hidden tools stay callable; the gate is advertisement.
func ProductionHidden() map[string]bool {
	doc, err := loadDefinitions()
	if err != nil {
		return nil
	}
	hidden := make(map[string]bool, len(doc.Hidden))
	for _, name := range doc.Hidden {
		hidden[name] = true
	}
	return hidden
}

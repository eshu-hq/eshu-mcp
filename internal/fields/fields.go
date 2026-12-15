// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package fields

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
)

const (
	// ArgumentName is the tool argument that selects item fields.
	ArgumentName = "fields"
	// MaxFields is the most field paths one request may name.
	MaxFields = 64
	// MaxDepth is the most dot-separated segments one field path may have.
	MaxDepth = 4
	// maxPathBytes bounds one path so a rejection never echoes a large value.
	maxPathBytes = 128
)

// Hint tells a caller how to shrink a truncated or budget-paged response.
const Hint = `pass fields (for example ["name","metadata.kind"]) to return only those fields of each item`

// Property returns a fresh input-schema property for the fields argument.
func Property() map[string]any {
	return map[string]any{
		"type":        "array",
		"items":       map[string]any{"type": "string"},
		"maxItems":    MaxFields,
		"description": "Optional dot-path field names to include in each returned item (pagination and truth metadata are always preserved).",
	}
}

// Set is a validated sparse fieldset. The zero value selects everything.
type Set struct {
	root tree
}

// tree maps a path segment to the segments requested below it. A nil subtree
// selects the whole value.
type tree map[string]tree

// Parse validates paths and builds a Set. No paths yields the empty Set.
func Parse(paths []string) (Set, error) {
	if len(paths) > MaxFields {
		return Set{}, fmt.Errorf("fields accepts at most %d paths, got %d", MaxFields, len(paths))
	}
	root := tree{}
	for index, path := range paths {
		if len(path) > maxPathBytes {
			return Set{}, fmt.Errorf("fields[%d] is longer than %d bytes", index, maxPathBytes)
		}
		segments := strings.Split(path, ".")
		if len(segments) > MaxDepth {
			return Set{}, fmt.Errorf("fields[%d] %q is deeper than %d segments", index, path, MaxDepth)
		}
		for _, segment := range segments {
			if !validSegment(segment) {
				return Set{}, fmt.Errorf("fields[%d] %q must be dot-separated names of letters, digits, '_' or '-'", index, path)
			}
		}
		root.add(segments)
	}
	if len(root) == 0 {
		return Set{}, nil
	}
	return Set{root: root}, nil
}

// Empty reports whether s selects everything.
func (s Set) Empty() bool { return len(s.root) == 0 }

// Split returns args without the fields argument and the fieldset it named.
// It never mutates args. A missing, null, or empty fields argument yields the
// empty Set; any other shape is an error.
func Split(args map[string]any) (map[string]any, Set, error) {
	raw, present := args[ArgumentName]
	if !present {
		return args, Set{}, nil
	}
	clean := maps.Clone(args)
	delete(clean, ArgumentName)
	var paths []string
	switch values := raw.(type) {
	case nil:
	case []string:
		paths = values
	case []any:
		paths = make([]string, len(values))
		for index, value := range values {
			path, ok := value.(string)
			if !ok {
				return clean, Set{}, fmt.Errorf("fields[%d] must be a string", index)
			}
			paths[index] = path
		}
	default:
		return clean, Set{}, errors.New("fields must be an array of strings")
	}
	set, err := Parse(paths)
	return clean, set, err
}

// ProjectRaw projects a raw JSON payload while keeping JSON numbers exact.
// When s is empty or raw cannot be decoded/encoded, it returns raw unchanged.
func (s Set) ProjectRaw(raw json.RawMessage) json.RawMessage {
	if s.Empty() || len(raw) == 0 {
		return raw
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return raw
	}
	encoded, err := json.Marshal(s.Project(decoded))
	if err != nil {
		return raw
	}
	return json.RawMessage(encoded)
}

func validSegment(segment string) bool {
	if segment == "" {
		return false
	}
	for _, char := range segment {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '_', char == '-':
		default:
			return false
		}
	}
	return true
}

// add merges one path into t. A shorter path wins over a longer one below it.
func (t tree) add(segments []string) {
	head, rest := segments[0], segments[1:]
	child, present := t[head]
	switch {
	case len(rest) == 0:
		t[head] = nil
	case present && child == nil:
	default:
		if child == nil {
			child = tree{}
			t[head] = child
		}
		child.add(rest)
	}
}

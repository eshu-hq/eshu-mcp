// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

func unsupportedFilesMetaKey(worktreeID string) string {
	return "unsupported_files:" + worktreeID
}

func unsupportedExtensionsMetaKey(worktreeID string) string {
	return "unsupported_extensions:" + worktreeID
}

func skippedFileBlockersMetaKey(worktreeID string) string {
	return "skipped_file_blockers:" + worktreeID
}

type coverageMeta struct {
	skippedFiles           []string
	skippedFileBlockers    []SkippedFileBlocker
	unsupportedFileCount   int
	unsupportedExtensions  []string
	unsupportedByExtension map[string]int
}

// loadCoverageMeta reads skipped_files, skipped_file_blockers,
// unsupported_files, and unsupported_extensions metadata for worktreeID.
// Missing rows map to empty/zero values; malformed JSON, wrong JSON types,
// or negative integers fail closed with a wrapped error naming the meta key.
func (s *Store) loadCoverageMeta(ctx context.Context, worktreeID string) (coverageMeta, error) {
	var out coverageMeta

	skippedKey := skippedFilesMetaKey(worktreeID)
	if raw, ok, err := s.readMetaValue(ctx, skippedKey); err != nil {
		return coverageMeta{}, err
	} else if ok {
		paths, parseErr := parseStrictMetaPathList(skippedKey, raw)
		if parseErr != nil {
			return coverageMeta{}, parseErr
		}
		out.skippedFiles = paths
	}

	blockersKey := skippedFileBlockersMetaKey(worktreeID)
	if raw, ok, err := s.readMetaValue(ctx, blockersKey); err != nil {
		return coverageMeta{}, err
	} else if ok {
		blockers, parseErr := parseSkippedFileBlockersMeta(blockersKey, raw)
		if parseErr != nil {
			return coverageMeta{}, parseErr
		}
		out.skippedFileBlockers = blockers
	}

	unsupportedFilesKey := unsupportedFilesMetaKey(worktreeID)
	hasUnsupportedFiles := false
	if raw, ok, err := s.readMetaValue(ctx, unsupportedFilesKey); err != nil {
		return coverageMeta{}, err
	} else if ok {
		hasUnsupportedFiles = true
		parsed, parseErr := parseUnsupportedFilesMeta(unsupportedFilesKey, raw)
		if parseErr != nil {
			return coverageMeta{}, parseErr
		}
		out.unsupportedFileCount = parsed.count
		out.unsupportedExtensions = parsed.extensions
		out.unsupportedByExtension = parsed.byExtension
	}

	unsupportedExtKey := unsupportedExtensionsMetaKey(worktreeID)
	if raw, ok, err := s.readMetaValue(ctx, unsupportedExtKey); err != nil {
		return coverageMeta{}, err
	} else if ok {
		exts, extSum, byExt, parseErr := parseUnsupportedExtensionsMeta(unsupportedExtKey, raw)
		if parseErr != nil {
			return coverageMeta{}, parseErr
		}
		if len(exts) > 0 {
			out.unsupportedExtensions = exts
		}
		if len(byExt) > 0 {
			out.unsupportedByExtension = byExt
		}
		if !hasUnsupportedFiles {
			out.unsupportedFileCount = extSum
		}
	}

	return out, nil
}

func (s *Store) readMetaValue(ctx context.Context, key string) (string, bool, error) {
	var raw string
	err := s.reader.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, s.wrapDBErr("read meta "+key, err)
	}
	return raw, true, nil
}

func parseStrictJSONStringSlice(key, raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' || !json.Valid([]byte(trimmed)) {
		return nil, fmt.Errorf("parse meta %q: expected JSON string array", key)
	}
	var ptrs []*string
	if err := json.Unmarshal([]byte(trimmed), &ptrs); err != nil {
		return nil, fmt.Errorf("parse meta %q: %w", key, err)
	}
	out := make([]string, 0, len(ptrs))
	for i, p := range ptrs {
		if p == nil {
			return nil, fmt.Errorf("parse meta %q: element %d must be a string, got null", key, i)
		}
		out = append(out, *p)
	}
	return out, nil
}

func parseStrictMetaPathList(key, raw string) ([]string, error) {
	items, err := parseStrictJSONStringSlice(key, raw)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		norm := normalizeRelFilePath(item)
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	if len(out) == 0 {
		return nil, nil
	}
	sort.Strings(out)
	return out, nil
}

func parseStrictNonNegativeInt(key, raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || !json.Valid([]byte(trimmed)) {
		return 0, fmt.Errorf("parse meta %q: expected non-negative integer", key)
	}
	if trimmed[0] != '-' && (trimmed[0] < '0' || trimmed[0] > '9') {
		return 0, fmt.Errorf("parse meta %q: expected non-negative integer", key)
	}
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse meta %q: expected non-negative integer: %w", key, err)
	}
	if n < 0 {
		return 0, fmt.Errorf("parse meta %q: count %d must be non-negative", key, n)
	}
	if n > int64(math.MaxInt) {
		return 0, fmt.Errorf("parse meta %q: count %d overflows int", key, n)
	}
	return int(n), nil
}

type unsupportedFilesMeta struct {
	count       int
	extensions  []string
	byExtension map[string]int
}

func parseUnsupportedFilesMeta(key, raw string) (unsupportedFilesMeta, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 {
		return unsupportedFilesMeta{}, fmt.Errorf("parse meta %q: empty metadata value", key)
	}
	switch trimmed[0] {
	case '[':
		paths, err := parseStrictMetaPathList(key, trimmed)
		if err != nil {
			return unsupportedFilesMeta{}, err
		}
		return unsupportedFilesMeta{count: len(paths)}, nil
	case '{':
		return parseUnsupportedFilesObjectMeta(key, trimmed)
	default:
		count, err := parseStrictNonNegativeInt(key, trimmed)
		if err != nil {
			return unsupportedFilesMeta{}, err
		}
		return unsupportedFilesMeta{count: count}, nil
	}
}

// parseUnsupportedFilesObjectMeta parses the canonical upstream object
// {"total":N,"by_extension":{".vue":2}}. Unknown fields, a missing or
// non-integer total, and negative or overflowing extension counts fail
// closed. {"total":0,"by_extension":{}} maps to zero with nil extensions
// and a nil map so fully indexed repos keep exact truth.
func parseUnsupportedFilesObjectMeta(key, trimmed string) (unsupportedFilesMeta, error) {
	var obj struct {
		Total       json.RawMessage `json:"total"`
		ByExtension json.RawMessage `json:"by_extension"`
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return unsupportedFilesMeta{}, fmt.Errorf("parse meta %q: %w", key, err)
	}
	if err := requireJSONEOF(dec); err != nil {
		return unsupportedFilesMeta{}, fmt.Errorf("parse meta %q: %w", key, err)
	}
	if len(obj.Total) == 0 {
		return unsupportedFilesMeta{}, fmt.Errorf("parse meta %q: missing total", key)
	}
	total, err := parseStrictNonNegativeInt(key, string(obj.Total))
	if err != nil {
		return unsupportedFilesMeta{}, err
	}
	out := unsupportedFilesMeta{count: total}
	if len(obj.ByExtension) == 0 {
		return out, nil
	}
	if string(obj.ByExtension) == "null" {
		return unsupportedFilesMeta{}, fmt.Errorf("parse meta %q: by_extension must be an object, got null", key)
	}
	byExt, exts, _, err := parseExtensionCountMap(key, obj.ByExtension)
	if err != nil {
		return unsupportedFilesMeta{}, err
	}
	out.extensions = exts
	out.byExtension = byExt
	return out, nil
}

func requireJSONEOF(dec *json.Decoder) error {
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON value")
		}
		return err
	}
	return nil
}

// parseExtensionCountMap parses {".vue":2} strictly: every value must be a
// non-negative integer and the sum must not overflow int. Zero counts and
// blank keys are dropped, so an all-zero map yields nil outputs.
func parseExtensionCountMap(key string, raw json.RawMessage) (map[string]int, []string, int, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, nil, 0, fmt.Errorf("parse meta %q: %w", key, err)
	}
	byExt := make(map[string]int, len(rawMap))
	var total int64
	for extKey, valRaw := range rawMap {
		count, err := parseStrictNonNegativeInt(key, string(valRaw))
		if err != nil {
			return nil, nil, 0, err
		}
		if count == 0 {
			continue
		}
		if int64(count) > int64(math.MaxInt)-total {
			return nil, nil, 0, fmt.Errorf("parse meta %q: extension count sum overflows int", key)
		}
		total += int64(count)
		ext := strings.TrimSpace(extKey)
		if ext == "" {
			continue
		}
		byExt[ext] = count
	}
	if len(byExt) == 0 {
		return nil, nil, int(total), nil
	}
	exts := make([]string, 0, len(byExt))
	for ext := range byExt {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	return byExt, exts, int(total), nil
}

func parseSkippedFileBlockersMeta(key, raw string) ([]SkippedFileBlocker, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, fmt.Errorf("parse meta %q: expected JSON array of skipped file blockers", key)
	}
	type rawBlocker struct {
		Path        *string `json:"path"`
		BlockerKind *string `json:"blocker_kind"`
		Detail      *string `json:"detail"`
	}
	var ptrs []*rawBlocker
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ptrs); err != nil {
		return nil, fmt.Errorf("parse meta %q: %w", key, err)
	}
	if err := requireJSONEOF(dec); err != nil {
		return nil, fmt.Errorf("parse meta %q: %w", key, err)
	}
	out := make([]SkippedFileBlocker, 0, len(ptrs))
	for i, p := range ptrs {
		if p == nil {
			return nil, fmt.Errorf("parse meta %q: element %d must be an object, got null", key, i)
		}
		if p.Path == nil || strings.TrimSpace(*p.Path) == "" {
			return nil, fmt.Errorf("parse meta %q: element %d missing path", key, i)
		}
		if p.BlockerKind == nil || strings.TrimSpace(*p.BlockerKind) == "" {
			return nil, fmt.Errorf("parse meta %q: element %d missing blocker_kind", key, i)
		}
		detail := ""
		if p.Detail != nil {
			detail = strings.TrimSpace(*p.Detail)
		}
		out = append(out, SkippedFileBlocker{
			Path:        strings.TrimSpace(*p.Path),
			BlockerKind: strings.TrimSpace(*p.BlockerKind),
			Detail:      detail,
		})
	}
	if len(out) == 0 {
		return nil, nil
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].BlockerKind != out[j].BlockerKind {
			return out[i].BlockerKind < out[j].BlockerKind
		}
		return out[i].Detail < out[j].Detail
	})
	return out, nil
}

func parseUnsupportedExtensionsMeta(key, raw string) ([]string, int, map[string]int, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || !json.Valid([]byte(trimmed)) {
		return nil, 0, nil, fmt.Errorf("parse meta %q: expected JSON object or string array", key)
	}
	switch trimmed[0] {
	case '[':
		items, err := parseStrictJSONStringSlice(key, trimmed)
		if err != nil {
			return nil, 0, nil, err
		}
		seen := make(map[string]struct{}, len(items))
		out := make([]string, 0, len(items))
		for _, item := range items {
			ext := strings.TrimSpace(item)
			if ext == "" {
				continue
			}
			if _, dup := seen[ext]; dup {
				continue
			}
			seen[ext] = struct{}{}
			out = append(out, ext)
		}
		if len(out) == 0 {
			return nil, 0, nil, nil
		}
		sort.Strings(out)
		return out, 0, nil, nil
	case '{':
		byExt, exts, total, err := parseExtensionCountMap(key, json.RawMessage(trimmed))
		if err != nil {
			return nil, 0, nil, err
		}
		return exts, total, byExt, nil
	default:
		return nil, 0, nil, fmt.Errorf("parse meta %q: expected JSON object or string array", key)
	}
}

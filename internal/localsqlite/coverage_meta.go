// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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

type coverageMeta struct {
	skippedFiles          []string
	unsupportedFileCount  int
	unsupportedExtensions []string
}

// loadCoverageMeta reads skipped_files, unsupported_files, and
// unsupported_extensions metadata for worktreeID. Missing rows map to
// empty/zero values; malformed JSON, wrong JSON types, or negative integers
// fail closed with a wrapped error naming the meta key.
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

	unsupportedFilesKey := unsupportedFilesMetaKey(worktreeID)
	hasUnsupportedFiles := false
	if raw, ok, err := s.readMetaValue(ctx, unsupportedFilesKey); err != nil {
		return coverageMeta{}, err
	} else if ok {
		hasUnsupportedFiles = true
		count, parseErr := parseUnsupportedFilesMeta(unsupportedFilesKey, raw)
		if parseErr != nil {
			return coverageMeta{}, parseErr
		}
		out.unsupportedFileCount = count
	}

	unsupportedExtKey := unsupportedExtensionsMetaKey(worktreeID)
	if raw, ok, err := s.readMetaValue(ctx, unsupportedExtKey); err != nil {
		return coverageMeta{}, err
	} else if ok {
		exts, extSum, parseErr := parseUnsupportedExtensionsMeta(unsupportedExtKey, raw)
		if parseErr != nil {
			return coverageMeta{}, parseErr
		}
		out.unsupportedExtensions = exts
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

func parseUnsupportedFilesMeta(key, raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, fmt.Errorf("parse meta %q: empty metadata value", key)
	}
	if trimmed[0] == '[' {
		paths, err := parseStrictMetaPathList(key, trimmed)
		if err != nil {
			return 0, err
		}
		return len(paths), nil
	}
	return parseStrictNonNegativeInt(key, trimmed)
}

func parseUnsupportedExtensionsMeta(key, raw string) ([]string, int, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || !json.Valid([]byte(trimmed)) {
		return nil, 0, fmt.Errorf("parse meta %q: expected JSON object or string array", key)
	}
	switch trimmed[0] {
	case '[':
		items, err := parseStrictJSONStringSlice(key, trimmed)
		if err != nil {
			return nil, 0, err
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
			return nil, 0, nil
		}
		sort.Strings(out)
		return out, 0, nil
	case '{':
		var rawMap map[string]json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &rawMap); err != nil {
			return nil, 0, fmt.Errorf("parse meta %q: %w", key, err)
		}
		seen := make(map[string]struct{}, len(rawMap))
		out := make([]string, 0, len(rawMap))
		var total int64
		for extKey, valRaw := range rawMap {
			count, err := parseStrictNonNegativeInt(key, string(valRaw))
			if err != nil {
				return nil, 0, err
			}
			if count == 0 {
				continue
			}
			if int64(count) > int64(math.MaxInt)-total {
				return nil, 0, fmt.Errorf("parse meta %q: extension count sum overflows int", key)
			}
			total += int64(count)
			ext := strings.TrimSpace(extKey)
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
			return nil, int(total), nil
		}
		sort.Strings(out)
		return out, int(total), nil
	default:
		return nil, 0, fmt.Errorf("parse meta %q: expected JSON object or string array", key)
	}
}

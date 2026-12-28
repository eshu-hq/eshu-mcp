// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
)

func generatedFilesMetaKey(worktreeID string) string {
	return "generated_files:" + worktreeID
}

func skippedFilesMetaKey(worktreeID string) string {
	return "skipped_files:" + worktreeID
}

// LoadDeadCodeSnapshot loads all Schema v2 exact dead-code inputs (symbol_roots,
// generated_files meta, files, skipped_files meta, file_exactness, nodes,
// edges, and exactness_blockers) inside a single read-only SQLite transaction
// so concurrent WAL commits cannot cause torn reads across tables.
func (s *Store) LoadDeadCodeSnapshot(ctx context.Context) (exactdeadcode.Snapshot, error) {
	s.queriesTotal.Add(1)
	if s.schemaVersion < 2 {
		return exactdeadcode.Snapshot{}, fmt.Errorf(
			"%w: LoadDeadCodeSnapshot requires schema v2, found v%d",
			ErrSchemaMismatch,
			s.schemaVersion,
		)
	}

	snap, worktreeRoot, err := s.loadDeadCodeSnapshotTx(ctx)
	if err != nil {
		return exactdeadcode.Snapshot{}, err
	}
	// Populate Go PackageName after the read-only SQLite transaction closes so
	// WAL read locks are never held across filesystem I/O, and hash-verify each
	// file against its snapshotted ContentHash so stale on-disk edits cannot
	// tear the snapshot.
	populateSnapshotGoPackageNames(worktreeRoot, snap.Files)
	return snap, nil
}

func (s *Store) loadDeadCodeSnapshotTx(ctx context.Context) (exactdeadcode.Snapshot, string, error) {
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return exactdeadcode.Snapshot{}, "", s.wrapDBErr("begin dead-code snapshot tx", err)
	}
	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) && s.logger != nil {
			s.logger.Warn("rollback dead-code snapshot tx", "error", rbErr)
		}
	}()

	worktreeID, worktreeRoot, err := s.requireWorktreeTx(ctx, tx)
	if err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}

	snap := exactdeadcode.Snapshot{WorktreeID: worktreeID}
	if snap.Roots, err = s.loadSymbolRootsTx(ctx, tx, worktreeID); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}

	generated, err := s.loadMetaStringListTx(ctx, tx, generatedFilesMetaKey(worktreeID))
	if err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	generatedSet := make(map[string]struct{}, len(generated))
	for _, p := range generated {
		generatedSet[p] = struct{}{}
	}
	for _, r := range snap.Roots {
		if r.Kind == "go.generated_file" {
			generatedSet[r.Path] = struct{}{}
		}
	}

	if snap.Files, err = s.loadSnapshotFilesTx(ctx, tx, worktreeID, generatedSet); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	if s.deadCodeSnapshotReadHook != nil {
		s.deadCodeSnapshotReadHook()
	}
	if snap.SkippedFiles, err = s.loadMetaStringListTx(ctx, tx, skippedFilesMetaKey(worktreeID)); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	if snap.Coverage, err = s.loadSnapshotCoverageTx(ctx, tx, worktreeID); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	if snap.Nodes, err = s.loadSnapshotNodesTx(ctx, tx, worktreeID); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	if snap.Edges, err = s.loadSnapshotEdgesTx(ctx, tx, worktreeID); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	if snap.Blockers, err = s.loadSnapshotBlockersTx(ctx, tx, worktreeID); err != nil {
		return exactdeadcode.Snapshot{}, "", err
	}
	if strings.TrimSpace(worktreeRoot) == "" {
		worktreeRoot = s.WorktreeRoot()
	}
	return snap, worktreeRoot, nil
}

func (s *Store) requireWorktreeTx(ctx context.Context, tx *sql.Tx) (string, string, error) {
	currentID := s.WorktreeID()
	var row *sql.Row
	if currentID != "" {
		row = tx.QueryRowContext(ctx, `SELECT worktree_id, worktree_root FROM worktrees WHERE worktree_id = ?`, currentID)
	} else {
		row = tx.QueryRowContext(ctx, `SELECT worktree_id, worktree_root FROM worktrees ORDER BY indexed_at DESC LIMIT 1`)
	}
	var id, root string
	err := row.Scan(&id, &root)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("%w: no indexed worktree in %q", ErrNotIndexed, s.dbPath)
	}
	if err != nil {
		return "", "", s.wrapDBErr("read active worktree in snapshot tx", err)
	}
	return id, root, nil
}

func (s *Store) loadMetaStringListTx(ctx context.Context, tx *sql.Tx, key string) ([]string, error) {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, s.wrapDBErr("load meta list", err)
	}
	var out []string
	if jsonErr := json.Unmarshal([]byte(raw), &out); jsonErr != nil {
		return nil, fmt.Errorf("unmarshal meta list %q: %w", key, jsonErr)
	}
	return out, nil
}

func (s *Store) loadSymbolRootsTx(ctx context.Context, tx *sql.Tx, worktreeID string) ([]exactdeadcode.SymbolRootRecord, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT uid, path, root_category, root_kind, framework, detail FROM symbol_roots
		 WHERE worktree_id = ? ORDER BY uid ASC, root_category ASC, root_kind ASC`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load symbol roots", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close symbol roots rows", "error", closeErr)
		}
	}()
	var out []exactdeadcode.SymbolRootRecord
	for rows.Next() {
		var r exactdeadcode.SymbolRootRecord
		if scanErr := rows.Scan(&r.UID, &r.Path, &r.Category, &r.Kind, &r.Framework, &r.Detail); scanErr != nil {
			return nil, s.wrapDBErr("scan symbol root", scanErr)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate symbol roots", err)
	}
	return out, nil
}

func (s *Store) loadSnapshotFilesTx(
	ctx context.Context,
	tx *sql.Tx,
	worktreeID string,
	generatedSet map[string]struct{},
) ([]exactdeadcode.FileRecord, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT path, content_hash, language, extractor FROM files WHERE worktree_id = ? ORDER BY path ASC`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load snapshot files", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close snapshot files rows", "error", closeErr)
		}
	}()
	var out []exactdeadcode.FileRecord
	for rows.Next() {
		var f exactdeadcode.FileRecord
		if scanErr := rows.Scan(&f.Path, &f.ContentHash, &f.Language, &f.Extractor); scanErr != nil {
			return nil, s.wrapDBErr("scan snapshot file", scanErr)
		}
		_, f.IsGenerated = generatedSet[f.Path]
		// Match core localgraph.Store.loadSnapshotFilesTx: exactdeadcode only
		// certifies Go scopes (non-Go files emit unsupported_exact_language
		// blockers and route to heuristic SQL), so Go's _test.go suffix is
		// sufficient for exact certification without diverging from core.
		f.IsTest = strings.HasSuffix(f.Path, "_test.go")
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate snapshot files", err)
	}
	return out, nil
}

func populateSnapshotGoPackageNames(worktreeRoot string, files []exactdeadcode.FileRecord) {
	if strings.TrimSpace(worktreeRoot) == "" {
		return
	}
	for i := range files {
		if strings.EqualFold(strings.TrimSpace(files[i].Language), "go") {
			files[i].PackageName = readGoPackageName(worktreeRoot, files[i].Path, files[i].ContentHash)
		}
	}
}

// readGoPackageName parses only the Go package clause for relPath under
// worktreeRoot after verifying that the on-disk file's SHA-256 matches
// expectedContentHash. Missing, stale, escaped, or unparseable files return ""
// so offline or concurrently modified worktrees never tear the snapshot.
func readGoPackageName(worktreeRoot, relPath, expectedContentHash string) string {
	expected := strings.TrimSpace(expectedContentHash)
	if expected == "" {
		return ""
	}
	cleanRoot := filepath.Clean(worktreeRoot)
	fullPath := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(relPath)))
	rel, err := filepath.Rel(cleanRoot, fullPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return ""
	}
	src, err := os.ReadFile(fullPath) // #nosec G304 -- path containment verified above via filepath.Rel
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(src)
	if hex.EncodeToString(sum[:]) != expected {
		return ""
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, fullPath, src, parser.PackageClauseOnly)
	if err != nil || parsed == nil || parsed.Name == nil {
		return ""
	}
	return parsed.Name.Name
}

func (s *Store) loadSnapshotCoverageTx(ctx context.Context, tx *sql.Tx, worktreeID string) ([]exactdeadcode.FileCoverage, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT path, coverage_method, content_hash FROM file_exactness WHERE worktree_id = ? ORDER BY path ASC`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load snapshot coverage", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close snapshot coverage rows", "error", closeErr)
		}
	}()
	var out []exactdeadcode.FileCoverage
	for rows.Next() {
		var c exactdeadcode.FileCoverage
		if scanErr := rows.Scan(&c.Path, &c.CoverageMethod, &c.ContentHash); scanErr != nil {
			return nil, s.wrapDBErr("scan snapshot coverage", scanErr)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate snapshot coverage", err)
	}
	return out, nil
}

func (s *Store) loadSnapshotNodesTx(ctx context.Context, tx *sql.Tx, worktreeID string) ([]exactdeadcode.NodeRecord, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT uid, path, name, qualified, kind, language, receiver, module_path, signature, exported, is_test, start_line, end_line
		 FROM nodes WHERE worktree_id = ? ORDER BY path ASC, start_line ASC, uid ASC`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load snapshot nodes", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close snapshot nodes rows", "error", closeErr)
		}
	}()
	var out []exactdeadcode.NodeRecord
	for rows.Next() {
		var n exactdeadcode.NodeRecord
		var exported, isTest int
		if scanErr := rows.Scan(
			&n.UID, &n.Path, &n.Name, &n.Qualified, &n.Kind, &n.Language,
			&n.Receiver, &n.ModulePath, &n.Signature, &exported, &isTest, &n.StartLine, &n.EndLine,
		); scanErr != nil {
			return nil, s.wrapDBErr("scan snapshot node", scanErr)
		}
		n.Exported, n.IsTest = exported != 0, isTest != 0
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate snapshot nodes", err)
	}
	return out, nil
}

func (s *Store) loadSnapshotEdgesTx(ctx context.Context, tx *sql.Tx, worktreeID string) ([]exactdeadcode.EdgeRecord, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT source_uid, target_uid, edge_kind, source_path, resolution_method, line
		 FROM edges WHERE worktree_id = ? ORDER BY source_path ASC, line ASC, source_uid ASC, target_uid ASC, edge_kind ASC`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load snapshot edges", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close snapshot edges rows", "error", closeErr)
		}
	}()
	var out []exactdeadcode.EdgeRecord
	for rows.Next() {
		var e exactdeadcode.EdgeRecord
		if scanErr := rows.Scan(&e.SourceUID, &e.TargetUID, &e.EdgeKind, &e.SourcePath, &e.ResolutionMethod, &e.Line); scanErr != nil {
			return nil, s.wrapDBErr("scan snapshot edge", scanErr)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate snapshot edges", err)
	}
	return out, nil
}

func (s *Store) loadSnapshotBlockersTx(ctx context.Context, tx *sql.Tx, worktreeID string) ([]exactdeadcode.BlockerRecord, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT path, blocker_kind, line, detail FROM exactness_blockers
		 WHERE worktree_id = ? ORDER BY path ASC, line ASC, blocker_kind ASC, detail ASC`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load snapshot blockers", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close snapshot blockers rows", "error", closeErr)
		}
	}()
	var out []exactdeadcode.BlockerRecord
	for rows.Next() {
		var b exactdeadcode.BlockerRecord
		if scanErr := rows.Scan(&b.Path, &b.Kind, &b.Line, &b.Detail); scanErr != nil {
			return nil, s.wrapDBErr("scan snapshot blocker", scanErr)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate snapshot blockers", err)
	}
	return out, nil
}

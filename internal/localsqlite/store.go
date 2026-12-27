// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const defaultBusyTimeoutMS = 5000

// Compile-time check that *Store satisfies Reader.
var _ Reader = (*Store)(nil)

type storeConfig struct {
	busyTimeoutMS int
	identity      WorktreeIdentity
	worktreeRoot  string
	logger        *slog.Logger
}

// Option configures Store behavior on Open.
type Option func(*storeConfig)

// WithWorktreeIdentity binds the store to a resolved WorktreeIdentity.
func WithWorktreeIdentity(id WorktreeIdentity) Option {
	return func(cfg *storeConfig) {
		cfg.identity = id
		if id.WorktreeRoot != "" {
			cfg.worktreeRoot = id.WorktreeRoot
		}
	}
}

// WithBusyTimeoutMS overrides the SQLite busy_timeout pragma in milliseconds.
func WithBusyTimeoutMS(ms int) Option {
	return func(cfg *storeConfig) {
		if ms > 0 {
			cfg.busyTimeoutMS = ms
		}
	}
}

// WithLogger sets a structured logger for store telemetry.
func WithLogger(logger *slog.Logger) Option {
	return func(cfg *storeConfig) {
		if logger != nil {
			cfg.logger = logger
		}
	}
}

// Store is a pure-Go, strictly read-only SQLite v1 code-graph reader.
type Store struct {
	dbPath        string
	busyTimeoutMS int
	reader        *sql.DB
	logger        *slog.Logger

	mu           sync.RWMutex
	worktreeID   string
	commonDir    string
	worktreeRoot string

	queriesTotal atomic.Int64
	busyRetries  atomic.Int64
}

// Open opens an existing SQLite v1 code-graph database strictly read-only.
// Missing databases fail closed with ErrNotIndexed; schema version mismatches
// fail closed with ErrSchemaMismatch.
func Open(ctx context.Context, dbPath string, opts ...Option) (*Store, error) {
	trimmedPath := strings.TrimSpace(dbPath)
	if trimmedPath == "" {
		return nil, fmt.Errorf("open localsqlite store: empty db path")
	}

	cfg := storeConfig{
		busyTimeoutMS: defaultBusyTimeoutMS,
		logger:        slog.Default(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	absDBPath, err := filepath.Abs(trimmedPath)
	if err != nil {
		return nil, fmt.Errorf("resolve db path %q: %w", trimmedPath, err)
	}

	info, statErr := os.Stat(absDBPath)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: database %q does not exist", ErrNotIndexed, absDBPath)
		}
		return nil, fmt.Errorf("stat db path %q: %w", absDBPath, statErr)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: database path %q is a directory", ErrNotIndexed, absDBPath)
	}

	dsn := buildReadOnlyDSN(absDBPath, cfg.busyTimeoutMS)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite reader: %w", err)
	}

	conns := max(2, min(8, runtime.GOMAXPROCS(0)))
	db.SetMaxOpenConns(conns)
	db.SetMaxIdleConns(conns)

	if err := db.PingContext(ctx); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			cfg.logger.Warn("close sqlite reader after ping failure", "error", closeErr)
		}
		return nil, wrapOpenErr("ping sqlite reader", err)
	}

	userVersion, tableCount, err := inspectSchemaState(ctx, db)
	if err != nil {
		if closeErr := db.Close(); closeErr != nil {
			cfg.logger.Warn("close sqlite reader after schema inspect failure", "error", closeErr)
		}
		return nil, wrapOpenErr("inspect localsqlite schema", err)
	}
	if userVersion != SchemaVersion || tableCount == 0 {
		if closeErr := db.Close(); closeErr != nil {
			cfg.logger.Warn("close sqlite reader after schema mismatch", "error", closeErr)
		}
		return nil, fmt.Errorf(
			"%w: found user_version=%d (tables=%d), expected %d",
			ErrSchemaMismatch,
			userVersion,
			tableCount,
			SchemaVersion,
		)
	}

	s := &Store{
		dbPath:        absDBPath,
		busyTimeoutMS: cfg.busyTimeoutMS,
		reader:        db,
		logger:        cfg.logger,
		worktreeID:    cfg.identity.WorktreeID,
		commonDir:     cfg.identity.CommonDir,
		worktreeRoot:  cfg.worktreeRoot,
	}

	if err := s.hydrateWorktreeMetadata(ctx); err != nil {
		if closeErr := s.Close(); closeErr != nil {
			cfg.logger.Warn("close sqlite store after metadata load failure", "error", closeErr)
		}
		return nil, err
	}
	return s, nil
}

func buildReadOnlyDSN(dbPath string, busyTimeoutMS int) string {
	if busyTimeoutMS <= 0 {
		busyTimeoutMS = defaultBusyTimeoutMS
	}

	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		absPath = filepath.Clean(dbPath)
	}
	slashed := filepath.ToSlash(absPath)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}

	uri := url.URL{
		Scheme: "file",
		Path:   slashed,
	}

	params := []string{
		"mode=ro",
		fmt.Sprintf("_pragma=busy_timeout(%d)", busyTimeoutMS),
		"_pragma=foreign_keys(ON)",
		"_pragma=query_only(ON)",
	}
	uri.RawQuery = strings.Join(params, "&")
	return uri.String()
}

func inspectSchemaState(ctx context.Context, db *sql.DB) (userVersion int, tableCount int, err error) {
	if err = db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&userVersion); err != nil {
		return 0, 0, fmt.Errorf("read user_version: %w", err)
	}
	if err = db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`,
	).Scan(&tableCount); err != nil {
		return 0, 0, fmt.Errorf("count tables: %w", err)
	}
	return userVersion, tableCount, nil
}

func (s *Store) hydrateWorktreeMetadata(ctx context.Context) error {
	s.mu.RLock()
	hasID := s.worktreeID != ""
	hasRoot := s.worktreeRoot != ""
	s.mu.RUnlock()

	if hasID && hasRoot {
		return nil
	}

	var id, commonDir, root string
	err := s.reader.QueryRowContext(
		ctx,
		`SELECT worktree_id, common_dir, worktree_root FROM worktrees ORDER BY indexed_at DESC LIMIT 1`,
	).Scan(&id, &commonDir, &root)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return s.wrapDBErr("load worktree metadata", err)
	}

	s.mu.Lock()
	if s.worktreeID == "" {
		s.worktreeID = id
	}
	if s.commonDir == "" {
		s.commonDir = commonDir
	}
	if s.worktreeRoot == "" {
		s.worktreeRoot = root
	}
	s.mu.Unlock()
	return nil
}

// Close closes the read-only SQLite connection pool.
func (s *Store) Close() error {
	if s.reader == nil {
		return nil
	}
	if err := s.reader.Close(); err != nil {
		return fmt.Errorf("close reader pool: %w", err)
	}
	return nil
}

// WorktreeRoot returns the worktree root path bound to this store.
func (s *Store) WorktreeRoot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.worktreeRoot
}

// WorktreeID returns the worktree ID bound to this store.
func (s *Store) WorktreeID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.worktreeID
}

// DBPath returns the absolute path to the SQLite database file.
func (s *Store) DBPath() string {
	return s.dbPath
}

// Metrics returns a snapshot of in-process operator telemetry counters.
func (s *Store) Metrics() StoreMetrics {
	return StoreMetrics{
		QueriesTotal: s.queriesTotal.Load(),
		BusyRetries:  s.busyRetries.Load(),
	}
}

func (s *Store) wrapDBErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if isBusyOrLockedErr(err) {
		s.busyRetries.Add(1)
		return fmt.Errorf("%s: %w: %w", op, ErrStoreBusy, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func wrapOpenErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if isBusyOrLockedErr(err) {
		return fmt.Errorf("%s: %w: %w", op, ErrStoreBusy, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func isBusyOrLockedErr(err error) bool {
	if errors.Is(err, sqlite3.BUSY) || errors.Is(err, sqlite3.LOCKED) {
		return true
	}
	var sqlErr *sqlite3.Error
	if errors.As(err, &sqlErr) {
		code := sqlErr.Code()
		return code == sqlite3.BUSY || code == sqlite3.LOCKED
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_busy") ||
		strings.Contains(msg, "sqlite_locked") ||
		strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "database table is locked")
}

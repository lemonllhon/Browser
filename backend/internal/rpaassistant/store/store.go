package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"trace-browser/backend/internal/apppath"

	_ "modernc.org/sqlite"
)

const (
	PrivateDatabaseRelativePath   = "data/local-private/rpa-assistant.db"
	PrivateAttachmentRelativePath = "data/local-private/rpa-assistant-attachments"
	BusyTimeout                   = 5 * time.Second
)

var ErrClosed = errors.New("rpa assistant private store is closed")

type Store struct {
	db              *sql.DB
	path            string
	attachmentRoot  string
	maintenance     sync.RWMutex
	maintenanceExec func(context.Context, string) error
	closeOnce       sync.Once
	closeErr        error
}

func Open(appRoot string) (*Store, error) {
	databasePath := apppath.Resolve(appRoot, PrivateDatabaseRelativePath)
	attachmentRoot := apppath.Resolve(appRoot, PrivateAttachmentRelativePath)
	if databasePath == "" || attachmentRoot == "" {
		return nil, errors.New("resolve rpa assistant private database path")
	}

	privateDir := filepath.Dir(databasePath)
	if err := os.MkdirAll(privateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create rpa assistant private directory: %w", err)
	}
	if err := os.Chmod(privateDir, 0o700); err != nil {
		return nil, fmt.Errorf("secure rpa assistant private directory: %w", err)
	}
	if err := os.MkdirAll(attachmentRoot, 0o700); err != nil {
		return nil, fmt.Errorf("create rpa assistant attachment directory: %w", err)
	}
	if err := os.Chmod(attachmentRoot, 0o700); err != nil {
		return nil, fmt.Errorf("secure rpa assistant attachment directory: %w", err)
	}

	file, err := os.OpenFile(databasePath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err == nil {
		if closeErr := file.Close(); closeErr != nil {
			return nil, fmt.Errorf("close new rpa assistant private database: %w", closeErr)
		}
	} else if !os.IsExist(err) {
		return nil, fmt.Errorf("create rpa assistant private database: %w", err)
	}
	if err := os.Chmod(databasePath, 0o600); err != nil {
		return nil, fmt.Errorf("secure rpa assistant private database: %w", err)
	}

	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		return nil, fmt.Errorf("open rpa assistant private database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	privateStore := &Store{db: db, path: databasePath, attachmentRoot: attachmentRoot}
	if err := privateStore.initialize(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return privateStore, nil
}

func (s *Store) initialize(ctx context.Context) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	pragmas := []string{
		fmt.Sprintf("PRAGMA busy_timeout = %d", BusyTimeout.Milliseconds()),
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = FULL",
		"PRAGMA secure_delete = ON",
	}
	for _, statement := range pragmas {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure rpa assistant private database: %w", err)
		}
	}
	if err := s.migrate(ctx); err != nil {
		return err
	}
	if err := s.reconcileAttachmentFiles(ctx); err != nil {
		return err
	}
	if _, err := s.RecoverInterruptedRepairAttempts(ctx, time.Now().UTC()); err != nil {
		return err
	}
	if _, err := NewSessionStore(s).PurgeExpired(ctx, time.Now().UTC()); err != nil {
		return err
	}
	if pending, err := s.PendingCleanupTombstones(ctx); err != nil {
		return err
	} else if pending > 0 {
		if err := s.RetryPhysicalErasure(ctx); err != nil {
			return err
		}
	}
	return s.secureDatabaseFiles()
}

func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *Store) AttachmentRoot() string {
	if s == nil {
		return ""
	}
	return s.attachmentRoot
}

func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		if s.db != nil {
			s.closeErr = s.db.Close()
			s.db = nil
		}
	})
	return s.closeErr
}

func (s *Store) secureDatabaseFiles() error {
	for _, path := range []string{s.path, s.path + "-wal", s.path + "-shm"} {
		if err := os.Chmod(path, 0o600); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("secure rpa assistant private database file: %w", err)
		}
	}
	return nil
}

func (s *Store) beginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error) {
	if s == nil || s.db == nil {
		return nil, ErrClosed
	}
	tx, err := s.db.BeginTx(ctx, options)
	if err != nil {
		return nil, fmt.Errorf("begin rpa assistant private transaction: %w", err)
	}
	return tx, nil
}

func (s *Store) executeMaintenance(ctx context.Context, statement string) error {
	if s.maintenanceExec != nil {
		return s.maintenanceExec(ctx, statement)
	}
	_, err := s.db.ExecContext(ctx, statement)
	return err
}

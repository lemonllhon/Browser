package browser

import (
	"database/sql"
	"errors"
	"fmt"
)

// ExtensionLifecycleDB deliberately bypasses the list cache: lifecycle records
// use revision checks and must always observe other application windows.
func (d *SQLiteExtensionDAO) ExtensionLifecycleDB() *sql.DB { return d.db }

func (d *CachedExtensionDAO) ExtensionLifecycleDB() *sql.DB {
	if provider, ok := d.inner.(interface{ ExtensionLifecycleDB() *sql.DB }); ok {
		return provider.ExtensionLifecycleDB()
	}
	return nil
}

type ExtensionLifecycleStore struct{ DB *sql.DB }

func (s ExtensionLifecycleStore) EnsureSchema() error {
	_, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS browser_extension_lifecycle (
		kind TEXT NOT NULL, record_id TEXT NOT NULL, revision INTEGER NOT NULL DEFAULT 1,
		document TEXT NOT NULL, PRIMARY KEY(kind, record_id))`)
	return err
}

func (s ExtensionLifecycleStore) Read(kind, id string) ([]byte, int64, error) {
	var document string
	var revision int64
	err := s.DB.QueryRow(`SELECT document, revision FROM browser_extension_lifecycle WHERE kind = ? AND record_id = ?`, kind, id).Scan(&document, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	return []byte(document), revision, err
}

// CompareAndSwap prevents a slow snapshot/export from undoing a newer group move.
func (s ExtensionLifecycleStore) CompareAndSwap(kind, id string, revision int64, document []byte) (bool, error) {
	var result sql.Result
	var err error
	if revision == 0 {
		result, err = s.DB.Exec(`INSERT INTO browser_extension_lifecycle(kind, record_id, document) VALUES(?,?,?) ON CONFLICT(kind,record_id) DO NOTHING`, kind, id, string(document))
	} else {
		result, err = s.DB.Exec(`UPDATE browser_extension_lifecycle SET document=?, revision=revision+1 WHERE kind=? AND record_id=? AND revision=?`, string(document), kind, id, revision)
	}
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s ExtensionLifecycleStore) List(kind string) (map[string][]byte, error) {
	rows, err := s.DB.Query(`SELECT record_id, document FROM browser_extension_lifecycle WHERE kind=? ORDER BY record_id`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var id, document string
		if err := rows.Scan(&id, &document); err != nil {
			return nil, err
		}
		out[id] = []byte(document)
	}
	return out, rows.Err()
}

func (s ExtensionLifecycleStore) WriteNew(kind, id string, document []byte) error {
	ok, err := s.CompareAndSwap(kind, id, 0, document)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("插件操作记录已存在: %s", id)
	}
	return nil
}

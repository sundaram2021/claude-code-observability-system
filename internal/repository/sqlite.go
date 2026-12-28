package repository

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/claude-code/observability/internal/domain"
	_ "modernc.org/sqlite"
)

// OpenStore keeps a bounded working set and writes only the changed turn.
// A single SQLite connection keeps page cache and writer contention bounded.
func OpenStore(path string, maxTraces, maxSessions int, capture bool) (*MemoryStore, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, ".claude", "observability", "traces.db")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		f.Close()
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := NewMemoryStore(maxTraces, maxSessions)
	if err = store.restore(db, capture); err != nil {
		db.Close()
		return nil, err
	}
	store.db = db
	return store, nil
}

func (s *MemoryStore) restore(db *sql.DB, capture bool) error {
	_, err := db.Exec(`PRAGMA busy_timeout=3000; PRAGMA journal_mode=WAL;
 PRAGMA synchronous=NORMAL; PRAGMA cache_size=-512; PRAGMA wal_autocheckpoint=128;
 CREATE TABLE IF NOT EXISTS turns (seq INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, payload BLOB NOT NULL);`)
	if err != nil {
		return err
	}
	if _, err = db.Exec("DELETE FROM turns WHERE seq IN (SELECT seq FROM turns ORDER BY seq DESC LIMIT -1 OFFSET ?)", s.capacity); err != nil {
		return err
	}
	rows, err := db.Query("SELECT payload FROM turns ORDER BY seq")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return err
		}
		var t domain.Trace
		if err = json.Unmarshal(b, &t); err != nil {
			return fmt.Errorf("decode stored turn: %w", err)
		}
		if !capture {
			t.Redact()
		}
		if err = s.SaveTrace(&t); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *MemoryStore) persist(t *domain.Trace, evict string) error {
	if s.db == nil {
		return nil
	}
	row := *t
	row.RootSpan = nil
	b, err := json.Marshal(row)
	if err != nil {
		return err
	}
	const put = "INSERT OR REPLACE INTO turns(id,payload) VALUES (?,?)"
	if evict == "" {
		_, err = s.db.Exec(put, t.ID, b)
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM turns WHERE id=?", evict); err != nil {
		return err
	}
	if _, err = tx.Exec(put, t.ID, b); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *MemoryStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

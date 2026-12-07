// Package share is the host-wide service through which the Shelleys of one
// machine publish pages and Markdown for people and other Shelleys to read
// and comment on. See docs/sharing.md.
package spacecat

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"

	_ "modernc.org/sqlite"

	"github.com/aifoundry-org/spacecat/sharedb"
)

//go:generate go tool github.com/sqlc-dev/sqlc/cmd/sqlc generate -f ../sqlc.yaml

//go:embed schema/*.sql
var schemaFS embed.FS

// Store is the service's state: a git repository per page for its files and
// versions, and a SQLite database for everything around them.
type Store struct {
	db    *sql.DB
	q     *sharedb.Queries
	pages string
}

// OpenStore opens (creating and migrating as needed) the state under dir.
func OpenStore(ctx context.Context, dir string) (*Store, error) {
	pages := filepath.Join(dir, "pages")
	if err := os.MkdirAll(pages, 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + (&url.URL{Path: filepath.Join(dir, "share.db")}).EscapedPath() +
		"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection: writes are rare and small, and it keeps transactions simple.
	db.SetMaxOpenConns(1)
	s := &Store{db: db, q: sharedb.New(db), pages: pages}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	entries, err := schemaFS.ReadDir("schema")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var done []string
	for i, e := range entries {
		sqlText, err := schemaFS.ReadFile("schema/" + e.Name())
		if err != nil {
			return err
		}
		if i == 0 { // the migrations table itself; idempotent
			if _, err := s.db.ExecContext(ctx, string(sqlText)); err != nil {
				return fmt.Errorf("%s: %w", e.Name(), err)
			}
			if done, err = s.q.ListMigrations(ctx); err != nil {
				return err
			}
			continue
		}
		if slices.Contains(done, e.Name()) {
			continue
		}
		err = s.tx(ctx, func(q *sharedb.Queries, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(sqlText)); err != nil {
				return err
			}
			return q.RecordMigration(ctx, e.Name())
		})
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
	}
	return nil
}

func (s *Store) tx(ctx context.Context, fn func(*sharedb.Queries, *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(s.q.WithTx(tx), tx); err != nil {
		return err
	}
	return tx.Commit()
}

// repo is where a page's files and history live.
func (s *Store) repo(a sharedb.Artifact) repo {
	return repo(filepath.Join(s.pages, url.PathEscape(a.Owner), a.Slug+".git"))
}

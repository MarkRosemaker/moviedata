// Package sqlite opens an app's SQLite database, a file on this machine: it
// creates the file and its directory, encrypts it where given a key, brings it
// up to date with its migrations, and logs every query run on it.
//
// It registers no driver: the app's open.go imports the one its go.mod
// requires, modernc.org/sqlite or github.com/ncruces/go-sqlite3, which alone
// can encrypt, and names it here.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/MarkRosemaker/webapp/database"
)

// Options configure every connection:
//
//   - foreign_keys: SQLite ignores the references in a schema unless told not to.
//   - busy_timeout: a writer that finds the lock taken waits, up to five
//     seconds, rather than failing at once.
//   - WAL: readers and the writer do not block each other.
//   - txlock=immediate: a transaction takes the write lock when it begins, so
//     two read-modify-write transactions wait for each other rather than one
//     failing after it has read.
const Options = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)" +
	"&_pragma=journal_mode(WAL)&_txlock=immediate"

// poolSize is how many connections are kept open to an encrypted database:
// readers in WAL mode do not wait for each other, and writers take turns.
const poolSize = 8

// Config is the database to open.
type Config struct {
	// Name is the database's, as its package is named: what its queries are
	// logged under.
	Name string
	// Driver is the name the app's driver registers: "sqlite" for
	// modernc.org/sqlite, "sqlite3" for github.com/ncruces/go-sqlite3.
	Driver string
	// Path is the file.
	Path string
	// Key encrypts the file where not empty, which every connection opens it
	// with: a wrong one fails, as "file is not a database". It needs the
	// ncruces driver and its adiantum VFS, imported by the app.
	Key string
	// Migrations hold the database's up-migrations, under
	// [database.MigrationsGlob].
	Migrations fs.FS
}

// Open opens the database c names, creating it and its directory where they
// do not exist yet, and brings it up to date with [Migrate].
func Open(ctx context.Context, c Config) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o700); err != nil {
		return nil, fmt.Errorf("creating the directory for %s: %w", c.Path, err)
	}

	dsn := "file:" + c.Path + "?" + Options
	if c.Key != "" {
		dsn = "file:" + c.Path + "?vfs=adiantum&textkey=" + url.QueryEscape(c.Key) + "&" + Options
	}

	db, err := sql.Open(c.Driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", c.Path, err)
	}

	if c.Key != "" {
		// Each connection derives the key from the text with Argon2id, 64 MiB and 3 passes, as it opens: tens to
		// hundreds of milliseconds. database/sql keeps 2 idle by default and closes the rest, so three queries at once
		// paid it again and again; a fixed pool, kept open, pays it once a connection.
		db.SetMaxOpenConns(poolSize)
		db.SetMaxIdleConns(poolSize)
		db.SetConnMaxIdleTime(0)
		db.SetConnMaxLifetime(0)
	}

	if err := Migrate(ctx, db, c.Migrations); err != nil {
		return nil, errors.Join(fmt.Errorf("migrating %s: %w", c.Path, err), db.Close())
	}

	return db, nil
}

// Migrate applies the migrations in migrations that db has not had yet, in
// order, each in a transaction of its own.
//
// The version is kept where golang-migrate keeps it, so a database it
// migrated carries on from where it was.
func Migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error {
	if _, err := db.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version uint64, dirty bool)`); err != nil {
		return fmt.Errorf("creating schema_migrations: %w", err)
	}

	current, dirty := int64(-1), false

	err := db.QueryRowContext(ctx,
		`SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&current, &dirty)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("reading the schema version: %w", err)
	}

	if dirty {
		return fmt.Errorf("migration %d failed part-way and has to be repaired by hand", current)
	}

	all, err := database.Migrations(migrations)
	if err != nil {
		return err
	}

	for _, m := range all {
		if m.Version <= current {
			continue
		}

		if err := apply(ctx, db, m); err != nil {
			return fmt.Errorf("migration %s: %w", m.File, err)
		}
	}

	return nil
}

func apply(ctx context.Context, db *sql.DB, m database.Migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op once committed

	if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM schema_migrations`); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, dirty) VALUES (?, ?)`, m.Version, false); err != nil {
		return err
	}

	return tx.Commit()
}

// WithTx runs fn in a transaction on db: everything it writes lands together,
// or none of it does.
func WithTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if err := fn(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}

	return tx.Commit()
}

// DBTX is what sqlc's queries run on: a *sql.DB or a *sql.Tx, and what
// [Logged] makes of either.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Logged is db, logging every query run through it with
// [database.LogQuery], under the database's name.
func Logged(name string, db DBTX) DBTX { return logged{db, name} }

type logged struct {
	DBTX

	name string
}

func (l logged) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	start := time.Now()
	res, err := l.DBTX.ExecContext(ctx, query, args...)
	database.LogQuery(ctx, l.name, query, start, err)

	return res, err
}

func (l logged) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	start := time.Now()
	rows, err := l.DBTX.QueryContext(ctx, query, args...)
	database.LogQuery(ctx, l.name, query, start, err)

	return rows, err
}

func (l logged) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	start := time.Now()
	row := l.DBTX.QueryRowContext(ctx, query, args...)
	database.LogQuery(ctx, l.name, query, start, row.Err())

	return row
}

// Package database is what every app's databases share, whatever keeps them:
// their migrations, read in order from the files sqlc and golang-migrate name,
// and the log of every query run on them. The sqlite and postgres packages
// open a database with them; devtool generates each app's open.go and
// migrate.go as a few lines calling one of the two.
package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MigrationsGlob is where an app's package keeps its up-migrations, named
// the way golang-migrate names them: <version>_<title>.up.sql. The first is
// the initial schema.
const MigrationsGlob = "migrations/*.up.sql"

// Migration is one up-migration: its version and its SQL.
type Migration struct {
	Version int64
	File    string
	SQL     string
}

// Migrations are the up-migrations in fsys, in the order they apply.
func Migrations(fsys fs.FS) ([]Migration, error) {
	files, err := fs.Glob(fsys, MigrationsGlob)
	if err != nil {
		return nil, err
	}

	all := make([]Migration, 0, len(files))

	for _, f := range files {
		prefix, _, _ := strings.Cut(strings.TrimPrefix(f, "migrations/"), "_")

		version, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s does not start with a version: %w", f, err)
		}

		body, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}

		all = append(all, Migration{Version: version, File: f, SQL: string(body)})
	}

	slices.SortFunc(all, func(a, b Migration) int { return cmp.Compare(a.Version, b.Version) })

	return all, nil
}

// SlowQuery is how long a query may take before it is logged as slow.
const SlowQuery = 250 * time.Millisecond

// LogQuery logs a query on the database named name at debug level, and at
// warning level where it failed or was slow: its name, how long it took and
// how it failed, never its arguments, which are the data the database holds.
// A row that is not there is an answer, not a failure.
func LogQuery(ctx context.Context, name, query string, start time.Time, err error) {
	took := time.Since(start)
	attrs := []slog.Attr{
		slog.String("database", name),
		slog.String("query", QueryName(query)),
		slog.Duration("took", took),
	}

	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		slog.LogAttrs(ctx, slog.LevelWarn, "query failed", append(attrs, slog.Any("error", err))...)
	case took > SlowQuery:
		slog.LogAttrs(ctx, slog.LevelWarn, "slow query", attrs...)
	default:
		slog.LogAttrs(ctx, slog.LevelDebug, "query", attrs...)
	}
}

// QueryName is the name sqlc gives a query in the comment it begins with,
// "-- name: ListItems :many", or for a statement sqlc did not write, such as
// a transaction's begin, its first word, which holds none of its values.
func QueryName(query string) string {
	name, ok := strings.CutPrefix(query, "-- name: ")
	if !ok {
		if words := strings.Fields(query); len(words) > 0 {
			return strings.ToLower(words[0])
		}

		return "query"
	}

	name, _, _ = strings.Cut(name, " ")
	name, _, _ = strings.Cut(name, "\n")

	return name
}

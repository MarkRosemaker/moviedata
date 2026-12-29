// Package moviedata looks films and shows up at The Movie Database, and shows at
// TVmaze too, which has some The Movie Database lacks, and keeps
// what it finds: the fields of them that are read, and searches, in a SQLite
// database, their images as files beside it. What is once fetched is answered
// from there ever after, so a program asks this package, never The Movie
// Database's client directly.
package moviedata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/civil"
	"github.com/MarkRosemaker/moviedata/databases/data"
	"github.com/go-api-libs/api"
	"github.com/go-api-libs/themoviedb/pkg/themoviedb"
	"github.com/go-api-libs/tvmaze/pkg/tvmaze"
)

// DebugFile is where the responses the client cannot decode are added, for it
// to learn from, relative to the working directory.
const DebugFile = "debug/themoviedb.json"

// Client answers from what it keeps, and fetches from The Movie Database, or
// TVmaze where a call says so, what it does not keep yet.
//
// Where something does not exist, at The Movie Database or among a season's
// episodes or a film's images, the error it returns is [fs.ErrNotExist].
type Client struct {
	db  *data.DB
	dir string

	cli    *themoviedb.Client
	cliErr error

	maze  *tvmaze.Client
	every time.Duration // between two calls to TVmaze

	mu   sync.Mutex
	next time.Time // when TVmaze may be called next
}

// Path is where the database lives by default: data.db in ~/.moviedata. Its
// images are kept in the images directory beside it.
func Path() (string, error) { return data.Path() }

// Open opens the database at path, creating it where it does not exist, and
// keeps images in the directory beside it.
//
// Without TMDB_API_TOKEN set it still opens:
// what is kept is answered, and fetching what is not fails. TVmaze needs no token.
func Open(ctx context.Context, path string) (*Client, error) {
	maze, err := tvmaze.NewClient(tvmaze.WithDebugFile(TVmazeDebugFile))
	if err != nil {
		return nil, err
	}

	return open(ctx, path, maze, tvmazeEvery, themoviedb.WithDebugFile(DebugFile))
}

func open(ctx context.Context, path string, maze *tvmaze.Client, every time.Duration, opts ...themoviedb.ClientOption) (*Client, error) {
	db, err := data.Open(ctx, path)
	if err != nil {
		return nil, err
	}

	cli, cliErr := themoviedb.NewClient(opts...)

	return &Client{db: db, dir: filepath.Dir(path), cli: cli, cliErr: cliErr, maze: maze, every: every}, nil
}

// Close closes the database.
func (c *Client) Close() error { return c.db.Close() }

// client is the client to fetch with, or why there is none.
func (c *Client) client() (*themoviedb.Client, error) {
	if c.cliErr != nil {
		return nil, fmt.Errorf("fetching from The Movie Database: %w", c.cliErr)
	}

	return c.cli, nil
}

// kept is what read finds, else what fetch answers, which write then keeps.
func kept[T any](read, fetch func() (T, error), write func(T) error) (T, error) {
	v, err := read()
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return v, err
	}

	if v, err = fetch(); err != nil {
		return v, err
	}

	return v, write(v)
}

// fetchers is how many films or shows Movies and Shows fetch at once, so that a
// long list does not send The Movie Database all of its requests together.
const fetchers = 4

// many yields what kept reads of ids, then each of the rest as get has it, from
// fetchers goroutines, until the caller stops; it returns once they have ended.
// Where ctx is done first, each of those still to come has get's error saying so.
func many[ID comparable, T any](ctx context.Context, ids []ID, kept func([]ID) (map[ID]T, error), get func(context.Context, ID) (T, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		ids = unique(ids)
		if len(ids) == 0 {
			return
		}

		have, err := kept(ids)
		if err != nil {
			var zero T

			yield(zero, err)

			return
		}

		var missing []ID

		for _, id := range ids {
			v, ok := have[id]
			if !ok {
				missing = append(missing, id)
			} else if !yield(v, nil) {
				return
			}
		}

		if len(missing) == 0 {
			return
		}

		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		type got struct {
			v   T
			err error
		}

		todo, done, left := make(chan ID), make(chan got), make(chan struct{})

		go func() {
			defer close(todo)

			for _, id := range missing {
				select {
				case todo <- id:
				case <-left:
					return
				}
			}
		}()

		var wg sync.WaitGroup
		for range min(fetchers, len(missing)) {
			wg.Go(func() {
				for id := range todo {
					v, err := get(ctx, id)
					select {
					case done <- got{v, err}:
					case <-left:
						return
					}
				}
			})
		}

		go func() {
			wg.Wait()
			close(done)
		}()

		// Once the caller stops, the rest is read to its end, so the fetchers end before this returns.
		stopped := false
		for g := range done {
			if !stopped && !yield(g.v, g.err) {
				stopped = true

				close(left)
				cancel()
			}
		}
	}
}

// unique is ids without repeats, in their order.
func unique[ID comparable](ids []ID) []ID {
	seen := make(map[ID]bool, len(ids))

	return slices.DeleteFunc(slices.Clone(ids), func(id ID) bool {
		if seen[id] {
			return true
		}

		seen[id] = true

		return false
	})
}

// int64s is ids as the database keys them.
func int64s[T ~int32](ids []T) []int64 {
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}

	return out
}

// normalize is the query a search is kept under: two that differ in case or
// surrounding space find the same.
func normalize(query string) string { return strings.ToLower(strings.TrimSpace(query)) }

// notFound makes The Movie Database's 404 an [fs.ErrNotExist].
func notFound(err error) error {
	var e *api.Error
	if errors.As(err, &e) && e.Response != nil && e.Response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}

	return err
}

// nullDate is d, or NULL where it is not a date: The Movie Database leaves dates it does not know empty.
func nullDate(d civil.Date) *civil.Date {
	if !d.IsValid() {
		return nil
	}

	return &d
}

func dateOf(d *civil.Date) civil.Date {
	if d == nil {
		return civil.Date{}
	}

	return *d
}

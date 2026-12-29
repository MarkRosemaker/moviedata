package moviedata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"regexp"
	"strings"
	"time"

	"cloud.google.com/go/civil"
	"github.com/MarkRosemaker/moviedata/databases/data"
	"github.com/go-api-libs/tvmaze/pkg/tvmaze"
)

// TVmazeDebugFile is where the responses TVmaze's client cannot decode are
// added, as DebugFile is for The Movie Database's.
const TVmazeDebugFile = "debug/tvmaze.json"

// tvmazeEvery is how far apart calls to TVmaze begin: it allows 20 in 10 seconds.
const tvmazeEvery = 500 * time.Millisecond

// TVmazeID is a show's id at TVmaze.
type TVmazeID int32

// TVmazeShow is a show, as TVmaze has it. TVmaze asks a program that shows its
// data to link to it, as to URL.
type TVmazeShow struct {
	ID           TVmazeID
	Name         string
	Language     string // in English, such as Russian
	Overview     string // plain text
	FirstAirDate civil.Date
	Popularity   int     // 0 to 100
	VoteAverage  float64 // out of 10
	PosterURL    string  // empty where it has none
	URL          string  // its page
	IMDbID       string  // empty where unknown
	TVDBID       int     // 0 where unknown
}

func tvmazeShowFromAPI(s tvmaze.Show) TVmazeShow {
	return TVmazeShow{
		ID: TVmazeID(s.ID), Name: s.Name, Language: s.Language, Overview: plainText(s.Summary), FirstAirDate: s.Premiered,
		Popularity: s.Weight, VoteAverage: orZero(s.Rating.Average), PosterURL: s.Image.Original.String(), URL: s.URL.String(),
		IMDbID: s.Externals.IMDb, TVDBID: orZero(s.Externals.TheTVDB),
	}
}

func tvmazeShowFromRow(r data.TvmazeShow) TVmazeShow {
	return TVmazeShow{
		ID: TVmazeID(r.ID), Name: r.Name, Language: r.Language, Overview: r.Overview, FirstAirDate: dateOf(r.FirstAirDate),
		Popularity: int(r.Popularity), VoteAverage: r.VoteAverage, PosterURL: r.PosterUrl, URL: r.Url,
		IMDbID: r.ImdbID, TVDBID: int(r.TvdbID),
	}
}

func putTVmazeShow(ctx context.Context, q *data.Queries, s TVmazeShow) error {
	return q.PutTVmazeShow(ctx, data.PutTVmazeShowParams{
		ID: int64(s.ID), Name: s.Name, Language: s.Language, Overview: s.Overview, FirstAirDate: nullDate(s.FirstAirDate),
		Popularity: int64(s.Popularity), VoteAverage: s.VoteAverage, PosterUrl: s.PosterURL, Url: s.URL,
		ImdbID: s.IMDbID, TvdbID: int64(s.TVDBID),
	})
}

// TVmazeEpisode is an episode of a show, as TVmaze has it. Its season's number
// can differ from The Movie Database's: a daily show's is its year.
type TVmazeEpisode struct {
	ShowID        TVmazeID
	SeasonNumber  int32
	EpisodeNumber int32
	Name          string
	Overview      string     // plain text
	AirDate       civil.Date // zero where unknown
	Runtime       int        // minutes
	VoteAverage   float64
	StillURL      string // empty where it has none
	URL           string // its page
}

func tvmazeEpisodeFromRow(r data.TvmazeEpisode) TVmazeEpisode {
	return TVmazeEpisode{
		ShowID: TVmazeID(r.ShowID), SeasonNumber: int32(r.SeasonNumber), EpisodeNumber: int32(r.EpisodeNumber),
		Name: r.Name, Overview: r.Overview, AirDate: dateOf(r.AirDate), Runtime: int(r.Runtime),
		VoteAverage: r.VoteAverage, StillURL: r.StillUrl, URL: r.Url,
	}
}

var tag = regexp.MustCompile(`<[^>]*>`)

// plainText is a summary of TVmaze's, which is HTML, without its tags.
func plainText(summary string) string {
	return strings.TrimSpace(html.UnescapeString(tag.ReplaceAllString(summary, "")))
}

// turn waits until TVmaze may be called again.
func (c *Client) turn(ctx context.Context) error {
	c.mu.Lock()

	at := c.next
	if now := time.Now(); at.Before(now) {
		at = now
	}

	c.next = at.Add(c.every)
	c.mu.Unlock()

	select {
	case <-time.After(time.Until(at)):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TVmazeShow is show id at TVmaze.
func (c *Client) TVmazeShow(ctx context.Context, id TVmazeID) (TVmazeShow, error) {
	return kept(
		func() (TVmazeShow, error) {
			r, err := c.db.GetTVmazeShow(ctx, int64(id))

			return tvmazeShowFromRow(r), err
		},
		func() (TVmazeShow, error) {
			if err := c.turn(ctx); err != nil {
				return TVmazeShow{}, err
			}

			s, err := c.maze.GetShow(ctx, int(id))
			if err != nil {
				return TVmazeShow{}, fmt.Errorf("getting show %d from TVmaze: %w", id, notFound(err))
			}

			return tvmazeShowFromAPI(*s), nil
		},
		func(s TVmazeShow) error { return putTVmazeShow(ctx, c.db.Queries, s) },
	)
}

// SearchTVmaze is TVmaze's shows for query, best first.
func (c *Client) SearchTVmaze(ctx context.Context, query string) ([]TVmazeShow, error) {
	q := normalize(query)

	id, err := c.db.GetTVmazeSearch(ctx, q)
	if err == nil {
		rows, err := c.db.ListTVmazeSearchResults(ctx, id)
		if err != nil {
			return nil, err
		}

		out := make([]TVmazeShow, len(rows))
		for i, r := range rows {
			out[i] = tvmazeShowFromRow(r.TvmazeShow)
		}

		return out, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if err := c.turn(ctx); err != nil {
		return nil, err
	}

	res, err := c.maze.SearchShows(ctx, tvmaze.SearchShowsParams{Query: q})
	if err != nil {
		return nil, fmt.Errorf("searching TVmaze for the show %q: %w", query, err)
	}

	out := make([]TVmazeShow, len(res))
	for i, m := range res {
		out[i] = tvmazeShowFromAPI(m.Show)
	}

	return out, c.db.WithTx(ctx, func(tx *data.Queries) error {
		id, err := tx.PutTVmazeSearch(ctx, q)
		if err != nil {
			return err
		}

		if err := tx.ClearTVmazeSearchResults(ctx, id); err != nil {
			return err
		}

		for rank, s := range out {
			if err := putTVmazeShow(ctx, tx, s); err != nil {
				return err
			}

			if err := tx.AddTVmazeSearchResult(ctx, data.AddTVmazeSearchResultParams{
				SearchID: id, Rank: int64(rank), ShowID: int64(s.ID),
			}); err != nil {
				return err
			}
		}

		return nil
	})
}

// TVmazeEpisodes is the episodes of show id at TVmaze in order, without its
// specials, which have no number there. Those kept are fetched again where they
// were kept before the day by, by which the episode looked for had aired; the zero
// date asks for no more than what is kept.
func (c *Client) TVmazeEpisodes(ctx context.Context, id TVmazeID, by civil.Date) ([]TVmazeEpisode, error) {
	if err := c.keepTVmazeEpisodes(ctx, id, by); err != nil {
		return nil, err
	}

	rows, err := c.db.ListTVmazeEpisodes(ctx, int64(id))
	if err != nil {
		return nil, err
	}

	out := make([]TVmazeEpisode, len(rows))
	for i, r := range rows {
		out[i] = tvmazeEpisodeFromRow(r)
	}

	return out, nil
}

// TVmazeEpisode is episode e of season n of show id at TVmaze.
func (c *Client) TVmazeEpisode(ctx context.Context, id TVmazeID, n, e int32) (TVmazeEpisode, error) {
	if err := c.keepTVmazeEpisodes(ctx, id, civil.Date{}); err != nil {
		return TVmazeEpisode{}, err
	}

	r, err := c.db.GetTVmazeEpisode(ctx, data.GetTVmazeEpisodeParams{ShowID: int64(id), SeasonNumber: int64(n), EpisodeNumber: int64(e)})
	if errors.Is(err, sql.ErrNoRows) {
		return TVmazeEpisode{}, fmt.Errorf("episode %d of season %d of show %d at TVmaze: %w", e, n, id, fs.ErrNotExist)
	}

	return tvmazeEpisodeFromRow(r), err
}

func (c *Client) keepTVmazeEpisodes(ctx context.Context, id TVmazeID, by civil.Date) error {
	return c.current(
		by,
		func() (time.Time, error) { return c.db.GetTVmazeEpisodesFetchedAt(ctx, int64(id)) },
		func() error {
			if err := c.turn(ctx); err != nil {
				return err
			}

			eps, err := c.maze.ListEpisodes(ctx, int(id))
			if err != nil {
				return fmt.Errorf("listing the episodes of show %d at TVmaze: %w", id, notFound(err))
			}

			return c.db.WithTx(ctx, func(tx *data.Queries) error {
				if err := tx.ClearTVmazeEpisodes(ctx, int64(id)); err != nil {
					return err
				}

				if err := tx.PutTVmazeEpisodeList(ctx, int64(id)); err != nil {
					return err
				}

				for _, ep := range eps {
					if orZero(ep.Number) == 0 {
						continue
					}

					if err := tx.PutTVmazeEpisode(ctx, data.PutTVmazeEpisodeParams{
						ShowID: int64(id), SeasonNumber: int64(ep.Season), EpisodeNumber: int64(*ep.Number),
						Name: ep.Name, Overview: plainText(ep.Summary), AirDate: nullDate(ep.AirDate), Runtime: int64(orZero(ep.Runtime)),
						VoteAverage: orZero(ep.Rating.Average), StillUrl: ep.Image.Original.String(), Url: ep.URL.String(),
					}); err != nil {
						return err
					}
				}

				return nil
			})
		},
	)
}

// TVmazePoster is the file TVmaze's poster of show id is kept in.
func (c *Client) TVmazePoster(ctx context.Context, id TVmazeID) (string, error) {
	s, err := c.TVmazeShow(ctx, id)
	if err != nil {
		return "", err
	}

	if s.PosterURL == "" {
		return "", fmt.Errorf("poster of show %d at TVmaze: %w", id, fs.ErrNotExist)
	}

	return c.tvmazeImage(ctx, s.PosterURL)
}

// TVmazeStill is the file TVmaze's still of episode e of season n of show id is kept in.
func (c *Client) TVmazeStill(ctx context.Context, id TVmazeID, n, e int32) (string, error) {
	ep, err := c.TVmazeEpisode(ctx, id, n, e)
	if err != nil {
		return "", err
	}

	if ep.StillURL == "" {
		return "", fmt.Errorf("still of episode %d of season %d of show %d at TVmaze: %w", e, n, id, fs.ErrNotExist)
	}

	return c.tvmazeImage(ctx, ep.StillURL)
}

// tvmazeImage is the file TVmaze's image at rawURL is kept in, named apart from The Movie Database's.
func (c *Client) tvmazeImage(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	return c.keepImage("tvmaze-", u.Path, func() (io.ReadCloser, error) { return c.maze.GetImage(ctx, *u) })
}

// orZero is what p points to, or the zero value where TVmaze answered null.
func orZero[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}

	return *p
}

package moviedata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"cloud.google.com/go/civil"
	"github.com/MarkRosemaker/moviedata/databases/data"
	"github.com/go-api-libs/themoviedb/pkg/themoviedb"
)

// ShowIDs is what a show of The Movie Database's is called elsewhere.
type ShowIDs struct {
	IMDb   string   // empty where unknown
	TVDB   int      // 0 where unknown
	TVmaze TVmazeID // 0 where TVmaze does not have it, or it cannot be told which of its shows it is
}

// MovieIMDbID is film id's id at IMDb, empty where The Movie Database knows none.
func (c *Client) MovieIMDbID(ctx context.Context, id MovieID) (string, error) {
	return kept(
		func() (string, error) {
			r, err := c.db.GetMovieIDs(ctx, int64(id))

			return r.ImdbID, err
		},
		func() (string, error) {
			cli, err := c.client()
			if err != nil {
				return "", err
			}

			d, err := cli.GetMovie(ctx, themoviedb.MovieID(id), nil)
			if err != nil {
				return "", fmt.Errorf("getting film %d: %w", id, notFound(err))
			}

			return d.ImdbID, nil
		},
		func(imdb string) error {
			return c.db.PutMovieIDs(ctx, data.PutMovieIDsParams{MovieID: int64(id), ImdbID: imdb})
		},
	)
}

// ShowIDs is what show id is called at IMDb, TheTVDB and TVmaze. TVmaze's is the
// show of its name there that has the same id at IMDb or TheTVDB, or, where TVmaze
// knows neither, that first aired the same day.
func (c *Client) ShowIDs(ctx context.Context, id ShowID) (ShowIDs, error) {
	r, err := kept(
		func() (data.ShowID, error) { return c.db.GetShowIDs(ctx, int64(id)) },
		func() (data.ShowID, error) {
			cli, err := c.client()
			if err != nil {
				return data.ShowID{}, err
			}

			x, err := cli.TvSeriesExternalIDs(ctx, themoviedb.ShowID(id))
			if err != nil {
				return data.ShowID{}, fmt.Errorf("getting what show %d is called elsewhere: %w", id, notFound(err))
			}

			return data.ShowID{ShowID: int64(id), ImdbID: x.ImdbID, TvdbID: int64(x.TvdbID)}, nil
		},
		func(r data.ShowID) error { return c.db.PutShowIDs(ctx, data.PutShowIDsParams(r)) },
	)
	if err != nil {
		return ShowIDs{}, err
	}

	ids := ShowIDs{IMDb: r.ImdbID, TVDB: int(r.TvdbID)}

	s, err := c.Show(ctx, id)
	if err != nil {
		return ids, err
	}

	found, err := c.SearchTVmaze(ctx, s.Name)
	if err != nil {
		return ids, err
	}

	for _, m := range found {
		if ids.IMDb != "" && m.IMDbID == ids.IMDb || ids.TVDB != 0 && m.TVDBID == ids.TVDB {
			ids.TVmaze = m.ID

			return ids, nil
		}
	}

	for _, m := range found {
		if m.IMDbID == "" && m.TVDBID == 0 && SameTitle(m.Name, s.Name) && s.FirstAirDate.IsValid() && m.FirstAirDate == s.FirstAirDate {
			ids.TVmaze = m.ID

			break
		}
	}

	return ids, nil
}

// SameTitle reports whether a and b are one title, written with other case,
// punctuation or spaces, or & for and.
func SameTitle(a, b string) bool {
	a = plainTitle(a)

	return a != "" && a == plainTitle(b)
}

func plainTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}

		return -1
	}, strings.ReplaceAll(s, "&", "and"))
}

// EpisodesAired is the episodes of show id that aired on day, by The Movie
// Database: those of the season under way then. What is kept of the show is fetched
// again where it was kept before day.
func (c *Client) EpisodesAired(ctx context.Context, id ShowID, day civil.Date) ([]Episode, error) {
	if err := c.keepSeasons(ctx, id, day); err != nil {
		return nil, err
	}

	seasons, err := c.db.ListShowSeasons(ctx, int64(id))
	if err != nil {
		return nil, err
	}

	season, began := int64(0), civil.Date{}

	for _, s := range seasons {
		if at := dateOf(s.AirDate); s.SeasonNumber > 0 && at.IsValid() && !at.After(day) && !at.Before(began) {
			season, began = s.SeasonNumber, at
		}
	}

	if season == 0 {
		return nil, nil
	}

	if err := c.keepSeason(ctx, id, int32(season), day); err != nil {
		return nil, err
	}

	rows, err := c.db.ListEpisodes(ctx, data.ListEpisodesParams{ShowID: int64(id), SeasonNumber: season})
	if err != nil {
		return nil, err
	}

	var out []Episode

	for _, r := range rows {
		if dateOf(r.AirDate) == day {
			out = append(out, episodeFromRow(r))
		}
	}

	return out, nil
}

// keepSeasons keeps which seasons show id has and when each began.
func (c *Client) keepSeasons(ctx context.Context, id ShowID, by civil.Date) error {
	return c.current(
		by,
		func() (time.Time, error) { return c.db.GetSeasonsFetchedAt(ctx, int64(id)) },
		func() error {
			cli, err := c.client()
			if err != nil {
				return err
			}

			d, err := cli.GetShow(ctx, themoviedb.ShowID(id), nil)
			if err != nil {
				return fmt.Errorf("getting show %d: %w", id, notFound(err))
			}

			return c.db.WithTx(ctx, func(tx *data.Queries) error {
				if err := tx.ClearSeasons(ctx, int64(id)); err != nil {
					return err
				}

				if err := tx.PutSeasonList(ctx, int64(id)); err != nil {
					return err
				}

				for _, s := range d.Seasons {
					if err := tx.PutShowSeason(ctx, data.PutShowSeasonParams{
						ShowID: int64(id), SeasonNumber: int64(s.SeasonNumber), AirDate: nullDate(s.AirDate),
					}); err != nil {
						return err
					}
				}

				return nil
			})
		},
	)
}

// current has fetch keep a list where it is not kept yet, or was before the day by,
// so that what aired by then is in it. Where fetching it again fails, what is kept stays.
func (c *Client) current(by civil.Date, fetchedAt func() (time.Time, error), fetch func() error) error {
	at, err := fetchedAt()
	if errors.Is(err, sql.ErrNoRows) {
		return fetch()
	} else if err != nil {
		return err
	}

	// A day still to come is no reason to ask again and again.
	if today := civil.DateOf(time.Now()); by.After(today) {
		by = today
	}

	if by.IsValid() && by.After(civil.DateOf(at.Local())) {
		_ = fetch()
	}

	return nil
}

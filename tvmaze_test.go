package moviedata

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"cloud.google.com/go/civil"
)

func mazeShow(id int, name, premiered, imdb string, tvdb int) string {
	return fmt.Sprintf(`{"id":%d,"url":"https://www.tvmaze.com/shows/%d/x","name":%q,"type":"Scripted","language":"English","genres":[],`+
		`"status":"Ended","runtime":60,"averageRuntime":60,"premiered":%q,"ended":null,"officialSite":null,`+
		`"schedule":{"time":"","days":[]},"rating":{"average":8.1},"weight":70,"network":null,"webChannel":null,"dvdCountry":null,`+
		`"externals":{"tvrage":null,"thetvdb":%s,"imdb":%s},"image":{"medium":"https://static.tvmaze.com/m/%d.jpg","original":"https://static.tvmaze.com/o/%d.jpg"},`+
		`"summary":"<p>What <b>it</b> is &amp; does.</p>","updated":1,"_links":{"self":{"href":"https://api.tvmaze.com/shows/%d"}}}`,
		id, id, name, premiered, null(tvdb != 0, strconv.Itoa(tvdb)), null(imdb != "", `"`+imdb+`"`), id, id, id)
}

func null(known bool, v string) string {
	if known {
		return v
	}

	return "null"
}

func mazeEpisode(season, number int, name, aired string) string {
	return fmt.Sprintf(`{"id":1,"url":"https://www.tvmaze.com/episodes/1/x","name":%q,"season":%d,"number":%s,"type":"regular","airdate":%q,`+
		`"airtime":"","airstamp":null,"runtime":60,"rating":{"average":null},"image":{"medium":"https://static.tvmaze.com/m/e.jpg","original":"https://static.tvmaze.com/o/e.jpg"},`+
		`"summary":null,"_links":{"self":{"href":"x"},"show":{"href":"x","name":"x"}}}`, name, season, null(number != 0, strconv.Itoa(number)), aired)
}

func match(show string) string { return `[{"score":1,"show":` + show + `}]` }

// A show only TVmaze has is answered from what is kept after the first time, its episodes,
// its poster and its stills too, without a token of The Movie Database's.
func TestTVmaze(t *testing.T) {
	t.Setenv("TMDB_API_TOKEN", "")

	ctx, path := t.Context(), newDB(t)
	f := newFake(map[string]route{
		"/search/shows":     {body: match(mazeShow(7, "Obscura", "2001-02-03", "", 0))},
		"/shows/7/episodes": {body: "[" + mazeEpisode(1, 1, "Pilot", "2001-02-03") + "," + mazeEpisode(1, 0, "A special", "2001-03-01") + "," + mazeEpisode(1, 2, "Next", "") + "]"},
		"/shows/8":          {body: mazeShow(8, "Other", "2002-01-01", "tt8", 8)},
		"img/o/7.jpg":       {body: "POSTER"},
		"img/o/e.jpg":       {body: "STILL"},
	})
	c := openWithTVmaze(t, path, f)

	for range 2 {
		found, err := c.SearchTVmaze(ctx, " obscura")
		if err != nil || len(found) != 1 {
			t.Fatalf("searched %+v, %v", found, err)
		}

		if s := found[0]; s.ID != 7 || s.Overview != "What it is & does." || s.FirstAirDate.Year != 2001 || s.VoteAverage != 8.1 || s.Popularity != 70 {
			t.Errorf("found %+v", s)
		}

		eps, err := c.TVmazeEpisodes(ctx, 7, civil.Date{})
		if err != nil || len(eps) != 2 || eps[0].Name != "Pilot" || eps[1].AirDate.IsValid() {
			t.Errorf("episodes %+v, %v; want two, the special left out", eps, err)
		}

		if s, err := c.TVmazeShow(ctx, 8); err != nil || s.IMDbID != "tt8" || s.TVDBID != 8 {
			t.Errorf("show %+v, %v", s, err)
		}

		for want, get := range map[string]func() (string, error){
			"POSTER": func() (string, error) { return c.TVmazePoster(ctx, 7) },
			"STILL":  func() (string, error) { return c.TVmazeStill(ctx, 7, 1, 1) },
		} {
			p, err := get()
			if err != nil {
				t.Fatal(err)
			}

			if b, _ := os.ReadFile(p); string(b) != want || filepath.Base(p)[:7] != "tvmaze-" {
				t.Errorf("%s holds %q, want %s", p, b, want)
			}
		}
	}

	for _, key := range []string{"/search/shows", "/shows/7/episodes", "/shows/8", "img/o/7.jpg", "img/o/e.jpg"} {
		if n := f.asked(key); n != 1 {
			t.Errorf("asked for %s %d times, want once", key, n)
		}
	}

	if _, err := c.TVmazeShow(ctx, 9); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a show TVmaze does not have: %v", err)
	}

	if _, err := c.TVmazeEpisode(ctx, 7, 3, 1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an episode TVmaze does not have: %v", err)
	}

	// An episode that aired since the episodes were kept is looked for again; a failure leaves what is kept.
	if _, err := c.db.DB().ExecContext(ctx, "UPDATE tvmaze_episode_lists SET fetched_at = '2020-01-01 00:00:00'"); err != nil {
		t.Fatal(err)
	}

	f.set("/shows/7/episodes", route{status: 500, body: `{}`})

	if eps, err := c.TVmazeEpisodes(ctx, 7, civil.Date{Year: 2020, Month: 5, Day: 1}); err != nil || len(eps) != 2 {
		t.Errorf("with TVmaze failing, episodes %+v, %v; want those kept", eps, err)
	}

	f.set("/shows/7/episodes", route{body: "[" + mazeEpisode(2, 1, "Back", "2020-05-01") + "]"})

	if eps, err := c.TVmazeEpisodes(ctx, 7, civil.Date{Year: 2020, Month: 5, Day: 1}); err != nil || len(eps) != 1 || eps[0].Name != "Back" {
		t.Errorf("episodes %+v, %v; want them fetched again", eps, err)
	}

	asked := f.asked("/shows/7/episodes")
	if _, err := c.TVmazeEpisodes(ctx, 7, civil.Date{Year: 2999, Month: 1, Day: 1}); err != nil || f.asked("/shows/7/episodes") != asked {
		t.Errorf("a day to come had the episodes fetched again: %v", err)
	}
}

// Calls to TVmaze begin no closer together than it allows, and one waiting stops with its context.
func TestTVmazePace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &Client{every: tvmazeEvery}
		began := time.Now()

		for range 21 {
			if err := c.turn(t.Context()); err != nil {
				t.Fatal(err)
			}
		}

		if took := time.Since(began); took != 10*time.Second {
			t.Errorf("21 calls took %v, want 10s", took)
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		if err := c.turn(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("a call waiting ended with %v", err)
		}
	})
}

// A show is the one of its name at TVmaze with its id elsewhere, or, where TVmaze knows
// none, that first aired the same day; one of its name alone is not taken for it.
func TestShowIDs(t *testing.T) {
	ctx := t.Context()

	for name, tc := range map[string]struct {
		show string
		want TVmazeID
	}{
		"by its id at IMDb":           {mazeShow(30, "Crown", "1999-01-01", "tt4786824", 0), 30},
		"by its id at TheTVDB":        {mazeShow(31, "Crown", "1999-01-01", "", 305574), 31},
		"by its name and first day":   {mazeShow(32, "the crown!", "2016-11-04", "", 0), 32},
		"not by its name alone":       {mazeShow(33, "The Crown", "1999-01-01", "", 0), 0},
		"not with another id at IMDb": {mazeShow(34, "The Crown", "2016-11-04", "tt1", 0), 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(map[string]route{
				"/tv/65494":              {body: theCrownDetails},
				"/tv/65494/external_ids": {body: `{"id":65494,"imdb_id":"tt4786824","tvdb_id":305574}`},
			})
			c := openWithTVmaze(t, newDB(t), newFake(map[string]route{"/search/shows": {body: match(tc.show)}}), withFake(f)...)

			for range 2 {
				ids, err := c.ShowIDs(ctx, 65494)
				if err != nil || ids != (ShowIDs{IMDb: "tt4786824", TVDB: 305574, TVmaze: tc.want}) {
					t.Errorf("got %+v, %v, want TVmaze's %d", ids, err, tc.want)
				}
			}

			if n := f.asked("/tv/65494/external_ids"); n != 1 {
				t.Errorf("asked for its ids %d times, want once", n)
			}
		})
	}
}

func TestMovieIMDbID(t *testing.T) {
	f := newFake(map[string]route{"/movie/603": {body: theMatrix[:len(theMatrix)-1] + `,"imdb_id":"tt0133093"}`}})
	c := openTest(t, newDB(t), withFake(f)...)

	for range 2 {
		if id, err := c.MovieIMDbID(t.Context(), 603); err != nil || id != "tt0133093" {
			t.Errorf("got %q, %v", id, err)
		}
	}

	if n := f.asked("/movie/603"); n != 1 {
		t.Errorf("asked %d times, want once", n)
	}

	if _, err := c.MovieIMDbID(t.Context(), 1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a film The Movie Database does not have: %v", err)
	}
}

// theCrownDetails is the show with its seasons.
var theCrownDetails = strings.TrimSuffix(theCrown, `,"genre_ids":[18]}`) + `,"seasons":[` +
	`{"id":1,"name":"Specials","air_date":"2016-01-01","overview":"","season_number":0,"vote_average":0,"episode_count":1},` +
	`{"id":2,"name":"Season 1","air_date":"2016-11-04","overview":"","season_number":1,"vote_average":0,"episode_count":10},` +
	`{"id":3,"name":"Season 2","air_date":"2017-12-08","overview":"","season_number":2,"vote_average":0,"episode_count":10}]}`

// The episodes that aired on a day are those of the season under way then.
func TestEpisodesAired(t *testing.T) {
	ctx := t.Context()
	f := newFake(map[string]route{"/tv/65494": {body: theCrownDetails}, "/tv/65494/season/1": {body: crownSeason1}})
	c := openTest(t, newDB(t), withFake(f)...)

	for range 2 {
		eps, err := c.EpisodesAired(ctx, 65494, civil.Date{Year: 2016, Month: 11, Day: 4})
		if err != nil || len(eps) != 1 || eps[0].SeasonNumber != 1 || eps[0].EpisodeNumber != 2 {
			t.Errorf("aired %+v, %v; want season 1's episode 2", eps, err)
		}
	}

	if n := f.asked("/tv/65494") + f.asked("/tv/65494/season/1"); n != 2 {
		t.Errorf("asked %d times, want for the show and the season once each", n)
	}

	for _, day := range []civil.Date{{Year: 2016, Month: 11, Day: 5}, {Year: 2010, Month: 1, Day: 1}} {
		if eps, err := c.EpisodesAired(ctx, 65494, day); err != nil || len(eps) != 0 {
			t.Errorf("aired on %v: %+v, %v; want none", day, eps, err)
		}
	}
}

func TestSameTitle(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"Open Wide, O Earth", "open wide o earth", true},
		{"Law & Order", "Law and Order", true},
		{"Dune", "Dune Part Two", false},
		{"...", "!!!", false},
	} {
		if got := SameTitle(tc.a, tc.b); got != tc.want {
			t.Errorf("SameTitle(%q, %q) = %v", tc.a, tc.b, got)
		}
	}
}

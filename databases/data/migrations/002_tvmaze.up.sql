-- What TVmaze answered, kept as The Movie Database's answers are, and what
-- other sites call a film or a show.

-- The seasons of a show and when each began, which say which one a day is in.
CREATE TABLE show_season_lists (
    show_id INTEGER PRIMARY KEY,                           -- int64
    fetched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP -- time.Time
);

CREATE TABLE show_seasons (
    show_id INTEGER NOT NULL REFERENCES show_season_lists (show_id) ON DELETE CASCADE, -- int64
    season_number INTEGER NOT NULL,                                                    -- int64
    air_date DATE,                                                                     -- *civil.Date: NULL where unknown
    PRIMARY KEY (show_id, season_number)
);

CREATE TABLE movie_ids (
    movie_id INTEGER PRIMARY KEY, -- int64: at The Movie Database
    imdb_id TEXT NOT NULL         -- string: empty where it has none
);

CREATE TABLE show_ids (
    show_id INTEGER PRIMARY KEY, -- int64: at The Movie Database
    imdb_id TEXT NOT NULL,       -- string: empty where it has none
    tvdb_id INTEGER NOT NULL     -- int64: 0 where it has none
);

CREATE TABLE tvmaze_shows (
    id INTEGER PRIMARY KEY,                                -- int64
    name TEXT NOT NULL,                                    -- string
    language TEXT NOT NULL,                                -- string: in English, as Russian
    overview TEXT NOT NULL,                                -- string: plain text
    first_air_date DATE,                                   -- *civil.Date: NULL where unknown
    popularity INTEGER NOT NULL,                           -- int64: 0 to 100
    vote_average REAL NOT NULL,                            -- float64
    poster_url TEXT NOT NULL,                              -- string: empty where it has none
    url TEXT NOT NULL,                                     -- string: its page
    imdb_id TEXT NOT NULL,                                 -- string: empty where it has none
    tvdb_id INTEGER NOT NULL,                              -- int64: 0 where it has none
    fetched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP -- time.Time
);

-- A show in this table is one whose episodes are all kept, as they were then.
CREATE TABLE tvmaze_episode_lists (
    show_id INTEGER PRIMARY KEY,                           -- int64
    fetched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP -- time.Time
);

CREATE TABLE tvmaze_episodes (
    show_id INTEGER NOT NULL REFERENCES tvmaze_episode_lists (show_id) ON DELETE CASCADE, -- int64
    season_number INTEGER NOT NULL,                                                       -- int64
    episode_number INTEGER NOT NULL,                                                      -- int64
    name TEXT NOT NULL,                                                                   -- string
    overview TEXT NOT NULL,                                                               -- string: plain text
    air_date DATE,                                                                        -- *civil.Date: NULL where unknown
    runtime INTEGER NOT NULL,                                                             -- int64: minutes
    vote_average REAL NOT NULL,                                                           -- float64
    still_url TEXT NOT NULL,                                                              -- string: empty where it has none
    url TEXT NOT NULL,                                                                    -- string: its page
    PRIMARY KEY (show_id, season_number, episode_number)
);

CREATE TABLE tvmaze_searches (
    id INTEGER PRIMARY KEY,                                 -- int64
    query TEXT NOT NULL,                                    -- string: trimmed and lower-cased
    fetched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, -- time.Time
    UNIQUE (query)
);

CREATE TABLE tvmaze_search_results (
    search_id INTEGER NOT NULL REFERENCES tvmaze_searches (id) ON DELETE CASCADE, -- int64
    rank INTEGER NOT NULL,                                                        -- int64: 0 is best
    show_id INTEGER NOT NULL REFERENCES tvmaze_shows (id),                        -- int64
    PRIMARY KEY (search_id, rank)
);

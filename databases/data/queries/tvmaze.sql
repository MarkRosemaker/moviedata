-- name: GetTVmazeShow :one
SELECT * FROM tvmaze_shows WHERE id = ?;

-- name: PutTVmazeShow :exec
INSERT INTO tvmaze_shows (
    id, name, language, overview, first_air_date, popularity, vote_average,
    poster_url, url, imdb_id, tvdb_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name,
    language = excluded.language,
    overview = excluded.overview,
    first_air_date = excluded.first_air_date,
    popularity = excluded.popularity,
    vote_average = excluded.vote_average,
    poster_url = excluded.poster_url,
    url = excluded.url,
    imdb_id = excluded.imdb_id,
    tvdb_id = excluded.tvdb_id,
    fetched_at = CURRENT_TIMESTAMP;

-- name: GetTVmazeEpisodesFetchedAt :one
SELECT fetched_at FROM tvmaze_episode_lists WHERE show_id = ?;

-- name: ClearTVmazeEpisodes :exec
DELETE FROM tvmaze_episode_lists WHERE show_id = ?;

-- name: PutTVmazeEpisodeList :exec
INSERT INTO tvmaze_episode_lists (show_id) VALUES (?);

-- name: PutTVmazeEpisode :exec
INSERT INTO tvmaze_episodes (
    show_id, season_number, episode_number, name, overview, air_date,
    runtime, vote_average, still_url, url
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListTVmazeEpisodes :many
SELECT * FROM tvmaze_episodes WHERE show_id = ? ORDER BY season_number, episode_number;

-- name: GetTVmazeEpisode :one
SELECT * FROM tvmaze_episodes WHERE show_id = ? AND season_number = ? AND episode_number = ?;

-- name: GetTVmazeSearch :one
SELECT id FROM tvmaze_searches WHERE query = ?;

-- name: PutTVmazeSearch :one
INSERT INTO tvmaze_searches (query) VALUES (?)
ON CONFLICT (query) DO UPDATE SET fetched_at = CURRENT_TIMESTAMP
RETURNING id;

-- name: ClearTVmazeSearchResults :exec
DELETE FROM tvmaze_search_results WHERE search_id = ?;

-- name: AddTVmazeSearchResult :exec
INSERT INTO tvmaze_search_results (search_id, rank, show_id) VALUES (?, ?, ?);

-- name: ListTVmazeSearchResults :many
SELECT sqlc.embed(tvmaze_shows) FROM tvmaze_search_results
JOIN tvmaze_shows ON tvmaze_shows.id = tvmaze_search_results.show_id
WHERE tvmaze_search_results.search_id = ?
ORDER BY tvmaze_search_results.rank;

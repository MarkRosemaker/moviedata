-- name: GetMovieIDs :one
SELECT * FROM movie_ids WHERE movie_id = ?;

-- name: PutMovieIDs :exec
INSERT INTO movie_ids (movie_id, imdb_id) VALUES (?, ?)
ON CONFLICT (movie_id) DO UPDATE SET imdb_id = excluded.imdb_id;

-- name: GetShowIDs :one
SELECT * FROM show_ids WHERE show_id = ?;

-- name: PutShowIDs :exec
INSERT INTO show_ids (show_id, imdb_id, tvdb_id) VALUES (?, ?, ?)
ON CONFLICT (show_id) DO UPDATE SET
    imdb_id = excluded.imdb_id,
    tvdb_id = excluded.tvdb_id;

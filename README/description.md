---
tagline: Films and shows from The Movie Database, each fetched once and kept.
---

A cache in front of [The Movie Database](https://www.themoviedb.org), for Go
programs that show films and shows. Each film, show, season and episode is fetched
once, through its Go client
[go-api-libs/themoviedb](https://github.com/go-api-libs/themoviedb), and the fields
of it that are read are kept in a SQLite database. Each search is kept as its query
and the ids it found, and each poster and still is downloaded once into the `images`
directory beside the database. After that, the answer comes from there, offline and
without a token.

A program uses this package, never `themoviedb` directly: `Movie`, `Show` and
`Episode` are this package's own, and it takes no client options: responses
the client cannot decode go to `debug/themoviedb.json`.

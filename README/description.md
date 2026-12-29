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

Shows are looked up at [TVmaze](https://www.tvmaze.com) too, through
[go-api-libs/tvmaze](https://github.com/go-api-libs/tvmaze), without a token:
`SearchTVmaze`, `TVmazeShow` and `TVmazeEpisodes` answer for shows The Movie Database
lacks, and `ShowIDs` and `MovieIMDbID` say what a show or a film is called at TVmaze,
IMDb and TheTVDB. TVmaze has no films. It licenses its data under
[CC BY-SA](https://creativecommons.org/licenses/by-sa/4.0/): a program that shows it
links to it, as to a show's `URL`.

A program uses this package, never `themoviedb` directly: `Movie`, `Show` and
`Episode` are this package's own, and it takes no client options: responses
the clients cannot decode go to `debug/themoviedb.json` and `debug/tvmaze.json`.

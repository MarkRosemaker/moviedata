module github.com/MarkRosemaker/moviedata

go 1.27.3

require (
	cloud.google.com/go v0.123.0
	github.com/go-api-libs/api v0.0.0-20261210170812-cb573007f9a4
	github.com/go-api-libs/themoviedb v0.0.0-20261210173506-15f9a9e494f6
	github.com/ncruces/go-sqlite3 v0.39.0
)

require (
	github.com/MarkRosemaker/cassette v0.0.0-20261210170607-c10ce15d87f0 // indirect
	github.com/MarkRosemaker/jsonutil v0.0.0-20261210170349-2d6fd6a9fd8c // indirect
	github.com/ncruces/go-sqlite3-wasm/v6 v6.7.35401 // indirect
	github.com/ncruces/julianday v1.0.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

// go-sqlite3 v0.38.2 panics loading SQLite 3.55.0 (memory_init); drop these once a go-sqlite3 release requires it.
exclude (
	github.com/ncruces/go-sqlite3-wasm/v6 v6.7.35500
	github.com/ncruces/go-sqlite3-wasm/v6 v6.8.35500
)

# Roadmap

## Refreshing

Nothing kept is fetched again. A film's popularity and votes drift, and a
running show gains seasons and episodes. Add an age past which a row is
fetched again (`fetched_at` is there for it), shorter for searches and
running shows than for released films.

At most six months, as
[The Movie Database's terms](https://www.themoviedb.org/api-terms-of-use) allow
nothing of theirs to be kept longer: neither a row nor an image, whose file says
only by its modification time when it was fetched.

## One fetch for concurrent first requests

Two goroutines asking for the same film at once both fetch it; the second
write wins and nothing breaks, but it is two requests. `singleflight` per
key would make it one.

## Not-found answers

A 404 is not kept, so asking again for a film The Movie Database lacks asks
it again. Keep negative answers if that becomes frequent.

## Language

Everything is fetched in The Movie Database's default language. Supporting
another means adding the language to every key.

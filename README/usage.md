Set `TMDB_API_TOKEN` to an API read access token of your account at
[The Movie Database](https://www.themoviedb.org/settings/api). It is needed only to
fetch what is not kept yet.

```go
path, err := moviedata.Path() // ~/.moviedata/data.db
if err != nil {
	return err
}

c, err := moviedata.Open(ctx, path)
if err != nil {
	return err
}
defer c.Close()

m, ok, err := c.Find(ctx, "The Matrix", 1999)
if err != nil || !ok {
	return err
}

poster, err := c.Poster(ctx, m.ID) // a file under ~/.moviedata/images
```

What does not exist, at The Movie Database or in what it answered, is an error
that is `fs.ErrNotExist`. `Movies` and `Shows` get many at once, each as soon
as it is had: those kept first, the rest fetched a few at a time.

```go
for m, err := range c.Movies(ctx, 603, 680) { // the kept first, then each fetched
	...
}
```

[The Movie Database's terms](https://www.themoviedb.org/api-terms-of-use) ask a
program that shows its data to credit it, and not to keep the data longer than six
months. Nothing kept is fetched again yet: until it is, delete `~/.moviedata` from
time to time.

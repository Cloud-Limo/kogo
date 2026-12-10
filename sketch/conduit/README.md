# Conduit, sketched in Kogo

A sketch of RealWorld's Conduit, a small Medium-style blog, written to
`doc/way.md` to find what Kogo and the Kogo way lack (DEV-1641). It is
on a branch of its own and is never merged. The holes it found are in
DEV-1641's Answer; each is marked `HOLE` or `STAND-IN` where it bit.

Conduit's templates, CSS and default picture are RealWorld's, under the
MIT licence in `web/public/LICENSE-realworld.txt`.

## What is here

| Path | What |
| -- | -- |
| `db/migrations/` | the numbered migrations; there is one |
| `db/migrate`, `db/fresh` | STAND-IN for a migrator: applies what is not yet applied; makes the sketch's database and its tests' template |
| `server/` | the Kogo: package `conduit`, one file a subject, a `_test.kg` beside each |
| `server/schema/` | STAND-IN for `kogo schema`: the row classes, by hand, in a package of their own |
| `server/article.kg` | the one table file: the article statement two subjects read |
| `cmd/server`, `cmd/test` | the Go `main` of the server and of the tests |
| `web/` | the pages: React, Vite, and the calling layer in `web/src/api/call.ts` |
| `web/PACKAGES.md` | each package of the front end, with its reason |
| `ci/check` | the application's CI, with the three checks the Kogo way names |

The operations are all of Conduit's: sign up, in and out, settings,
profiles and following, articles with their tags, the list with its
filters and pages, the feed, favourites and comments. The pages are
sign-up and sign-in, the list, the editor, and as much of an
article's page and of settings as those need. Profiles and comments
have no page.

## Choices the Kogo way left open

- **Files**: as the table above; one Kogo package for the
  application and one for its row classes.
- **The password** is hashed by pgcrypto's `crypt()` with bcrypt. The
  choice is Greg's (DEV-1641's Answer).
- **A session** is a row keyed by its token, a cookie of 40
  characters from `randomString`, found by `=`, ending after 30 days.
  The list's check compares `Origin` with the pages' own.
- **A list** selects its ids and its count in one statement, then
  reads its rows with `previews` (`server/article.kg`), so the
  projection is written once.
- **A date** goes to the page as text the server wrote: the day, in
  UTC.
- **A blank optional text** (a bio, a picture) is made null by the
  server; a blank required one is refused.
- **A failed call** is told in one place (`App.tsx`), and its promise
  never settles, so the page that made it stays as it was.
- **A stranger** who presses a control that needs a reader is sent to
  sign in; the page knows who is signed in from one `me` call.

## Run it

```sh
db/fresh                                   # the database and its template
kogo emit server out && go build -o /tmp/conduit ./cmd/server
DATABASE_URL=postgres://kogo:kogo@127.0.0.1/conduit_sketch_1641 /tmp/conduit &
(cd web && npm ci && npx vite)             # http://localhost:5641
ci/check                                   # with KOGO=<path to kogo>
```

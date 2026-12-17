module github.com/Cloud-Limo/kogo/x

go 1.27.4

// x is required at Kogo's own commit (doc/plans/kogox.md, section 3):
// this is the commit before the one that made x/. Its own tests build
// against the core beside it; an application ignores this replace.
require github.com/Cloud-Limo/kogo v0.0.0-20261217011322-25641c5a935b

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.12.0 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/Cloud-Limo/kogo => ../

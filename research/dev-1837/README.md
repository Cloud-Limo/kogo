# DEV-1837 scratch: not for main

The trials of DEV-1837's review of the Kogo checker's speed, each
commit named for its mend. The scripts were run from /tmp; their
paths say so. /tmp/dburl held the URL of cusoon2's `cusoon` database
(role `cusoon`, read only) and is not here.

- `bench.sh` runs `selfhost/out/checkcmp/bench_test.go`'s TestBench:
  the Go checker, the Kogo checker, both parsers and both pairs, on
  cusoon2's port, median of N runs each.
- `build.sh NAME [apply...]` emits afresh, applies a trial to the
  emitted Go, builds a test binary; `run.sh` runs the binaries in turn.
- `same.sh` runs the comparison on the emitted Go as it stands.
- `count.sh`, the line counts; `kgloops.py`, the in-loop growth count;
  `cmp.py` and `cat.py`, the profile by fun and by cause.

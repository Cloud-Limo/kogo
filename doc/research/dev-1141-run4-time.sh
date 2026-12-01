#!/usr/bin/env bash
# Times the sketch's 35 tests both ways (DEV-1141, run 4 of 1 Dec 2026):
# on savepoints of a rolled-back test, as runs 1 and 3 built them, and
# committing, each test on a copy of the template. Each way runs RUNS
# times through `kogo test`, which checks, emits, builds the test main
# and runs it; the runner writes each test's time to a file, with the
# copy, the first connection and the drop of a committing test's
# database. A third way, ahead, is committing with the copy of the
# next test made while a test runs and each drop made while the next
# runs (KOGO_TEST_COPIES=ahead): what the copy costs once it is
# Postgres's work beside the tests. Run it from the worktree's root after `mise run testdb`:
#   mise exec -- bash doc/research/dev-1141-run4-time.sh
# It writes times/<way>-<file>-<n>.tsv and whole.tsv under OUT.
set -euo pipefail
cd "$(dirname "$0")/../.."
RUNS=${RUNS:-3}
OUT=${OUT:-/tmp/dev-1141-run4}
export DATABASE_URL=${KOGO_TEST_DATABASE_URL:?run it under mise}
rm -rf "$OUT" && mkdir -p "$OUT/times"
go build -o "$OUT/kogo" ./cmd/kogo
emitted=cmd/kogo/emitted-run4 # inside the module, as TestServe's is
trap 'rm -rf "$emitted"' EXIT
for n in $(seq "$RUNS"); do
  for way in savepoints committing ahead; do
    for file in work/parcels calls/desk; do
      src=$(mktemp -d)
      cp examples/34_work.kg cmd/kogo/testdata/calls/desk.kg "$src/"
      if [[ $way == savepoints ]]; then
        cp "cmd/kogo/testdata/${file}_savepoints_test.kg" "$src/"
      else
        cp "cmd/kogo/testdata/${file}_test.kg" "$src/"
      fi
      rm -rf "$emitted" && mkdir -p "$emitted"
      sed "s#ROOT#github.com/Cloud-Limo/kogo/$emitted#" cmd/kogo/testdata/work/main.go > "$emitted/main.go"
      times="$OUT/times/$way-${file#*/}-$n.tsv"
      start=$(date +%s%N)
      copies=; [[ $way == ahead ]] && copies=ahead
      KOGO_TEST_COPIES=$copies KOGO_TEST_TIMES_FILE=$times "$OUT/kogo" test "$src" "$emitted" "$emitted"
      end=$(date +%s%N)
      printf '%s\t%s\t%d\t%d\n' "$way" "${file#*/}" "$n" $(( (end - start) / 1000 )) >> "$OUT/whole.tsv"
      rm -rf "$src"
    done
  done
done
echo "written under $OUT"

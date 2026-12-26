#!/usr/bin/env bash
# The stress run of DEV-1566, in a short form: builds the stand-in and
# the two daemons under -race and runs rounds of the queue and of the
# ledger, each on a Postgres of the harness's own under $STRESS_OUT.
# It exits 1 where a promise broke that is not known to break.
#
#   stress/run.sh [queue rounds] [ledger rounds] [first seed]
#
# stress/gen is `kogo emit stress/kg stress/gen`, checked in, and
# stress/build.sh emits it again for the build it is asked for: the
# effects' attempts, and the alert as an action fun or as a fun that
# takes a Tx.
set -euo pipefail
cd "$(dirname "$0")/.."
bin=${STRESS_BIN:-/tmp/stress-bin} out=${STRESS_OUT:-/tmp/stress-out}
queue=${1:-20} ledger=${2:-10} seed=${3:-1}
DATABASE_URL=${DATABASE_URL:?a database that holds stress/schema.sql, to emit against} stress/build.sh 3 desk "$bin"
go build -race -o "$bin/" ./stress/ledgerd
# Known to break, and why: Q01, a write with no key is made again
# (18.7); Q09, an alert that takes no Tx dies with its daemon (18.7);
# Q16, two daemons act at once inside the pass in flight when a lock's
# session ended (18.4), which Q25 holds to that pass. The four that
# DEV-1566 knew besides (Q08, Q10, Q11, Q19) hold since DEV-1572.
"$bin/harness" -mode queue -seed "$seed" -rounds "$queue" -workers 4 -bin "$bin" -out "$out" -known Q01,Q09,Q16
"$bin/harness" -mode ledger -seed "$seed" -rounds "$ledger" -workers 2 -bin "$bin" -out "$out"

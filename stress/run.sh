#!/usr/bin/env bash
# The stress run of DEV-1566, in a short form: builds the stand-in and
# the two daemons under -race and runs rounds of the queue and of the
# ledger, each on a Postgres of the harness's own under $STRESS_OUT.
# It exits 1 where a promise broke that is not known to break.
#
#   stress/run.sh [queue rounds] [ledger rounds] [first seed]
#
# stress/gen is `kogo emit stress/kg stress/gen`, checked in: emit it
# again, against a database that holds stress/schema.sql, when
# stress/kg changes.
set -euo pipefail
cd "$(dirname "$0")/.."
bin=${STRESS_BIN:-/tmp/stress-bin} out=${STRESS_OUT:-/tmp/stress-out}
queue=${1:-20} ledger=${2:-10} seed=${3:-1}
go build -race -o "$bin/" ./stress/courier ./stress/depotd ./stress/ledgerd
go build -o "$bin/harness" ./stress/harness
# Known to break, and why (the Answer on DEV-1566): Q01, a write with no
# key is made again; Q09, an alert dies with its daemon; Q16, a lock
# lost is not taken again; Q08, Q11 and Q19, a job's row failed by a
# connection that ended.
"$bin/harness" -mode queue -seed "$seed" -rounds "$queue" -workers 4 -bin "$bin" -out "$out" -known Q01,Q09,Q16,Q08,Q11,Q19
"$bin/harness" -mode ledger -seed "$seed" -rounds "$ledger" -workers 2 -bin "$bin" -out "$out" -ports 15600

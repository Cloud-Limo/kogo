#!/usr/bin/env bash
# run.sh ONLY N NAME...: runs each built variant in turn, R rounds, printing its BENCH lines
cd /home/agent/kogo/selfhost/out/checkcmp
export KOGO_CHECK_PORT=/home/agent/cusoon2/kogo/port KOGO_CHECK_EXT=/home/agent/cusoon2/kogo/go KOGO_BENCH_ONLY=$1 KOGO_BENCH_N=$2
[ "${DB:-}" = 1 ] && export KOGO_CHECK_DATABASE=$(cat /tmp/dburl)
[ "${NOTESTS:-}" = 1 ] && export KOGO_BENCH_NOTESTS=1
for r in $(seq ${R:-2}); do for n in "${@:3}"; do /tmp/bin/$n.test -test.run TestBench -test.v 2>&1 | grep BENCH | sed "s/^ *bench_test.go:[0-9]*: BENCH/$n/"; done; done

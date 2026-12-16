#!/usr/bin/env bash
# bench.sh [db] [notests] -- runs TestBench; extra env passes through
cd /home/agent/kogo
export KOGO_CHECK_PORT=/home/agent/cusoon2/kogo/port KOGO_CHECK_EXT=/home/agent/cusoon2/kogo/go
[ "${DB:-}" = 1 ] && export KOGO_CHECK_DATABASE=$(cat /tmp/dburl)
[ "${NOTESTS:-}" = 1 ] && export KOGO_BENCH_NOTESTS=1
mise exec -- go test -count=1 -tags selfhost -run TestBench ./selfhost/out/checkcmp -v "$@" 2>&1 | grep -E "BENCH|FAIL|panic|error" 

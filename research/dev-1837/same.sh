#!/usr/bin/env bash
# Runs the comparison on the emitted Go as it stands (no re-emit): every input but check's corpus, the port signed.
cd /home/agent/kogo
KOGO_CHECK_PORT=/home/agent/cusoon2/kogo/port KOGO_CHECK_EXT=/home/agent/cusoon2/kogo/go KOGO_CHECK_DATABASE=$(cat /tmp/dburl) mise exec -- go test -count=1 -tags "selfhost ${TAGS:-}" -run TestSameCheck ./selfhost/out/checkcmp -v 2>&1 | grep -vE "^=== |^\s+--- (PASS|SKIP)" | tail -${1:-8}

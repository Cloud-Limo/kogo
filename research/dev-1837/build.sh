#!/usr/bin/env bash
# build.sh NAME [apply-script...]: emits afresh, applies the trials named, builds /tmp/bin/NAME.test
set -e
cd /home/agent/kogo
mise exec -- go run ./cmd/kogo emit -ext selfhost/ext selfhost selfhost/out >/dev/null
rm -f selfhost/out/internal/selfhost/check/packnode.go
for a in "${@:2}"; do "$a"; done
mise exec -- go test -c -tags "selfhost ${TAGS:-}" -o /tmp/bin/$1.test ./selfhost/out/checkcmp

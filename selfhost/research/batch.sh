#!/usr/bin/env bash
# batch.sh ROUNDS: each configuration in /tmp/r/wt, TestSpeed's fastest of 20, ROUNDS times.
# Run from a clone of research-dev-1772; the configurations build in a
# scratch worktree at /tmp/r/wt made from main (git worktree add
# --detach /tmp/r/wt be60e39), and cusoon2 stands at /home/agent/cusoon2.
R=$(cd "$(dirname "$0")" && pwd)
set -uo pipefail
B=be60e39
declare -A C=(
 [base]=""
 [c1]="4a6289c"
 [c2a]="2d3083f"
 [c2b]="6f7393e"
 [c3]="D"
 [c4]="17b7792"
 [all-c1]="4a6289c"
 [all-c2a]="4a6289c 2d3083f"
 [all-c2b]="4a6289c 2d3083f 6f7393e"
 [all-c3]="4a6289c 2d3083f 6f7393e D"
 [all-c4]="4a6289c 2d3083f 6f7393e D 17b7792"
 [c1b]="S"
 [c6]="fd336fb"
 [all-c6]="4a6289c 2d3083f 6f7393e D 17b7792 S fd336fb"
 [c2-c6]="4a6289c 2d3083f 6f7393e fd336fb"
 [all-c5]="4a6289c 2d3083f 6f7393e D 17b7792 S 9c91a87"
 [c5]="9c91a87"
 [all-c1b]="4a6289c 2d3083f 6f7393e D 17b7792 S"
 [set-not-c1]="2d3083f 6f7393e D 17b7792 S"
 [all-but-c1]="2d3083f 6f7393e D 17b7792"
)
ORDER="${ORDER:-base c1 c2a c2b c3 c4 all-c1 all-c2a all-c2b all-c3 all-c4}"
cd /tmp/r/wt
for round in $(seq 1 $1); do
for name in $ORDER; do
  git checkout -q -f $B -- . 2>/dev/null; git checkout -q --detach -f $B; git clean -qfd selfhost/research
  direct=""
  for c in ${C[$name]}; do
    case $c in
      D) direct=1 ;;
      S) python3 "$R"/c1b.py ;;

      *) git -C "$R" diff $c~1 $c | git apply ;;
    esac
  done
  mise exec -- go run ./cmd/kogo emit selfhost/syntax selfhost/out >/dev/null || { echo "$name: emit failed"; continue; }
  [ -n "$direct" ] && python3 "$R"/direct.py selfhost/out/internal/selfhost/syntax/kogo.go 2>/dev/null
  cp "$R"/../out/compare/prof_test.go selfhost/out/compare/ 2>/dev/null
  (cd selfhost/out/compare && KOGO_SELFHOST_SRC=/home/agent/cusoon2/kogo mise exec -- go test -count=1 -tags selfhost -run 'TestSpeed$' -v . 2>&1 | grep -E "Go:|Kogo:|FAIL|panic|error" | tr -s ' ' | tr '\n' ' ' | sed "s/^/$round $name: /"; echo)
done
done

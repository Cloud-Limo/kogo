#!/bin/bash
export DATABASE_URL=postgres://kogo:kogo@127.0.0.1/kogo_hunt_2224 PORT=18225
./$1 2> server.log &
pid=$!
sleep 1
/tmp/hunt/go.sh /tmp/hunt/r6 run ./client
if kill -0 $pid 2>/dev/null; then echo "process: alive"; kill $pid; wait $pid 2>/dev/null; else wait $pid; echo "process: ended, exit $?"; fi
grep -a -m1 -A12 'DATA RACE' server.log | cut -c1-160
grep -a -m3 'fatal error\|unexpected signal\|SIGSEGV\|panic:' server.log | cut -c1-200
grep -a -c 'level=ERROR' server.log

#!/bin/bash
# probe.sh <op> <body|@file>: start the server, send ping, the probe, ping again; say what became of the process.
export DATABASE_URL=postgres://kogo:kogo@127.0.0.1/kogo_hunt_2224 PORT=18224
op=$1; body=$2; limit=${3:-8000000000}
prlimit --as=$limit ./server 2> server.log &
pid=$!
for i in $(seq 50); do curl -s -o /dev/null http://127.0.0.1:$PORT/ping -X POST -H 'Content-Type: application/json' && break; sleep 0.1; done
post() { : > /tmp/hunt/p3/resp; curl -s -m ${T:-60} -o /tmp/hunt/p3/resp -w '%{http_code} in %{time_total}s' -X POST -H 'Content-Type: application/json' --data-binary "$2" http://127.0.0.1:$PORT/$1; echo " $(head -c 150 /tmp/hunt/p3/resp)"; }
echo "ping before: $(post ping '')"
# a slow request in flight beside the probe
( T=30 post spin '{"n": 3000000000}' > inflight.out 2>&1 ) &
sleep 0.2
echo "$op: $(post $op "$body")"
wait %2 2>/dev/null
echo "the request in flight beside it: $(cat inflight.out)"
echo "ping after: $(post ping '')"
if kill -0 $pid 2>/dev/null; then echo "process: alive"; kill $pid; wait $pid 2>/dev/null; else wait $pid; echo "process: ended, exit $?"; fi
grep -m3 -a 'fatal error\|runtime: \|panic\|signal' server.log | cut -c1-200

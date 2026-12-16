#!/usr/bin/env bash
# Applies the packed-Node trial to the emitted Go of the Kogo checker.
set -e
cd /home/agent/kogo
G=selfhost/out/internal/selfhost/check/kogo.go
sed -i 's/table\.Keyed_\(Get\|Put\|GetOrPut\|fun\)\[Node, /node\1[/g' $G
cp /tmp/trial/packnode.go selfhost/out/internal/selfhost/check/packnode.go

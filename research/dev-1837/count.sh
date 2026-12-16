#!/usr/bin/env bash
# count.sh FILE...: non-blank lines, comment lines (first non-space chars //), code lines
awk 'FNR==1{} /^[[:space:]]*$/{next} /^[[:space:]]*\/\//{c++; next} {k++} END{printf "%d %d %d\n", c+k, k, c}' "$@"

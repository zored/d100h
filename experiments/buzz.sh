#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
source ./log-path.sh
log=$(new_experiment_log buzz)
printf 'Log: %s\n' "$log"
{
    [ -x send ] || clang -o send send.c -framework IOKit -framework CoreFoundation
    frames=$(python3 -I -c 'import sys; sys.path.insert(0, "."); import tea; print(" ".join(tea.frame(bytes.fromhex(a)).hex() for a in sys.argv[1:]))' \
      0601230001 0107330258020000ff 01073302e8030000ff 010733020a000000ff)
    echo "3 attempts: time 600, 1000, 10 (units unknown), intensity 255"
    ./send $frames
} 2>&1 | tee -a "$log"

#!/usr/bin/env bash
set -euo pipefail
CFLAGS=$(pkg-config --cflags-only-I LimeSuite 2>/dev/null || echo "-I/usr/include")
swig -cgo -go -intgosize 64 $CFLAGS limewrap.i

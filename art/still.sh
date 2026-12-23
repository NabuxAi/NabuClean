#!/bin/bash
# still.sh <size> <samples> name...   renders test stills (4 at a time) and one overview
cd "$(dirname "$0")"; T=../../art/test; S=$1; N=$2; shift 2
export NC_THREADS=1
printf '%s\n' "$@" | xargs -P4 -I{} sh -c "timeout 200 ../../art/venv/bin/python shoot.py {} still $S $N $T 2>&1 | grep -E 'RENDERED|Error:|error:|Traceback|line [0-9]' | grep -v CUEW"
cd $T; montage $(printf '%s.png ' "$@") -background '#2a1550' -tile 4x -geometry ${S}x${S}+4+4 sheet.jpg

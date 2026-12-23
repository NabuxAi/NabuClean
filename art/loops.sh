#!/bin/bash
# Renders every loop: 120 pictures per object, four quiet workers. Can be started again at any time, finished pictures are kept.
cd "$(dirname "$0")"; OUT=../../art/loops; mkdir -p $OUT
export NC_THREADS=1
for n in smart cleanup protection performance apps clutter lens cloud; do for p in 0 1 2 3; do echo "$n $p"; done; done |
  xargs -P4 -L1 sh -c 'nice -n 19 ../../art/venv/bin/python shoot.py $0 loop 512 14 ../../art/loops 120 $1/4 2>&1 | grep -E "RENDERED|Error" | grep -v CUEW >> ../../art/loops.log'
echo ALL DONE >> ../../art/loops.log

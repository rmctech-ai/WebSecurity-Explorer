#!/bin/bash
# usage: difftest.sh files...  compares real `go run` vs interpreter
pass=0; fail=0
mkdir -p /tmp/gorun
for f in "$@"; do
  cp "$f" /tmp/gorun/main.go
  ( cd /tmp/gorun && [ -f go.mod ] || go mod init x >/dev/null 2>&1; timeout 20 go run . > /tmp/real.out 2> /tmp/real.err; echo $? > /tmp/real.code )
  timeout 20 /tmp/goplay < "$f" > /tmp/mine.out 2> /tmp/mine.err; echo $? > /tmp/mine.code
  if cmp -s /tmp/real.out /tmp/mine.out; then pass=$((pass+1)); st=OK; else fail=$((fail+1)); st=DIFF; fi
  rc=$(cat /tmp/real.code); mc=$(cat /tmp/mine.code)
  echo "== $st $(basename $f) exit real=$rc mine=$mc"
  if [ $st = DIFF ]; then diff /tmp/real.out /tmp/mine.out | head -${DL:-12}; fi
  if [ "$rc" != "$mc" ] || [ -n "$SHOWERR" ]; then echo "  real err: $(head -3 /tmp/real.err | tr '\n' '|')"; echo "  mine err: $(head -3 /tmp/mine.err | tr '\n' '|')"; fi
done
echo "PASS $pass FAIL $fail"

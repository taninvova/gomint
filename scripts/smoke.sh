#!/usr/bin/env bash
# Generates a project for each framework / database / data-layer combination
# and compiles it. Usage: scripts/smoke.sh [quick]
#   quick = one project per framework and per data layer instead of the full matrix.
set -uo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
bin="$root/bin/gokick"
work="$root/.smoke"
[ -x "$bin" ] || (cd "$root" && go build -o bin/gokick ./cmd/gokick) || exit 1
rm -rf "$work" && mkdir -p "$work" && cd "$work" || exit 1

pass=0; fail=0; failed=()
check() { # framework db orm
  local name="p-$1-$2-$3"
  if "$bin" new "$name" -y -no-git -framework "$1" -db "$2" -orm "$3" >"$name.log" 2>&1 \
     && (cd "$name" && go build ./... && go vet ./...) >>"$name.log" 2>&1; then
    pass=$((pass+1)); echo "ok    $1 $2 $3"
  else
    fail=$((fail+1)); failed+=("$name"); echo "FAIL  $1 $2 $3   (see .smoke/$name.log)"
  fi
}

if [ "${1:-}" = quick ]; then
  for f in nethttp chi gin echo echo5 fiber; do check "$f" postgres sql; done
  for o in sqlx gorm bun ent; do check nethttp postgres "$o"; done
  check nethttp mysql gorm; check nethttp sqlite ent; check nethttp none sql
else
  for f in nethttp chi gin echo echo5 fiber; do
    check "$f" none sql
    for d in postgres mysql sqlite; do
      for o in sql sqlx gorm bun ent; do check "$f" "$d" "$o"; done
    done
  done
fi

echo; echo "passed: $pass  failed: $fail"
[ "$fail" -eq 0 ]

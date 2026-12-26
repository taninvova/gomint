#!/usr/bin/env bash
# Generates a project for each framework / database / data-layer combination,
# plus one with the Redis and OpenSearch clients, a few with sqlc and a few
# with the testcontainers test. Each project is compiled (the integration
# tests too, without being run), vetted, and its own tests are run.
# When golangci-lint is on the PATH, each project is linted as well, and when
# actionlint is, so is each generated GitHub workflow.
# The sqlc projects only compile their generated code when sqlc is on the PATH.
# The gRPC projects use buf from the PATH, or build it with "go run" (slow the
# first time).
# Usage: scripts/smoke.sh [quick]
#   quick = one project per framework and per data layer instead of the full matrix.
set -uo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
bin="$root/bin/gomint"
work="$root/.smoke"
[ -x "$bin" ] || (cd "$root" && go build -o bin/gomint ./cmd/gomint) || exit 1
rm -rf "$work" && mkdir -p "$work" && cd "$work" || exit 1

pass=0; fail=0; failed=()
lint=true
command -v golangci-lint >/dev/null 2>&1 && lint="golangci-lint run"
workflow() { # lints .github/workflows when there is one and actionlint is installed
  [ ! -d .github/workflows ] || ! command -v actionlint >/dev/null 2>&1 || actionlint .github/workflows/*.yml
}
check() { # framework db orm [suffix extra-flags...]
  local f="$1" d="$2" o="$3" suffix="${4:-}"
  shift 3; [ $# -gt 0 ] && shift
  local name="p-$f-$d-$o${suffix:+-$suffix}"
  if "$bin" new "$name" -y -no-git -framework "$f" -db "$d" -orm "$o" "$@" >"$name.log" 2>&1 \
     && (cd "$name" && go build ./... && go vet -tags integration ./... && go test ./... && $lint && workflow) >>"$name.log" 2>&1; then
    pass=$((pass+1)); echo "ok    $f $d $o $*"
  else
    fail=$((fail+1)); failed+=("$name"); echo "FAIL  $f $d $o $*   (see .smoke/$name.log)"
  fi
}

# Options that do not depend on the framework: checked once in either mode.
common() {
  check nethttp postgres sql extras -redis yes -opensearch yes
  check nethttp postgres pgx sqlc -sqlc yes
  check nethttp postgres sql sqlc -sqlc yes
  check nethttp mysql sql sqlc -sqlc yes
  check nethttp sqlite sql sqlc-noschema -sqlc yes -migrations no
  check nethttp postgres sql notests -tests no
  check nethttp postgres sql tc -testcontainers yes
  check nethttp postgres pgx tc -testcontainers yes
  check nethttp postgres ent tc -testcontainers yes
  check nethttp postgres gorm tc-nomig -testcontainers yes -migrations no
  check nethttp mysql sql tc -testcontainers yes
  check nethttp mysql bun tc -testcontainers yes
  check nethttp mongodb sql tc -testcontainers yes
  check nethttp postgres sql ci-github -ci github -testcontainers yes
  check nethttp postgres sql ci-gitlab -ci gitlab -testcontainers yes
  # OpenAPI, gRPC and tracing touch each framework's server template.
  for f in nethttp chi gin echo echo5 fiber; do
    check "$f" postgres sql api -openapi yes -grpc yes -otel yes
  done
  # Query tracing and the scheduled-job lock differ per data layer.
  for o in pgx sqlx gorm bun ent; do check nethttp postgres "$o" otel-cron -otel yes -cron yes; done
  check nethttp mysql sqlx otel -otel yes
  check nethttp mongodb sql otel-grpc -otel yes -grpc yes -cron yes
  check nethttp postgres sql services -redis yes -kafka yes -cron yes -flags yes
  check nethttp mysql sql cron-redis -redis yes -cron yes
  check nethttp sqlite sql cron-nolock -cron yes -flags yes
  check gin postgres ent everything -sqlc no -redis yes -opensearch yes -kafka yes -cron yes -flags yes -otel yes -openapi yes -grpc yes -testcontainers yes -ci github
}

if [ "${1:-}" = quick ]; then
  for f in nethttp chi gin echo echo5 fiber; do check "$f" postgres sql; done
  for o in sqlx gorm bun ent; do check nethttp postgres "$o"; done
  check nethttp mysql gorm; check nethttp sqlite ent; check nethttp none sql
  check nethttp mongodb sql; check nethttp postgres pgx
  common
else
  common
  for f in nethttp chi gin echo echo5 fiber; do
    check "$f" none sql
    check "$f" mongodb sql
    check "$f" postgres pgx
    for d in postgres mysql sqlite; do
      for o in sql sqlx gorm bun ent; do check "$f" "$d" "$o"; done
    done
  done
fi

echo; echo "passed: $pass  failed: $fail"
[ "$fail" -eq 0 ]

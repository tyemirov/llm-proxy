#!/usr/bin/env bash
set -euo pipefail

# Without arguments, run every Go test pass and require 100% merged coverage.
# GitHub Actions runs the same passes in parallel jobs:
#   list                     Print the pass names.
#   pass <name> <directory>  Run one pass and write its coverage profile to the directory.
#   verify <directory>       Merge the profiles of all passes and require 100% coverage.

GO_BIN="${GO:-go}"
RUNTIME_COVERPKG="./cmd/cli,./internal/constants,./internal/proxy,./internal/utils"
CLIENT_COVERPKG="./llm-proxy-client,./pkg/llmproxyclient"
COVERPKG="$RUNTIME_COVERPKG,$CLIENT_COVERPKG"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COVERAGE_FILE="${COVERAGE_FILE:-$ROOT_DIR/coverage.out}"
TMP_DIR="$(mktemp -d)"
COVERAGE_PROBE_TIMEOUT_SECONDS=5
CLIENT_COVERAGE_PROBE_PROMPT="coverage probe"
GO_TEST_PASSES=(funds payments media runtime hosted-first hosted-remaining remaining-first remaining-middle remaining-final)

cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

cd "$ROOT_DIR"

run_coverage_probe() {
  local cover_dir="$1"
  shift
  local probe_status=0
  timeout -k "${COVERAGE_PROBE_TIMEOUT_SECONDS}s" -s SIGKILL "${COVERAGE_PROBE_TIMEOUT_SECONDS}s" env -i GOCOVERDIR="$cover_dir" "$@" </dev/null >/dev/null 2>/dev/null || probe_status=$?
  if [[ "$probe_status" -eq 124 || "$probe_status" -eq 137 ]]; then
    printf 'coverage probe timed out: %s\n' "$*" >&2
    return "$probe_status"
  fi
}

run_test_pass() {
  local pass_name="$1"
  local profile_directory="$2"
  local -a selection

  case "$pass_name" in
    funds) selection=(-run='^TestHostedFunds') ;;
    payments) selection=(-run='^TestHostedPayments') ;;
    media) selection=(-run='^TestHostedMedia') ;;
    runtime) selection=(-run='^TestHostedRuntime') ;;
    hosted-first) selection=(-run='^TestHosted[A-M]' -skip='^TestHosted(Funds|Payments|Media|Runtime)') ;;
    hosted-remaining) selection=(-run='^TestHosted' -skip='^TestHosted(Funds|Payments|Media|Runtime|[A-M])') ;;
    remaining-first) selection=(-run='^Test[A-L]' -skip='^TestHosted') ;;
    remaining-middle) selection=(-run='^TestM') ;;
    remaining-final) selection=(-skip='^Test(Hosted|[A-M])') ;;
    *)
      printf 'unknown Go test pass: %s\n' "$pass_name" >&2
      return 2
      ;;
  esac

  mkdir -p "$profile_directory"
  "$GO_BIN" test -count=1 ./... "${selection[@]}" -covermode=count -coverpkg="$COVERPKG" -coverprofile="$profile_directory/$pass_name.coverprofile"
}

verify_coverage() {
  local profile_directory="$1"
  local pass_name
  local coverage_output
  local total_coverage
  local uncovered_blocks
  local -a test_profiles=()

  for pass_name in "${GO_TEST_PASSES[@]}"; do
    if [[ ! -s "$profile_directory/$pass_name.coverprofile" ]]; then
      printf 'coverage profile is missing: %s\n' "$pass_name" >&2
      return 1
    fi
    test_profiles+=("$profile_directory/$pass_name.coverprofile")
  done

  "$GO_BIN" build -cover -covermode=count -coverpkg="$RUNTIME_COVERPKG" -o "$TMP_DIR/llm-proxy.cover" ./cmd/cli
  "$GO_BIN" build -cover -covermode=count -coverpkg="$CLIENT_COVERPKG" -o "$TMP_DIR/llm-proxy-client.cover" ./llm-proxy-client

  builtin printf '%s\n' 'management:
  enabled: true' >"$TMP_DIR/obsolete-config.yml"

  mkdir -p "$TMP_DIR/cov-help" "$TMP_DIR/cov-missing-config" "$TMP_DIR/cov-obsolete-config" "$TMP_DIR/cov-client-missing-config"
  run_coverage_probe "$TMP_DIR/cov-help" "$TMP_DIR/llm-proxy.cover" --help
  run_coverage_probe "$TMP_DIR/cov-missing-config" "$TMP_DIR/llm-proxy.cover" --config "$TMP_DIR/missing.yml"
  run_coverage_probe "$TMP_DIR/cov-obsolete-config" "$TMP_DIR/llm-proxy.cover" --config "$TMP_DIR/obsolete-config.yml"
  run_coverage_probe "$TMP_DIR/cov-client-missing-config" "$TMP_DIR/llm-proxy-client.cover" --prompt "$CLIENT_COVERAGE_PROBE_PROMPT"

  "$GO_BIN" tool covdata textfmt -i="$TMP_DIR/cov-help" -o="$TMP_DIR/bin-help.coverprofile"
  "$GO_BIN" tool covdata textfmt -i="$TMP_DIR/cov-missing-config" -o="$TMP_DIR/bin-missing-config.coverprofile"
  "$GO_BIN" tool covdata textfmt -i="$TMP_DIR/cov-obsolete-config" -o="$TMP_DIR/bin-obsolete-config.coverprofile"
  "$GO_BIN" tool covdata textfmt -i="$TMP_DIR/cov-client-missing-config" -o="$TMP_DIR/bin-client-missing-config.coverprofile"

  awk '
    FNR == 1 { next }
    {
      split($0, fields, " ")
      block = fields[1]
      statements[block] = fields[2]
      counts[block] += fields[3]
    }
    END {
      print "mode: count"
      for (block in statements) {
        print block, statements[block], counts[block]
      }
    }
  ' "${test_profiles[@]}" "$TMP_DIR/bin-help.coverprofile" "$TMP_DIR/bin-missing-config.coverprofile" "$TMP_DIR/bin-obsolete-config.coverprofile" "$TMP_DIR/bin-client-missing-config.coverprofile" >"$COVERAGE_FILE"

  coverage_output="$("$GO_BIN" tool cover -func="$COVERAGE_FILE")"
  printf '%s\n' "$coverage_output"

  total_coverage="$(printf '%s\n' "$coverage_output" | awk '/^total:/ {print $3}')"
  if [[ "$total_coverage" != "100.0%" ]]; then
    printf 'coverage total %s, want 100.0%%\n' "$total_coverage" >&2
    return 1
  fi

  uncovered_blocks="$(awk 'FNR > 1 { split($0, fields, " "); if (fields[3] == 0) print fields[1] }' "$COVERAGE_FILE")"
  if [[ -n "$uncovered_blocks" ]]; then
    printf 'uncovered coverage blocks remain:\n%s\n' "$uncovered_blocks" >&2
    return 1
  fi
}

case "${1:-}" in
  "")
    for pass_name in "${GO_TEST_PASSES[@]}"; do
      run_test_pass "$pass_name" "$TMP_DIR/profiles"
    done
    verify_coverage "$TMP_DIR/profiles"
    ;;
  list)
    printf '%s\n' "${GO_TEST_PASSES[@]}"
    ;;
  pass)
    run_test_pass "${2:?Go test pass name is required}" "${3:?coverage profile directory is required}"
    ;;
  verify)
    verify_coverage "${2:?coverage profile directory is required}"
    ;;
  *)
    printf 'unknown coverage command: %s\n' "$1" >&2
    exit 2
    ;;
esac

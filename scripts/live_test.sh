#!/usr/bin/env bash
set -euo pipefail

readonly PRODUCTION_API_ORIGIN="https://llm-proxy-api.mprlab.com"
readonly TENANT_IDENTITY_PATH="/v2/identity"
readonly TENANT_TEXT_MODELS_PATH="/v1/models?operation=text"
readonly TEXT_PATH="/v2"
readonly ECHO_REQUEST_TIMEOUT_SECONDS=90
readonly ECHO_CURL_TIMEOUT_SECONDS=120
readonly LONG_COMPLETION_REQUEST_TIMEOUT_SECONDS=900
readonly LONG_COMPLETION_CURL_TIMEOUT_SECONDS=930
readonly CURL_CONNECT_TIMEOUT_SECONDS=15
readonly ECHO_RESPONSE_MARKER="LLM_PROXY_LIVE_ECHO_OK"
readonly LONG_COMPLETION_RESPONSE_MARKER="LLM_PROXY_LIVE_COMPLEX_OK"
readonly LONG_COMPLETION_MAX_TOKENS=512
readonly GEMINI_LONG_COMPLETION_MAX_TOKENS=32768
readonly LONG_COMPLETION_MINIMUM_REQUEST_BYTES=16384
readonly SYSTEM_ONE_SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/system_one_live_acceptance.ts"

LIVE_TEST_PROVIDERS=(openai anthropic meta gemini moonshot)
LONG_COMPLETION_PROVIDERS=(openai anthropic meta gemini)
SYSTEM_ONE_CASES=(text image)
TEMPORARY_DIRECTORY=""

usage() {
  builtin printf '%s\n' \
    'Usage: make live-test' \
    '' \
    'Runs paid production requests against the Default tenant at https://llm-proxy-api.mprlab.com.' \
    "Requires LLM_PROXY_API_KEY, the Default tenant's API key." \
    'Requires LLM_PROXY_EXPECTED_TENANT_ID, the exact Default-tenant identifier.' \
    'It never loads dotenv files or local upstream-provider credentials.' \
    '' \
    'The command first validates managed API key retrieval without calling a provider.' \
    'The command sends one echo-marker request to OpenAI, Anthropic, Meta, Gemini, and Moonshot,' \
    'then sends matching large-completion requests through OpenAI, Anthropic, Meta, and Gemini.' \
    'The long Gemini case uses the newest tenant-visible pollable Interactions route with enough output capacity.' \
    'It also verifies Jev Choice, Score, Noul, and Box answers through POST /v1/systemone with the TypeScript SDK.' \
    'The Default tenant must have a saved TypeSafe provider connection.'
}

fail() {
  builtin printf 'error: %s\n' "$1" >&2
  exit 1
}

cleanup() {
  local exit_status=$?
  trap - EXIT HUP INT TERM
  if [[ -n "${TEMPORARY_DIRECTORY}" && -d "${TEMPORARY_DIRECTORY}" ]]; then
    rm -rf "${TEMPORARY_DIRECTORY}"
  fi
  exit "${exit_status}"
}

build_echo_request() {
  builtin printf '%s' '{"messages":[{"role":"user","content":"Reply with exactly LLM_PROXY_LIVE_ECHO_OK and no other text."}]}'
}

build_long_completion_request() {
  local max_tokens="$1"
  python3 -c '
import json
import sys

marker = "LLM_PROXY_LIVE_COMPLEX_OK"
regions = ("north", "south", "east", "west")
channels = ("direct", "partner", "self-serve", "enterprise")
records = []
for record_index in range(1, 121):
    records.append(
        "Portfolio {index:03d}: region={region}; channel={channel}; baseline={baseline}; "
        "forecast={forecast}; risk={risk}; dependency={dependency}; required_control={control}.".format(
            index=record_index,
            region=regions[record_index % len(regions)],
            channel=channels[record_index % len(channels)],
            baseline=120 + ((record_index * 37) % 880),
            forecast=140 + ((record_index * 53) % 1040),
            risk=("low", "medium", "high")[record_index % 3],
            dependency=("legal", "security", "data", "operations")[record_index % 4],
            control=("two-person review", "rollback plan", "access review", "budget cap")[record_index % 4],
        )
    )
prompt = "\n".join(
    (
        "Inspect every record in the complete fictional portfolio below.",
        "For every record, emit one normalized line containing its portfolio number, region, channel, baseline,",
        "forecast, risk, dependency, and required control. Do not omit, combine, or summarize any record.",
        "After all 120 normalized lines, calculate the total forecast uplift for records where region is north and",
        "risk is high, then count records where dependency is security and forecast is below 600. End with exactly " +
        marker + " followed by the two integer results separated by a single comma. Do not include any other summary.",
        "",
        "\n".join(records),
    )
)
payload = {
    "messages": [
        {
            "role": "system",
            "content": "You are a meticulous program analyst. Follow the user response-format instruction exactly.",
        },
        {"role": "user", "content": prompt},
    ],
    "max_tokens": int(sys.argv[1]),
}
print(json.dumps(payload, separators=(",", ":")))
' "${max_tokens}"
}

write_curl_config() {
  local request_path="$1"
  local provider_identifier="$2"
  local model_identifier="$3"
  local provider_query=""
  local model_query=""
  if [[ -n "${provider_identifier}" ]]; then
    provider_query="&provider=${provider_identifier}&format=text%2Fplain"
  fi
  if [[ -n "${model_identifier}" ]]; then
    model_query="&model=${model_identifier}"
  fi
  local query="${provider_query}${model_query}"
  query="${query#&}"
  if [[ -n "${query}" ]]; then
    query="?${query}"
  fi
  builtin printf 'url = "%s%s%s"\nheader = "Authorization: Bearer %s"\n' \
    "${PRODUCTION_API_ORIGIN}" \
    "${request_path}" \
    "${query}" \
    "${LLM_PROXY_API_KEY}"
}

read_tenant_resource() {
  local resource="$1"
  local headers_path="$2"
  local response_path="$3"
  curl \
    --silent \
    --show-error \
    --config <(write_curl_config "${resource}" "" "") \
    --request GET \
    --connect-timeout "${CURL_CONNECT_TIMEOUT_SECONDS}" \
    --max-time "${ECHO_CURL_TIMEOUT_SECONDS}" \
    --dump-header "${headers_path}" \
    --output "${response_path}" \
    --write-out '%{http_code}' </dev/null
}

run_tenant_identity_preflight() {
  local headers_path="${TEMPORARY_DIRECTORY}/tenant-identity.headers"
  local response_path="${TEMPORARY_DIRECTORY}/tenant-identity.response"
  local http_status=""
  local response_bytes
  local response_request_id=""
  local identity_status=0

  if ! http_status="$(read_tenant_resource "${TENANT_IDENTITY_PATH}" "${headers_path}" "${response_path}")"; then
    response_bytes="$(response_size "${response_path}")"
    builtin printf 'live test identity preflight failed: api_key=transport_error response_bytes=%s\n' "${response_bytes}" >&2
    return 1
  fi

  response_bytes="$(response_size "${response_path}")"
  if ! response_request_id="$(validated_response_request_id "${headers_path}")"; then
    builtin printf 'live test identity preflight failed: api_key=unconfirmed status=%s response_bytes=%s invalid_request_id_header\n' \
      "${http_status}" "${response_bytes}" >&2
    return 1
  fi
  if [[ "${http_status}" != '200' ]]; then
    builtin printf 'live test identity preflight failed: api_key=rejected status=%s response_bytes=%s request_id=%s\n' \
      "${http_status}" "${response_bytes}" "${response_request_id}" >&2
    return 1
  fi

  if python3 -c '
import json
import pathlib
import sys

try:
    payload = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
except (OSError, UnicodeError, json.JSONDecodeError):
    raise SystemExit(2)
if not isinstance(payload, dict) or set(payload) != {"tenant_id"} or not isinstance(payload["tenant_id"], str):
    raise SystemExit(2)
if payload["tenant_id"] != sys.argv[2]:
    raise SystemExit(3)
' "${response_path}" "${LLM_PROXY_EXPECTED_TENANT_ID}"
  then
    identity_status=0
  else
    identity_status=$?
  fi
  case "${identity_status}" in
    0)
      ;;
    2)
      builtin printf 'live test identity preflight failed: api_key=unconfirmed status=%s response_bytes=%s request_id=%s invalid_identity_response\n' \
        "${http_status}" "${response_bytes}" "${response_request_id}" >&2
      return 1
      ;;
    3)
      builtin printf 'live test identity preflight failed: api_key=unexpected_tenant status=%s response_bytes=%s request_id=%s\n' \
        "${http_status}" "${response_bytes}" "${response_request_id}" >&2
      return 1
      ;;
    *)
      fail 'tenant identity validation failed'
      ;;
  esac

  builtin printf 'live test identity preflight passed: tenant=expected status=%s response_bytes=%s request_id=%s\n' \
    "${http_status}" "${response_bytes}" "${response_request_id}"
}

tenant_gemini_polling_model() {
  local headers_path="${TEMPORARY_DIRECTORY}/tenant-text.headers"
  local response_path="${TEMPORARY_DIRECTORY}/tenant-text.response"
  local http_status
  http_status="$(read_tenant_resource "${TENANT_TEXT_MODELS_PATH}" "${headers_path}" "${response_path}")" ||
    fail 'tenant text discovery failed: transport_error'
  [[ "${http_status}" == "200" ]] || fail "tenant text discovery failed: status=${http_status}"
  validated_response_request_id "${headers_path}" >/dev/null ||
    fail 'tenant text discovery failed: invalid_request_id_header'
  python3 -c '
import json
import pathlib
import sys
from urllib.parse import quote

try:
    payload = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
except (OSError, UnicodeError, json.JSONDecodeError):
    raise SystemExit("error: tenant text discovery failed: invalid response")
if not isinstance(payload, dict) or payload.get("object") != "list" or not isinstance(payload.get("data"), list):
    raise SystemExit("error: tenant text discovery failed: invalid model list")
limit = int(sys.argv[2])
candidates: list[tuple[int, str]] = []
for record in payload["data"]:
    offering = record.get("llm_proxy_text_offering") if isinstance(record, dict) else None
    if not isinstance(offering, dict) or offering.get("provider") != "gemini":
        continue
    model, created = offering.get("model"), record.get("created")
    capacity, capabilities = offering.get("output_token_limit"), offering.get("capabilities")
    if (not isinstance(model, str) or not model or record.get("id") != "gemini/" + model
            or type(created) is not int or created < 0 or type(capacity) is not int
            or not isinstance(capabilities, list) or "text" not in capabilities):
        raise SystemExit("error: tenant text discovery failed: invalid Gemini route")
    if (offering.get("wire_contract") == "gemini_interactions"
            and offering.get("execution_lifecycle") == "pollable_resource" and capacity >= limit):
        candidates.append((created, model))
if not candidates:
    raise SystemExit("error: tenant text discovery failed: no eligible Gemini polling route")
print(quote(max(candidates)[1], safe=""))
' "${response_path}" "${GEMINI_LONG_COMPLETION_MAX_TOKENS}"
}

response_size() {
  local response_path="$1"
  if [[ ! -f "${response_path}" ]]; then
    builtin printf '%s' '0'
    return
  fi
  wc -c <"${response_path}" | tr -d '[:space:]'
}

has_expected_timeout_header() {
  local headers_path="$1"
  local request_timeout_seconds="$2"
  [[ -f "${headers_path}" ]] || return 1
  tr -d '\r' <"${headers_path}" | grep -Eiq "^X-LLM-Proxy-Request-Timeout-Seconds:[[:space:]]*${request_timeout_seconds}[[:space:]]*$"
}

validated_response_request_id() {
  local headers_path="$1"
  [[ -f "${headers_path}" ]] || return 1
  python3 -c '
import re
import sys

header_path = sys.argv[1]
with open(header_path, encoding="utf-8", errors="strict") as header_file:
    values = [
        line.split(":", 1)[1].strip()
        for line in header_file
        if line.lower().startswith("x-llm-proxy-request-id:")
    ]
if len(values) != 1 or re.fullmatch(r"[A-Z2-7]{26,}", values[0]) is None:
    raise SystemExit(1)
print(values[0], end="")
' "${headers_path}"
}

run_live_case() {
  local case_identifier="$1"
  local provider_identifier="$2"
  local request_body="$3"
  local expected_marker="$4"
  local request_timeout_seconds="$5"
  local curl_timeout_seconds="$6"
  local model_identifier="$7"
  local headers_path="${TEMPORARY_DIRECTORY}/${case_identifier}.headers"
  local response_path="${TEMPORARY_DIRECTORY}/${case_identifier}.response"
  local http_status=""
  local response_bytes
  local response_request_id=""

  if ! http_status="$(
    printf '%s' "${request_body}" | curl \
      --silent \
      --show-error \
      --config <(write_curl_config "${TEXT_PATH}" "${provider_identifier}" "${model_identifier}") \
      --request POST \
      --header 'Content-Type: application/json' \
      --header "X-LLM-Proxy-Request-Timeout-Seconds: ${request_timeout_seconds}" \
      --connect-timeout "${CURL_CONNECT_TIMEOUT_SECONDS}" \
      --max-time "${curl_timeout_seconds}" \
      --dump-header "${headers_path}" \
      --output "${response_path}" \
      --write-out '%{http_code}' \
      --data-binary @-
  )"; then
    response_bytes="$(response_size "${response_path}")"
    if response_request_id="$(validated_response_request_id "${headers_path}")"; then
      builtin printf 'live test failed: case=%s provider=%s transport_error response_bytes=%s request_id=%s\n' \
        "${case_identifier}" "${provider_identifier}" "${response_bytes}" "${response_request_id}" >&2
    else
      builtin printf 'live test failed: case=%s provider=%s transport_error response_bytes=%s\n' \
        "${case_identifier}" "${provider_identifier}" "${response_bytes}" >&2
    fi
    return 1
  fi

  response_bytes="$(response_size "${response_path}")"
  if ! response_request_id="$(validated_response_request_id "${headers_path}")"; then
    builtin printf 'live test failed: case=%s provider=%s status=%s response_bytes=%s invalid_request_id_header\n' \
      "${case_identifier}" "${provider_identifier}" "${http_status}" "${response_bytes}" >&2
    return 1
  fi
  if [[ "${http_status}" != '200' ]]; then
    builtin printf 'live test failed: case=%s provider=%s status=%s response_bytes=%s request_id=%s\n' \
      "${case_identifier}" "${provider_identifier}" "${http_status}" "${response_bytes}" "${response_request_id}" >&2
    return 1
  fi
  if ! has_expected_timeout_header "${headers_path}" "${request_timeout_seconds}"; then
    builtin printf 'live test failed: case=%s provider=%s status=%s response_bytes=%s request_id=%s missing_timeout_header\n' \
      "${case_identifier}" "${provider_identifier}" "${http_status}" "${response_bytes}" "${response_request_id}" >&2
    return 1
  fi
  if [[ ! -f "${response_path}" ]] || ! grep -Fq "${expected_marker}" "${response_path}"; then
    builtin printf 'live test failed: case=%s provider=%s status=%s response_bytes=%s request_id=%s missing_response_marker\n' \
      "${case_identifier}" "${provider_identifier}" "${http_status}" "${response_bytes}" "${response_request_id}" >&2
    return 1
  fi

  builtin printf 'live test passed: case=%s provider=%s status=%s response_bytes=%s request_id=%s\n' \
    "${case_identifier}" "${provider_identifier}" "${http_status}" "${response_bytes}" "${response_request_id}"
}

if [[ "${1:-}" == '--help' || "${1:-}" == '-h' ]]; then
  usage
  exit 0
fi
if [[ $# -ne 0 ]]; then
  usage >&2
  fail 'make live-test accepts no arguments'
fi
if [[ -z "${LLM_PROXY_API_KEY:-}" ]]; then
  fail "LLM_PROXY_API_KEY must contain the Default tenant's API key"
fi
if [[ -z "${LLM_PROXY_EXPECTED_TENANT_ID:-}" ]]; then
  fail 'LLM_PROXY_EXPECTED_TENANT_ID must contain the Default-tenant identifier'
fi
command -v curl >/dev/null 2>&1 || fail 'curl is required for make live-test'
command -v python3 >/dev/null 2>&1 || fail 'python3 is required for make live-test'
command -v node >/dev/null 2>&1 || fail 'Node.js is required for make live-test'
node --experimental-strip-types "${SYSTEM_ONE_SCRIPT}" "${PRODUCTION_API_ORIGIN}" "${ECHO_REQUEST_TIMEOUT_SECONDS}" preflight || exit 1

umask 077
TEMPORARY_DIRECTORY="$(mktemp -d)"
trap cleanup EXIT HUP INT TERM

run_tenant_identity_preflight || exit 1
gemini_polling_model="$(tenant_gemini_polling_model)"

echo_request_body="$(build_echo_request)"
long_completion_request_body="$(build_long_completion_request "${LONG_COMPLETION_MAX_TOKENS}")"
gemini_long_completion_request_body="$(build_long_completion_request "${GEMINI_LONG_COMPLETION_MAX_TOKENS}")"
if [[ "$(printf '%s' "${long_completion_request_body}" | wc -c | tr -d '[:space:]')" -lt "${LONG_COMPLETION_MINIMUM_REQUEST_BYTES}" ]]; then
  fail 'large completion request did not meet the minimum request size'
fi
if [[ "$(printf '%s' "${gemini_long_completion_request_body}" | wc -c | tr -d '[:space:]')" -lt "${LONG_COMPLETION_MINIMUM_REQUEST_BYTES}" ]]; then
  fail 'Gemini large completion request did not meet the minimum request size'
fi

failed_case_count=0
for provider_identifier in "${LIVE_TEST_PROVIDERS[@]}"; do
  if ! run_live_case \
    "${provider_identifier}-echo" \
    "${provider_identifier}" \
    "${echo_request_body}" \
    "${ECHO_RESPONSE_MARKER}" \
    "${ECHO_REQUEST_TIMEOUT_SECONDS}" \
    "${ECHO_CURL_TIMEOUT_SECONDS}" \
    ""; then
    failed_case_count=$((failed_case_count + 1))
  fi
done
for provider_identifier in "${LONG_COMPLETION_PROVIDERS[@]}"; do
  case_identifier="${provider_identifier}-long-completion"
  if [[ "${provider_identifier}" == 'openai' ]]; then
    case_identifier='openai-background-polling'
  fi
  if [[ "${provider_identifier}" == 'gemini' ]]; then
    case_identifier='gemini-background-polling'
    model_identifier="${gemini_polling_model}"
    provider_request_body="${gemini_long_completion_request_body}"
  else
    model_identifier=''
    provider_request_body="${long_completion_request_body}"
  fi
  if ! run_live_case \
    "${case_identifier}" \
    "${provider_identifier}" \
    "${provider_request_body}" \
    "${LONG_COMPLETION_RESPONSE_MARKER}" \
    "${LONG_COMPLETION_REQUEST_TIMEOUT_SECONDS}" \
    "${LONG_COMPLETION_CURL_TIMEOUT_SECONDS}" \
    "${model_identifier}"; then
    failed_case_count=$((failed_case_count + 1))
  fi
done

for system_one_case in "${SYSTEM_ONE_CASES[@]}"; do
  if ! node --experimental-strip-types "${SYSTEM_ONE_SCRIPT}" "${PRODUCTION_API_ORIGIN}" "${ECHO_REQUEST_TIMEOUT_SECONDS}" "${system_one_case}"; then
    failed_case_count=$((failed_case_count + 1))
  fi
done

if [[ "${failed_case_count}" -ne 0 ]]; then
  builtin printf 'live test failed: failed_cases=%s total_cases=%s\n' \
    "${failed_case_count}" \
    "$(( ${#LIVE_TEST_PROVIDERS[@]} + ${#LONG_COMPLETION_PROVIDERS[@]} + ${#SYSTEM_ONE_CASES[@]} ))" >&2
  exit 1
fi
builtin printf 'live test passed: total_cases=%s\n' \
  "$(( ${#LIVE_TEST_PROVIDERS[@]} + ${#LONG_COMPLETION_PROVIDERS[@]} + ${#SYSTEM_ONE_CASES[@]} ))"

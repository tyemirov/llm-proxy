#!/usr/bin/env bash
set -euo pipefail

usage() {
  builtin printf '%s\n' 'Usage: scripts/test_live_gemini_candidates.sh

Runs paid Google Interactions acceptance for the first two enabled Gemini
text routes with polling and reasoning in catalog order. Select one exact
offering to test a disabled, synchronous, or transcription candidate.
The text test covers each declared thinking level and one omitted level.
Pollable routes also require completion, active retrieval, cancellation,
and deletion.

Required environment:
  GEMINI_API_KEY

Optional environment:
  LLM_PROXY_LIVE_GEMINI_MODEL      Select one exact supported candidate.
  LLM_PROXY_LIVE_REASONING_MATRIX  Exact true or false. Default: true.
  LLM_PROXY_LIVE_TIMEOUT           Per-request curl timeout. Default: 45.
  LLM_PROXY_LIVE_GEMINI_AUDIO_FILE  PCM WAV fixture for a dictation route.
  LLM_PROXY_LIVE_GEMINI_EXPECTED_TRANSCRIPT
                                  Expected words for transcription acceptance.'
}

if [[ $# -gt 0 ]]; then
  case "$1" in
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
fi

command -v curl >/dev/null 2>&1 || { echo "error: curl is required for Gemini candidate acceptance" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "error: python3 is required for Gemini candidate acceptance" >&2; exit 1; }
command -v node >/dev/null 2>&1 || { echo "error: Node.js is required for Gemini candidate acceptance" >&2; exit 1; }
[[ -n "${GEMINI_API_KEY:-}" ]] || { echo "error: GEMINI_API_KEY is required for Gemini candidate acceptance" >&2; exit 1; }

REASONING_MATRIX="${LLM_PROXY_LIVE_REASONING_MATRIX:-true}"
if [[ "${REASONING_MATRIX}" != "true" && "${REASONING_MATRIX}" != "false" ]]; then
  echo "error: LLM_PROXY_LIVE_REASONING_MATRIX must be true or false" >&2
  exit 1
fi
REQUEST_TIMEOUT="${LLM_PROXY_LIVE_TIMEOUT:-45}"
if [[ ! "${REQUEST_TIMEOUT}" =~ ^[1-9][0-9]*$ ]]; then
  echo "error: LLM_PROXY_LIVE_TIMEOUT must be a positive integer" >&2
  exit 1
fi

readonly GEMINI_INTERACTIONS_URL="https://generativelanguage.googleapis.com/v1beta/interactions"
readonly GEMINI_API_REVISION="2026-05-20"
readonly VISIBILITY_RETRY_LIMIT=6
readonly POLL_LIMIT=12
readonly POLL_INTERVAL_SECONDS=5

TMP_DIR="$(mktemp -d)"
chmod 700 "${TMP_DIR}"
INTERACTION_IDS=()
CREATED_INTERACTION_ID=""

gemini_request() {
  local method="$1"
  local request_url="$2"
  local response_path="$3"
  local request_path="${4:-}"
  local curl_arguments=(
    -sS
    --max-time "${REQUEST_TIMEOUT}"
    -X "${method}"
    -H "x-goog-api-key: ${GEMINI_API_KEY}"
    -H "Api-Revision: ${GEMINI_API_REVISION}"
    -o "${response_path}"
    -D "${response_path}.headers"
    -w "%{http_code}"
  )
  if [[ -n "${request_path}" ]]; then
    curl_arguments+=(
      -H "Content-Type: application/json"
      --data-binary "@${request_path}"
    )
  fi
  local http_status
  http_status="$(curl "${curl_arguments[@]}" "${request_url}")" || return $?
  if [[ ! "${http_status}" =~ ^2[0-9][0-9]$ ]]; then
    report_provider_error "${response_path}" "${request_path}"
  fi
  printf '%s' "${http_status}"
}

report_provider_error() {
  python3 -c '
import json
import os
import pathlib
import re
import sys

response_path = pathlib.Path(sys.argv[1])
private_values = [os.environ["GEMINI_API_KEY"]]
if sys.argv[2]:
    request = json.loads(pathlib.Path(sys.argv[2]).read_text(encoding="utf-8"))
    def collect_strings(value: object) -> None:
        if isinstance(value, str) and value:
            private_values.append(value)
        elif isinstance(value, list):
            for item in value:
                collect_strings(item)
        elif isinstance(value, dict):
            for item in value.values():
                collect_strings(item)
    collect_strings(request.get("input"))

try:
    response = json.loads(response_path.read_text(encoding="utf-8"))
except (ValueError, UnicodeError):
    print("Gemini provider diagnostic: invalid JSON error body")
    raise SystemExit(0)
if not isinstance(response, dict) or not isinstance(response.get("error"), dict):
    print("Gemini provider diagnostic: error object absent")
    raise SystemExit(0)
error = response["error"]
summary = {key: error[key] for key in ("code", "status", "message") if isinstance(error.get(key), (str, int))}
details = error.get("details", [])
if isinstance(details, list):
    for detail in details:
        if not isinstance(detail, dict):
            continue
        if detail.get("@type") == "type.googleapis.com/google.rpc.RetryInfo" and isinstance(detail.get("retryDelay"), str):
            summary["retryDelay"] = detail["retryDelay"]
        if detail.get("@type") == "type.googleapis.com/google.rpc.QuotaFailure" and isinstance(detail.get("violations"), list):
            summary["quota_violations"] = [{key: item[key] for key in ("quotaMetric", "quotaId", "quotaValue") if isinstance(item.get(key), (str, int))} for item in detail["violations"] if isinstance(item, dict)]
for line in pathlib.Path(str(response_path) + ".headers").read_text(encoding="utf-8").splitlines():
    name, separator, value = line.partition(":")
    if separator and name.lower() == "retry-after" and re.fullmatch(r"[0-9]+", value.strip()):
        summary["retry_after"] = value.strip()

def redact(value: object) -> object:
    if isinstance(value, str):
        for private in sorted(private_values, key=len, reverse=True):
            value = value.replace(private, "[redacted]")
        value = re.sub(r"https?://\S+", "[url]", value)
        value = re.sub(r"projects/[A-Za-z0-9_-]+", "projects/[redacted]", value)
        return value[:2000]
    if isinstance(value, dict):
        return {key: redact(item) for key, item in value.items()}
    if isinstance(value, list):
        return [redact(item) for item in value[:10]]
    return value

print("Gemini provider diagnostic: " + json.dumps(redact(summary), separators=(",", ":"), ensure_ascii=True))
' "$1" "$2" >&2
}

delete_interaction() {
  local interaction_id="$1"
  local response_path="${TMP_DIR}/delete-response.json"
  local http_status
  http_status="$(gemini_request DELETE "${GEMINI_INTERACTIONS_URL}/${interaction_id}" "${response_path}")"
  if [[ "${http_status}" != "200" && "${http_status}" != "204" ]]; then
    echo "error: Gemini candidate deletion failed: status=${http_status}" >&2
    return 1
  fi
  local remaining_ids=()
  local candidate_id
  for candidate_id in "${INTERACTION_IDS[@]}"; do
    if [[ "${candidate_id}" != "${interaction_id}" ]]; then
      remaining_ids+=("${candidate_id}")
    fi
  done
  INTERACTION_IDS=("${remaining_ids[@]}")
}

cleanup() {
  local exit_status=$?
  local interaction_id
  trap - EXIT HUP INT TERM
  for interaction_id in "${INTERACTION_IDS[@]}"; do
    gemini_request DELETE "${GEMINI_INTERACTIONS_URL}/${interaction_id}" "${TMP_DIR}/cleanup-response.json" >/dev/null 2>&1 || true
  done
  rm -rf "${TMP_DIR}"
  return "${exit_status}"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

write_reasoning_request() {
  local model="$1"
  local reasoning_effort="$2"
  local request_path="$3"
  python3 -c '
import json
import pathlib
import sys

payload = {
    "model": sys.argv[1],
    "input": "Reply with exactly OK and no punctuation.",
    "background": False,
    "store": False,
}
if sys.argv[2]:
    payload["generation_config"] = {"thinking_level": sys.argv[2]}
pathlib.Path(sys.argv[3]).write_text(
    json.dumps(payload, separators=(",", ":")),
    encoding="utf-8",
)
' "${model}" "${reasoning_effort}" "${request_path}"
  chmod 600 "${request_path}"
}

write_background_request() {
  local model="$1"
  local lifecycle="$2"
  local request_path="$3"
  local output_ceiling="$4"
  local reasoning_effort="$5"
  python3 -c '
import json
import pathlib
import sys

if sys.argv[2] == "completion":
    prompt = "Reply with exactly OK and no punctuation."
    output_limit = 4096
else:
    prompt = "Write the integers from 1 through 10000 in ascending order."
    output_limit = 65536
payload = {
    "model": sys.argv[1],
    "input": prompt,
    "background": True,
    "store": True,
    "generation_config": {
        "max_output_tokens": min(output_limit, int(sys.argv[4])),
    },
}
if sys.argv[5]:
    payload["generation_config"]["thinking_level"] = sys.argv[5]
pathlib.Path(sys.argv[3]).write_text(
    json.dumps(payload, separators=(",", ":")),
    encoding="utf-8",
)
' "${model}" "${lifecycle}" "${request_path}" "${output_ceiling}" "${reasoning_effort}"
  chmod 600 "${request_path}"
}

interaction_summary() {
  local response_path="$1"
  python3 -c '
import json
import pathlib
import sys

interaction = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
identifier = interaction.get("id", "")
status = interaction.get("status", "")
texts = []
for step in interaction.get("steps", []):
    if isinstance(step, dict) and step.get("type") == "model_output":
        for content in step.get("content", []):
            if isinstance(content, dict) and isinstance(content.get("text"), str):
                texts.append(content["text"])
print(json.dumps({
    "id": identifier,
    "status": status,
    "text": "".join(texts).strip(),
}, separators=(",", ":")))
' "${response_path}"
}

summary_field() {
  local summary="$1"
  local field="$2"
  python3 -c '
import json
import sys

value = json.loads(sys.argv[1]).get(sys.argv[2], "")
if not isinstance(value, str):
    raise SystemExit(1)
print(value)
' "${summary}" "${field}"
}

run_reasoning_request() {
  local model="$1"
  local upstream_model="$2"
  local reasoning_effort="$3"
  local effort_label="${reasoning_effort:-omitted}"
  local request_path="${TMP_DIR}/reasoning-${model}-${effort_label}.json"
  local response_path="${TMP_DIR}/reasoning-${model}-${effort_label}-response.json"
  local http_status
  local summary
  write_reasoning_request "${upstream_model}" "${reasoning_effort}" "${request_path}"
  http_status="$(gemini_request POST "${GEMINI_INTERACTIONS_URL}" "${response_path}" "${request_path}")"
  if [[ "${http_status}" != "200" ]]; then
    echo "error: Gemini candidate reasoning failed: model=${model} reasoning_effort=${effort_label} status=${http_status}" >&2
    exit 1
  fi
  summary="$(interaction_summary "${response_path}")"
  if [[ "$(summary_field "${summary}" status)" != "completed" ||
    "$(summary_field "${summary}" text)" != "OK" ]]; then
    echo "error: Gemini candidate reasoning returned an invalid response: model=${model} reasoning_effort=${effort_label}" >&2
    exit 1
  fi
  echo "live Gemini candidate reasoning passed: model=${model} reasoning_effort=${effort_label} status=200"
}

create_background_interaction() {
  local model="$1"
  local lifecycle="$2"
  local upstream_model="$3"
  local output_ceiling="$4"
  local reasoning_effort="$5"
  local request_path="${TMP_DIR}/${lifecycle}-${model}.json"
  local response_path="${TMP_DIR}/${lifecycle}-${model}-create-response.json"
  local http_status
  local summary
  local interaction_id
  local interaction_status
  write_background_request "${upstream_model}" "${lifecycle}" "${request_path}" "${output_ceiling}" "${reasoning_effort}"
  http_status="$(gemini_request POST "${GEMINI_INTERACTIONS_URL}" "${response_path}" "${request_path}")"
  if [[ "${http_status}" != "200" ]]; then
    echo "error: Gemini candidate background create failed: model=${model} lifecycle=${lifecycle} status=${http_status}" >&2
    exit 1
  fi
  summary="$(interaction_summary "${response_path}")"
  interaction_id="$(summary_field "${summary}" id)"
  interaction_status="$(summary_field "${summary}" status)"
  if [[ ! "${interaction_id}" =~ ^[A-Za-z0-9._~-]+$ ]]; then
    echo "error: Gemini candidate background create returned an invalid resource: model=${model} lifecycle=${lifecycle}" >&2
    exit 1
  fi
  INTERACTION_IDS+=("${interaction_id}")
  if [[ "${interaction_status}" != "queued" && "${interaction_status}" != "in_progress" ]]; then
    echo "error: Gemini candidate background create returned an invalid resource: model=${model} lifecycle=${lifecycle}" >&2
    exit 1
  fi
  CREATED_INTERACTION_ID="${interaction_id}"
}

retrieve_active_interaction() {
  local model="$1"
  local lifecycle="$2"
  local interaction_id="$3"
  local response_path="${TMP_DIR}/${lifecycle}-${model}-active-response.json"
  local attempt
  local http_status
  local summary
  local interaction_status
  for ((attempt = 0; attempt <= VISIBILITY_RETRY_LIMIT; attempt += 1)); do
    http_status="$(gemini_request GET "${GEMINI_INTERACTIONS_URL}/${interaction_id}" "${response_path}")"
    if [[ "${http_status}" == "200" ]]; then
      summary="$(interaction_summary "${response_path}")"
      interaction_status="$(summary_field "${summary}" status)"
      if [[ "$(summary_field "${summary}" id)" != "${interaction_id}" ||
        ( "${interaction_status}" != "queued" && "${interaction_status}" != "in_progress" ) ]]; then
        echo "error: Gemini candidate active retrieval returned an invalid resource: model=${model} lifecycle=${lifecycle} status=${interaction_status}" >&2
        exit 1
      fi
      return
    fi
    if [[ ( "${http_status}" != "400" && "${http_status}" != "403" && "${http_status}" != "404" ) || "${attempt}" -eq "${VISIBILITY_RETRY_LIMIT}" ]]; then
      echo "error: Gemini candidate active retrieval failed: model=${model} lifecycle=${lifecycle} status=${http_status}" >&2
      exit 1
    fi
    sleep "${POLL_INTERVAL_SECONDS}"
  done
}

complete_background_interaction() {
  local model="$1"
  local interaction_id="$2"
  local response_path="${TMP_DIR}/completion-${model}-poll-response.json"
  local attempt
  local http_status
  local summary
  local interaction_status
  for ((attempt = 0; attempt < POLL_LIMIT; attempt += 1)); do
    sleep "${POLL_INTERVAL_SECONDS}"
    http_status="$(gemini_request GET "${GEMINI_INTERACTIONS_URL}/${interaction_id}" "${response_path}")"
    if [[ "${http_status}" != "200" ]]; then
      echo "error: Gemini candidate completion retrieval failed: model=${model} status=${http_status}" >&2
      exit 1
    fi
    summary="$(interaction_summary "${response_path}")"
    interaction_status="$(summary_field "${summary}" status)"
    if [[ "${interaction_status}" == "queued" || "${interaction_status}" == "in_progress" ]]; then
      continue
    fi
    if [[ "${interaction_status}" != "completed" ||
      "$(summary_field "${summary}" id)" != "${interaction_id}" ||
      "$(summary_field "${summary}" text)" != "OK" ]]; then
      echo "error: Gemini candidate completion returned an invalid resource: model=${model} status=${interaction_status}" >&2
      exit 1
    fi
    delete_interaction "${interaction_id}"
    echo "live Gemini candidate completion lifecycle passed: model=${model} status=completed"
    return
  done
  echo "error: Gemini candidate completion did not reach a terminal state: model=${model}" >&2
  exit 1
}

cancel_background_interaction() {
  local model="$1"
  local interaction_id="$2"
  local response_path="${TMP_DIR}/cancellation-${model}-response.json"
  local http_status
  local summary
  http_status="$(gemini_request POST "${GEMINI_INTERACTIONS_URL}/${interaction_id}/cancel" "${response_path}")"
  if [[ "${http_status}" != "200" ]]; then
    echo "error: Gemini candidate cancellation failed: model=${model} status=${http_status}" >&2
    exit 1
  fi
  summary="$(interaction_summary "${response_path}")"
  if [[ "$(summary_field "${summary}" id)" != "${interaction_id}" ||
    "$(summary_field "${summary}" status)" != "cancelled" ]]; then
    echo "error: Gemini candidate cancellation returned an invalid resource: model=${model}" >&2
    exit 1
  fi
  delete_interaction "${interaction_id}"
  echo "live Gemini candidate cancellation lifecycle passed: model=${model} status=cancelled"
}

run_text_candidate() {
  local model="$1"
  local upstream_model="$2"
  local lifecycle="$3"
  local output_ceiling="$4"
  local declared_efforts="$5"
  local reasoning_effort
  local background_effort="${declared_efforts##* }"
  local efforts=()
  local completion_id
  local cancellation_id
  run_reasoning_request "${model}" "${upstream_model}" ""
  if [[ "${REASONING_MATRIX}" == "true" && -n "${declared_efforts}" ]]; then
    read -r -a efforts <<<"${declared_efforts}"
    for reasoning_effort in "${efforts[@]}"; do
      run_reasoning_request "${model}" "${upstream_model}" "${reasoning_effort}"
    done
  fi
  if [[ "${lifecycle}" == "synchronous_completion" ]]; then
    return
  fi
  create_background_interaction "${model}" completion "${upstream_model}" "${output_ceiling}" "${background_effort}"
  completion_id="${CREATED_INTERACTION_ID}"
  complete_background_interaction "${model}" "${completion_id}"
  create_background_interaction "${model}" cancellation "${upstream_model}" "${output_ceiling}" "${background_effort}"
  cancellation_id="${CREATED_INTERACTION_ID}"
  retrieve_active_interaction "${model}" cancellation "${cancellation_id}"
  cancel_background_interaction "${model}" "${cancellation_id}"
}

run_transcription_candidate() {
  local model="$1"
  local upstream_model="$2"
  local request_path="${TMP_DIR}/transcription.json"
  local response_path="${TMP_DIR}/transcription-response.json"
  local http_status
  if [[ -z "${LLM_PROXY_LIVE_GEMINI_AUDIO_FILE:-}" || -z "${LLM_PROXY_LIVE_GEMINI_EXPECTED_TRANSCRIPT:-}" ]]; then
    echo "error: Gemini transcription acceptance requires an audio file and expected transcript" >&2
    return 1
  fi
  python3 -c '
import base64
import json
import pathlib
import sys
import wave

audio_path = pathlib.Path(sys.argv[1])
if audio_path.stat().st_size > 15000000:
    raise SystemExit("error: Gemini transcription fixture exceeds the inline request limit")
with wave.open(str(audio_path), "rb") as audio:
    if audio.getnframes() == 0 or audio.getcomptype() != "NONE":
        raise SystemExit("error: Gemini transcription fixture must contain PCM WAV audio")
payload = {
    "model": sys.argv[2],
    "input": [{"type": "audio", "mime_type": "audio/wav", "data": base64.b64encode(audio_path.read_bytes()).decode("ascii")}],
    "background": False,
    "store": False,
}
encoded = json.dumps(payload, separators=(",", ":"))
if len(encoded.encode("utf-8")) > 20000000:
    raise SystemExit("error: Gemini transcription fixture exceeds the inline request limit")
pathlib.Path(sys.argv[3]).write_text(encoded, encoding="utf-8")
' "${LLM_PROXY_LIVE_GEMINI_AUDIO_FILE}" "${upstream_model}" "${request_path}"
  http_status="$(gemini_request POST "${GEMINI_INTERACTIONS_URL}" "${response_path}" "${request_path}")"
  if [[ "${http_status}" != "200" ]]; then
    echo "error: Gemini candidate transcription failed: model=${model} status=${http_status}" >&2
    return 1
  fi
  python3 -c '
import json
import pathlib
import re
import sys

response = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
text = "".join(content.get("text", "") for step in response.get("steps", []) if step.get("type") == "model_output" for content in step.get("content", []) if content.get("type") == "text")
expected = re.findall(r"[^\W_]+", sys.argv[2].casefold())
actual = re.findall(r"[^\W_]+", text.casefold())
if response.get("status") != "completed" or not expected or actual != expected:
    raise SystemExit("error: Gemini candidate transcription did not match the expected words")
' "${response_path}" "${LLM_PROXY_LIVE_GEMINI_EXPECTED_TRANSCRIPT}"
  echo "live Gemini candidate transcription passed: model=${model} status=200"
}

# Select and validate the complete matrix before the first paid request.
(
  cd "$(dirname "${BASH_SOURCE[0]}")/.."
  node --input-type=module -e '
// @ts-check
import { readFileSync } from "node:fs";
import { load } from "js-yaml";

/** @typedef {{id: string, enabled: boolean, operations: string[]}} Model */
/** @typedef {{id: string, components: {request_codec: {id: string}, response_codec: {id: string}, execution: {id: string}}}} Transport */
/** @typedef {{model: string, upstream_model: string, enabled?: boolean, transport: string, operations: string[], output_token_limit?: number, reasoning_effort?: {adapter: string, efforts: string[]}}} Offering */
/** @typedef {{id: string, enabled?: boolean, transports: Transport[], offerings: Offering[]}} Provider */

const catalog = /** @type {{models: Model[], providers: Provider[]}} */ (load(readFileSync("configs/providers.yml", "utf8")));
const requested = process.argv[1];
const providers = catalog.providers.filter(provider => provider.id === "gemini");
if (providers.length !== 1 || (providers[0].enabled !== undefined && providers[0].enabled !== true)) {
  throw new Error("Gemini Developer API provider must be enabled");
}
const provider = providers[0];
if (new Set(provider.offerings.map(route => route.model)).size !== provider.offerings.length) {
  throw new Error("duplicate Gemini candidate offering");
}
const adapter = "gemini_interactions";
const maxDefaultModels = 2;
const rows = [];
for (const offering of provider.offerings) {
  if (requested && requested !== offering.model) continue;
  const models = catalog.models.filter(model => model.id === offering.model);
  const transports = provider.transports.filter(transport => transport.id === offering.transport);
  if (models.length !== 1 || transports.length !== 1) throw new Error("Gemini route must have one model and transport");
  if (typeof models[0].enabled !== "boolean" || (offering.enabled !== undefined && typeof offering.enabled !== "boolean")) {
    throw new Error("invalid Gemini activation setting");
  }
  if (!requested && (!models[0].enabled || offering.enabled === false)) continue;
  const components = transports[0].components;
  const lifecycle = components.execution.id;
  if (components.request_codec.id !== adapter || components.response_codec.id !== adapter) continue;
  const [operation] = offering.operations;
  if (offering.operations.length !== 1 || !models[0].operations.includes(operation) || !["text", "dictation"].includes(operation)) continue;
  const efforts = offering.reasoning_effort?.efforts ?? [];
  if (!requested && (operation !== "text" || lifecycle !== "pollable_resource" || efforts.length === 0)) continue;
  if (!["synchronous_completion", "pollable_resource"].includes(lifecycle)
      || (operation === "dictation" && lifecycle !== "synchronous_completion")) {
    throw new Error("unsupported Gemini candidate lifecycle");
  }
  const limit = offering.output_token_limit ?? 0;
  if (!/^[a-z0-9][a-z0-9._-]*$/.test(offering.model)
      || typeof offering.upstream_model !== "string" || !/^\S+$/.test(offering.upstream_model)
      || (operation === "text" && (!Number.isSafeInteger(limit) || limit < 1))
      || (offering.reasoning_effort && offering.reasoning_effort.adapter !== adapter)
      || !Array.isArray(efforts) || new Set(efforts).size !== efforts.length
      || efforts.some(effort => typeof effort !== "string" || !/^[a-z0-9_-]+$/.test(effort))) {
    throw new Error("invalid Gemini candidate controls");
  }
  rows.push([offering.model, offering.upstream_model, operation, lifecycle, limit, efforts.join(" ")].join("\t"));
  if (!requested && rows.length === maxDefaultModels) break;
}
if (rows.length === 0 || (requested && rows.length !== 1)) {
  process.stderr.write("error: unsupported Gemini candidate model selection\n");
  process.exit(1);
}
process.stdout.write(rows.join("\n") + "\n");
' "${LLM_PROXY_LIVE_GEMINI_MODEL:-}"
) >"${TMP_DIR}/candidates.tsv"

CANDIDATE_MODELS=()
while IFS=$'\t' read -r model upstream_model operation lifecycle output_ceiling efforts; do
  if [[ "${operation}" == "dictation" ]]; then
    run_transcription_candidate "${model}" "${upstream_model}"
  else
    run_text_candidate "${model}" "${upstream_model}" "${lifecycle}" "${output_ceiling}" "${efforts}"
  fi
  CANDIDATE_MODELS+=("${model}")
done <"${TMP_DIR}/candidates.tsv"
printf -v accepted_models '%s,' "${CANDIDATE_MODELS[@]}"
echo "live Gemini candidate acceptance passed: models=${accepted_models%,}"

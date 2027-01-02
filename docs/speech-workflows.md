# Speech Workflows

F042 moves shared speech execution from MediaOps into LLM Proxy.
LLM Proxy owns tenant assets, voices, operation state, provider calls, cancellation, and recovery.
Dictator owns speech engines and native workers.
The [operator's owner grant](local-setup.md#owner-access-to-higgs) is required for Dictator voice extraction and all Higgs synthesis.
Check the tenant's `GET /model/v1/capabilities` response before recording or uploading a sample.
WriterBlock is paused and is outside this migration.

## CLI

Use the `llm-proxy-client media` commands with an assigned tenant connection.
Set `LLM_PROXY_BASE_URL` to the API origin.
Set `LLM_PROXY_API_KEY` to the selected tenant's API key.
Keep provider credentials in the account connection.

| Command | Input | Result |
| --- | --- | --- |
| `capabilities` | Tenant configuration | Available media routes |
| `voices --provider dictator` | Provider ID and page query | Tenant voice page with an opaque continuation cursor |
| `upload --file sample.wav --mime-type audio/wav` | Local audio file | Tenant asset metadata |
| `submit --idempotency-key extraction-001` | One operation JSON object on stdin | Accepted operation |
| `status --operation-id mop_...` | Saved operation ID | Current operation |
| `wait --operation-id mop_...` | Saved operation ID | Terminal operation |
| `cancel --operation-id mop_...` | Saved operation ID | Observed cancellation result |
| `download --asset-id ast_...` | Output asset ID | Exact bytes on stdout |

Use [voice query flags](provider-voices.md) to filter the first page.
Use only `--provider` and `--cursor` to request each subsequent page.
Save upload metadata and the accepted operation response.
Use the saved asset ID in the operation input.
Reuse the same idempotency key only with the same complete request.
After interruption, use `status` or `wait` with the saved operation ID.
The `--timeout` option limits the client wait. It does not cancel accepted work.
An operation response can report `failed`, `cancelled`, or `uncertain`.
Check `state` before you use its outputs.
Use `cancel` for an explicit cancellation request. Check `cancellation_state` in its response.

This owner-only extraction request preserves the MediaOps duration control.

```json
{
  "capability": "audio.voice.extract",
  "provider": "dictator",
  "model": "whisper-base",
  "input": {
    "audio_asset_id": "ast_0123456789abcdef0123456789abcdef",
    "transcript": "hello world",
    "display_name": "Narrator",
    "language": "en"
  },
  "controls": {"model_size": "base", "duration_seconds": 0.5}
}
```

`duration_seconds` must be positive and not more than 28. Omission selects 20 seconds.
Other speech capabilities reject this control.
The [OpenAPI contract](openapi.yaml) defines all six operation requests.
Extraction returns a tenant voice resource through an output asset.
Use its `voice_id` for subsequent synthesis.
Use `higgs-tts-3` with an [extracted reference voice](#voice-cloning-with-higgs-tts-3).
Use `pocket-tts` with a [Pocket TTS narrator](#pocket-tts-narration). It is the default Dictator speech model.
Specify `controls.text_format` on every speech request. Use `plain` for unmarked text or the [explicit Higgs format](#expressive-higgs-speech) for delivery controls.
The service rejects a voice from an incompatible synthesis engine before upstream submission.
The selected Whisper model sets the model size for transcription, diarization, subtitles, and voice extraction.
For example, `whisper-large-v3` selects `large-v3` without a separate size control.
Dictator transcription uses `audio.transcribe` through the media API.
The transcription domain includes media operations and the separate `dictation` operation.
Only offerings with `dictation` can use `/dictate` or `/v1/audio/transcriptions`.
These endpoints reject a Dictator selection with HTTP 400 before provider execution, including a saved transcription default.
Download each output separately. Its MIME type and ordinal identify its result role.

## Pocket TTS Narration

The model `pocket-tts` reads text in English (`en`), French (`fr`), Spanish (`es`), and Russian (`ru`) with one female narrator.
It needs no reference recording.
Dictator owns the model files, the pronunciation rules, and the pauses.

Read all pages of the voice list. Select the voice with `pocket-tts` in `compatible_models` and the necessary `language`:

```sh
llm-proxy-client media voices --provider dictator --page-size 100 > voices.json
jq -r '.voices[] | select(.compatible_models | index("pocket-tts")) | [.language, .voice_id] | @tsv' voices.json
```

When `next_cursor` is not `null`, read the next page with `--provider dictator` and `--cursor`.

Submit one operation for each recording:

```json
{
  "capability": "audio.speech.generate",
  "provider": "dictator",
  "model": "pocket-tts",
  "input": {
    "voice_id": "voi_0123456789abcdef0123456789abcdef",
    "text": "Une nuit, quelqu’un frappa à la porte…\n\n« Qui est là ? » demanda-t-elle."
  },
  "controls": {
    "language": "fr",
    "text_format": "plain",
    "sample_rate_hz": 24000,
    "include_timeline": true
  }
}
```

```sh
llm-proxy-client media submit --idempotency-key story-1-fr < operation.json
llm-proxy-client media wait --operation-id mop_...
llm-proxy-client media download --asset-id ast_... > story-1-fr.wav
```

To use another language, change `voice_id`, `controls.language`, `text`, and the idempotency key.
The gateway rejects these requests with HTTP 400 before it submits a job:

- `controls.language` is not the language of the selected voice.
- The format differs from `plain`, or the target contains SSML or a reserved Higgs delimiter.
- `sample_rate_hz` is not `24000`.
- The text has no letter and no digit.

Keep paragraphs, `…`, `...`, `ё`, and combining stress marks in the text. Dictator uses them for pauses and pronunciation.
Output 0 is a mono PCM16 WAV recording at 24000 Hz. With `include_timeline`, output 1 is the JSON timeline of the spoken segments.
`max_duration_seconds` is optional.
When the model of one language fails, only operations in that language fail. The gateway does not select another speech model.

### Activation Order

The shipped provider catalog enables the `pocket-tts` offering.
A tenant can use the narrators after it gets a connection to a Dictator service with Pocket TTS.

Before you connect a tenant to a Dictator service:

1. Update clients that [reject unknown voice fields](provider-voices.md#dictator-voice-models).
2. Deploy a Dictator release with Pocket TTS.
3. Run `make test-dictator-pocket-live` against that service.

The hosted scope does not contain this offering. For hosted access, add the offering to the scope.

If a voice or a recording fails, correct the Dictator service or go back to its previous release.
Do not disable the offering in `configs/providers.yml`. It is the default speech offering and the target of a model replacement, so the catalog does not load without it.

The gateway does not start when a saved default, or a queued or running operation, has no enabled offering.
Status and asset reads of finished operations continue to work.

`server.dictator_media_operation_workers` sets the number of Dictator operations that run at the same time for all tenants. The shipped value is 1, so the four languages run one after the other.

## Voice Cloning With Higgs TTS 3

The model `higgs-tts-3` reads text with an extracted reference voice. It has no preset voices.
It replaces `qwen3-tts`. The gateway rejects a new request for `qwen3-tts` with HTTP 422 before it submits a job. A repeated request with the key of a finished operation still returns that operation.

First make a voice with `audio.voice.extract`. Then use its `voice_id` in the speech request.

```json
{
  "capability": "audio.speech.generate",
  "provider": "dictator",
  "model": "higgs-tts-3",
  "input": {
    "voice_id": "voi_0123456789abcdef0123456789abcdef",
    "text": "The river was quiet before the storm."
  },
  "controls": {
    "language": "en",
    "text_format": "plain",
    "sample_rate_hz": 24000
  }
}
```

The language of the text can differ from the language of the reference recording.
The gateway rejects these requests with HTTP 400 before it submits a job:

- The voice is not an extracted voice.
- Dictator does not support `controls.language` for this model. A region is permitted, for example `en-US`.
- The format is unknown, or the text contains SSML.
- The text has no letter and no digit after removal of controls.
- A plain target or a reference transcript contains the reserved delimiters `<|` or `|>`.

Extraction and synthesis check the reference transcript, including transcripts saved before synthesis. They reject SSML and reserved delimiters even when Unicode normalization or removal of control characters reveals the syntax.
Dictator accepts a reference recording of not more than 30 seconds. An extraction completes the last word and adds a short margin, so the recording can be longer than `duration_seconds`.
When the recording is longer than 30 seconds, the extraction fails with `provider_error` and makes no voice. Use a smaller `duration_seconds`.
A voice from an earlier release can have a longer recording. Its speech operations fail with `provider_error`. Extract the voice again.

Dictator loads the model for the first request and unloads it when a different job needs the GPU.
In the Dictator tests, a short text took approximately 7 seconds with a loaded model and 60 to 95 seconds with a model start.
`server.media_operation_lifetime_seconds` starts at acceptance and includes the time in the queue. The shipped value is 900 seconds.

### Expressive Higgs Speech

Use `GET /model/v1/capabilities` to check for `higgs_control_tokens` in the `text_format` control of `dictator/higgs-tts-3`.
Use `GET /model/v1/voices/{voice_id}` with the selected tenant's API key.
Require the exact ID, provider `dictator`, mode `extracted`, and `higgs-tts-3` in `compatible_models`.
A new reference artifact has a separate voice ID. A Pocket TTS ID, a voice from another tenant, or a superseded connection cannot authorize synthesis.
The reference recording, transcript and native ID stay private.

```json
{
  "capability": "audio.speech.generate",
  "provider": "dictator",
  "model": "higgs-tts-3",
  "input": {
    "voice_id": "voi_0123456789abcdef0123456789abcdef",
    "text": "<|emotion:affection|>Come here. <|style:whispering|><|prosody:speed_slow|>“Wait <|prosody:pause|> for me.” <|emotion:relief|>“There you are!”"
  },
  "controls": {
    "language": "en",
    "text_format": "higgs_control_tokens",
    "sample_rate_hz": 24000,
    "include_timeline": true
  }
}
```

The caller chooses the delivery. The gateway checks the [pinned P003 vocabulary and examples](../internal/proxy/testdata/higgs-controls-v1.json) and sends the original target in [Dictator Speech v1](../proto/README.md) with enum value 3.
A sentence can have no controls. A marked sentence uses these rules.

- Attach each delivery stack directly to the start of a sentence, before its opening quote. Use at most one value in each group of emotion, style, speed, pitch and expression. Separate sentences with a line break or terminal punctuation. A quoted ending can precede the next stack.
- Insert `<|prosody:pause|>` or `<|prosody:long_pause|>` between spoken phrases in the same sentence. Leave whitespace on at least one side. Each pause needs speech on both sides.
- Attach a sound to a written cue that starts with a letter, such as `<|sfx:cough|>Ahem`. The cue remains in the timeline.
- Each sound with its cue, or pause with both adjacent words, must fit in one chunk. `control_span_characters` is 400 Unicode code points after removing controls and folding whitespace. `control_span_characters_ja_ko_zh` is 130 for Japanese, Korean and Chinese. Dictator can split longer stories into multiple chunks.
- `reference_seconds` is 30. The output sample rate is 24000 or 48000 Hz. Output 0 is a mono PCM16 WAV recording. With `include_timeline`, output 1 is the JSON timeline of spoken segments. Delivery tags, sounds and pause tokens stay out of the transcript.

Use the [Go client example](../pkg/llmproxyclient/dictator_speech_test.go) or save the JSON as `operation.json` with your authorized voice ID.
Run `llm-proxy-client media submit --idempotency-key story-1-voice-1 < operation.json`.
Retain the returned operation ID. After interruption, use `wait` with that ID. If the acknowledgment was lost, repeat the identical submission with its original key.
Changing the provider, model, text, controls, language or voice under that key returns HTTP 409.

A text or reference validation failure returns HTTP 400 with `media_operation_invalid`. For known Dictator validation failures, `error.provider_code` contains the public reason.
The Go client exposes it through `HTTPFailure.ProviderErrorCode()`. A recognized provider refusal after acceptance sets the operation to `failed` and preserves the code in `error.code`.
The [OpenAPI schema](openapi.yaml) lists the allowed codes. The gateway withholds provider messages and unrecognized diagnostics.

### Permitted Use

The [Higgs license](https://huggingface.co/bosonai/higgs-tts-3-4b/blob/main/LICENSE) permits personal experiments and creative works of the service owner.
The operator must reserve a dedicated tenant for the owner's personal use.
Configure [owner access](local-setup.md#owner-access-to-higgs) on the gateway and assign a self-managed Dictator connection.
Startup rejects both Higgs speech and Dictator extraction in `hosted.offerings`.
The gateway applies the same restriction to plain text, control tokens and renamed offerings.
Without the grant, submission and replay return HTTP 422 with `media_operation_unavailable`.
Operation results, preview links and generated assets are inaccessible through HTTP and MCP.
The gateway retains ordinary uploads, applies the existing deletion rules and records cancellations and usage.

The owner can download a generated recording or use its asset ID for transcription and alignment on the original self-managed Dictator connection.
The same owner grant protects the resulting transcripts, word timings and subtitles, even after the source recording expires.
The gateway accepts only `application/x-subrip` for the alignment subtitle artifact.
The gateway rejects reuse as a chat attachment, voice sample, conversion input or video soundtrack.
It also withholds retained outputs of those transformations, including previews and subsequent copies.
Before workers start, it follows retained input and output references and records each restriction in private asset metadata.
Each authenticated media response includes `Cache-Control: no-store`.
Get explicit consent from each real person before you clone the voice.
Give this credit with each published work:

> This audio was created with Boson AI's Higgs Audio — https://www.boson.ai/higgs-audio

### Replacement Of Qwen3

At its first start, the new gateway release changes each saved speech default from `qwen3-tts` to `higgs-tts-3`.
In the same transaction, it changes each extracted Dictator voice to Higgs. The voice ID, reference recording, and transcript do not change.
The gateway does not start while a `qwen3-tts` operation is queued or running. It never sends such an operation to Higgs.
An earlier gateway release cannot use the changed database.

1. Wait until the accepted `qwen3-tts` operations finish, or cancel them.
2. Stop the gateway and make a backup of its database.
3. Deploy the Dictator release with Higgs TTS 3.
4. Configure [owner access to Higgs](local-setup.md#owner-access-to-higgs) for the owner's dedicated tenant.
   Without this grant, Higgs speech and Dictator voice extraction return HTTP 422 for all tenants, and their earlier results return HTTP 404.
5. Deploy the gateway release.

To go back to the earlier releases, restore the database backup.

## Removal Of Silero

The gateway does not offer `silero-ru` or the text format `ssml`.
At its first start, the new gateway release changes each saved speech default from `silero-ru` to `pocket-tts`.
It rejects a new request for `silero-ru` with HTTP 422, and a request with `ssml` or a Silero voice with HTTP 400, before it submits a job.
Finished operations and their assets stay available.
The voice list does not contain Silero voices, also when Dictator returns them.

1. Make sure that the Dictator service has Pocket TTS.
2. Stop new speech requests. Wait until all accepted media operations finish, or cancel them.
3. To keep the option to go back, stop the gateway and make a backup of its database. An earlier gateway release cannot use the changed database.
4. Deploy the gateway release.
5. Deploy a Dictator release without Silero only after this gateway release operates.

The gateway does not start while a `silero-ru` operation is queued or running. It reports `pending_media_operation` and the operation ID, and the database does not change.
In that case, start the earlier release, finish or cancel the operation, and deploy again.

## MCP

The [account MCP interface](mcp.md) exposes media submission, status, and cancellation.
Each tool checks the OAuth account's ownership of `tenant_id`.
Upload source files and discover voices through the CLI or official client.
Use the resulting tenant asset and voice IDs in MCP operation inputs.
The MCP server does not read caller filesystem paths.
HTTP and MCP share the same operation store, queue, provider adapter, and idempotency contract.

## Acceptance And Remaining Migration

`make test-media-cli` checks command inputs, outputs, and failures.
`make test-mcp` runs all six speech capabilities through authenticated MCP and a local Dictator protocol server.
That test also compiles the CLI and verifies extraction, wait, and download against the same real gateway.
`make test-dictator-live` qualifies all six HTTP capabilities against the selected live provider.
`make test-dictator-pocket-live` qualifies the Pocket TTS narrator in the four languages.

These checks establish destination execution. They do not establish a production consumer switch.
MediaOps I087 owns direct Dictator transport removal after the bounded switch and consumer acceptance.
All browser interfaces, CLI/MCP workflows, narration plans, and local composition stay in MediaOps.
F071 verifies that only model-provider access moves.
F026 and MediaOps I011 cover ElevenLabs provider access; its render-plan orchestration stays in MediaOps.
The [migration audit](dictator-migration-audit.md) records production ownership and store evidence.

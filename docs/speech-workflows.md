# Speech Workflows

F042 moves shared speech execution from MediaOps into LLM Proxy.
LLM Proxy owns tenant assets, voices, operation state, provider calls, cancellation, and recovery.
Dictator owns speech engines and native workers.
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

This extraction request preserves the MediaOps duration control:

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

`duration_seconds` must be positive. Omission selects 20 seconds.
Other speech capabilities reject this control.
The [OpenAPI contract](openapi.yaml) defines all six operation requests.
Extraction returns a tenant voice resource through an output asset.
Use its `voice_id` for subsequent synthesis.
Use `qwen3-tts` with an extracted reference voice.
Use `silero-ru` with a Silero preset voice.
Use `pocket-tts` with a [Pocket TTS narrator](#pocket-tts-narration).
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
- `text_format` is not `plain`, or the text has a `<speak>` root.
- `sample_rate_hz` is not `24000`.
- The text has no letter and no digit.

Keep paragraphs, `…`, `...`, `ё`, and combining stress marks in the text. Dictator uses them for pauses and pronunciation.
Output 0 is a mono PCM16 WAV recording at 24000 Hz. With `include_timeline`, output 1 is the JSON timeline of the spoken segments.
`max_duration_seconds` is optional.
When the model of one language fails, only operations in that language fail. The gateway does not select another speech model.

### Activation Order

The shipped provider catalog contains the `pocket-tts` offering with `enabled: false`.
Until activation, the gateway rejects this model and leaves its narrators out of the voice list.

1. Update clients that [reject unknown voice fields](provider-voices.md#dictator-voice-models).
2. Deploy this gateway version to each gateway instance.
3. Deploy a Dictator release with Pocket TTS.
4. Run `make test-dictator-pocket-live` against the selected Dictator service. The test enables the offering only in its local gateway.
5. Set `enabled: true` on the offering in `configs/providers.yml` and deploy again. For hosted access, add the offering to the hosted scope.

If a voice or a recording fails, keep the offering disabled.

To disable the offering after activation:

1. Change each saved speech default that selects `pocket-tts`.
2. Wait until the accepted `pocket-tts` operations finish.
3. Deploy the change.

The gateway does not start when a saved default, or a queued or running operation, has no enabled offering.
Status and asset reads of finished operations continue to work.

`server.dictator_media_operation_workers` sets the number of Dictator operations that run at the same time for all tenants. The shipped value is 1, so the four languages run one after the other.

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

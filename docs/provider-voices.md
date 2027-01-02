# Provider Voices

One provider resource defines voice discovery in `configs/providers.yml`.
Dictator and ElevenLabs use the same tenant voice API.
ElevenLabs uses the selected account or platform connection and its `api_key` field.
Voice observations do not create model offerings.

## Collection Contract

`GET /model/v1/voices` returns `voices`, `has_more`, `total_count`, and `next_cursor`.
The request requires the tenant's API key and the `provider` query field.
The first page accepts these optional query fields:

| Field | Values |
| --- | --- |
| `page_size` | Integer from 1 through 100. The default is 10. |
| `search` | Voice name search, with at most 1000 characters |
| `sort` | `name` or `created_at_unix` |
| `sort_direction` | `asc` or `desc` |
| `voice_type` | `personal`, `community`, `default`, `account`, `non-default`, `non-community`, or `saved` |
| `category` | `premade`, `cloned`, `generated`, or `professional` |
| `include_total_count` | `true` or `false` |

Use only `provider` and `cursor` for a continuation request.
The encrypted cursor retains the first-page query and private native page token.
It binds the page to the tenant, provider, account authority, and catalog revision.
It expires after 15 minutes.
An invalid cursor, or a cursor for an obsolete account authority or catalog revision, returns `400` before native discovery.

A missing count uses `total_count: null`.
The final page uses `has_more: false` and `next_cursor: null`.
The gateway preserves native page order and page boundaries.
ElevenLabs can return default voices in addition to the requested page size.
The public `account` voice type selects the native `workspace` voice type.
The public API does not accept the private native value.

A voice list read separates a provider refusal from a provider failure:

| Status | Code | Cause | Client action |
| --- | --- | --- | --- |
| `424` | `media_voice_provider_refused` | The provider refuses the connection or the request. An example is a revoked API key. | Stop. Correct the provider connection before another read. |
| `502` | `media_voice_provider_error` | The provider is unavailable, limits the request rate, or returns an invalid page. | Read again later. |

ElevenLabs refuses a read with a `4xx` status other than `408`, `425`, and `429`.
Dictator refuses a read with the gRPC code `UNAUTHENTICATED` or `PERMISSION_DENIED`.

Dictator discovery includes preset voices and retained extracted voices under the current account authority.
A Dictator server can list voices for a speech engine that the gateway does not offer. The gateway leaves these voices out of the list and returns the other voices.
Its local pages support name search, name sorting, direction, page size, and total count.
Dictator rejects provider-specific category, voice type, and creation-time filters.

## Dictator Voice Models

Each Dictator voice has a `compatible_models` field. Voices of other providers do not have this field.
The field lists the speech models that the tenant can use with the voice:

| Voice | `language` | `compatible_models` |
| --- | --- | --- |
| Pocket TTS narrator | `en`, `es`, `fr`, or `ru` | `["pocket-tts"]` |
| Extracted voice with [owner access](local-setup.md#owner-access-to-higgs) | The language of the recording | `["higgs-tts-3"]` |
| Extracted voice without owner access | The language of the recording | `[]` |

The gateway uses only enabled provider offerings. A hosted tenant sees only the models of its grant.
A preset without a compatible model is not in the list, and its detail read returns `404`.
The tenant keeps its extracted voice metadata when the operator revokes owner access.
In that case `compatible_models` is empty, preview links are absent and a saved preview URL returns `404`.
A hosted grant cannot authorize Higgs playback or reference extraction.
A provider definition without a speech offering returns all its voices with an empty list.

The Pocket TTS narrator has the same display name in the four languages. Each language has its own voice ID.
Use `language` and `compatible_models` to select a voice. Do not select it by name or by position in the list.
The four IDs stay the same after a new discovery read, a restart, and a second read of the page.
The list contains only the presets that Dictator returns at that time. Extracted voices come from the tenant's retained records.
When a list read no longer contains a preset, its detail read returns `404` and the gateway rejects speech with it. A queued operation with that preset fails with `media_operation_unavailable`, and a running operation continues.
Before the tenant reads the list again, the gateway uses the result of the last read. If Dictator returns the preset again, it has the same voice ID.
If the earlier pages change between two reads, the cursor is stale and returns `400`. Start again from the first page.
The gateway rejects a complete list with a repeated voice or an unsupported narrator, and returns `502`. The log message `provider voice list rejected` contains the cause.

A client that rejects unknown response fields must accept `compatible_models` before it reads Dictator voices.
Go and Python client releases before this change reject the field.

## Hosted Voice Access

Hosted voice reads require an active assigned grant for speech generation or speech conversion.
The grant must use the current catalog revision and a qualified platform credential version.
Hosted voice reads remain disabled while hosted admission is disabled.
Metadata reads do not create billable attempts or funds reservations.

The service checks authority before provider dispatch and after discovery.
A grant or credential change during discovery rejects the result.
Hosted cursors bind the grant identifier, grant revision, and credential version in addition to the existing page authority.
An obsolete cursor returns `400` before provider discovery.
A denied collection read returns `403`. An inaccessible voice or preview returns `404`.

Hosted ElevenLabs discovery uses native `voice_type=default` and `category=premade` filters.
Other voice types and categories return `400` for hosted access.
An unexpected private voice in the native response rejects the complete page before persistence or publication.
Account-owned connections retain their existing voice filters.

Hosted Dictator discovery combines provider presets with extracted voices retained for the requesting tenant and current credential authority.
Another tenant cannot list or read those extracted voices, even when both tenants share platform credentials.
Metadata permission cannot submit a provider job or upload an artifact.
Preview requests retain the existing origin restrictions and never send platform credentials to preview storage.
The service checks current hosted authority again before returning preview audio.

## Voice Observations

Each voice has a tenant-owned `voi_` identifier.
The response preserves descriptions, categories, labels, high-quality model observations, and verified languages.
Each verified language preserves its language, model, accent, locale, and preview link.
An absent language or default sample rate uses `null`.
Unknown sample rates use an empty array.
The gateway does not invent speech-engine values for hosted voices.

Native voice IDs and preview URLs remain private.
A connection change does not rebind an existing voice ID to a different account authority.
`GET /model/v1/voices/{voice_id}` rejects a voice from an absent or obsolete connection with `404`.
Retained Dictator records receive the current empty metadata and preview shapes during database migration.
The gateway uses only the current stored shape after this bounded migration.

## Preview Access

A `preview` field contains a gateway path or `null`.
`GET /model/v1/voices/{voice_id}/previews/{preview}` returns authenticated audio content.
Index zero selects the default preview.
Subsequent indices select verified-language previews in response order.
The response uses `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`.

The gateway checks tenant ownership and current account authority before the native request.
The native URL must use an artifact origin declared in the voice transport.
The ElevenLabs transport declares `https://storage.googleapis.com` and `https://api.us.elevenlabs.io`.
ElevenLabs returns premade voice previews on both origins. The second origin is the documented US API server.
The gateway sends no provider credential to a preview origin.
A page that contains a preview on an undeclared origin returns `502 media_voice_provider_error`.
Preview downloads use shared transfer admission, a 30-second timeout, and an 8 MiB limit.
Invalid native responses return a sanitized `502` response.

## Clients And Validation

The Go client uses `GetMediaVoices` with `MediaVoiceQuery` and returns `MediaVoicePage`.
The Python client uses `get_media_voices` with `ClientMediaVoiceQuery` and returns `ClientMediaVoicePage`.
Both clients preserve all page and voice observations.
`MediaVoice.CompatibleModels` is `nil` and `ClientMediaVoice.compatible_models` is `None` for a provider that does not return the field.
The CLI `media voices` command accepts the same query fields as flags and prints the complete page.

Local tests use the real gateway, local HTTP and gRPC servers, and both official clients.
They verify native queries, pagination, private references, account authority, previews, and retained Dictator records.
Hosted tests also verify grant restrictions, credential versions, private voice isolation, and rejection of paid dispatch through metadata permission.
These tests do not establish live ElevenLabs connectivity or MediaOps consumer acceptance.

## Native References

- [ElevenLabs voice search](https://elevenlabs.io/docs/api-reference/voices/search)
- [ElevenLabs voice and preview representation](https://elevenlabs.io/docs/api-reference/voices/get)

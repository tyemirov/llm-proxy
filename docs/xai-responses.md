# xAI Responses

## Shared codec

I259 uses the shared Responses codec with the xAI protocol variation.
The catalog selects this variation through `xai_responses`.
The shared code owns common message serialization, response items, and usage translation.
The xAI variation keeps image detail, caller tools, structured output, and output-limit reason checks.
Its execution remains synchronous. Requests use `store:false` and omit `background`.
OpenAI polling and response synthesis remain exclusive to the OpenAI variation.
Local protocol tests establish code behavior. The live acceptance requirements below remain separate.

All configured xAI text offerings use `xai_responses` with `synchronous_completion`.
The default remains `grok-4.3`. Provider keys and saved model selections retain their existing identities.

The codec sends one `POST /v1/responses` with ordered role messages and `store:false`.
It omits `background`, `previous_response_id`, and requests for encrypted reasoning.
The public `max_tokens` field becomes `max_output_tokens`.
The codec returns visible assistant `output_text` items and valid function calls.
It rejects error envelopes, refusals, unknown output types, and nonterminal synchronous results.
Provider reasoning is not a public result.

Grok 4.3 and its `grok-4.3-latest` alias accept explicit reasoning `none`.
The codec sends that value as `reasoning.effort`. Omitted reasoning remains omitted.
Provider key verification selects `none` when the selected offering declares that value.
This verification request retains its 16-token output limit and `store:false`.

An `incomplete` result with reason `max_output_tokens` starts the common continuation loop.
The next request includes the original messages, visible partial output, and the missing-suffix instruction.
Each continuation remains stateless. The proxy sums usage across requests.
It maps `input_tokens`, `output_tokens`, and `total_tokens` without adding reasoning tokens a second time.

Grok 4.5 keeps its current JPEG and PNG image support and media limits.
[Grok 4.6 and 4.7](grok-current-model.md) support four reasoning levels, image input, structured output and caller functions.
Speech-to-text keeps its separate multipart transcription transport.

## Provider evidence

The official sources were reviewed on 2026-09-05.
The [migration guide](https://docs.x.ai/developers/model-capabilities/text/comparison) specifies Responses as the current text API.
The [REST reference](https://docs.x.ai/developers/rest-api-reference/inference/chat) defines response states, typed output, usage, and storage.
Stored responses have a 30-day retention period. This integration sets `store:false`.

| Configured model identifiers | Model record |
|---|---|
| `grok-4.3`, `grok-4.3-latest` | [Grok 4.3](https://docs.x.ai/developers/models/grok-4.3) |
| `grok-4.6`, `grok-4.7` | [Grok 4.6](https://docs.x.ai/developers/models/grok-4.6) and [Grok 4.7](https://docs.x.ai/developers/models/grok-4.7) |
| `grok-4.5` | [Grok 4.5](https://docs.x.ai/developers/models/grok-4.5) |
| `grok-4.20-0309-reasoning` | [Grok 4.20 reasoning](https://docs.x.ai/developers/models/grok-4.20-0309-reasoning) |
| `grok-4.20-0309-non-reasoning` | [Grok 4.20 non-reasoning](https://docs.x.ai/developers/models/grok-4.20-0309-non-reasoning) |

## November catalog retirement

The authenticated model inventory on 2026-11-28 returned HTTP 404 for all five removed selectors.
The account exposes `grok-build-latest` as an alias of the exact model `grok-4.5`.
The catalog maps saved text defaults and profiles as follows.

| Removed selectors | Exact replacement | Live text request |
| --- | --- | --- |
| `grok-build-0.1`, `grok-code-fast`, `grok-code-fast-1`, `grok-code-fast-1-0825` | `grok-4.5` | `JBEV4CRJYG6ZCNIOFBERFUUVKY` |
| `grok-latest` | `grok-4.3` | `CMRVMBCLLT76L74BEOPBTRC65F` |

The disposable proxy verified the key and completed a text call for each replacement using omitted effort.
The bounded startup migration preserves compatible saved effort, historical usage, and accepted request identities.
Startup reports an incompatible inherited effort or hosted grant and rolls back the transaction.
Local HTTP tests cover exact dispatch and rejection of all five removed selectors. [xAI release notes](https://docs.x.ai/developers/release-notes)

## Live acceptance

Use the existing repository environment file with a valid `XAI_API_KEY`.
Run the catalog-derived matrix before production activation:

```bash
LLM_PROXY_LIVE_PROVIDERS=xai LLM_PROXY_LIVE_ALL_MODELS=true \
  make test-live-providers LIVE_ENV_FILE=configs/.env
```

The matrix performs a key verification and a text request for each configured text model.
Record failures by exact model identifier. Keep I041 open until every route passes.
Production activation belongs to the operator.

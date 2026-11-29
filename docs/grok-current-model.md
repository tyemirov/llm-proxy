# Current Grok Models

## Grok 4.7

F107 enables exact `xai/grok-4.7` through synchronous Responses with `store:false`. It supports `low`, `medium`, `high`, and `xhigh`, with provider default `high`. The proxy exposes text, JPEG and PNG inputs, structured text, and caller functions. Context is 500,000 tokens. The specification gives no separate output limit. Encrypted reasoning and summaries stay out of public output. [Grok 4.7 specification](https://docs.x.ai/developers/models/grok-4.7) [xAI reasoning](https://docs.x.ai/developers/model-capabilities/text/reasoning)

| Request input tokens | Input | Output | Cached input |
| --- | ---: | ---: | ---: |
| Below 200,000 | 2.00 | 6.00 | 0.50 |
| At least 200,000 | 4.00 | 12.00 | 1.00 |

These standard USD rates apply per million tokens. The higher tier applies to all tokens in a request at the threshold. [Exact model pricing](https://docs.x.ai/developers/models/grok-4.7)

On November 28, 2026, the disposable proxy passed key verification, omitted and all four explicit efforts, ordered PNG and JPEG input, schema output, and a caller-function round trip. A text request with a 256-token upstream limit continued to complete all six requested sections and reported 999 aggregate output tokens.

| Check | Proxy request ID |
| --- | --- |
| Highest explicit effort | `HOD3BFJVV4LECTWMCAS2B7XSCM` |
| Ordered image input | `A2HSZ2RC76XAKVPUAYPGXVDKAT` |
| Schema output | `HQKCDQBQPKXILK6J7TOHI2VMK7` |
| Function result turn | `E5UNMTJCVPX2G4RDRL7WL623VG` |
| Text continuation | `GSH5CS7WUPIV3QNGXP5CCN26GF` |

The fixed phrase text probe returned an HTTP 200 answer that did not follow the fixture wording. The replacement probe asked a short factual question and checked the semantic answer and measured usage for each effort. The existing Grok 4.3 default continues to select exact `grok-4.3`.

## Grok 4.6 candidate

F048 adds `grok-4.6` as a disabled xAI offering in the existing Grok family.
The provider default remains `grok-4.3`.
The model was released on August 12, 2026.

## Request contract

The route uses synchronous `POST /v1/responses` with `store:false`.
The adapter sends explicit reasoning effort in `reasoning.effort`.
Supported efforts are `low`, `medium`, `high`, and `xhigh`.
Omission preserves the provider's `high` default.
The proxy rejects `none`, `minimal`, and `max` before provider dispatch.
Provider reasoning summaries remain private.

The model accepts text, JPEG, and PNG input.
It supports the current structured output and caller function contracts.
The context window is 500,000 tokens.
The reviewed model page does not specify a separate maximum output size.
The catalog leaves that output limit unspecified.

Each image can contain at most 20 MiB of raw data.
The image count is unbounded.
The total inline request bound is unknown in the provider documentation.
The proxy retains its own request and asset admission limits.

## Standard prices

Prices are USD per million tokens, verified on September 5, 2026.

| Input-token count | Input | Output | Cache read |
|---|---:|---:|---:|
| Below 200,000 | 2.00 | 6.00 | 0.50 |
| At least 200,000 | 4.00 | 12.00 | 1.00 |

The threshold applies to all tokens in the request.
The catalog records both price tiers with explicit input-token conditions.

## Qualification

Local HTTP tests verify exact model dispatch, effort, images, structured output, usage, private reasoning, and function-call continuation.
Public discovery excludes this candidate.
These tests use a local provider protocol implementation.

`XAI_API_KEY` is absent from the process and all six private repository environment files.
The disposable candidate command stops with `required catalog environment is not set: XAI_API_KEY`.
No live Grok 4.6 request ran.

After the operator configures the key, run these checks:

```sh
LLM_PROXY_LIVE_REASONING_MATRIX=true make test-live-provider-candidate \
  LIVE_CANDIDATE_MODEL=xai/grok-4.6 LIVE_ENV_FILE=configs/.env
make test-live-provider-candidate-media \
  LIVE_CANDIDATE_MODEL=xai/grok-4.6 LIVE_ENV_FILE=configs/.env
```

The first command verifies the key and all catalog efforts in a disposable proxy.
The second command verifies image input.
Live structured output and a complete function-call round trip also require acceptance evidence before activation.
Keep the model disabled until all provider checks pass.
Production deployment belongs to the operator.

## Sources

- [Model contract](https://docs.x.ai/developers/models/grok-4.6)
- [Release announcement](https://x.ai/news/grok-4-6)
- [Reasoning levels and payload](https://docs.x.ai/developers/model-capabilities/text/reasoning)
- [Image formats and limits](https://docs.x.ai/developers/model-capabilities/images/understanding)
- [Standard and long-context prices](https://docs.x.ai/developers/pricing)

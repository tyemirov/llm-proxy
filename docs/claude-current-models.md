# Current Claude Models

F046 adds `claude-fable-5-1` and `claude-opus-5` through the existing Anthropic connection.
Both models passed live qualification on 2026-09-05 and are enabled in the repository catalog.
`claude-sonnet-4-6` remains the provider default. Existing tenant selections remain unchanged.
Repository activation does not establish production deployment.
The [Claude retirement migrations](claude-retirement.md) replace Opus 4.1 selections with Opus 5 and both Sonnet 4.5 selections with Sonnet 5.

## November 28 qualification

F106 enables `claude-sonnet-5-5`, `claude-opus-5-5`, and `claude-fable-5-2` through the Messages API revision `2023-06-01`. The authenticated Models API confirmed the exact IDs, one million input tokens, 128,000 output tokens, image input, native structured output, adaptive thinking, and the five existing explicit effort values. Omission uses the provider's default effort. Sonnet 5.5 and Fable 5.2 default to `high`. Opus 5.5 defaults to `medium`. [Claude models and controls](https://platform.claude.com/docs/en/models/overview) [Effort](https://platform.claude.com/docs/en/build-with-claude/effort)

Each exact model passed key verification, omitted effort, all five explicit efforts, ordered red PNG and blue JPEG input, and an independent JSON Schema request through a disposable proxy. The Fable test used synthetic input. The following representative receipts report measured usage.

| Model | Maximum effort | Ordered image input | Structured text |
| --- | --- | --- | --- |
| `claude-sonnet-5-5` | `Y6NEL4TTBD5C5GSPQVN34SS5GN` | `N5YPSMRGB6RQN42NHL5NAJPYJS` | `QSWOJY23DYP7RU236WCW4A3MUC` |
| `claude-opus-5-5` | `CT5D6U4GGUVJDKEFQPK57B4IAE` | `PGZZ4K4C4ULS3PLH33TFZREJUO` | `TD5Q3O3S63FMIGS4VQFJM3BYEX` |
| `claude-fable-5-2` | `LULFVGE7P3ZOFK5T2ENCC2O3TA` | `A56M5LBP6Z5S55LHZ676SA47OQ` | `TA4X3HIKZQZESYHKCETZNEPQIC` |

| Model | Input | Output | Cache read | 5-minute cache write | 1-hour cache write |
| --- | ---: | ---: | ---: | ---: | ---: |
| Sonnet 5.5 | 2 | 10 | 0.10 | 2.50 | 4 |
| Opus 5.5 | 4 | 20 | 0.20 | 5 | 8 |
| Fable 5.2 | 8 | 40 | 0.20 | 10 | 16 |

Prices are standard USD per million tokens. Fable 5.2 requires 30-day provider retention or explicit Anthropic authorization. [Claude prices](https://platform.claude.com/docs/en/about-claude/pricing) [Fable 5.2](https://platform.claude.com/docs/en/models/fable-5-2/overview)

## Request contract

Both offerings use the Messages API with the same canonical and upstream model ID.
They support text, ordered JPEG, PNG, and WebP attachments, and the existing structured output contract.
The public `reasoning_effort` field accepts `low`, `medium`, `high`, `xhigh`, and `max`.
The adapter sends the selected value in `output_config.effort` and preserves `output_config.format` when requested.
An omitted effort preserves the provider's default `high` effort and adaptive thinking behavior.
The adapter sends no explicit thinking control.

The response parser returns text blocks and excludes thinking blocks from public answers.
Output continuation retains the selected effort and appends visible assistant output followed by a user continuation instruction.

| Limit | Both models |
|---|---:|
| Input context | 1,000,000 tokens |
| Synchronous output | 128,000 tokens |
| Encoded request | 32,000,000 bytes |
| Encoded inline image | 10,000,000 bytes |
| Images per request | 600 |

The byte limits use decimal megabytes.
The current proxy attachment contract accepts JPEG, PNG, and WebP.
Provider GIF, PDF, batch, and tool capabilities require separate public capability work.

## Standard prices

Prices are USD per one million tokens, verified on 2026-09-05.

| Model | Input | Output | Cache read | 5-minute cache write | 1-hour cache write |
|---|---:|---:|---:|---:|---:|
| Fable 5.1 | 10 | 50 | 0.25 | 12.50 | 20 |
| Opus 5 | 5 | 25 | 0.50 | 6.25 | 10 |

The cache-write rates retain their durations in the catalog price conditions.
These prices describe the standard Claude API service tier.

## Provider retention

Fable 5.1 requires 30-day provider data retention unless Anthropic expressly authorizes a zero-retention arrangement.
The provider rejects a workspace without the required retention configuration.
The proxy uses the tenant's existing Anthropic key and workspace configuration.

## Qualification

The authenticated Models API returned both exact IDs, image support, structured output, limits, and all five effort levels.
Each disabled candidate passed key verification, default text, all five effort requests, and an image request through a disposable proxy.
The image test verifies that the model identifies the fixture color as `RED`.
The text test requires the exact answer `OK`.

Each model required two key verifications, six text requests, and one image request.
Evidence files are `/tmp/llm-proxy-f046-fable-live.log`, `/tmp/llm-proxy-f046-fable-image-live.log`,
`/tmp/llm-proxy-f046-opus-live.log`, and `/tmp/llm-proxy-f046-opus-image-live.log`.

For a disabled candidate, run:

```sh
LLM_PROXY_LIVE_REASONING_MATRIX=true make test-live-provider-candidate \
  LIVE_CANDIDATE_MODEL=anthropic/MODEL_ID LIVE_ENV_FILE=configs/.env
make test-live-provider-candidate-media \
  LIVE_CANDIDATE_MODEL=anthropic/MODEL_ID LIVE_ENV_FILE=configs/.env
```

For an enabled model, run the standard harness with its exact model override:

```sh
LLM_PROXY_LIVE_PROVIDERS=anthropic LLM_PROXY_LIVE_ANTHROPIC_MODEL=claude-opus-5 \
  LLM_PROXY_LIVE_REASONING_MATRIX=true make test-live-providers LIVE_ENV_FILE=configs/.env
LLM_PROXY_LIVE_PROVIDERS=anthropic LLM_PROXY_LIVE_ANTHROPIC_MODEL=claude-opus-5 \
  make test-live-provider-media LIVE_ENV_FILE=configs/.env
```

## Sources

- [Fable 5.1 specifications](https://platform.claude.com/docs/en/models/fable-5-1/overview)
- [Fable 5.1 migration and retention](https://platform.claude.com/docs/en/models/fable-5-1/migration-guide)
- [Opus 5 specifications](https://platform.claude.com/docs/en/models/opus-5/overview)
- [Opus 5 effort and thinking](https://platform.claude.com/docs/en/models/opus-5/whats-new-opus-5)
- [Vision limits](https://platform.claude.com/docs/en/build-with-claude/vision)
- [Standard prices](https://platform.claude.com/docs/en/about-claude/pricing)
- [Models API](https://platform.claude.com/docs/en/api/models/list)

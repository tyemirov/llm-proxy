# MiniMax M3

## MiniMax M3.1 Flash candidate

F111 stages `minimax/minimax-m3.1-flash` with exact upstream identifier `MiniMax-M3.1-Flash`. It uses the current Chat Completions adapter with text, inline images, and `low`, `medium`, `high`, `xhigh`, and `max` reasoning. The documented context and output limits are 1,000,000 and 524,288 tokens respectively. The provider publishes USD $0.15 input, $0.60 output, and $0.015 cache read per million tokens. The model remains disabled pending `MINIMAX_API_KEY`, exact text and image qualification, and provider-account inventory for the older M2 offerings. [MiniMax Chat Completions](https://platform.minimax.io/docs/api-reference/text-openai-api) [MiniMax pricing](https://platform.minimax.io/docs/pricing/overview)

Use the existing pay-as-you-go account at the [MiniMax API Keys console](https://platform.minimax.io/console/keys). The local qualification harness reads `MINIMAX_API_KEY` from the ignored LLM Proxy `configs/.env` file. [MiniMax credential types](https://platform.minimax.io/docs/guides/quickstart-preparation)

```shell
LLM_PROXY_LIVE_QUALIFICATION=true LLM_PROXY_LIVE_REASONING_MATRIX=true \
  make test-live-provider-candidate \
  LIVE_CANDIDATE_MODEL=minimax/minimax-m3.1-flash LIVE_ENV_FILE=configs/.env

LLM_PROXY_LIVE_QUALIFICATION=true \
  make test-live-provider-candidate-media \
  LIVE_CANDIDATE_MODEL=minimax/minimax-m3.1-flash LIVE_ENV_FILE=configs/.env
```

F045 adds exact model `minimax-m3` with upstream selector `MiniMax-M3`.
The model uses the existing MiniMax provider connection and Chat Completions transport.
Its separate `minimax-m3` family has open weights.
The provider default remains `minimax-m2.7`.

## Activation

The canonical catalog keeps M3 disabled until live text and image acceptance passes.
Normal routing, management selection, public model discovery, and standard live tests exclude M3.
The runtime also excludes its family until M3 is enabled.
Startup still validates its private metadata.

The candidate harness enables M3 only in a copied catalog for a disposable proxy.
It verifies the provider key through the authenticated management operation before each generation test.
Successful local protocol tests prove repository behavior. Live qualification proves provider connectivity.

## Request contract

The candidate uses public text generation and ordered JPEG, PNG, and WebP attachments.
The `minimax_chat_completions` profile sends `reasoning_split: true` for generation and key verification.
Public answers contain visible content. Output continuation keeps provider reasoning private.
The adapter maps public `max_tokens` to upstream `max_completion_tokens`.

| Limit | Catalog value |
|---|---:|
| Context | 1,000,000 tokens |
| Output | 524,288 tokens |
| Minimum output request | 1 token |
| Inline image | 10,000,000 bytes |
| Encoded inline request | 64,000,000 bytes |
| Image count | Unknown |

The byte limits use decimal megabytes for the provider's published 10 MB and 64 MB limits.
The current public attachment contract excludes GIF and video input.
The provider documents these formats, but they require separate public capability work.

## Standard prices

Prices are USD per one million tokens, verified on 2026-09-05.
The catalog records the provider's two input context tiers under `pay_as_you_go_standard`.

| Input context tier | Input | Output | Cache read |
|---|---:|---:|---:|
| Up to 512k | 0.30 | 1.20 | 0.06 |
| Above 512k | 0.60 | 2.40 | 0.12 |

Each rate retains the standard service tier in `conditions.service_tier`.
The published `512k` boundary remains in `conditions.input_tokens.unresolved_reason`.
The official pricing page does not state the exact integer for that boundary.
The 2026-09-23 review did not establish whether it means 512,000 or 524,288 tokens.
Hosted admission rejects this unresolved condition. The catalog retains both published rates for comparison.
The M3 candidate remains disabled under F045.

## Qualification

1. Set `MINIMAX_API_KEY` in the selected private environment file.
2. Run the paid text and image qualification command:

   ```sh
   make test-live-minimax-m3 LIVE_ENV_FILE=configs/.env
   ```

3. If qualification fails, correct the reported provider or request error before activation.
4. After both tests pass, record the evidence in F045 and enable M3 in the canonical catalog.
5. Verify the activation with `make test-minimax-m3` and `make test-provider-catalog`.

The command stops at the first failure.
A complete run submits two key verifications and two generation requests.
Output continuation can add provider calls.
It preserves the primary catalog and normal model availability.
The 2026-09-05 attempt stopped before a provider call because `MINIMAX_API_KEY` was absent from all authorized inputs.

## Sources

- [MiniMax OpenAI SDK guide](https://platform.minimax.io/docs/api-reference/text-openai-api)
- [MiniMax Chat Completions reference](https://platform.minimax.io/docs/api-reference/text-chat-openai)
- [MiniMax standard prices](https://platform.minimax.io/docs/guides/pricing-paygo)
- [Official MiniMax M3 weights](https://huggingface.co/MiniMaxAI/MiniMax-M3)

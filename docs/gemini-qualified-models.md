# Qualified Gemini Flash Models

The Gemini Developer API offers exact `gemini-3.6-flash` and `gemini-3.8-flash` text routes.
Verification and the provider text default select `gemini-3.6-flash`.
Google redirects the former Developer 3.5 and 3.7 Flash selectors to 3.6 and 3.8 Flash respectively. [Google Gemini deprecations](https://aistudio.google.com/docs/deprecations#gemini-3-models)

Startup updates saved Developer text defaults and provider profiles to the matching replacement. It preserves compatible saved effort, historical usage, and accepted request identities. Vertex retains its separate offerings.

| Model | Explicit reasoning efforts | Output limit | Context window |
| --- | --- | --- | --- |
| `gemini-3.6-flash` | `minimal`, `low`, `medium`, `high` | 65,536 tokens | 1,048,576 tokens |
| `gemini-3.8-flash` | `low`, `medium`, `high` | 65,536 tokens | 1,048,576 tokens |

Both routes use the existing `gemini_interactions` adapter and `pollable_resource` lifecycle.
The adapter sends the selected effort as `generation_config.thinking_level`.
If the request and tenant default omit the effort, the field is absent.
Google then applies its documented `medium` default.
The proxy rejects blank or undeclared efforts before provider dispatch.

Both routes accept the current public text, image, and audio message shapes.
Media requests use synchronous Interactions.
The encoded inline request limit is 20,000,000 bytes.
The image count limit is 3,600, and the declared file limit is 2,000,000,000 bytes.
The catalog marks the audio count limit as unknown.
Assistant history is rejected before dispatch.
An incomplete result returns a provider error after resource cleanup.

## Prices

Both models use the following [standard rates](https://aistudio.google.com/docs/pricing) in USD per million tokens. The catalog contains both schedules. The prepaid admission tests exercise the instant before the change and the first instant of the new schedule.

| Effective period (UTC) | Input | Output | Cache read | Cache storage per hour |
| --- | ---: | ---: | ---: | ---: |
| Through December 31, 2026 | 0.75 | 3.75 | 0.075 | 0.50 |
| From January 1, 2027 | 1.50 | 7.50 | 0.15 | 1.00 |

## Acceptance

On November 28, 2026, Gemini 3.6 Flash and Gemini 3.8 Flash each passed live verification, omitted effort, and every declared explicit effort through the disposable proxy. Representative high-effort request IDs are `YP574Z5W7DVNKCFNKYI44ZZ5G7` and `LY63Q6AIWRHNBVCMBL6VLOIPA3` respectively.
Gemini 3.8 Flash also passed active retrieval, completion, cancellation, and deletion, as well as ordered PNG and JPEG input, structured text, and structured WAV recognition. Structured text request `4K5MBUJE6DRIYBYNE2FJ44F7IK` and structured audio request `DMMF6TSXW662VOE7TNEOUY654X` returned measured usage.
Use the existing repository credential for repeat lifecycle checks.

```sh
LLM_PROXY_LIVE_GEMINI_MODEL=gemini-3.6-flash make test-live-gemini-candidate LIVE_ENV_FILE=configs/.env
LLM_PROXY_LIVE_GEMINI_MODEL=gemini-3.8-flash make test-live-gemini-candidate LIVE_ENV_FILE=configs/.env
```

Local HTTP tests cover reasoning, media, structured output, incomplete results, invalid requests, and saved model selections.
Browser tests cover each model's effort selector and Settings autosave.
Deployment and production acceptance remain operator-owned.

## Sources

- [Gemini 3.6 Flash](https://ai.google.dev/gemini-api/docs/models/gemini-3.6-flash)
- [Gemini 3.8 Flash](https://aistudio.google.com/docs/models/gemini-3.8-flash)
- [Gemini prices](https://ai.google.dev/gemini-api/docs/pricing)
- [Interactions API](https://ai.google.dev/api/interactions-api)
- [Background execution](https://ai.google.dev/gemini-api/docs/background-execution)

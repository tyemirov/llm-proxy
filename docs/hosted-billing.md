# Hosted Billing

F070 defines the prepaid hosted service. F065 through F069 own its implementation in that order.
This document records the shared contract and current decisions.
F065 through F070 development acceptance passed with controlled provider and processor protocols.
The tracked configuration enables prepaid provider access for the text offerings in [Normal Hosted Runtime](#normal-hosted-runtime). Production activation and actual processor qualification remain separate.

## Product Decisions

On 2026-09-22, the operator confirmed a 30% markup on provider prices.
The operator selected all providers and their supported operations.
The implementation must use one shared billing contract across providers.

The latest operator instruction selects advertised pricing for Responses image generation and editing.
This decision replaces the earlier actual-discounted-cost requirement for this route.
Apply the 30% markup to the published pricing schedule and reported native quantities.
Use standard image-input rates when the agreed schedule does not pass through cache discounts.
Keep absent cache measurements unknown. Do not describe the advertised-rate calculation as an exact provider invoice amount.

The minimum funding amount is USD 5. Customers can spend their balance down to USD 0.
The service does not require an unspent USD 5 reserve.
The operator selected Paddle for payments. The service must obey the applicable Paddle financial policies.

On 2026-12-07, the operator made these launch decisions for prepaid provider access:

- Enable every catalog text offering whose price bounds a funds reservation.
- Give every signed-in account prepaid provider access to the enabled offerings. F132 implements this decision. The tenant owner selects prepaid access for each provider. See [F065 Resource State](#f065-resource-state).
- The platform absorbs the provider cost of failed provider work. A customer cancellation is charged for measured usage. See [Failed Work Settlement](#failed-work-settlement).
- Absorbed cost has no per-account limit. The [operational financial signals](#operational-financial-signals) alert the operator.
- Retain platform financial records for seven years.
- Checkout adds tax to the funding amount. The live Paddle price uses tax mode `external`.
- Paddle fees reduce platform proceeds. The customer receives the full funding amount as credit.

The operator required reuse of the existing PoodleScanner and Hecate integrations and implementation approaches.
LLM Proxy has a browser application. Native mobile applications are outside this scope.

On 2026-09-23, the operator selected the existing Ledger account model and balance conservation for acceptance.
Use the existing append-only journal and verify each account balance against its recorded financial effects.
Include exact remainders, active reservations, and payment reversal holds in these checks.
F069 must extend conservation checks to payment credits, refunds, reversals, and recovery.

```text
customer_price = provider_price * 1.30
               = provider_price * 13 / 10
```

For example, a provider cost of USD 1 produces a customer price of USD 1.30 before monetary rounding.
The markup calculation uses provider prices before payment fees, taxes, or other platform expenses.
The service must retain those amounts separately from provider costs and customer usage charges.

F067 must retain the exact calculation until its specified monetary rounding boundary.
Each accepted request must retain its provider rates and customer rates in one immutable price snapshot.
Later catalog changes must not change an accepted price snapshot.
Unavailable provider rates must remain unavailable for hosted admission.
This restriction is an admission requirement, not a reduction of provider scope.
Each supported provider and operation requires metering, bounded pricing, and qualification evidence.
Missing evidence remains an explicit implementation or qualification gap.
Provider additions must use the same financial contract.

## Exact Rating and Ledger Amounts

Provider rates use exact decimal strings. Customer rates use the exact multiplier `13/10`.
The rating result retains reduced rational amounts for provider costs and customer charges.
A minute has 60 seconds. An hour has 3600 seconds.
The catalog uses `USD/1M_tokens` for one million tokens.
Cache storage uses `USD/1M_token_hours` and measured token-seconds.

A priced child replaces its part of an inclusive parent quantity.
Reasoning tokens that remain part of output tokens do not create another charge.
Unknown required quantities prevent settlement. They do not become zero quantities.
A provider minimum applies before the customer markup.

Ledger entries use integer USD cents. The maximum entry is `9223372036854775807` cents.
Settlement adds the retained account remainder before conversion to cents.
Settlement rounds down once and retains the exact remainder, which is less than one cent.
Settlement consumes the calculated rational directly and preserves it for the settlement record and tenant usage.
F068 must commit the remainder and the ledger entry in one transaction.
An exact usage credit reduces this remainder before it credits whole cents.
The conversion preserves the same fractional accounting boundary:

```text
residual = previous_remainder - exact_credit
credited_cents = max(0, ceil(-residual * 100))
next_remainder = residual + credited_cents / 100
```

The credit transaction retains the previous remainder, next remainder, and credited cents.
The credit calculation retains its parsed amount with the cent effect and next remainder. Tenant accounting reuses that amount.
Public amounts and stored remainders retain their boundary validation.
The next remainder stays below one cent.
Original provider costs, charges, and settlement records remain unchanged.

The reservation estimate rounds up to cents and includes each authorized attempt.
An upper bound for cached tokens does not establish a cache discount.
An unknown component bound or an amount above the ledger limit prevents authorization.

Provider services keep their prices in their catalog service declarations.
The shared price index uses the provider, an empty model, and the operation for each service.
Exact price selection and rating use that index for both model offerings and services.
Service snapshots preserve rates, conditions, markup, and unknown usage under the same financial rules.
Unavailable service prices retain their declared source and reason.
Price lookup alone does not qualify a service for hosted execution. Native metering and bounded admission remain required.

### Text Price Admission

Text admission bounds the usage of each authorized attempt.
Hosted configuration retains the resolved text offering and its validated service conditions for price admission.
HTTP adapters validate the requested output limit before financial admission.
Price admission uses the retained scope without repeated offering lookup or condition validation.

The catalog input ceiling is the smallest fixed input-token or context-token limit.
Input tokens are part of the total context, so both limits apply.
A scope with several attempts uses the catalog input ceiling and the model output limit for each attempt.
That output bound includes increases that a continuation can make after an empty response.

A single-attempt scope sizes the bounds from the validated request:

- The input bound is the canonical request intent length in bytes plus 4,096 tokens, within the catalog input ceiling.
  Each text token covers at least one UTF-8 byte, and the canonical intent contains every message, the tenant system prompt, the tool contract, and the structured output schema.
  The 4,096 tokens cover the chat template and tool instructions that the provider adds.
- A request with an attachment or provider web search uses the catalog input ceiling.
- The output bound is the requested output limit for `openai_responses` and `anthropic_messages`, within the model output limit.
  These protocols count reasoning and thinking tokens inside that limit.
  Other protocols and a request without an output limit use the model output limit.
- A separate reasoning quantity uses the model output limit.

Each cache quantity uses the input bound as its upper bound. The input bound also selects the input-token tier.
The request intent determines the bounds, so quote creation, quote execution, and replay retain the same price snapshot.
Usage above an accepted bound becomes `limit_unresolved`, and the reservation waits for reconciliation.
The input bound assumes that a provider counts at most one token for each UTF-8 byte of the request text and adds at most 4,096 tokens.
The provider enforces the catalog input ceiling but not this bound. A tokenizer that expands normalized text can exceed it, after the platform has paid the provider.
`make hosted-financial-signals` reports the held reservation and the known platform exposure. I360 tracks provider token-count evidence for the bound.
`TestHostedTextProviderBodiesDoNotRepeatCanonicalPayload` verifies that no packaged text protocol sends a caller payload more often than the canonical intent contains it.
`TestHostedRuntimeFundsOrdinaryRequestFromMinimumPurchase` verifies over HTTP that a USD 5 balance completes an ordinary `gpt-6.2-sol` request at catalog prices.

Without a fixed input or context limit, admission fails. A missing model output limit also prevents admission.
Provider search requires a fixed call limit, an exact call price, and a protocol that enforces the limit.
An exhausted attempt limit returns HTTP 409 with `usage_journal_conflict` before another provider call.

The calculation tests use the public Go package interface and local catalog fixtures.
The HTTP tests use local SQLite storage and the management API.

### Retained Prices and Charges

The admission transaction stores the selected provider rates, customer rates, markup, component bounds, and attempt limit.
The price snapshot retains its catalog revision and source evidence.
Later catalog or markup changes cannot replace accepted prices.
The rating worker reads retained prices without a current catalog dependency.
Each component retains all active input-token tiers in its `rates` array.
Measured input selects the tier at settlement. The reservation covers every tier within the accepted input bound.
A gap in that range prevents admission. Later price expiry does not invalidate an accepted snapshot.

Text price bindings use the existing native protocol meters and catalog components.
Responses and Chat Completions subtract priced cached input from inclusive input tokens.
Anthropic cache reads and writes remain separate from ordinary input.
Its five-minute and one-hour cache writes use their separate catalog rates.
The `additional_dimension` field identifies a separate native quantity that contributes to the same rate.
The calculation adds only disjoint quantities with the same unit. It rejects quantities already included in each other.
Missing contributions prevent settlement. The original journal quantities remain unchanged.

Google output prices include thinking tokens, which its native usage reports separately from visible output.
The Google bindings add `reasoning_tokens` to `output_tokens` before the output charge calculation.
See the [Google pricing contract](https://ai.google.dev/gemini-api/docs/pricing) and [native usage fields](https://ai.google.dev/api/generate-content#UsageMetadata).
The current Google input price components use the native input total, with priced cached tokens removed once.

Gemini Interactions supports implicit caching without explicit cache resources.
See the [Google cache contract](https://ai.google.dev/gemini-api/docs/caching).
The current Google adapters do not allocate or reference explicit cache resources.
Their snapshots retain `cache_storage` under `excluded_components` instead of inventing a zero storage measurement.
The `zero_dimensions` field requires reported zero tool input until provider-tool pricing is qualified.
Nonzero or unknown tool input prevents settlement. Vertex can omit a zero count under [Omitted Zero Counts](#omitted-zero-counts). These conditions also apply after restart.

OpenAI Responses search uses the native `web_search_calls` quantity and a selected `USD/call` rate.
The catalog must declare a fixed `web_search_calls` limit in `calls`.
The transport reads that accepted bound before each generation and sends it as `max_tool_calls`.
This also applies to continuations. Polling does not start a new generation.
The [OpenAI request contract](https://developers.openai.com/api/reference/cli/resources/responses/methods/create) defines this limit across built-in tools.
The reservation covers the initial input pass and one additional full input pass per authorized tool call.
It includes call charges and the output bound for each authorized attempt.
Missing search evidence prevents settlement. Usage above the accepted bound remains unresolved.
When search is disabled, the snapshot records `web_search_calls` under `excluded_components`.

Search content has a token cost in addition to the tool call cost.
See [OpenAI tool prices](https://developers.openai.com/api/docs/pricing).
Model qualification must verify the native token totals and any fixed-block search charges.
The current search acceptance tests use controlled prices and protocol responses.
Mixed response output counts only search actions. Missing tool types, actions, or identities retain an invalid quantity without an inferred count.
HTTP tests verify these cases, private-content exclusion, and replay without another provider call.
Production search rates and model-specific token rules still require qualification.

Media bindings use the native quantity and an explicit catalog conversion rate.
Dictation duration uses seconds with the selected per-second, per-minute, or per-hour rate.
Token prices require native token measurements. The calculation never converts tokens into an estimated duration.
Image prices use separate input and output text and image token quantities.
ElevenLabs `character_cost` and FAL `billable_units` require an explicit `USD/provider_unit` rate.
Provider units have no implicit currency or duration value.
Dictator speech can use measured output duration with a catalog time rate.
Dictator input operations use exact decoded input duration with a per-second, per-minute, or per-hour rate.
Missing measurements prevent settlement. An unsupported component prevents price admission.
Controlled HTTP tests cover dictation, ElevenLabs speech, and Images charges.
Image tests also verify duplicate delivery and usage above the accepted bound.
Media admission constructs bounds from fixed catalog limits for each priced native dimension.
Limit identifiers match native dimensions, such as `audio_seconds`, `input_image_tokens`, or `character_cost`.
Catalog units are `seconds`, `tokens`, and `provider_units` for those examples.
A missing limit, an account-dependent limit, or an incompatible unit prevents admission before provider dispatch.
The media API returns HTTP 422 with `media_operation_unavailable` in these cases.
Billing limits do not replace the capability limits that validate request controls.
The retained snapshot contains all selected bounds and the authorized attempt count.
The database adapter keeps the calculated maximum as an exact numeric amount after it checks the retained price document.
Rating and exposure use this amount within the same transaction. Exposure does not read and decode the price a second time.
Invalid retained prices return HTTP 500 with `usage_journal_unavailable` and prevent settlement until the original data is restored.
These tests use fixture prices and limits. They do not qualify production prices or provider limit enforcement.
Publish only verified provider ceilings or enforced request ceilings as billing limits.
A desired spending budget does not establish a usage ceiling.

The journal delivery transaction records one charge per attempt and observation.
The charge, settlement effect, and delivery acknowledgment share one transaction.
A storage failure during settlement rolls back the charge and leaves the observation pending.
Insufficient funds after a payment reversal produce a `settlement_insufficient_funds` reconciliation case.
The transaction keeps the usage evidence and acknowledges its delivery.
The reservation and account remainder stay unchanged. No settlement debit or release remains.
The affected request requires financial resolution. Reconciliation continues, and the HTTP service stays available.
The accepted attempt limit prevents another attempt from being prepared or dispatched.

Customer usage credits use separate adjustment records. The original rating and incurred provider cost remain unchanged.
Each adjustment has an account-scoped event identity, a positive exact credit, a reason code, and a creation time.
A repeated event has no additional effect. A changed event with the same identity fails.
The account lock serializes concurrent credits. Total credits cannot exceed the original customer charge.
Only a resolved charge can receive a usage credit.
Net charge calculation validates retained amounts and keeps its result as an exact rational through settlement.
The database decoder keeps validated numeric amounts for charge summaries and financial exposure calculations.
These calculations reuse the amounts without parsing the public string representation again.
The HTTP response boundary encodes this result as numerator and denominator strings.

The adjustment record and its settlement callback share one transaction.
A failed callback rolls back the adjustment. F068 connects this callback to the shared Ledger service.
The command is an internal financial interface. The customer HTTP resources remain read-only.
Paddle funding reversals remain separate F069 operations.

Charge responses retain `customer_charge` as the original charge.
They also expose `customer_adjustments` and `net_customer_charge` after those credits.
An unresolved charge has no net amount. A full credit leaves a zero net amount and retains the provider cost.
HTTP tests verify partial and full credits, event replay, restart recovery, account isolation, settlement failure, and concurrent over-credit rejection.
Database read and write failures roll back the credit, Ledger entries, receipt, and account remainder together.
A retry through a reopened database applies the credit once.

Each request has a charge summary across all its attempts.
The summary reads the request, attempts, charges, and credits from one database snapshot.
It adds exact amounts without rounding. Customer credits do not change the provider cost or original customer charge.
The customer summary includes charge-level adjustments and audited request credits from the public `funds-credits` resource.
Each retained request credit must pass the existing validation for exact amounts, Ledger cents, and account remainders.
Invalid evidence or a failed credit read prevents publication of a partial customer summary.
Financial exposure reads use the shared usage totals before later request credits. Those credits do not change the original reservation or authorization limit.

The `pending` state has no final totals.
It covers active work, unpublished results, and charges that await delivery.
The `unresolved` state has no customer totals. It retains the complete provider cost when that cost is known.
Missing usage of completed work, uncertain media results, and unresolved charge policies prevent a final customer total.
Settled failed work has the `rated` state and zero customer totals under [Failed Work Settlement](#failed-work-settlement). A charge resource with a rated price also shows a zero customer charge. An unrated charge resource keeps its null price and its unresolved state.
The `rated` state reports provider cost, original customer charges, customer credits, and net customer charges.

The account owner can read these resources:

| Method | Resource | Result |
| --- | --- | --- |
| `GET` | `/api/management/billing-accounts/{billing_account_id}/charges` | A page of at most 100 charges. |
| `GET` | `/api/management/billing-accounts/{billing_account_id}/charges/{charge_id}` | One charge with itemized calculations and evidence identifiers. |
| `GET` | `/api/management/billing-accounts/{billing_account_id}/requests/{request_id}/charge-summary` | Exact totals across the request attempts and credits. |
| `GET` | `/api/management/billing-accounts/{billing_account_id}/price-snapshots/{price_snapshot_id}` | The prices and bounds accepted for a request. |

The charge page uses ascending identifiers and a cursor.
The responses omit provider request identifiers, credentials, and request content.
Exact amounts use rational strings. The `reserved_cents` value is also a string.

Only the `rated` state permits a customer charge and a settlement call.
The `usage_unresolved` state retains unknown required quantities without a zero-cost assumption.
The `policy_unresolved` state retains known provider costs when failed work requires a customer policy decision.
The `limit_unresolved` state retains costs above an accepted component or attempt bound.
Unresolved states expose a null `customer_charge` and do not call settlement.
Their `rating` field retains the available calculations under the accepted prices.

Typed price conditions now supply token ranges, cache classes, service tiers, regions, and effective intervals.
F067 constructs native quantity bounds from fixed catalog limits and retains them with accepted prices.
Production qualification must verify each offering's prices, measurements, and enforced limits before hosted activation.
F068 connects the admission and settlement callbacks to shared Ledger transactions.

## Paddle Payment Contract

The following references were verified on 2026-09-22.
Paddle supports prepaid credit purchases with balances maintained by the application.
F069 must use one-time purchases for funding. F068 remains authoritative for spendable funds.
See [Paddle for AI companies](https://developer.paddle.com/get-started/how-paddle-works/ai-companies/).

Paddle acts as merchant of record for customer purchases.
Its financial records supply transaction amounts, tax, fees, and payout evidence.
The platform must retain the actual Paddle account and environment identity.
See [Paddle financial responsibilities](https://www.paddle.com/resources/paddle-heavy-lifting-finance).

Credit a funding order only after verified `transaction.completed` evidence matches its account, amount, and currency.
Bind each transaction to one funding order before crediting the account.
Use the latest successful payment `captured_at` as the receipt `paid_at` time.
Make sure each capture time is not later than the transaction `updated_at` timestamp.
The transaction contract has no `completed_at` field.
Retain tax, Paddle fees, customer credit, and payout amounts separately.
See [completed transactions](https://developer.paddle.com/webhooks/transactions/transaction-completed/).

Verify `Paddle-Signature` against the raw request bytes before JSON parsing.
Persist verified events before returning successful acceptance.
Deduplicate `event_id` and each transaction effect independently.
Use `occurred_at` and verified entity state when events arrive out of order.
See [signature verification](https://developer.paddle.com/webhooks/about/signature-verification/) and [webhook delivery](https://developer.paddle.com/webhooks/about/how-webhooks-work/).

Refund eligibility must obey the Paddle Buyer Terms and Refund Policy applicable to the purchase.
The customer interface must link to Paddle support and the applicable refund terms.
Do not promise unconditional refunds or reject mandatory refund rights because credits were consumed.
See [Paddle Refund Policy](https://www.paddle.com/legal/refund-policy).

Use Paddle adjustment resources for full refunds, partial refunds, and chargebacks.
Keep `pending_approval`, `approved`, `rejected`, and `reversed` distinct from local funding states.
A pending refund must hold the affected funds against new usage.
An approved adjustment must produce one compensating ledger effect.
A rejected refund must release its unused hold without recording a completed refund.
Chargeback warnings, chargebacks, and their reversals require distinct durable effects without duplicate deductions.
See [transaction adjustments](https://developer.paddle.com/build/transactions/create-transaction-adjustments/) and [adjustment events](https://developer.paddle.com/webhooks/adjustments/adjustment-created/).

Paddle customer credit balances serve transaction adjustments and subscription changes.
They do not replace the platform usage balance.
See [Paddle credit balances](https://developer.paddle.com/build/customers/get-customer-credit-balances/).

Retain financial records when customer access ends. Archive Paddle resources where its API requires retention.
Paddle reports five-year retention for certain transaction data after a buyer deletion request.
Its privacy policy also accounts for applicable legal periods and ongoing disputes.
These sources do not define a universal deletion date for the platform usage journal.
On 2026-12-07, the operator selected a seven-year retention period for platform financial records.
Specify dispute holds and authorized deletion procedures before the platform deletes any financial record.
See [entity retention](https://developer.paddle.com/api-reference/about/delete-entities/), [buyer deletion](https://www.paddle.com/help/manage/your-customers/requesting-buyer-data-deletion), and [data retention](https://www.paddle.com/legal/privacy).

## Component Ownership

### F065 Resource State

The development API has billing account, platform connection, hosted access grant, prepaid access, and tenant assignment resources.
The browser supports account creation, prepaid provider selection, and tenant API access without customer provider credentials.
The tracked configuration connects the offerings in [Normal Hosted Runtime](#normal-hosted-runtime) to financial admission.

`hosted.offerings` in the service configuration is the only source of enabled offerings.
Each enabled offering names an exact model or a provider service and its permitted operation.
A service entry omits `model`. This omission does not enable all models.
The current provider catalog controls which operations belong to a model or a service.
A provider accepts prepaid balance when it has enabled offerings and a platform connection.
Each provider has at most one platform connection. A second creation request returns HTTP `409`.
Each tenant profile lists the enabled offerings of these providers in `prepaid_offerings`.
A catalog revision does not change an assignment or its grant. Admission checks each request against the current enabled offerings.

The tenant owner selects prepaid access for one provider with `PUT /api/management/tenants/{tenant_id}/connections/{provider}` and the body `{"kind": "prepaid_access"}`.
The selection requires the owner's billing account, enabled offerings, and the provider's platform connection. Otherwise it returns HTTP `409`.
The selection issues an active hosted access grant and assigns it to the tenant in one database transaction.
A repeated selection keeps the current assignment.
Detachment revokes the grant. The grant revision and its audit record change in the same transaction.
A revoked grant cannot return to active state. A new selection issues a new grant.
Customers can read only their own grants. Their responses omit platform connection identifiers and operator audit details.
Tenant deletion returns a conflict when the tenant has hosted grant history, including revoked grants.
This conflict preserves tenant identity and its audit records.

Each billing account has one prepaid access state: `active` or `suspended`.
The account owner and operators read it with `GET /api/management/billing-accounts/{billing_account_id}/prepaid-access`.
Only operators change it with `PATCH` on the same path. The request requires `state`, the current `revision`, and a `reason`.
The state and its audit record change in one database transaction.
A suspended account keeps its assignments and defaults. Admission rejects its new work with HTTP `403`.
Suspension does not change customer connections.

The grant does not authorize execution by itself.
Admission also checks the enabled offerings, the prepaid access state, credential qualification, pricing, metering, funds, tenant limits, and the hosted activation gate.

Each tenant assignment selects `account_connection` with a connection `resource_id`, or `prepaid_access`.
The assignment list reports the grant identifier as the `resource_id` of a `prepaid_access` assignment.
Database constraints reject simultaneous assignments for the same tenant and provider.
The customer must detach the current resource before selecting another resource.
A tenant can use customer connections for some providers and prepaid access for other providers.
Hosted profiles retain customer model and prompt settings without platform credentials.
Selection keeps a saved text model that is an enabled offering. Otherwise the profile receives the catalog default text model when it is enabled, or no model.
The browser lists each provider that accepts prepaid balance, its enabled offerings, and the saved assignment.
Customers save text, transcription, and speech defaults from the enabled offerings of an assigned provider.
Selection sets an unset tenant default only to an enabled offering. See [Defaults after assignment](tenant-connections.md#defaults-after-assignment).
The server validates each written default against the enabled offerings without exposing platform credentials.
Startup accepts a saved prepaid default that the current configuration no longer enables. Admission rejects requests outside the enabled offerings.

The F132 startup step replaces operator-created grants with system-issued grants once.
It runs only when the grant table has the `catalog_revision` column.
It requires zero journal requests and at most one platform connection for each provider. Otherwise startup stops without changes.
It clears tenant defaults that name a provider with a hosted assignment. It deletes hosted assignments, grants, grant audit records, and retained grant creation responses.
Each affected tenant owner selects prepaid access again. I361 removes this step after the production database runs it.

### F066 Journal State

The development API has account-owned request collection and detail resources.
The collection uses a cursor and ascending request identifiers.
The browser client reads these resources through the authenticated management API.
The responses omit platform connection identifiers, worker claims, request content, and private provider identifiers.

Journal admission retains one request for each tenant and idempotency key.
Changed request intent produces a conflict.
Admission selects the active grant and qualified credential version before it records the request.
The reservation operation and request creation use the same database transaction.
A reservation failure rolls back both effects.

Each attempt requires a current worker claim and an active, assigned grant before dispatch.
The journal records dispatch intent when a request leaves the provider queue, before the caller can send provider work.
A request that never leaves the queue keeps a prepared attempt. Its reservation returns in full.
A second dispatch for the same attempt produces a conflict.
Recovery marks expired, unobserved dispatches as uncertain and creates a reconciliation case.
Recovery does not change requests with live worker claims.

Usage observations retain decimal quantities, source fields, adapter revisions, and inclusion relations.
Missing quantities have an explicit unknown reason. They are not measured zero, except for the [omitted zero counts](#omitted-zero-counts) that a provider protocol defines.
Unknown usage prevents a new continuation attempt.
The observation and its delivery record use the same database transaction.
The accounting effect and completed delivery also use one database transaction.
Database tests verify rollback, repeated delivery, and retained evidence after the database connection closes and reopens.

An admitted text execution records provider attempts through the shared HTTP transport.
Controlled HTTP tests supply the financial authorization operation.
Each continuation and synthesis call has its own attempt.
Provider polling keeps the existing attempt and its private provider identifier.
Local journal and authorization failures stop provider polling without another status request.
The response keeps the original failure code. A provider identity conflict returns HTTP 409 instead of a timeout.
Provider transport failures retain the existing retry policy for read-only status requests.
File staging and cleanup do not create generation attempts.

A lost response leaves an uncertain attempt and a reconciliation case.
Invalid JSON produces unknown usage.
A grant denial during synthesis produces HTTP `403` and prevents another provider call.
These tests do not prove financial admission or live provider qualification.
Financial admission, usage extraction for all operations, execution recovery, and financial settlement remain incomplete.

### Customer Journal Views

Billing history reads hosted request history from the owned billing account.
Each request has separate collections for attempts, usage observations, and reconciliation cases.
The collections use ascending opaque identifiers and cursor pagination with at most 100 records per response.
The browser loads each additional page only when the customer requests it.

The browser updates the loaded pages every 30 seconds while the application is visible.
It also updates them when the application receives focus.
Successful updates preserve the selected request and its loaded evidence pages.

The account and request ownership checks apply to every collection read.
Journal GET requests do not change retained evidence. Responses use `Cache-Control: no-store`.
Provider identifiers, source fields, adapter details, and private resolution notes stay private.
Invalid retained evidence produces `usage_journal_unavailable` with HTTP `500`.

Usage values remain exact decimal strings through the API and browser.
Unknown measurements retain their reason and have no numeric value.
The browser shows inclusion relations to distinguish a quantity from its inclusive parent.
Execution completion and complete usage do not establish a final customer charge.

The usage journal reads request totals from the existing `charge-summary` resource.
It shows the provider cost, customer charge, customer credits, and net charge when those amounts are available.
Pending and unresolved totals remain explicit. The browser does not display an unknown charge as zero.
The `charges` collection supplies itemized usage, customer rates, minimum adjustments, and approved credits with cursor pagination.

The browser validates financial responses before display and formats exact integer fractions without floating-point conversion.
The display uses at most six decimal places and marks nonterminating or smaller fractions as approximate amounts.
Values below USD 0.000001 display `Less than $0.000001`.
Each amount retains its exact numerator and denominator in its title.
A failed charge read removes the prior charge list and shows an error.
The next automatic update reads the charges again.

The request children are `attempts`, `observations`, and `reconciliation-cases` under the current account request resource.
The browser shows open and resolved cases through safe identifiers and reasons.
The public case reasons include unknown usage, unknown dispatch outcome, unknown execution outcome, and missing execution result.
The missing-result reason is `execution_result_unknown`. It identifies completed provider work whose result was not durably published.
This case remains visible after recovery and does not authorize another paid execution.

HTTP acceptance verifies account isolation, pagination, private-field omission, exact quantities, and unchanged journal records.
Browser acceptance covers desktop and phone widths, additional pages, failed reads, and rejection of numeric measurement values.
It also covers itemized charges, customer credits, unresolved totals, large amounts, and exact fractions through controlled financial responses.
F066 remains open. The tracked runtime configuration enables the offerings in [Normal Hosted Runtime](#normal-hosted-runtime).

### Normal Hosted Runtime

The optional `hosted` configuration selects exact offering scopes for financial admission.
Omit this configuration to keep hosted execution disabled.
An explicit `hosted` block requires a nonempty offering list. The CLI rejects an empty object before service startup or database creation.
The normal server connects native text, client protocols, MCP, and dictation to the existing completion coordinator.
That coordinator retains request identity, reserves Ledger funds, enforces attempt limits, and preserves uncertain outcomes.
The normal financial worker records charges and settles completed usage.
The normal media service uses the same price and Ledger admission components before it queues an operation.
The media worker checks the saved request controls and financial reservation before dispatch.
The media constructor attaches hosted financial admission before workers can start or resume queued operations.
Restart preserves the configured scope for accepted operations.
The server keeps customer-owned assignments separate from this hosted path.

The following shape selects the controlled text fixture. It does not qualify a published offering:

```yaml
hosted:
  offerings:
    - provider: openai
      model: gpt-6.2-sol
      operation: text
      maximum_attempts: 1
      conditions:
        billing_mode: standard
        service_tier: standard
```

Each scope requires a canonical provider, model or service, operation, positive integer attempt count, and exact categorical price conditions.
For a model-free service, omit `model` and identify the catalog operation.
The server rejects duplicate scopes and unknown provider, model, or operation selections.
It also rejects noncanonical identifiers, invalid price conditions, and fractional or quoted attempt counts.
Effective intervals, token ranges, cache classes, rates, and the approved markup remain in the catalog and retained price snapshot.
The configuration cannot supply replacement rates or a customer markup.

An active grant and qualified platform credential remain necessary for each request.
A configured scope still requires available rates, measured billing dimensions, and fixed catalog bounds before dispatch.
The request supplies its search selection and output limit to the existing price calculation.
Image price conditions for quality and resolution must match the normalized request controls.
Other request conditions require a codec-specific mapping before the server can use their rates.
The request retains the resulting price snapshot and funds reservation in one transaction.
An omitted hosted configuration or unlisted scope rejects hosted execution.
After restart, these restrictions also reject queued hosted media before provider dispatch.
Financial reconciliation releases the unused reservation. Restoring the scope cannot repeat the failed operation or its financial effects.
Unavailable pricing produces `financial_admission_unavailable`. Insufficient funds produce `insufficient_funds`.
These rejected requests cause no upstream work.

Controlled normal-runtime HTTP acceptance verifies disabled activation, unlisted scopes, unavailable prices, and unfunded rejection.
It also verifies one funded execution, idempotent replay, automatic settlement, and the exact fractional remainder.
Media acceptance verifies these effects through the normal HTTP listener, worker, and financial settlement process.
It also verifies zero provider calls for an image request with an unmatched quality condition.
Run `make test-hosted-runtime` for configuration and normal-runtime acceptance.
The broader `make test-hosted-billing` target includes these tests.

#### Complete Text Catalog Acceptance

`TestHostedRuntimeTextCatalogFinancialAcceptance` derives its scope from every enabled text offering in the current catalog.
It runs the normal server, provider adapters, financial worker, shared Ledger, and management charge resources.
Controlled upstream responses supply native protocol quantities. Explicit fixture prices and ceilings keep actual supplier qualification separate.
The fixture routes every selected transport to its local protocol server through the existing endpoint configuration.

Each offering must reject unfunded requests through `/`, `/v2`, `/v1/chat/completions`, and `/v1/responses` without upstream work.
Each interface then submits funded work. The same intent replays through all four interfaces without another provider call.
The upstream fixture verifies the selected native model and platform credential.
Public charge pages must show one exact provider cost and customer charge for each accepted request.
The fixture covers cache reads, Anthropic cache lifetimes, and separate Google reasoning tokens.
The final Ledger balance must equal verified funding minus all whole-cent charges, with the exact remaining fraction retained.
All reservations must be released after automatic settlement.

The same runtime fixture checks image and audio inputs through `/v2` for each offering that declares those inputs.
It sends ordered PNG images, WAV audio, and mixed image/audio messages through the existing provider adapters.
The provider fixture verifies the original media bytes and their order, alongside the native model and platform credential.
Google fixtures report separate input token quantities for the supplied media types within the exact input total.

Each media case verifies unfunded rejection, exact charges, automatic settlement, and replay without another provider call.
Removed media, changed bytes, and changed attachment order must return HTTP 409 under the accepted key.
Response bodies must not expose the input media. The final account balance and exact remainder must explain every charge.

Run `make test-hosted-runtime` for this matrix and the normal text, image, dictionary, and CLI checks.
This matrix does not establish actual supplier prices, account limits, connectivity, or invoice agreement.
Other operations and separate live qualification remain subject to the complete F070 acceptance requirements.

The rendered funded usage flow passed controlled browser acceptance. Actual provider-operation qualification remains separate from the completed F070 development acceptance.
All existing providers and supported operations remain in scope.
The tracked configuration enables every catalog text offering whose price bounds a funds reservation. Each scope uses one attempt and the catalog service conditions of its price.
I357 tracks priced offerings with missing token ceilings, incomplete rate schedules or unavailable billing quantities.
`TestPackagedHostedScopesCoverEveryBoundedTextOffering` keeps the packaged scopes equal to this set. A catalog change that adds or removes a qualifying offering must update `configs/config.yml` in the same change.
Text admission sizes each reservation from the request (see [Text Price Admission](#text-price-admission)).
`TestHostedRuntimeFundsOrdinaryRequestFromMinimumPurchase` checks a controlled minimum purchase. The packaged scope test checks reservations at each rate transition in the shipped catalog. Request limits can lower the output allowance for OpenAI Responses and Anthropic Messages. Other codecs retain the model output limit.
Each request also requires an active hosted access grant and a qualified platform connection for its provider.
Each scope permits one attempt. A request that needs an empty-response retry or another continuation attempt fails. I358 owns continuation attempts.
Gemini Developer API 3.6 and 3.8 Flash switch rates at `2027-01-01T00:00:00Z`. Prepaid admission continues across the boundary. The Developer API Gemini 4 routes and Vertex Project Neon and Hydrogen have a different boundary at `2027-01-12T00:00:00Z`. At that time new prepaid requests fail admission until the meter and prices cover the [automatic cache writes](https://aistudio.google.com/docs/caching#gemini-4-caching-pricing-changes). I357 tracks this work. Accepted requests retain their original price snapshots.

### Hosted Text Identity

The development text coordinator uses database admission and the existing text request store.
Native text, MCP, Chat Completions, and Responses use one normalized request intent.
Hosted text requires one tenant-scoped `Idempotency-Key`.
The intent includes resolved messages, media content digests, tools, schema, and generation controls.
The journal keeps the execution identifier, catalog revision, grant revision, and credential version selected at admission.

Only the current journal worker can dispatch the accepted execution.
Concurrent duplicates return HTTP `202` with the original execution identifier.
Identical completed requests return the saved result without provider dispatch.
Changed intent returns HTTP `409`.
Client result identifiers and timestamps use the accepted execution receipt during replay.
Structured JSON remains the validated JSON result.

The existing `GET /v2/requests` resource reads hosted state through the journal.
A saved hosted completion contains `text`, optional `tool_calls`, and optional operational `usage`.
This usage field does not supply financial evidence.
An uncertain journal receipt produces HTTP `409` even when the response store recorded a transport failure.
After result expiry, HTTP `410` reports `hosted_result_expired`. The journal identity remains and prevents another execution.
Grant revocation prevents new work but does not remove a saved result.
Native text and dictation replays use the durable failure envelope for retained HTTP 502 failures.
Client protocol replays use their existing error envelope. Neither replay sends another provider request.

Without an explicit `hosted` configuration, the router does not install financial authorization.
It denies hosted text with HTTP `403` after request validation.
MCP uses the `idempotency_key` tool input for the same tenant-scoped identity.
Concurrent duplicates return the retained execution identifier with `state: dispatched`.
Uncertain outcomes return the retained identifier and an explicit tool error.
Go, Python, and the CLI accept a request key without a structured-output schema.
The clients preserve pending states and recognized hosted error codes.
Media admission now uses the existing operation identity in controlled HTTP tests.
Controlled acceptance covers all active text offerings through their declared provider codecs.
Each route retains exact usage and one execution across replay.
Request timeout and client disconnect after dispatch retain the journal outcome, and the hold returns under [Failed Work Settlement](#failed-work-settlement).
Replay cannot repeat this provider work.
Image editing acceptance covers both Images and Responses through the existing adapter.
Financial admission and settlement remain with F067 and F068.

### Reported Provider Cost

The xAI Responses meter retains `usage.cost_in_usd_ticks` as `provider_cost`, with the unit `usd_tick`.
The [xAI cost contract](https://docs.x.ai/developers/cost-tracking) defines 10000000000 ticks per USD.
This reported amount includes applicable discounts and provider tool costs.
The journal keeps the exact integer separately from token measurements. It does not round or calculate customer charges.
F067 must distinguish reported provider cost from calculated provider cost and apply the selected customer price schedule.

Missing cost fields remain unknown. Negative, fractional, and nonnumeric values produce `invalid_quantity`.
HTTP tests verify exact large values, zero, missing and invalid costs, and replay without another provider request.
Reported cost remains available after provider rejection or contradictory token measurements.

### Omitted Zero Counts

Two text protocols omit a token count when its value is zero. The meter records zero for these counts only under the following conditions.

| Protocol | Omitted counts | Condition |
| --- | --- | --- |
| Vertex GenerateContent | Output, cached input, reasoning, and tool input tokens | `totalTokenCount` equals the sum of the reported input, output, reasoning, and tool input counts. |
| OpenAI Chat Completions | Cached input tokens | The input count is known. |

A Vertex subdivision without its inclusive count contradicts a zero value, so the count stays unknown.
Google defines the [total as the sum of these four counts](https://docs.cloud.google.com/gemini-enterprise-agent-platform/reference/rest/v1/GenerateContentResponse).
The [ProtoJSON format](https://protobuf.dev/programming-guides/json/) permits omission of zero values.
Meta documents a [default of zero](https://dev.meta.ai/docs/api-reference/chat-completions/schemas) for this optional count.
Z.AI documents the [same field](https://docs.z.ai/guides/capabilities/cache) and gives no rule for its omission. B431 owns the live check.
Kimi can report cached input in `usage.prompt_tokens_details.cached_tokens` or in `usage.cached_tokens`. Two different values produce `invalid_quantity`. See the [Kimi chat contract](https://platform.kimi.ai/docs/api/chat.md).
The adapter revision of both meters is `2`. Observations of revision `1` remain unchanged.
Every other protocol leaves an absent count unknown.

### Cache Lifetime Evidence

The Anthropic Messages meter retains separate five-minute and one-hour cache writes as exact token quantities.
The dimensions are `cache_write_5m_tokens` and `cache_write_1h_tokens`. Both belong to the inclusive `cache_write_tokens` total.
Cache writes and cache reads remain separate from ordinary input tokens.
The [Anthropic cache contract](https://platform.claude.com/docs/en/build-with-claude/prompt-caching) defines these inclusion rules and response fields.
F067 must select lifetime-specific rates without charging both a subdivision and its inclusive total.

The shared token meter validates inclusive counts and complete partitions before it records usage.
Contradictory counts become unknown quantities with `invalid_quantity`. Numeric source evidence remains available for reconciliation.
Missing lifetime fields remain unknown, including when the provider reports a cache-write total.
HTTP tests verify exact values, zero, missing subdivisions, contradictory sums, private-field omission, and replay without repeated dispatch.

### Google Modality Evidence

Gemini Interactions and Vertex GenerateContent use one shared reader for provider token arrays.
The reader retains exact counts for text, image, audio, video, and document inputs and outputs.
Cache and tool input subdivisions retain their respective inclusive totals.
The [Interactions response contract](https://ai.google.dev/api/interactions-api) defines the lowercase modality names and usage arrays.
The [Vertex modality contract](https://docs.cloud.google.com/gemini-enterprise-agent-platform/reference/rest/v1/ModalityTokenCount) defines uppercase names and the default text modality.

Missing or partial arrays remain unknown when their reported total is positive.
A reported zero total does not require a subdivision. The meter does not replace missing measurements with zero.
Duplicate modalities, invalid quantities, and subdivisions above their total produce unknown evidence.
Cache subdivisions cannot exceed the corresponding input subdivision.
Numeric source fields remain available for reconciliation. Private labels and response content do not enter source evidence.
HTTP tests verify both protocols, exact values, zero, malformed arrays, contradictory counts, and replay without repeated dispatch.

### Web Search Evidence

Accepted web search intent enables tool metering for each provider attempt, including polling and continuations.
The [official OpenAI documentation](https://developers.openai.com/api/docs/guides/tools-web-search) distinguishes search actions from page opens and page searches.
The meter records completed search actions as `web_search_calls`, with the unit `call`.
It counts actions rather than query strings. Page opens and page searches do not increase this quantity.
The numeric source path `derived.output.web_search.search_count` identifies a count derived from the provider output list.
The financial evidence excludes tool identifiers, queries, URLs, page contents, and caller tool arguments.

An explicit empty output list establishes zero search actions. Missing output remains unknown.
Incomplete or failed tool calls remain unknown because their charge cannot be established from that response.
Duplicate identifiers and invalid shapes produce `invalid_quantity`. Unknown action types produce `unsupported_meter`.
Polling records the terminal observation only. Each continuation has its own attempt and tool count.
Unknown usage prevents another paid attempt. A failed evidence transaction cannot publish a successful result.
HTTP tests verify these rules, safe failure replay, and one retained accounting delivery per observation.

### Hosted Media Admission

The media operation, journal request, and reservation operation use one database transaction.
The journal retains the operation identifier and the accepted grant and credential version.
Concurrent requests with the same key return one operation and create one reservation.
Changed intent or a key already used for text produces HTTP `409`.

Adapter validation uses the selected credential reference.
The shared admission boundary also supplies the selected hosted authority to the existing validator.
Dictator speech validation verifies voice ownership and credential authority before admission.
Validation does not submit provider work or reserve funds.

Admission checks that reference again under the database writer lock.
Credential rotation or grant revocation during validation prevents admission.
A failed reservation or operation write rolls back all admission records.
An accepted operation remains readable after grant revocation.

Admission tests use the existing image adapter and an injected reservation operation.
These admission tests do not start media workers or move customer funds.
Production media admission remains disabled without the financial operation.
Text recovery does not change media journal records.

### Hosted Media Execution

The media worker generation and journal claim change in one transaction.
Claim renewal updates both records together.
Attempt authorization, journal dispatch intent, and media dispatch intent also use one transaction.
The shared credential reader loads the platform version selected at admission.
It rejects missing or unknown fields before returning provider settings.
Malformed documents and ciphertext for another connection or version also prevent provider calls.

Provider submission requires the current worker claim and an active grant.
The dispatch guard also requires the journal record for that worker.
A failed read, absent record, or different owner prevents the provider call and preserves reserved funds.
Recovery and HTTP replay preserve the uncertain result without another provider call or customer debit.
HTTP and gRPC calls use the same dispatch guard and permit one generation per execution attempt.
The generated Dictator SDK uses explicit roles for job submission, status, cancellation, upload, and download.
Unknown SDK methods have no hosted execution authority.
Artifact uploads require the active grant. Artifact streams verify worker authority during transfer.
Controlled stream tests fail database authorization before stream creation, message transfer, and receipt reads.
These failures retain reserved funds without public outputs or a customer debit. Retained native usage remains available for reconciliation.
HTTP replay cannot submit the uncertain operation again after database access returns.

Status reads and transfers require the current worker claim.
Result and preview publication hold the database writer lock against claim replacement.
An obsolete worker cannot submit provider work or publish an operation result.

The adapter supplies separate recovery data and an explicit provider request identifier.
The operation retains the recovery data. The journal retains only the supplied identifier.
Both records use one transaction before polling starts.
An absent identifier stays absent. Recovery URLs, dictionary content, and adapter metadata do not become journal identifiers.

A replacement worker recovers the accepted provider job without another submission or reservation.
Grant revocation prevents new provider work but permits recovery through the accepted credential version.
Unknown provider outcomes remain uncertain and require reconciliation.
Failure to create a dispatch identifier prevents provider work. Recovery releases the unused hold.
Failure to create terminal journal evidence rolls back the terminal transaction and preserves the hold for reconciliation.
Neither failure creates a partial financial observation or settlement. Recovery does not repeat provider work.

Provider observations and their delivery records use one transaction.
The terminal operation and journal outcome use one transaction.
Failed uncertainty writes preserve the funds reservation without partial journal cases, observations, or delivery records.
Restart records the uncertain outcome without repeated provider work. An ignored journal claim prevents dispatch and preserves queued work.
Unavailable usage extraction produces `unsupported_meter` evidence and unknown usage.
It does not produce a measured zero or a settled customer charge.
Confirmed cancellation records journal state `failed` with failure code `operation_cancelled`.
[Failed Work Settlement](#failed-work-settlement) defines the financial effect of cancellation.

Controlled HTTP tests exercise image submission, result publication, rotation, revocation, worker replacement, provider recovery, and cancellation.
These tests do not prove live provider qualification or usage extraction for every operation.

Hosted Dictator speech tests use a retained tenant-owned voice and the existing gRPC adapter.
They verify voice isolation, accepted credential versions, admission races, and retained request identity.
Hosted gRPC speech tests cover dispatch fencing, recovery, artifact transfer, and cancellation.
Recovery cannot submit another job, even when the grant remains active.
Cancellation requires a current cancellation request and can proceed after grant revocation.
A new explicit cancellation request renews requested state after an unsupported outcome on running work.
Restored authority or provider access can then confirm cancellation. Replays of confirmed cancellation do not repeat provider work.
Hosted voice discovery reuses the existing HTTP and gRPC adapters with current grant and credential checks.
Voice pages and previews preserve tenant isolation without creating billable attempts.
Hosted ElevenLabs discovery exposes default premade voices. Hosted Dictator discovery includes tenant-owned extracted voices.
Metadata permission cannot submit provider work. Obsolete grant and credential versions invalidate hosted page cursors.
See [Provider Voices](provider-voices.md) for the resource and privacy contract.
The dictation section records current acceptance and its remaining boundaries.
The remaining operations still require complete hosted acceptance.

### Hosted Provider Services

Hosted admission uses the existing model-free media operation contract.
The journal omits `model` for these service requests.
Grant matching requires the exact provider and service operation.
A model grant does not authorize a model-free service.
The browser displays these grant entries as `Provider services` with their selected operations.

Controlled HTTP tests verify dictionary creation and audio alignment through existing adapters and accepted platform credentials.
Admission and dispatch each require financial authorization through the shared transaction callback.
Duplicate requests retain one operation and one provider submission.
Changed intent conflicts. Grant revocation rejects new work and preserves accepted results.
Dictionary creation records one `service_calls` quantity from a validated native receipt.
The journal uses `call` as the quantity unit. It does not infer money from the receipt.
An explicit `service_calls` catalog rate in `USD/call` supplies the monetary conversion and effective interval.
The existing adapter submits one creation call per attempt. Financial admission uses that fixed bound and the configured maximum attempt count.
Receipt recovery restores the same observation without another provider call or another charge.
An invalid or absent receipt leaves the outcome uncertain and does not establish a measured call.
An absent service measurement remains unknown until provider evidence establishes its quantity.

Alignment now saves its normalized output, provider trace, and request interval through the existing receipt transaction.
Receipt recovery after a failed publication restores the output without another paid request.
Failed receipt writes leave no partial provider identity or published result.
HTTP tests reject malformed stored receipts and permit recovery after restoration.
Separate runtime checks verify the downloaded output and replay after restart.
Hosted alignment reads native usage through `POST /v1/workspace/analytics/query/usage-by-product-over-time`.
The query uses the saved request interval, with one minute on each side, and an exact `trace_id` equality filter.
Native `total_minutes` becomes `input_audio_seconds` through exact rational arithmetic.
The journal retains `total_minutes`, `total_cost`, and `usage_count` as numeric source fields.
The native table must declare minutes, USD, and one request. Multiple requests or invalid measurements leave the outcome uncertain.
Empty rows and zero-count empty buckets keep the operation pending. One request with zero duration establishes measured zero.

The catalog rate is USD 0.22/hour, qualified on 2026-09-25. The customer rate includes the 30% markup.
Admission uses the provider's 36000-second maximum and the configured attempt count.
One attempt reserves USD 2.86 through Ledger. The proxy does not infer billed duration from output timestamps or the credit header.
An absent trace records unknown usage. Invalid evidence creates no charge, and the funds reservation remains held.

Shutdown preserves a valid output receipt for another worker and expires the current claim without a terminal journal transition.
The funds reconciler leaves dispatched media recovery to the media worker. Ledger keeps the funds reserved during recovery.
The worker reads usage through the retained trace and interval without another paid submission.
Funded HTTP tests verify delayed usage, exact settlement, measured zero, malformed evidence, replay, and recovery across shutdown.
The qualified 1.79625-second fixture costs exactly USD `5269/48000000` before the markup.
Its customer charge is USD `68497/480000000`. Settlement preserves this fraction below the Ledger cent unit.

Alignment acceptance also covers failed observation writes, failed credential reads, and oversized usage responses.
These failures keep the reservation and prevent output publication without another provider submission.
Two authenticated customers cannot read or cancel each other's operations, assets, or financial records.
The isolation checks run before settlement, after settlement, and after two restarts.
An unfunded customer cannot reuse another customer's idempotency key to obtain service.

The normal HTTP test uses a controlled rate of USD 0.50 per call and verifies a USD 0.65 customer charge.
Eight calls spend a USD 5.20 balance down to zero. Subsequent admission returns HTTP 402 without another provider call.
The test also verifies automatic settlement, released funds, exact provider costs, and idempotent replay.
Separate HTTP checks verify receipt recovery after failed usage or terminal writes and preserve invalid receipt uncertainty.
These fixture prices do not establish actual supplier rates or authorize production activation.

### Media Worker Failure Reports

The configured service logger records media worker persistence failures.
The worker preserves the database cause when claim, dispatch, or final result writes fail.
Adapter callbacks report usage, provider handle, preview, and claim renewal failures before returning the error.
Output, voice, and dictionary write failures also produce reports.
Reports add operation context without request content, credentials, or provider response bodies.

| Log event | Context fields |
| --- | --- |
| `media operation worker failed` | `worker_id`, `operation_id`, `error` |
| `media operation persistence failed` | `operation_id`, `phase`, `error` |
| `media operation maintenance failed` | `operation_id`, `phase`, `error` |

These reports do not authorize another provider submission.
The retained operation, claim, and journal state control recovery.
HTTP tests verify the reports, caller-visible states, and duplicate request identity.
Maintenance reports identify queue selection, recovery scans, usage scans, retention scans, usage delivery, and terminal deletion.
Scan reports have an empty operation identifier because the failed query selects a batch.
Transaction failures preserve the operation for the next maintenance pass.
HTTP tests verify rollback, repeated maintenance, and financial journal retention after operational deletion.

### Speech Usage Evidence

The existing ElevenLabs generation and conversion adapters share one cost reader before audio validation or publication.
The [ElevenLabs API introduction](https://elevenlabs.io/docs/api-reference/introduction#tracking-generation-costs) documents the `character-cost` and `request-id` headers.
The journal retains the exact decimal value as `character_cost`, with the unit `provider_unit`.
The numeric source path is `headers.character_cost`. The provider request identifier remains private.
This evidence does not establish a currency amount or a conversion to text length.
F067 must select a verified price mapping before it can calculate a charge.

Missing headers produce unknown usage. Invalid or duplicate values produce `invalid_quantity`.
Reported zero remains measured zero. Provider failures and invalid audio do not erase reported usage.
Observation and delivery writes commit together. Failed writes prevent audio publication and return `usage_journal_unavailable`.
HTTP tests cover all current generation and conversion offerings, including multipart audio and timestamped generation responses.
Tests also verify exact decimals, failures, duplicate requests, transaction rollback, and repeated worker execution.

### Speech Financial Acceptance

The financial tests cover each current ElevenLabs speech and conversion offering through the real HTTP and media worker interfaces.
A controlled price of USD 0.004 per provider unit and a 100-unit bound require a 52-cent reservation.
A response with 12.5 units produces a USD 0.05 provider cost and a USD 0.065 customer charge.
Two settlements debit 13 cents without loss of the account remainder.
The tests include timestamped speech, multipart conversion, unfunded rejection, and replay without another provider call.

Zero usage releases the reservation without a debit.
Missing, invalid, and duplicate usage values keep the reservation for reconciliation.
Failed provider requests return the reservation and keep the known provider cost as platform exposure.
Uncertain results keep the reservation and known provider costs. They have no final customer total or automatic debit.
Usage above the accepted bound keeps the reservation and reports the exact excess provider cost.
The tests check balances, charge summaries, reconciliation cases, and exposure through management HTTP resources.
Controlled prices and responses do not establish actual supplier rates or live provider acceptance.

### Dictator Duration Evidence

The hosted gRPC boundary records terminal synthesis duration before the existing Dictator adapter transfers artifacts.
The journal retains `output_audio_seconds`, with the unit `second`, from `audio_duration_seconds` in the native synthesis job response.
The decimal representation restores the same value when read as a native double.
Negative and nonfinite values produce `invalid_quantity`.
The protobuf field has no presence marker. Its zero default remains unknown and does not establish measured zero usage.

Queued and running job responses do not create duration observations.
Succeeded, failed, and canceled jobs retain reported positive duration.
Artifact transfer failures do not erase this evidence. Journal write failures prevent artifact transfer and publication.
HTTP tests use the existing adapter and a real gRPC server with controlled native responses.
The tests verify duration precision, unknown values, terminal states, transaction rollback, artifact loss, and request replay.

Transcription, diarization, alignment, subtitle creation, and voice extraction use native measurements from published SDK v1.12.0.
The gRPC boundary retains `input_audio_usage.sample_count` and `input_audio_usage.sample_rate_hz` as exact integer source fields.
It divides these integers without floating-point conversion and records `input_audio_seconds` with unit `second`.
A present measurement with zero samples establishes measured zero. An absent measurement remains `not_reported`.
A zero sample rate produces `invalid_quantity`.
A duration without a finite decimal representation remains `unsupported_meter`. The journal retains its source integers without rounding.

Upload metadata, word timestamps, and selected output clips do not establish processed input duration.
Voice extraction also retains `output_audio_seconds` from `sample_artifact.audio_metadata.duration_seconds`.
This output quantity remains separate from measured input. The synthesis duration rules also apply to extracted samples.
The measurement adapter revision is `dictator_speech_v1:2`.

The gRPC boundary records terminal evidence before result parsing, artifact transfer, or voice publication.
Controlled HTTP tests cover all current Dictator audio input offerings and both subtitle modes.
They verify exact integers beyond floating-point precision, measured zero, absent usage, invalid rates, terminal states, failed writes, and replay.
No duration measurement establishes a provider price or customer charge.

### Dictator Financial Acceptance

The synthesis duration tests use real gRPC responses, runtime financial admission, and Ledger settlement.
They cover Higgs TTS 3 and Pocket TTS with a controlled scope through the existing HTTP media interface.
Unfunded requests cause no synthesis submission.
A controlled rate of USD 0.04 per output second requires a 52-cent reservation for a ten-second bound.
A 1.125-second response produces a USD 0.045 provider cost and a USD 0.0585 customer charge.
Settlement debits five cents and keeps the exact USD 0.0085 remainder.

The precision case checks the exact decimal value represented by the native duration field.
A default zero duration remains unknown and keeps the reservation.
Invalid durations and uncertain results keep funds for reconciliation. Failed and cancelled jobs settle under [Failed Work Settlement](#failed-work-settlement).
Usage write errors cannot produce a charge or release the reservation.
The tests check charge summaries, balances, account remainders, and replay without another synthesis submission.
Input financial tests cover transcription, diarization, alignment, subtitles, and voice extraction through the same HTTP and gRPC boundaries.
They use equivalent per-second, per-minute, and per-hour rates with a ten-second input bound and a 52-cent reservation.
A measurement of 32001 samples at 16000 Hz establishes 2.0000625 input seconds.
The controlled rate produces a USD 0.0800025 provider cost and a USD 0.10400325 customer charge.
Settlement debits ten cents and retains the exact USD 0.00400325 remainder.

Measured zero settles without a charge. Absent, invalid, and unsupported input measurements retain the reservation.
Completed input above the accepted bound and uncertain results retain funds for reconciliation. Failed and cancelled jobs settle under [Failed Work Settlement](#failed-work-settlement).
Failed evidence writes cannot create a charge or release the reservation.
The tests verify replay without repeated provider work and stable settlement after the financial worker reopens the database.
Controlled rates do not qualify production prices.

### FAL Queue Usage Evidence

The existing queue image adapter records `X-Fal-Billable-Units` before result decoding or artifact download.
The [FAL header contract](https://fal.ai/docs/documentation/model-apis/common-parameters#response-headers) defines these charged units.
The shared decimal header reader also serves the ElevenLabs adapters.
The journal retains `billable_units` with the unit `provider_unit` and the numeric source path `headers.x_fal_billable_units`.
F067 must bind these units to the selected endpoint price. Output count does not establish billed units.

Failed submissions, terminal status failures, and result failures retain reported units.
Missing, invalid, and duplicate headers produce unknown evidence.
Journal write failures prevent artifact download and publication.
Recovery reads the original queue job under its retained authority. It does not submit another generation request.
HTTP tests verify exact decimals, zero, unknown units, failure evidence, transaction rollback, and recovery after grant revocation.

### Image Usage Evidence

The existing Images API adapter records usage before image validation or asset publication.
JSON responses and completed stream events use the same journal boundary.
Preview events do not create billable observations.
The journal retains exact integer token counts, numeric source fields, and inclusion relations.
Text and image subdivisions remain part of their input or output total.
Contradictory totals produce invalid measurements while the journal retains the numeric source evidence.

The [OpenAI Images API reference](https://developers.openai.com/api/reference/resources/images/methods/generate) defines aggregate tokens and text and image subdivisions.
It does not establish separate cached text and image measurements.
The [image generation guide](https://developers.openai.com/api/docs/guides/image-generation#cached-input-pricing) states that cached input pricing does not apply to direct Images requests.
The direct Images meter omits cache quantities. Its adapter revision is `openai_images:2`.

Absent documented fields remain `not_reported`. Invalid fields remain `invalid_quantity`.
Complete native counts establish complete direct Images usage without an inapplicable cache measurement.

An evidence write failure prevents result publication and retains an uncertain operation.
The operation exposes `usage_journal_unavailable` through the existing error representation.
Duplicate requests retain this operation without another provider submission.
An obsolete worker cannot record new observations or publish its delayed result.
Controlled HTTP tests cover these boundaries with local provider responses.
Direct Images provider qualification remains separate from these controlled checks.

The Responses image adapter retains terminal usage from JSON, polling, and stream responses before image decoding and publication.
The meter uses `responses_` quantity names for the response model and separate quantities for its image tool.
Response totals include input and output tokens. Cache counters remain part of input tokens, and reasoning remains part of output tokens.
The journal keeps exact reported values, including zero, without converting them to floating-point numbers.

The [OpenAI Responses reference](https://developers.openai.com/api/reference/resources/responses/methods/create) does not describe the observed `tool_usage` field.
Live qualification on 2026-09-25 established `tool_usage.image_gen` as the source of separate image-tool token counts.
The qualified response reports total, input, and output counts, with text and image subdivisions.
The adapter retains these quantities and their native source paths through revision `openai_responses:image:2`.
The model and tool meters validate their token partitions separately. Invalid tool totals do not remove valid response-model evidence.
An absent image-tool quantity remains `not_reported`. Invalid numeric values and contradictory totals remain `invalid_quantity`.

The image generation guide states that cached image-tool input counts are absent from Responses output, although cache discounts affect billing.
These cache quantities remain `unsupported_meter`. Neither a missing count nor the top-level `billing.payer` value establishes zero cached usage.
Partial and queued responses do not produce usage observations.
Failed, incomplete, and cancelled responses retain reported quantities without establishing charge eligibility.

Controlled HTTP tests verify retained quantities, separate cost layers, missing usage, inconsistent totals, replay, and evidence write failures.
Exact discounted provider cost measurement still requires authoritative cache measurements.
The operator-selected advertised schedule does not require those cache measurements for the customer price.
Hosted admission still requires a complete price bound for both paid components.

The [organization Costs API](https://developers.openai.com/api/reference/resources/admin/subresources/organization/subresources/usage/methods/costs) provides daily cost buckets.
Its documented filters and groups include project, API key, and line item. They do not include a request identifier.
These aggregate costs cannot establish one request's exact discounted cost when a bucket contains multiple requests.
The existing provider reconciliation import keeps aggregate evidence separate from request settlement.

### Image Financial Acceptance

Controlled HTTP tests cover OpenAI image generation and editing through JSON and completed stream events.
The tests use the current adapters, runtime financial admission, journal delivery, and Ledger settlement.
A controlled set of modality rates produces a USD 0.016 provider cost and a USD 0.0208 customer charge.
Settlement debits two cents, releases the reservation, and keeps the exact USD 0.0008 remainder.
Zero usage releases funds without a debit. Missing usage keeps funds for reconciliation.
An invalid output image keeps the known provider cost but has no final customer charge.

Responses image admission uses one price snapshot for the image tool and the selected response model.
Each component retains its provider, model, operation, source URL, and verification date under `origin`.
Response-model dimensions and price components use the `responses_` prefix.
The snapshot fixes both schedules before dispatch. Later catalog changes cannot change an accepted charge.

The catalog contains the advertised standard GPT Image 2 rates per million tokens.
Text input costs USD 2.50, image input costs USD 4, and image output costs USD 15.
The GPT-5 rates are USD 1.25 for input, USD 0.125 for reported cached input, and USD 10 for output.
The [OpenAI pricing page](https://developers.openai.com/api/docs/pricing) supplies these rates.
The `provider_cost` rating field holds the amount calculated from this accepted schedule. It is not proof of an actual invoice amount.
Image-tool cache quantities remain unknown. Standard image-input rates apply without an assumed cache discount.

Admission requires fixed token ceilings for both models and an enforced image-tool call limit.
The reservation includes the response-model passes before and after each permitted tool call.
The default catalog contains the documented GPT-5 context and output limits. It does not invent image-tool token ceilings.
An operator must qualify and declare these image limits before hosted admission can succeed.
Published per-image estimates do not establish token ceilings.
Combined schedules with request minimums or token tiers remain unavailable because the current advertised schedule has neither.

Controlled funded HTTP tests cover generation and editing through JSON, polling, and stream events.
The combined advertised cost is USD 0.00501. The 30% markup produces an exact USD 0.006513 charge.
The controlled token ceilings require a six-cent reservation. Settlement releases it and retains the exact charge remainder.
Zero usage and failed work release funds. Missing usage, excess usage, and uncertain results keep funds for reconciliation.
Replay and database recovery do not duplicate provider work or financial effects.
Incomplete prices and limits reject admission without financial changes. The same request succeeds after catalog repair.
Invalid retained component origins fail at the database boundary without a financial change.
Actual provider qualification remains separate from these controlled checks.

The FAL queue tests use a controlled price of USD 0.02 per reported provider unit.
A response with 2.125 units produces a USD 0.0425 provider cost and a USD 0.05525 customer charge.
The tests check zero and missing units, excess cost, submission errors, result errors, and artifact transfer errors.
Unresolved outcomes keep the reservation and the known provider cost. A rejected submission returns the reservation.
Unfunded requests cause no provider work. Replay does not submit, retrieve, or download the same result again.
Worker replacement and grant revocation preserve one submission and one settlement through the accepted queue receipt.

### Remaining Provider Measurement Contracts

The operator authorized limited paid provider qualification on 2026-09-25.
The following probes used existing credentials. Production activation remains separate.

- One OpenAI Responses image request completed with `gpt-4.1-mini` and `gpt-image-2`, low quality, and `1024x1024` output.
  The response supplied 1968 input tokens and 38 output tokens. Its image call supplied no separate usage or cost field.
  The first report omitted top-level `tool_usage` and `billing` values, although it listed both field names.
  A second authorized request preserved these fields. `tool_usage.image_gen` reported 18 text-input tokens and 196 image-output tokens.
  Image-input and text-output counts were zero. The image-tool total was 214 tokens, separate from the response model's 2006 tokens.
  The `billing` object contained only `payer: openai`. It supplied no dollar amount or cached-input quantity.
  The stored response was deleted after qualification. No generated image or secret was retained.
  The [Responses image-call schema](https://developers.openai.com/api/reference/resources/responses/methods/create) also has no image-tool usage field.
  The [image guide](https://developers.openai.com/api/docs/guides/image-generation) identifies both response-model costs and image generation costs.
  Complete hosted admission requires one bound for both components and qualified usage for settlement.
- One ElevenLabs alignment request completed for a synthetic clip with 28740 samples at 16000 Hz.
  Its response supplied `character-cost: 1`. The JSON body supplied no billed duration.
  The [usage analytics API](https://elevenlabs.io/docs/api-reference/analytics/workspace/usage) reported one `eleven_alignment_v1` request.
  Its row contained `0.0299375` minutes and `0.00010977083333333333` USD, with charge type `stt_minute`.
  This result matches the clip duration at USD 0.22/hour, within the reported decimal precision.
  The [alignment overview](https://elevenlabs.io/docs/overview/capabilities/forced-alignment) gives alignment the speech-to-text rate.
  The [API pricing page](https://elevenlabs.io/pricing/api) lists USD 0.22/hour for Scribe.
  The rounded credit header does not establish an exact USD conversion for each request.
  A `trace_id` equality filter selected this request. An unrelated trace returned no rows.
  A second probe used twice the audio. Its trace selected twice the native duration and cost, with one request.
  Both responses supplied the same rounded credit header. The second probe's usage was absent immediately and appeared in a later query.
  Delayed native measurement retrieval and funded runtime acceptance are implemented as described under Hosted Provider Services.

The advertised Responses schedule preserves absent cache measurements as unknown. Final stack validation passed after this implementation.
The alignment probes establish native measurement retrieval. Controlled runtime tests verify its financial integration.
The Dictator measurement dependency is resolved with published SDK v1.12.0 and the input acceptance described above.

### Hosted Dictation

Hosted dictation reuses the completion admission, pinned credentials, response store, and recovery code used by hosted text.
The existing provider adapters continue to own transcription requests and response parsing.
Both `/dictate` and `/v1/audio/transcriptions` require one tenant-scoped `Idempotency-Key` for hosted work.
The request intent includes the audio digest, byte count, file extension, provider, model, and operation.
The journal does not retain the audio or transcript as financial evidence.

The multipart transcription protocol requires a JSON object with a nonempty string `text` field.
Provider metadata can accompany that field. Raw text, alternative text fields, and other JSON shapes fail with HTTP 502.
The failed result remains available for replay across both interfaces after restart.
Absent usage preserves the funds reservation without a customer debit. Replay does not repeat the provider request.

Identical requests share one execution across both interfaces and service instances.
Concurrent requests return HTTP `202`. Changed audio returns HTTP `409`.
A revoked grant prevents new work but preserves replay of an accepted result.
Expired results return HTTP `410` without another provider dispatch.
`GET /v2/requests` reads the saved transcript through the existing completion representation.

The [OpenAI transcription reference](https://developers.openai.com/api/reference/resources/audio/subresources/transcriptions/methods/create) defines duration and token usage variants.
The multipart meter retains `usage.seconds` as exact decimal seconds when `usage.type` is `duration`.
The token variant retains totals and audio and text subdivisions from `input_token_details`.
Invalid or contradictory measurements remain unknown. Missing usage never becomes measured zero.
The Meta protocol has no qualified duration meter. Its duration remains `unsupported_meter`.
Gemini and Vertex dictation use their existing response token meters.

Controlled HTTP tests verify cross-interface replay, concurrent requests, restart identity, revocation, expiry, and exact duration and token evidence.
Lost responses and evidence write failures retain uncertain requests and prevent another paid call.
Catalog-driven tests exercise every current dictation offering through its existing provider adapter and both HTTP interfaces.
Process-interruption tests verify all five completion boundaries for text and dictation.
Live meter qualification remains open.

Provider file requests use the accepted credential version and current worker claim.
Each upload request also requires the active grant. Grant revocation stops further file transmission and generation.
The current worker can still read or delete an accepted provider file after grant revocation.
An expired or replaced worker cannot send provider file requests or poll provider completion status.
File staging and cleanup do not create model generation observations.

Controlled upload tests verify complete execution, revocation during staging, claim expiry, cleanup failure, and request replay.
A replacement worker can resume before generation dispatch while preserving the accepted execution identity.
Cleanup failure prevents transcript publication and preserves measured generation usage.

### Dictation Financial Acceptance

The financial matrix covers every enabled dictation offering through `/dictate` and `/v1/audio/transcriptions`.
It uses the current provider adapters, platform credentials, runtime financial admission, usage journal, and Ledger settlement.
Each request keeps one identity across both interfaces. Replay does not cause another provider call.
Unfunded requests return HTTP 402 before provider dispatch.
The tests check the native model field declared for each provider protocol.

Controlled prices exercise multipart duration and token meters, plus Gemini and Vertex modality tokens.
Duration prices convert measured seconds to minutes before the exact 30% markup.
Google output charges include separately reported reasoning tokens.
The tests check exact provider costs, customer charges, funds release, balances, and account remainders after two settlements.
Missing usage of completed work keeps the reservation for reconciliation. It does not create a zero charge or change the account remainder.
These checks do not establish actual supplier rates, live meter accuracy, or support for an unqualified meter.

### Completion Recovery

An expired worker claim permits another worker to take accepted work only before the first dispatch.
The new worker keeps the accepted request, execution, attempt, catalog revision, and credential version.
This transition does not create another initial funds reservation.
An obsolete worker cannot dispatch or change the response store.

An interrupted dispatch remains uncertain when the provider outcome is unknown.
An interruption after observation retains the measured usage and an uncertain execution outcome.
Neither state permits another paid call without reconciliation.
The journal keeps a reconciliation case for each unresolved outcome. An automatic settlement closes the case.

Initial response storage must succeed before provider dispatch.
A directory, read, write, or saved identity failure retains a failed request without a provider call or customer charge.
Restart releases its unused reservation. Restored storage permits a new request, but the failed identity retains its original outcome.
HTTP tests verify repeated replay, unchanged saved results, and stable financial effects after restart.

Response publication writes and synchronizes a temporary file before it takes the database writer lock.
The lock covers the claim check and the file rename. It protects them against worker replacement and recovery.
The service then synchronizes the directory and records the publication receipt in a second transaction. A receipt always names a durable file.
The background check removes a temporary response file only after one hour, because a worker can still publish a newer file.
The check keeps prepaid text and dictation work that the journal owns. It deletes a published prepaid result, or the record of a failed prepaid request that lost its claim, only after the retention period.
The response file and its database publication receipt remain separate durable effects.
After an interruption, recovery can repair a missing receipt from the saved result.
When no result exists, recovery records an uncertain result and preserves the known usage.
Recovery cannot use a damaged saved result or a result with a different identity. It keeps the hold, and each pass reports the request ID.
The operator restores the saved result or removes it. After removal, recovery records an uncertain result and returns the reservation.
Response expiry cannot remove a saved result before its publication receipt exists.

The result store checks the saved request, intent, tenant, key, provider, and model against the journal before replay or status output.
An identity conflict preserves funds and cannot cause another provider call.
Before claim expiry, incomplete publication remains pending. After expiry, recovery preserves uncertainty when no completed result exists.

A failed terminal journal write cannot produce a terminal response file.
The response remains pending until journal recovery decides the execution outcome.
Recovery can dispatch accepted work only when the journal proves that no attempt reached the provider.
Interrupted work that reached the provider retains its uncertain outcome without another dispatch. Its hold returns under [Failed Work Settlement](#failed-work-settlement).

Recovery, replay, and status reads require a JSON object with a non-null text string in the saved completion.
Invalid completion data cannot repair a publication receipt or produce a successful response.
Failed recovery preserves pending financial evidence and held funds without another provider call.

Each funds pass checks expired completed requests that lack a publication receipt.
An identical POST also checks an expired completed request after a result write failure.
Status GET requests do not change the journal.
Process interruption tests verify these boundaries through authenticated HTTP requests and a controlled provider.
These tests do not prove funds settlement, provider reconciliation, or recovery for every operation.

### Funds Admission and Settlement

F068 uses the shared Ledger service in the managed database transaction.
Admission, settlement, credits, and refund holds share typed Ledger input construction.
The adapter reports invalid Ledger amount, reservation, and event identifiers before a service call.
Metadata, idempotency keys, transaction ownership, and Ledger operations retain their existing contracts.

Admission locks the billing account before it reads funds or creates a reservation.
Admission rejects a retained account remainder that is malformed, negative, or at least one cent.
This check uses the same remainder validator as balance reads and settlement, before payment holds or provider dispatch.
The transaction retains the request, accepted price, and reservation together.
An unsuccessful transaction retains none of these effects.
All tenants of the account use the same Ledger balance.

The reservation covers the accepted maximum cost, rounded up to cents.
It has no automatic expiry.
An identical request reuses its reservation and execution identity.
Insufficient funds produce `402` before provider dispatch.
A suspended financial account produces `403`.
A financial admission failure produces `503`.
Media admission uses these same errors before it creates queued work.

Usage delivery retains each exact charge before settlement.
Settlement waits for request completion and a resolved charge for every attempt.
The transaction releases the hold, posts the charge in cents, and retains the exact account remainder.
It also retains a settlement record and acknowledges usage delivery.
A failed write rolls back all these effects and leaves delivery pending.
A repeated delivery cannot post another charge or release.

For completed work, unknown usage, unresolved charge policy, and usage above the accepted bound retain the hold for reconciliation.
The account API exposes the reason through the request's reconciliation cases.
Controlled acceptance uses local HTTP providers and reopened database connections.
Production activation remains disabled.
Audited financial decisions use the F068 resolution resources. Commercial charge policies and complete service acceptance remain open under F070.

An audited usage credit uses the existing charge adjustment transaction and its account lock.
Credit commands retain the exact amount validated at their input boundary.
Authorization and cent calculation use that amount without another parse of the command.
Database reads still validate stored charges, credits, and account remainders.
A compensating Ledger grant restores whole cents when required.
This supports credits for several fractional charges that shared one settled cent.
A separate credit record links the Ledger effect to the original adjustment and request.
Repeated adjustment identifiers cannot change funds twice.
Charge reads and later correction authorization require valid retained usage credits.
Each credit must have a positive amount, a valid reason, and a creation timestamp.
Invalid records prevent another credit without changes to funds, Ledger entries, receipts, or account remainders.
Before settlement, a credit reduces the pending charge. The settlement record retains the identifiers of those credits.

Controlled tests verify fractional credits, concurrent adjustments, duplicate events, and rollback after a failed financial write.
The public calculation tests verify that exact credits reverse cent settlements, including the maximum Ledger amount.
F069 owns payment refunds and funding reversals through Paddle.

Each funds pass first closes interrupted journal work and repairs result receipts.
It then expires quotes, delivers pending funded observations, and reviews held reservations in bounded batches.
Each financial effect has one transaction. A later run resumes pending records without a process-local checkpoint.
Invalid retained charges or credits stop settlement before funds change.
Failed credit or Ledger account reads also preserve the hold and exact account remainder.
Restored records permit one settlement with the existing credit across repeated application starts.

The HTTP service starts one funds pass when it starts and repeats it once per second.
The first pass does not delay HTTP or media workers.
Its lifecycle owns the financial worker, media workers, and HTTP listener.
Shutdown cancels active media execution and waits for media workers, adapters, and maintenance to stop.
Interrupted media retains an uncertain outcome with `worker_shutdown`. Its funds remain held until reconciliation establishes the financial result.

Embedded Go callers use `BuildRouter` to obtain a `Router`. It runs one funds pass with a ten-second limit and logs a failure. The next `BuildRouter` call retries the retained work.
After HTTP shutdown, callers must call `Router.Close()` and handle its error.
Close stops media workers, drains accepted usage writes, and closes the application-owned database.
Concurrent and repeated close calls wait for the same cleanup and return the same error.
Failed construction releases the resources it opened and preserves both the construction error and any cleanup error.

Stores that borrow a database stop their usage writer. The database owner closes its connection separately.
The shared router fixtures register cleanup before they release their test databases.
Provisioned fixtures use a temporary database file, so bootstrap shutdown does not discard the tenant records.
The constructor does not start workers before all router components initialize.

### Reconciliation Failures

A failed record keeps its state for the next pass. It does not stop the other records, the other passes, or HTTP.
The `funds`, `payments`, and `checkouts` passes run separately. A slow checkout does not delay a payment credit.
Quotes, usage deliveries, held reservations, interrupted executions, checkouts, and payment events fail independently.
A busy database has the same effect. The next pass retries the record.
Database transactions in one service process run in arrival order, so a request cannot lose its turn to later requests. Read-only transactions do not wait.
While another process holds the database writer, the service repeats the usage record of a completed provider response for up to ten seconds.
Admission does not depend on the background passes. A request that cannot lock its tenant or reserve its funds receives HTTP `503` before provider dispatch.

The service logs `financial reconciliation failed` with the `pass` name and the failed record identifiers.
Each record type lists at most ten failures and the number of other failures.
Each pass logs at most one entry per minute. The entry omits SQL statements.
Configure an alert for this message.

A payment that does not match its order or a refused processor call is not a technical failure, so the service logs no entry.
Configure alerts for `unresolved_payment_events` and `unresolved_checkouts` in the [operational financial signals](#operational-financial-signals).

Only a failed HTTP listener stops the service. The response store directory must also be valid before HTTP starts. A damaged response file does not stop the service.
An interrupt or termination signal cancels the worker and active requests.
HTTP shutdown has a ten-second limit.

### Settlement And Recovery

Settlement of completed work requires a published result and final charges for all attempts.
A completed request with no publication receipt retains its reservation.
A later reconciliation pass can settle the request after publication.

A failed request with no dispatch evidence releases its reservation.
For an expired undispatched request, recovery closes the journal request before it releases funds.
This transition prevents a stale worker from dispatching with released funds.
Recovery leaves active worker claims unchanged.

A failed recovery write leaves the financial effect pending for the next pass.
Controlled tests interrupt real service processes before dispatch, after dispatch, and during settlement.
The settlement interruption occurs after Ledger release and spend operations, before the caller commits the transaction.
Restart tests verify rollback, retained holds, exact remainders, and one financial effect per accepted request.
Two concurrent service processes share one funded balance and reject excess reservations before provider work.
Normal HTTP acceptance also covers two tenants with separate credentials and grants on one billing account.
Concurrent three-cent holds cannot exceed a five-cent balance. With ten cents, both tenants can reserve funds.
The same idempotency key identifies separate requests for each tenant.
Three settled requests keep the exact shared remainder and unchanged charges after two restarts.
Two running service processes also settle new completed work through the shared database without restart.
Runtime tests verify failed settlement rollback, continued HTTP service, recovery, and request cancellation during shutdown.

### Failed Work Settlement

The platform absorbs the provider cost of failed work. The request outcome selects the settlement of the hold.

| Outcome | Customer charge | Hold |
| --- | --- | --- |
| The request never reached the provider | None | Released |
| The provider failed, the connection failed, the request timed out, or the server stopped | USD 0 | Released through a zero settlement |
| The result was invalid, empty, or not stored | USD 0 | Released through a zero settlement |
| The customer cancelled, and the usage of all attempts is known and inside the limit | The measured usage | Settled |
| The customer cancelled, and usage is unknown | USD 0 | Released through a zero settlement |
| The customer cancelled, and usage is above the limit | Requires an operator decision | Held |
| The customer cancelled a media operation after a partial output, and usage is unknown | Requires an operator decision | Held |
| The request completed, and usage is unknown or above the limit | Requires an operator decision | Held |
| A media result is uncertain | Requires an operator decision | Held |

A client that disconnects before the response cancels its request. A media client cancels through the operation resource.
A confirmed OpenAI Responses image cancellation records the usage from the cancellation response.
Usually, the provider does not report the usage of a disconnected text request, so that request has no charge.
Error responses exclude partial text.

A zero settlement keeps the charge evidence and closes the reconciliation cases of the request.
Its known provider cost becomes platform exposure. Usage that arrives later changes the exposure and not the customer charge.
Absorbed cost has no limit for each account. Monitor `absorbed_requests` and `known_platform_exposure_usd`.

### Platform Exposure

Reservation details include `known_provider_cost`, `known_platform_exposure`, and `provider_cost_complete`.
Known costs include only attempts with complete retained pricing results.
An incomplete cost response does not establish a zero total cost.
Known exposure is the positive difference between known provider costs and the exact request authorization.
For absorbed failed work, known exposure is the complete known provider cost.
It is a lower bound when provider costs remain incomplete.

Usage delivery retains positive exposure with a `platform_exposure` reconciliation case in the same financial transaction.
Absorbed failed work has an exposure record without a case, because its settlement is final.
A failed write leaves usage delivery pending and keeps the hold.
Repeated delivery and recovery retain one exposure record and case for the request.
Customer credits and financial waivers do not erase provider costs or exposure.
Delayed accounting adds provider costs and updates exposure after an operator decision.
It preserves the retained decision, account balance, exact remainder, and tenant usage.
The browser journal shows the exposure case. Reservation details expose the exact amounts to the owner and operator.

### Audited Financial Resolution

An operator can resolve a reservation in `reconciliation_required` after the request reaches a final execution state.
The decision records a final net customer charge, reason, evidence reference, operator identity, and time.
The charge cannot exceed the exact authorized maximum, even when the rounded hold permits a larger amount.
When all provider costs are known, the accepted customer pricing can reduce this upper limit.
Prior customer credits also reduce the limit.
Reservation details expose the resulting `resolution_charge_limit`.
A zero charge waives the request charge and releases the hold.
No default failure-charge policy applies through this command.

The financial transaction commits the decision, settlement receipt, Ledger effects, account remainder, and tenant total together.
A failed audit write rolls back all these effects.
An identical repeat returns the retained decision. A different decision for the same request produces `409`.
Later credits cannot exceed the amount actually settled for that request.

Original usage, provider costs, and charges remain unchanged.
The financial decision does not establish missing provider evidence or close its usage cases.
The account owner can read the financial receipt. Private operator identity and evidence references remain in the audit record.
The database adapter checks the receipt against its settlement before it returns the financial response.
The exact charge, settled cents, and account remainders must agree. Invalid evidence returns HTTP 500 without a partial receipt.
These reads do not change financial records. Restoring the original evidence permits reads and idempotent replay.

Use this procedure for an approved decision:

1. Read `GET /api/management/billing-accounts/{billing_account_id}/reservations/{request_id}` with an operator session.
2. Review the reservation state, current revision, exact authorization, and retained financial evidence.
3. Prepare the final net USD amount as `customer_charge`, including prior credits.
4. Set `reason` to the approved reason code and `evidence_reference` to the retained review identifier.
5. Submit these fields and the reservation `revision` to `PUT /api/management/billing-accounts/{billing_account_id}/requests/{request_id}/funds-resolution`.
6. If the response is `409`, review the current reservation and decision before another submission.
7. Read the same resolution resource with `GET` to verify the retained receipt.

The command rejects customer sessions and active execution.
Management request bodies must contain one JSON value. Additional values or trailing non-whitespace bytes produce `400` before any state change.
It does not create a funding credit or change the payment processor records.

An operator can credit a settled request through `PUT /api/management/billing-accounts/{billing_account_id}/requests/{request_id}/funds-credits/{credit_id}`.
This resource also supports a settled decision with unresolved provider usage.
The request body contains a positive exact `credit`, a `reason`, and an `evidence_reference`.
The account owner or an operator can read the receipt with `GET` at the same resource.
The audit record retains the operator identity and evidence reference. Customer responses omit these private fields.
Retained receipts require a positive credit, a valid reason code, and a creation timestamp.
The exact credit must also match the recorded Ledger cents and before and after account remainders.
Receipt reads, identical replay, and later credit authorization share this database validation.
Inconsistent evidence prevents further credit effects. Restored evidence permits recovery without repeated effects.
Corrupt receipts return HTTP 500 with `billing_account_store_failed` and no partial receipt.

Each request credit has one immutable identifier. A changed repeat produces `409`.
The account lock serializes request credits and usage credits against the same settled amount.
The transaction retains the credit, Ledger effect, exact account remainder, and tenant total together.
The original settlement, financial decision, charges, and provider evidence remain unchanged.
These credits correct customer usage charges. F069 owns Paddle payment refunds and funding reversals.

### Financial Backup and Restore

`make snapshot-managed-database` copies the complete managed SQLite database through the SQLite snapshot API.
The copy includes journal records, price snapshots, charges, Ledger entries, reservations, credits, tenant totals, financial decisions, exposure records, and payment inbox records.
It also includes all other tables in that database. The command does not select a subset of financial records.
Committed WAL data forms part of the snapshot. Uncommitted writes do not.

The command opens the source for reads only and checks the copied database for integrity and foreign key errors.
It publishes the complete image at a new destination and refuses to replace an existing path.
The JSON receipt contains the source, destination, byte count, SHA-256, and completion time.
A failed check returns a nonzero exit status without publishing the invalid image.

Use the configured `management.database_path` as the source:

```bash
SNAPSHOT_SOURCE=/srv/llm-proxy/managed.db \
SNAPSHOT_DESTINATION=/srv/backups/llm-proxy-2026-09-23.db \
make --silent snapshot-managed-database
```

Create the destination directory before this command. Use a new path for each backup.
Retain the JSON receipt with the backup and verify its SHA-256 before restoration.
The database snapshot is consistent while the service runs.

For a complete application backup, stop all service instances before the database and asset copies.
Retain the matching `server.asset_store_path` directory, including stored request results.
Retain the configuration and credential encryption key through the existing credential storage procedure.
The database command does not copy these external files.

Use this restore procedure:

1. Stop all instances that use the affected database.
2. Verify the backup against its retained SHA-256 receipt.
3. Copy the backup to a new database path with the same snapshot command.

```bash
SNAPSHOT_SOURCE=/srv/backups/llm-proxy-2026-09-23.db \
SNAPSHOT_DESTINATION=/srv/llm-proxy/restored-2026-09-23.db \
make --silent snapshot-managed-database
```

4. Set `management.database_path` to the restored path and restore the matching asset directory and credential configuration.
5. Start one instance and verify the schema and financial recovery results before more instances start.
6. Compare account balances, reservations, charges, usage evidence, and financial decisions with the retained backup records.
7. Reconcile external payments and provider work after the backup time before hosted admission resumes.

An older backup cannot contain financial effects that occurred after its snapshot.
Do not copy only the main file of an active WAL database or replace individual financial tables.
Do not start old and restored instances against different financial copies for the same customers.

`make test-managed-database-snapshot` verifies the CLI and restores financial fixtures through the management HTTP API.
The test retains an uncertain hold and compares financial responses after two recovery runs.
Restore acceptance includes verified processor events, their private bodies, and replay after restart.
The fixture also preserves funding orders, verified receipts, adjustments, payment reconciliation, and their Ledger effects.
Replay after restoration does not apply those effects again.

### Tenant Spending Limits

An account owner can set an optional USD limit for each tenant.
The default has no tenant limit. The account balance still limits all paid work.
The tenant limit covers total net charges and active reservations. It does not reset automatically.
Credits reduce net charges. A lower limit does not cancel existing reservations.

Admission checks the tenant limit under the same account lock as the Ledger reservation.
Settlement and usage credits update exact tenant totals in their financial transactions.
Fractional charges reduce the remaining allowance before they form a whole cent.
The tenant total does not replace the shared Ledger balance.
Free requests with a zero maximum remain available when the allowance is zero.

`GET /api/management/billing-accounts/{billing_account_id}/tenant-limits/{tenant_id}` reads the limit and exact net usage.
The read creates no financial records and prohibits caching.
`PUT` sets `limit_cents` to a nonnegative decimal string, or `null` to remove the limit.
The body requires the current `revision`. A conflicting revision produces `409`.
A repeat of the last identical change returns the same result.
Both methods require ownership of the account and tenant.

The balance panel shows the selected tenant's limit and remaining allowance.
An account owner can save or remove the limit in this panel.
After a revision conflict, the panel shows the current value for review before another change.

### Account Balance Resource

`GET /api/management/billing-accounts/{billing_account_id}/balance` requires the account owner's management session.
The response uses one database snapshot and prohibits caching.
The read does not create a Ledger account or financial records.
An unfunded account returns zero amounts.

All cent amounts use decimal strings to preserve integer precision in browsers.
`posted_cents` contains net posted credits and debits.
`reserved_cents` contains all active Ledger holds.

`available_cents` equals posted cents minus reserved cents.
`spent_cents` contains cumulative settled usage debits before compensating credits.
`pending_cents` identifies reservations that require financial reconciliation and forms part of reserved cents.

`unsettled_fraction` retains an exact USD charge below one cent for later settlement.
If the stored fraction is invalid, the balance read returns HTTP 500 with `billing_account_store_failed`.
Settlement and credits use the same fraction validation.
The account state identifies active, suspended, or reconciliation-required financial access.
Financial read failures return an error without partial balance data.

The account resource also provides `GET /reservations` and `GET /ledger-entries` as child collections.
Both collections use ascending identifiers, bounded pages, and `next_cursor`.
Entries with the same timestamp remain distinct across pages.
New records can appear before an existing cursor. Start a new read to obtain those records.

A reservation uses its request identifier and retains its currency, maximum cents, state, revision, and timestamps.
Ledger responses retain entry identifiers, types, signed cent amounts, timestamps, and reservation or refund references.
Private metadata and idempotency keys remain outside these responses.

The existing dashboard shows available, reserved, spent, pending, and posted amounts for its billing account.
The browser formats integer cents without conversion to floating point.
It shows the USD 5 funding minimum and the zero balance floor.
Balance activity in Billing history provides reservation and Ledger pages with separate continuation controls.

A failed balance refresh removes prior financial values and provides an error with a retry control.
Malformed financial responses do not produce displayed balances.
The usage journal accepts financial reconciliation reasons for unresolved usage, policy, and authorized limits.
Browser acceptance covers desktop and narrow widths with the real local management stack and controlled financial responses.

### Funding Orders

The account owner can read `funding-offers` and create `funding-orders` under the billing account resource.
The creation request contains one `offer_code` and an `Idempotency-Key` header.
The server selects the Paddle price and USD funding amount from its configured offers.
Each offer requires at least 500 cents. The browser cannot supply an amount, currency, account identity, or return URL.

Order creation retains the offer, price, amount, supplier, processor account, and environment in one immutable snapshot.
The order and its checkout delivery intent commit in one database transaction.
A failed delivery write rolls back the order. Creation does not change the Ledger balance.
The account and creation key identify one order across service instances and restarts.
A repeated request retains the original snapshot when the offer changes or leaves the current catalog.
A changed offer code, supplier, processor account, or environment returns `409` for that key.

The owner can read one order or its paginated order history.
The API orders history by ascending identifier and returns `next_cursor` for the next page.
Order responses exclude private processor configuration and the creation key digest.
Existing order reads remain available when new funding is disabled.

Controlled HTTP tests configure funding offers explicitly. The normal runtime uses the optional `payments` configuration.
The snapshot fixture verifies restoration and replay of orders, customer associations, checkout delivery, payment receipts, and Ledger credits.

### Checkout Delivery

The delivery worker uses the shared Paddle commerce client from `utils/billing`.
F102 uses the native per-transaction checkout URL in published `utils/billing` v0.20.0.
The application resolves that release through its normal Go module dependency.
Before transaction creation or uncertain recovery, it reads the retained price through that client.
The price must match the order identity and amount and have no recurring billing cycle.
A failed price read remains retryable without a new transaction dispatch intent.
An incompatible price leaves checkout unavailable with a retained reconciliation reason.
A durable customer association binds the processor customer to one billing account and environment.
The worker records its dispatch intent before it creates the processor transaction.
It verifies the returned transaction against the retained order, customer, price, quantity, currency, and server metadata.
The owner can read the verified transaction through the order's `checkout` resource.
Checkout creation does not grant funds.

A lost response or receipt write leaves the outcome unresolved.
Recovery reads processor transactions for the retained customer and order reference.
The worker requires one matching transaction before it completes delivery.
It does not repeat transaction creation after an uncertain dispatch.
Concurrent workers use durable claims and reject obsolete claim tokens.

### Completed Payment Credits

The processor worker reads signed events from the durable inbox.
A funding credit requires a completed event and the current processor transaction for the retained checkout.
Both sources must match the order's customer, price, quantity, amount, currency, and server metadata.
Captured payment amounts must explain the transaction total.
Conflicting, unavailable, or unmatched evidence remains unresolved with a reason and retry time.

The receipt, Ledger credit, paid order state, and applied event state commit in one database transaction.
The order identifies the financial effect independently of the event identifier.
Duplicate events and concurrent workers produce one receipt and one credit.
A failed receipt, order, or event write rolls back the Ledger credit.
A technical failure keeps the event pending and delays its retry by 30 seconds. Other events continue.
A delayed payment collection event cannot repeat a credit or change a paid order to pending.

The receipt retains gross payment, tax, processor fees, earnings, customer credit, and payout currency separately.
Unknown processor fees remain null. Payout amounts retain their own currency.
Controlled fixtures use the retained offer amount as the customer credit and keep processor fees separate.
These fixtures do not decide the production fee allocation or tax policy.
Owned receipt resources expose customer amounts without private processor evidence.

### Payment State Evidence

The worker verifies lifecycle events against the current processor transaction and the retained checkout.
A verified canceled transaction changes an unpaid order to `failed` without a credit.
A failed payment attempt leaves the order `pending` so the customer can retry checkout.
A completed transaction without its completed event remains unresolved with `completion_event_required`.
Lifecycle events cannot reverse a retained receipt. Paddle adjustments control financial reversals.

Each accepted processor observation retains its timestamp, complete evidence, and digest.
The observation, order state, and event state commit together under the account writer lock.
Funding credits and adjustments use the same observation check within their financial transaction.
An older processor snapshot cannot replace a newer retained observation.
Different evidence at the same processor timestamp requires reconciliation.
A corrupt retained observation at the same processor timestamp defers the affected event with `transaction_observation_integrity` and leaves its financial state intact. The worker continues processing other events.
The processor snapshot must not precede the signed event that requires its verification.
The observation boundary owns transaction revision checks before any refund effect.
The adjustment boundary separately rejects missing records, older adjustment revisions, and conflicting data at the same adjustment timestamp.
Refund hold refresh uses the saved evidence without another processor read.

Controlled HTTP tests cover cancellation, retryable failure, reordered events, concurrent workers, and failed writes.
Ignored account locks and order updates cannot commit partial observations, receipts, or Ledger entries.
Recovery applies one cancellation or funding credit. Restart and event replay preserve the financial effects.
The backup fixture restores observations with payment receipts and Ledger effects.
The browser shows a failed payment without a change to the existing balance.

### Receipts And Processor Portal

`GET /api/management/billing-accounts/{billing_account_id}/funding-orders/{order_id}/receipt` reads one verified payment receipt.
The response includes original and adjusted gross amounts, taxes, customer credit, credit reversals, and pending refund allocations.
It also includes the invoice number, payment time, environment, and current order state.
The database supplies one consistent snapshot. An unpaid order has no receipt.
Private processor fees, payout evidence, customer identifiers, and event bodies do not enter this response.

`POST /api/management/billing-accounts/{billing_account_id}/payment-portal-sessions` accepts an empty JSON object.
The server selects the owned processor customer in its configured environment and returns a temporary Paddle URL.
The response uses `201`, `Location`, and `Cache-Control: no-store`.
Each request creates a new session without a financial effect.
The service does not store or cache the URL.
The [Paddle customer portal](https://developer.paddle.com/api-reference/customer-portals/create-customer-portal-session/) supplies transaction history and invoice downloads.
The browser must open this URL directly, without an iframe.

### Browser Payment History

Billing history shows funding orders and verified receipts for the owned account. The account menu opens Billing history.
The view refreshes payment records automatically. The customer can request each additional page.
Each order shows its state, credit amount, environment, identifier, and creation time.
Pending orders have no receipt. A browser return URL cannot grant funds.

The receipt shows original and current payment amounts, taxes, customer credit, reversals, and pending refund allocations.
The browser keeps cent amounts as decimal strings and formats them with integer arithmetic.
It rejects invalid amounts, currencies, and receipt identities before display.
A failed refresh removes the affected records and shows a retry message.
Balance activity accepts opaque Ledger reservation identifiers, including payment refund holds.
A balance refresh disables its actions in place and exposes its busy state.
The refresh preserves focused inputs and unsaved spending-limit text.

The invoice button creates a temporary Paddle portal session and opens it in a separate tab.
The browser does not retain the session URL. A failed session request closes the empty tab.
Disconnecting the view cancels its pending requests and closes an unfinished portal tab.

`tests/blackbox/hosted-payments.spec.js` runs the normal CLI, authentication service, SQLite database, and browser.
A controlled Paddle HTTP protocol supplies transactions, signed events, adjustments, and portal sessions.
The test verifies delayed funding, receipts, pending holds, partial refunds, pagination, failure recovery, and desktop and narrow widths.
These checks do not qualify a live Paddle environment.
Controlled payment and provider reconciliation checks pass. F087 owns actual Paddle sandbox qualification without blocking F069 or F070 development completion.

### Browser Checkout

The browser adapts the PoodleScanner transaction checkout approach for one-time funding.
The owned `funding-offers` response supplies the provider, environment, public client token, and available credit amounts.
The response excludes the API key and webhook secret.
The customer selects a server offer. The browser sends its code with a creation key.

The browser retains the creation key and order reference in account-specific session storage.
A lost response retains the same key for retry after reload.
After order creation, the browser reads that order until checkout delivery finishes.
New orders, saved intents, history actions, and payment links use the same owned-order checkout resolver.
Each checkout opening reads current funding offers and matches their environment to the retained order and checkout.
A closed funding gate leaves order and receipt status readable.
Invalid saved intent stops checkout actions for that account and preserves the stored intent and payment link.

The adapter loads Paddle.js from its official CDN and initializes it once per page.
A token or environment change requires a page reload.
It opens the verified server transaction with customer changes and discount entry disabled.
See [Paddle transaction checkout](https://developer.paddle.com/build/transactions/pass-transaction-checkout/).

Paddle checkout events must match the active transaction identifier.
A completion event starts server status reads. It does not grant funds.
Verified server state refreshes the account balance and payment history.
A closed checkout retains the order for later use.
Automatic status reads stop after 30 attempts. The customer can request another status check.
Disconnecting the component cancels its requests and timers and closes its active checkout.

Add funds shows the funding amounts with links to the Paddle Buyer Terms, Refund Policy, and buyer support.
A retained order shows `Resume checkout` beside the Prepaid balance title and `Check payment status` in its status line.
The controlled browser tests cover response loss, reload, duplicate events, delayed confirmation, SDK failure, and checkout closure.
The tests also verify recovery from funding history without a retained browser intent.
Actual Paddle connectivity remains a separate qualification step.

### Payment Runtime Configuration

The optional `payments` object in the server configuration enables the signed webhook, event processing, and portal sessions.
Set `payments.checkout_enabled` to `true` to expose funding offers and accept and deliver new checkouts. Omit the field or set it to `false` to keep funding closed while the webhook operates.
Omit the `payments` object to disable payment processing and the webhook route.
An explicit empty object is invalid. The CLI retains it for payment validation before service startup or database access.
Owned historical records remain readable when payment processing is disabled.
The production configuration enables checkout for the dedicated Paddle account and USD 5 funding offer. Paddle approved the checkout domain, and LLM Proxy verified signed delivery from the dedicated live destination before the checkout configuration changed.
F101 tracks the operator deployment and live purchase validation.
See the [live preparation record](evidence/paddle-live-2026-11-19.md).

The following configuration shows the field contract. It does not authorize live payment qualification.

```yaml
payments:
  environment: sandbox
  checkout_enabled: true
  checkout_url: https://llm-proxy.mprlab.com/app/
  client_token: "${PADDLE_CLIENT_TOKEN}"
  processor_account_id: selected-paddle-account
  supplier_id: selected-platform-supplier
  api_key: "${PADDLE_API_KEY}"
  webhook_secret: "${PADDLE_WEBHOOK_SECRET}"
  offers:
    - code: five
      price_id: pri_00000000000000000000000000
      funding_cents: 500
```

The normal CLI reads configured values through its existing environment interpolation.
The required public client token starts with `test_` for sandbox or `live_` for production.
The server rejects a token from the wrong environment before database access.
Create this token in the selected Paddle account under Developer tools, Authentication.
The [Paddle.js initialization contract](https://developer.paddle.com/paddle-js/methods/paddle-initialize/) uses this token instead of the API key.
Configure an approved account default payment link before actual Paddle qualification.
Keep the shared account default when it serves another application.
The required `checkout_url` supplies this application's HTTPS checkout page for each transaction.
It must have no credentials, query, or fragment. The server adds the funding order identifier.
The public shell generator emits one synchronous inline capture in both browser entry pages.
The capture removes order and `_ptxn` query parameters before external scripts run.
Authenticated continuation verifies the owned order and its exact retained transaction through the normal APIs before opening checkout.
The Paddle.js adapter requires a clean current URL both before it requests the SDK and before it initializes the SDK.
Customers can select another known order from funding history or a checkout link. `Continue payment` in funding history returns to the dashboard and continues that order in Add funds. An unresolved creation request retains its original idempotency key. Transient continuation failures remain recoverable. Actual live acceptance remains F101 work.
Use an HTTPS test host for the sandbox default payment link. The November 19 dashboard rejected localhost. Production requires Paddle domain verification.
See the [default payment link contract](https://developer.paddle.com/build/transactions/default-payment-link/).
The [transaction checkout prerequisites](https://developer.paddle.com/build/transactions/pass-transaction-checkout/) define this processor setup requirement.
The same Paddle client, checkout delivery, and signed event processor run in both environments.
`payments.environment` selects `https://sandbox-api.paddle.com` for sandbox or `https://api.paddle.com` for production.
Controlled sandbox tests can set `api_base_url` to a loopback IP over HTTP, such as `http://127.0.0.1:18080`.
The test origin contains no path, credentials, query, or fragment. Real Paddle configurations use the origin selected by the environment.
The client treats redirects as failed requests. A redirected transaction creation retains its dispatch intent for reconciliation.
Offer amounts must be at least 500 cents. The server rejects incomplete processor identities and secrets at startup.
The selected price must satisfy the retained funding amount and currency before the service credits funds.

The normal service runs event processing when it starts and once per second during operation. It runs checkout delivery separately on the same schedule when checkout is enabled. Queued checkout delivery waits while checkout is closed.
The worker retains uncertain processor outcomes with a reason and retry time.
A failed checkout or event does not stop HTTP or other payments. See [Reconciliation Failures](#reconciliation-failures).
Shutdown cancels active processor requests through the shared client.
The payment database binds to one environment. A different environment requires a separate database.

### Payment Adjustments

F069 reads current transaction totals and all transaction adjustments through the shared Paddle client in utils v0.20.0.
Each adjustment must match the retained transaction, customer, currency, and funding item.
The worker checks approved amounts against the current adjusted totals before a financial change.
Separate [Paddle adjustment records](https://developer.paddle.com/api-reference/adjustments/list-adjustments/) retain refund status, tax, fees, and payout evidence.

Pending refunds reserve affected funds through Ledger. Rejected refunds release the hold.
Approved refunds produce cumulative compensating entries. Replayed events cannot repeat the same deduction.
Chargeback warnings and chargebacks cannot deduct more than the original customer credit for one order.
Reversed original adjustments and separate reversal records cannot restore the same funds twice.
The worker retains exact evidence and each applied revision in the same transaction as the Ledger effects.
Funding credits and current adjustments commit together, including refunds that precede the initial funding event.

Reconciliation, hold refresh, and receipt reads verify the digest of retained adjustment evidence through one database boundary.
That boundary compares stored reversal and pending amounts with the exact evidence through the shared cumulative rounding calculation.
The held amount cannot exceed the pending amount. The hold identity must match its order and revision.

Identical event replay performs this check before it accepts the retained result.
Changed evidence prevents financial effects, funded dispatch during hold refresh, and receipt publication.
Restoration of the original evidence permits recovery without repeated financial effects.

Development fixtures allocate customer credit in proportion to the original payment subtotal.
The cumulative debit rounds down to whole cents. Pending holds round up to whole cents.
Each revision retains the exact fraction. Full reversal removes the complete original credit.
Taxes and processor fees remain separate from the customer debit.
This development calculation does not select the production tax or fee policy.

A mandatory reversal can produce a negative account balance.
The service rejects new hosted work when available funds are negative or a pending refund lacks its complete hold.
This payment restriction does not replace an operator suspension.
New funding and admission checks use available funds to complete retained refund holds.
Controlled tests cover refund approval, rejection, concurrent processing, chargeback replay, reversal, and failed financial writes.
Failed Ledger account reads after hold release or refund debit roll back the complete adjustment transaction.
The original hold, receipt, order, and Ledger entries remain unchanged. The payment event stays pending for recovery.
Restored reads permit one refund across a reopened database and event replay.
Payment and provider reconciliation have controlled acceptance. F087 owns actual processor sandbox qualification without blocking F069 or F070 development completion.

### Audited Payment Reconciliation

The operator command compares processor transactions with funding orders, receipts, refund projections, and Ledger entries.
The command uses the configured shared Paddle client and the current service database.
It retains private processor evidence and its digest for each comparison.
It does not grant funds, reverse funds, or change a payment state.

```bash
make reconcile-payments PAYMENT_RECONCILIATION_CONFIG=config.yml PAYMENT_RECONCILIATION_RUN_ID=payments-2026-09-23T20
```

The run identifier binds to one processor account, supplier, and environment.
A new run retains its complete order set before it reads processor evidence.
Each result and its checkpoint commit in one transaction.
Concurrent workers use the same checkpoint. A failed write cannot leave a partial result.
Processor transport failure stops the command and leaves unfinished orders available for another attempt.
Retry the same command with the same run identifier after correction of the failure.

A completed run returns its retained JSON report without another processor request.
Use a new run identifier to compare newer records or include orders created after the previous run started.
The report separates timing, currency, discount, fee, amount, adjustment, Ledger, and duplicate-effect differences.
Each item identifies its funding order, billing account, observation time, and retained evidence digest.
A completed report can contain differences. Command success does not establish financial agreement.

For scheduled execution, use one new identifier for each UTC hourly interval.
Retry an unfinished interval with its existing identifier before the next scheduled run.
Keep the report with the run identifier. Review every nonempty `differences` collection.
Do not create corrective monetary entries without explicit approval and a retained audit record.
The scheduler contract does not activate a production schedule.

The complete backup includes runs, order sets, checkpoints, private evidence, and reports.
Controlled tests verify seeded differences, concurrent runs, failed checkpoints, processor outages, replay, and backup restoration.
Provider cost imports and approved corrections use the following contracts.

### Provider Cost Reconciliation

The provider comparison uses imported invoices or usage exports and the existing usage journal.
One import selects a provider, platform connection, credential version, and half-open UTC period.
Optional model and operation fields restrict this scope. Empty fields include all models and operations in the selected account scope.
The comparison includes attempts whose dispatch time is at least `period_start` and less than `period_end`.
It uses retained ratings and does not recalculate accepted prices from the current catalog.
The database decoder validates each retained charge. The comparison uses its decoded rational provider cost without parsing the public strings again.

```bash
make reconcile-provider-costs \
  PROVIDER_RECONCILIATION_CONFIG=config.yml \
  PROVIDER_RECONCILIATION_RUN_ID=provider-2026-09-22 \
  PROVIDER_RECONCILIATION_EVIDENCE=provider-evidence.json \
  PROVIDER_RECONCILIATION_SOURCE=provider-export.csv
```

The operator maps source fields into one normalized JSON object with these fields.
The original source can be an invoice, CSV export, or another retained provider document.

| Field | Required content |
| --- | --- |
| `source_reference` | Stable identifier for this source revision and scope |
| `source_sha256` | SHA-256 of the original source bytes |
| `provider` | Canonical provider identifier |
| `platform_connection_id`, `credential_version` | Retained credential binding for the source account |
| `provider_account_reference` | External account identifier declared by the operator |
| `period_start`, `period_end`, `reported_at` | RFC 3339 timestamps |
| `model`, `operation` | Optional exact scope filters |
| `currency` | Three-letter source currency |
| `usage_amount` | Usage cost before discounts, fees, and taxes |
| `discount`, `fees` | Separate source amounts, including explicit zero values |
| `attempt_count` | Optional count of provider attempts in this scope |

Each amount uses `numerator` and `denominator` strings. The denominator must be positive.
The service uses exact rational arithmetic and makes no currency conversion.
It compares USD usage amounts with known provider costs before the customer markup.
Discounts and fees remain separate report differences. They do not change customer charges.
An absent rating produces a missing-usage difference and prevents a complete cost comparison.
A source reported before the period ends produces a timing difference.
Repeated provider request identifiers produce a duplicate-effect difference.

The declared account mapping and normalized amounts are operator evidence.
The file digest proves retained-byte identity. It does not prove provider authenticity or correct source interpretation.
Without an imported attempt count, the report compares amounts but cannot establish that the provider listed every attempt.
Actual provider qualification remains separate from these controlled import tests.

The command limits normalized JSON to one MiB and the original source to 16 MiB.
It rejects unknown fields, changed source bytes, invalid amounts, and absent or mismatched credential bindings.
The source, normalized scope, local evidence, and report commit together.
A failed write leaves no partial import. Concurrent imports retain one report for the run identifier.
A completed run returns its retained report. A new run can compare later local observations against the same source.
A changed source revision requires a new source reference.

The complete backup preserves imported documents and reports with the journal, prices, Ledger, and payment records.
Schedule each provider comparison after its source period and export are available.
Use one identifier per comparison and retry that identifier after a failed import.
Review differences before any separately approved monetary correction.

### Approved Reconciliation Corrections

Reconciliation reports do not authorize monetary entries.
Use the existing F068 financial resolution and request credit resources for an approved customer charge correction.
An operator session must approve each request. Customer sessions cannot create these financial decisions.
Paddle remains authoritative for payment refunds and reversals.

1. Read the retained payment or provider report and its original evidence.
2. Verify the account, request, period, scope, and evidence digest before approval.
3. Record the approved amount and reason in the external review record.
4. For an unresolved reservation, use the financial resolution procedure in this document.
5. For a settled request, create its immutable `funds-credits/{credit_id}` resource with an operator session.
6. Put the retained report reference in `evidence_reference` and the approved reason code in `reason`.
7. Verify the returned credit receipt and current account balance.
8. Run a new reconciliation comparison after the correction.

For a provider report, use `provider-reconciliation:{run_id}:{local_evidence_digest}` as the retained report reference.
The API retains this reference as review evidence. The operator verifies its scope before approval.
The audit record retains the operator identity, exact credit, reason, report reference, time, and Ledger effect.
A repeated credit identifier has one effect. A different repeat produces `409`.
The correction cannot exceed the settled customer charge after prior credits.

The original rating, provider cost, payment receipt, and completed reconciliation report remain unchanged.
A new provider comparison can still show the original cost difference after a customer credit.
The credit records an approved customer decision. It does not certify the provider invoice or replace missing usage evidence.

Controlled acceptance funds an account through Paddle, incurs a metered charge, and retains a provider cost difference.
Customer approval attempts fail. The operator credit applies once and restores the exact account remainder.
A later Paddle refund produces the expected balance and a payment report without financial differences.
The existing F068 tests cover failed audit writes, concurrent corrections, and restart recovery.

### Operational Financial Signals

Use the existing managed database for operational financial signals:

```bash
make hosted-financial-signals HOSTED_SIGNALS_CONFIG=/private/path/config.yml
```

The command opens the database in read-only mode and reads one consistent transaction.
It does not initialize a schema, create accounts, contact providers, or change financial records.
Its JSON report contains aggregate counts, timestamps, exact amounts, and comparison codes.
It excludes account identifiers, provider credentials, request content, and raw processor evidence.
A missing database, failed read, or invalid retained comparison stops the command with an error.

| Signal | Meaning |
| --- | --- |
| `unresolved_attempts` | Count and oldest creation time of uncertain provider attempts without a settlement. |
| `active_attempts` | Count and oldest creation time of prepared or dispatched attempts of open requests. |
| `pending_usage_deliveries` | Count and oldest creation time of observations awaiting financial delivery. |
| `unsettled_completed_requests` | Completed requests with held reservations. The timestamp is the oldest request update time. |
| `open_reconciliation_cases` | Count and oldest creation time of cases without a resolution. |
| `absorbed_requests` | Count and oldest settlement time of failed requests that settled at zero. |
| `unresolved_payment_events` | Count and oldest receipt time of payment events that did not pass verification. |
| `unresolved_checkouts` | Count and oldest creation time of undelivered checkouts with a failed attempt. |
| `pending_payment_comparisons` | Count and oldest creation time of incomplete payment comparison runs. |
| `latest_payment_comparisons` | Number of orders with a completed comparison and the oldest selected observation time. |
| `latest_provider_comparisons` | Number of compared provider scopes and the oldest selected comparison time. |
| `payment_differences` | Difference counts by code from the latest completed comparison for each funding order. |
| `provider_differences` | Difference counts by code from the latest comparison for each provider scope. |
| `posted_cents`, `reserved_cents` | Exact totals from the existing Ledger balance reader across billing accounts. |
| `reconciliation_held_cents` | Total funds held for financial reconciliation. |
| `unsettled_fraction_usd` | Exact sum of account charge remainders. |
| `known_platform_exposure_usd` | Exact sum of known provider costs of absorbed requests and of costs above request authorization. |
| `incomplete_provider_costs` | Number of exposure records whose provider cost remains incomplete. |

A provider scope includes its connection, credential version, supplier account, period, model, operation, and currency.
Comparison selection uses the observation or creation time, with the run identifier as a stable tie-breaker.
Older differences remain in their audit records but do not replace the latest comparison for the same scope.
Zero compared orders or scopes means comparison evidence is absent. It does not establish agreement with external records.
Known exposure can remain after a customer waiver. An incomplete cost does not establish zero additional exposure.
The sum of account remainders can exceed one cent. The report does not settle that sum across accounts.

Compare queue timestamps with `observed_at` to measure age.
Select alert thresholds in the deployment monitor according to the approved service policy.
Keep active requests separate from uncertain attempts when evaluating these signals.
Use the existing reconciliation procedures to investigate differences and unresolved work.
Run `make test-hosted-signals` for CLI, financial snapshot, and comparison acceptance.

### Payment Event Inbox

F069 adds `POST /api/payments/paddle/events` through the shared Paddle signature verifier from `github.com/tyemirov/utils/billing`.
The package resolves from `@latest` to v0.19.0.
The receiver verifies `Paddle-Signature` against the raw body before JSON parsing.
The configured secret binds each receiver to one processor account and environment.
The receiver rejects duplicate signature headers and bodies above one MiB.

The inbox retains the verified body, event identifier, entity identifier, event time, receipt time, and processor identity.
These records are private financial evidence. They are not customer response fields or log messages.
The database key includes the environment, processor account, and event identifier.
An identical event has one record across service instances and restarts.
Notification identifiers, JSON property order, and equivalent timestamp offsets do not change event identity.
Different content for the same event produces `409`.

The receiver returns `200` only after the inbox transaction commits. A database failure produces `503`.
Inbox acceptance does not grant funds or establish that an event matches a funding order.
The event starts as `pending` for the payment processor worker.
Paddle distinguishes completed transaction processing from initial payment collection.
F069 funding requires verified `transaction.completed` evidence and a matching order.
See [Paddle transaction completion](https://developer.paddle.com/webhooks/transactions/transaction-completed/).

`make test-hosted-payments` tests the real HTTP receiver with the shared verifier and SQLite storage.
The current component has controlled development integration only.
Payment and provider reconciliation have controlled acceptance. F087 owns actual processor sandbox qualification without blocking F069 or F070 development completion.
Production payments remain disabled.

### Processor Sandbox Qualification

On 2026-09-23, the operator moved sandbox setup and actual qualification to F087.
F087 does not block F069 or F070 development completion.
The controlled acceptance suite remains required.

Read-only product and notification requests succeeded with the sandbox API key from this private local file:

`/Users/tyemirov/Development/PoodleScanner/configs/.env.ps`

The file contains `PADDLE_API_KEY_SANDBOX`, `PADDLE_CLIENT_TOKEN_SANDBOX`, and `PADDLE_WEBHOOK_SECRET_SANDBOX`.
Only the API key was verified against Paddle. No credential values were copied or disclosed.
At that inspection, the account had active PoodleScanner, Hecate, and Crossword products, but no active LLM Proxy product or USD 5 funding price.
No listed notification destination targeted LLM Proxy.
These API results do not establish the platform supplier or the canonical Paddle account identity.

F087 must configure a distinct product, a one-time USD 5 price, the checkout origin, and the LLM Proxy notification destination.
The notification destination must use its own secret.
Do not use PoodleScanner or Hecate product identifiers for LLM Proxy funding.
Hecate uses RevenueCat for browser Paddle commerce. F069 retains the direct shared Paddle integration used by PoodleScanner.
Production payments remain disabled.

This procedure uses actual Paddle sandbox transactions through the normal application runtime.
Controlled protocol tests and simulated notifications cannot establish actual checkout or refund acceptance.
Obtain the operator authorization required by the development acceptance contract before this procedure.
The native target verifies financial checkpoints. F087 owns actual sandbox scenario receipts.
Sandbox setup and actual qualification do not block F069 or F070 development completion.

On November 19, 2026, F087 verified the existing Marco Polo Research Lab sandbox account and created dedicated LLM Proxy product, price, and notification resources.
The authenticated dashboard confirmed the supplier and saved the LLM Proxy default payment link.
A new unpaid order opened actual Paddle Checkout with the correct USD 5 item.
Actual checkout, delayed confirmation, signed delivery, replay, partial and full refunds, isolation, two-order native reconciliation, and financial backup restoration passed after B334 through B337 corrections.
Final local `make ci` passed all 15 gates with exact 100.0% Go coverage, 188 frontend browser cases, and all 13 authenticated browser cases.
The temporary qualification runtime is stopped and its dedicated notification destination is paused; a continuing pilot needs a durable checkout host and webhook origin.
Generated checkout URLs depend on account settings and can change without a transaction revision.
Revision comparisons exclude only that URL and computed refund aggregates; original transaction evidence and independent adjustment history remain authoritative.
See the [dated sandbox qualification record](evidence/paddle-sandbox-2026-11-19.md) for results and the private resume location.

#### Required Inputs

Record the source commit, authorization reference, sandbox supplier, processor account, and qualification run identifier.
Use the normal server configuration with `payments.environment: sandbox`, `payments.checkout_enabled: true`, and a separate managed database.
Omit `payments.api_base_url` so the shared client selects the actual Paddle sandbox API.
Use sandbox credentials and a `test_` client token from the same processor account.
Keep credentials in the existing private environment input. Do not copy credentials into qualification reports.
Select a one-time USD price that matches the configured funding offer of at least 500 cents.
Record its tax treatment and expected customer credit before checkout.
Use isolated application accounts and no paid model-provider dispatches during payment qualification.

Record the browser origin, API origin, authentication configuration, and externally reachable webhook URL.
Configure the sandbox notification destination for `/api/payments/paddle/events` on that API origin.
Select the transaction and adjustment events required by the payment state contracts in this document.
Use the destination secret in the application configuration.
Configure the default payment link for the browser origin.
Do not infer these origins from a production deployment or a controlled browser fixture.

#### Required Scenarios

| Scenario | Procedure and required evidence |
| --- | --- |
| Checkout | Create a fresh application account and funding order through the browser. Complete the server-created transaction with a Paddle test card. Retain its transaction identifier, funding order, and rendered receipt. |
| Delayed confirmation | Hold delivery of the completion notification after sandbox checkout. Verify that browser completion leaves funds unavailable. Restore delivery and verify one funding credit after processor verification. |
| Signature rejection | Send an invalid signature to the selected receiver. Verify rejection and no funding change. Retain a valid Paddle delivery identifier and its successful response separately. |
| Notification replay | Replay the completion notification through Paddle. Restart the application and verify one receipt and one funding credit. |
| Partial refund | Request a partial sandbox refund for the funded transaction. Verify the pending hold, approved reversal, adjusted receipt, and remaining available funds. |
| Full refund | Refund the remaining refundable amount. Verify the complete customer credit reversal and zero remaining funds for an unused account. |
| Account isolation | Use another application account to read the funding order and receipt. Verify denial and no exposure of processor evidence. |
| Reconciliation | Run `make reconcile-payments` with the sandbox configuration and a new run identifier. Resolve each difference through the documented review procedure. Replay the run and verify the same report. |

Use the current [Paddle sandbox test cards](https://developer.paddle.com/sdks/sandbox/) for checkout.
Paddle sandbox automatically approves refund adjustments every ten minutes.
Record the observed pending and approved states instead of assuming immediate approval.
Use Paddle notification replay for the original transaction. An unrelated simulated transaction cannot establish this financial chain.

#### Native Financial Checkpoint

After each stable financial transition, write the expected order state and exact receipt amounts to a private JSON file.
Use actual account and order identifiers. Keep the expected amounts independent of the observed application response.
The following example describes a USD 5 credit with USD 0.50 tax and no refund:

```json
{
  "orders": [{
    "order_id": "funding-REPLACE_WITH_ACTUAL_ORDER",
    "billing_account_id": "billing-REPLACE_WITH_ACTUAL_ACCOUNT",
    "state": "paid",
    "receipt": {
      "credit_cents": "500",
      "gross_cents": "550",
      "tax_cents": "50",
      "reversed_cents": "0",
      "pending_refund_cents": "0"
    }
  }]
}
```

For an unpaid `created`, `pending`, or `failed` order, specify `"receipt": null`.
For a pending refund, keep the current funding state and specify the expected `pending_refund_cents`.
For an approved refund, specify `partially_refunded` or `refunded` and the expected cumulative `reversed_cents`.
The original gross, tax, and credit amounts remain unchanged.

```bash
make qualify-paddle-sandbox \
  PADDLE_SANDBOX_CONFIG=/private/path/config.yml \
  PADDLE_SANDBOX_RUN_ID=sandbox-paid-2026-09-23T20 \
  PADDLE_SANDBOX_EXPECTATIONS=/private/path/expected-paid.json
```

Use the normal environment interpolation for credentials in the selected configuration.
The target requires the managed SQLite database and actual sandbox API selection without an origin override.
It reads the selected orders and receipts before and after the existing payment reconciliation command logic.
That logic uses the shared Paddle client and retains its normal durable report.
Each selected order must have matching account ownership, state, amounts, processor evidence, and no reconciliation differences.
The target rejects empty expectations and missing orders. It does not create payments or change customer funds.

Use a new run identifier for each checkpoint so an earlier report cannot substitute for current processor reads.
If reconciliation stops, resume its retained run with `make reconcile-payments` before a new qualification checkpoint.
The successful target prints the safe report and retains its evidence through the existing database resources.
Other orders in the report remain outside the selected checkpoint assertions.
This target does not prove browser checkout, webhook delivery timing, or the complete scenario procedure by itself.
Normal CI skips this actual sandbox lane. Controlled tests verify its input rejection separately.

#### Evidence And Failure Handling

Retain UTC times, scenario results, safe resource identifiers, application receipts, notification delivery results, and reconciliation run identifiers.
Record browser acceptance at desktop and narrow widths through automated browsers.
Retain the private consistent database snapshot through the existing backup procedure.
Keep raw payment evidence private. Exclude secrets, session cookies, and personal customer details from shared reports.
For each failure, retain the first failed assertion and its safe diagnostic output.
Continue from the retained order and run identifiers after correction. Do not create another payment to hide an uncertain outcome.
Leave sandbox qualification incomplete until all required scenarios have their actual evidence.
The qualification report must distinguish actual sandbox results, controlled protocol results, and unexecuted scenarios.
Sandbox completion does not authorize production activation or establish provider invoice acceptance.

### Issue Responsibilities

| Issue | Resources and responsibilities |
| --- | --- |
| F065 | Billing accounts, platform connections, hosted access grants, prepaid access, tenant assignments, and customer onboarding |
| F066 | Request identities, billable attempts, usage observations, usage journal, and recovery |
| F067 | Price snapshots, provider costs, customer charges, and maximum authorized costs |
| F068 | Credit ledger, funds reservations, admission, settlement, and account holds |
| F069 | Funding orders, payment receipts, payment inbox, delivery outbox, and reconciliation |
| F070 | Shared decisions, complete service acceptance, and launch requirements |

F036 owns public price comparison. F067 must use the same catalog condition model.
P006 owns proposed service commitments. This document does not establish a service commitment.

## Existing Integration Reuse

The source review on 2026-09-22 identified the following implementation sources.
These are source findings, not evidence of deployed payment acceptance.

| Source | Reuse in LLM Proxy |
| --- | --- |
| `utils/billing` | Shared Paddle provider, signature verifier, checkout, portal, and webhook interfaces |
| `PoodleScanner/internal/billing` | Direct Paddle integration, catalog verification, and credit grant adapter |
| `PoodleScanner/web/site/js/core/billingCheckoutClient.js` | Browser checkout initialized from server configuration and an existing transaction ID |
| `PoodleScanner/test/web/tests/acceptance/billing-reconciliation-boundary.spec.js` | Checkout reconciliation and account isolation test approach |
| `Hecate/backend/internal/crosswordapi/billing_service.go` | Durable event records, transaction identity, retry state, and idempotent grants |
| `ledger/pkg/ledger` and `ledger/api/credit/v1/credit.proto` | Shared grant, reserve, capture, release, refund, and account isolation contracts |

Paths in this table are relative to the sibling repositories under the common development directory.
PoodleScanner currently imports `github.com/tyemirov/utils v0.17.1`.
Its billing integration uses `github.com/tyemirov/utils/billing`.
The shared package exposes `NewPaddleProvider`, `NewPaddleWebhookVerifier`, and `WebhookProcessor`.
Use the shared package instead of creating another Paddle transport or signature implementation.
Verify the selected release API before adding its dependency.

PoodleScanner creates Paddle transactions on the server before opening browser checkout.
Reuse this sequence and its separate sandbox and production configuration.
Browser completion must trigger a server status read, not a credit grant.
The selected account and funding order must control each transaction association.

Hecate currently routes purchases through RevenueCat and grants credits through Ledger.
Reuse its durable event and retry approach for direct Paddle funding.
LLM Proxy does not require RevenueCat, App Store, or Google Play integration.
Desktop and mobile browser widths remain part of browser acceptance.

The source products have different commercial rules.
PoodleScanner requires an active subscription for its top-up packs.
Hecate retains previously granted credits after purchase refunds.
LLM Proxy requires prepaid funding without a subscription and compensating entries for payment reversals.
Adapt these product rules explicitly while retaining the shared integration code.

### Shared Ledger Assessment

Ledger supports `Reserve`, `Capture`, `Release`, `Refund`, and atomic batches within one Ledger account.
Its current amounts use integer cents.
Its reservation expiry makes held funds spendable and prevents later capture.
Its refund operation credits a prior usage debit. It does not reverse a funding grant.

F067 defines exact fractional accounting without interpreting `amount_cents` as another unit.
F068 preserves holds for unresolved provider work without automatic Ledger expiry.
F069 applies payment reversals separately from refunds of usage debits.

The Ledger integration guide also describes an embedded Go service and a public `Store` interface.
Ledger F004 exposes the existing GORM adapter as `pkg/gormstore` in [merged PR 102](https://github.com/tyemirov/ledger/pull/102).
LLM Proxy uses this package from the published Ledger v1.1.0 module.
Its public integration tests prove that application records and Ledger effects share the caller's transaction.
They also verify permanent holds after restart and atomic settlement below the reserved amount.
The operator authorized publication on 2026-09-23. Release CI and publication completed for commit `7ba6162535652bcac01a08cd1bb6bf97085878d8`.
Use shared Ledger domain code or the existing service contract wherever it satisfies that boundary.
Keep one authority for balances. Do not add a competing local balance ledger.
Implement missing shared capabilities in their owning package instead of creating incompatible financial behavior in LLM Proxy.

A remote Ledger transaction cannot commit atomically with the LLM Proxy database.
F068 requires request admission, reservation, and ledger effects in one database transaction.
The published GORM store supplies this transaction boundary.
The credit boundary accepts the shared Ledger `MetadataJSON` type.
A closed set of string fields supplies the metadata for reservations, settlement, credits, and payment adjustments.
Public tests check transaction recovery and rejection before unauthorized provider dispatch.

## Current Integration Boundaries

The management API uses TAuth sessions and an explicit administrator identity.
`management_api.go` registers account resources and applies authentication and mutation middleware.
The current administrator boundary can restrict platform connection mutations.

`management_store.go` owns the managed database and encrypted provider credentials.
`account_connections_store.go` owns customer connections and tenant assignments.
Current assignments select either a customer connection or prepaid access through a system-issued hosted access grant.
The service must not substitute platform credentials when a customer connection fails.

`catalog_service.go` owns exact provider price selection.
Its current condition model includes provider billing conditions.
F067 must extend that contract where hosted pricing requires additional conditions.

`management_usage_writer.go` records operational telemetry through a memory queue.
These records do not establish customer funds or financial history.
F066 writes financial evidence durably before dispatch and before settlement.
HTTP acceptance fills this queue before a hosted request.
The request retains exact usage and one delivery record while the telemetry writer drops its records.
Replay returns the saved result without another provider call.

`media_operations.go` retains operation identities, catalog revisions, and credential references.
The development admission path binds these identities to the usage journal in the same transaction.
The worker connects dispatch and recovery to that identity.
The shared journal records native usage or explicit unknown quantities through the supported execution adapters.
Credential rotation must preserve recovery references for accepted work.
Revocation must prevent new provider work while permitting authorized result recovery.

`upstream_admission.go` controls provider capacity.
F068 enforces financial admission separately and before each paid dispatch.
Native HTTP, client protocols, MCP, dictation, and media workers require the same financial authority.

## Launch Decisions

The operator resolved these decisions on 2026-12-07 unless stated otherwise. See [Product Decisions](#product-decisions).

- Platform supplier and Paddle account: Marco Polo Research Lab, seller 287367. See the [live preparation record](evidence/paddle-live-2026-11-19.md).
- Tax: checkout adds tax to the selected funding amount.
- Paddle fees: they reduce platform proceeds, not customer credit.
- Maximum account exposure: no per-account limit for absorbed cost. Financial signals alert the operator.
- Failed work: the platform absorbs provider failures. Customer cancellations are charged for measured usage.
- Retention: seven years for platform financial records.

These decisions remain open:

- Charges for provider continuations.
- Dispute holds and authorized deletion procedures consistent with Paddle requirements.
- Commercial authorization and paid capacity for each provider with enabled offerings.

## Development Acceptance

The table shows each child issue with its implementation and selected acceptance tests.
The tests use public interfaces with controlled dependencies. F065 through F070 development acceptance passed on 2026-09-26.

| Issue | Implementation | Acceptance evidence |
| --- | --- | --- |
| F065 | [Accounts](../internal/proxy/hosted_accounts.go), [platform credentials](../internal/proxy/hosted_platform_connections.go), [grants](../internal/proxy/hosted_grants.go), and [assignments](../internal/proxy/hosted_assignments.go) | [Grant isolation and revisions](../internal/proxy/hosted_grants_test.go), [startup integrity](../internal/proxy/hosted_funds_schema_recovery_internal_test.go), and [browser setup](../tests/blackbox/hosted-access.spec.js) |
| F066 | [Journal](../internal/proxy/hosted_journal.go), [text identity](../internal/proxy/hosted_text_requests.go), and [media execution](../internal/proxy/hosted_media_worker.go) | [Interrupted execution](../internal/proxy/hosted_journal_interruption_recovery_internal_test.go), [journal reads](../internal/proxy/hosted_financial_reads_internal_test.go), and [telemetry independence](../internal/proxy/hosted_telemetry_independence_internal_test.go) |
| F067 | [Exact rating](../internal/proxy/catalog_rating.go), [price snapshots](../internal/proxy/hosted_rating_snapshot.go), and [charge summaries](../internal/proxy/hosted_rating_summary.go) | [Price integrity](../internal/proxy/hosted_rating_integrity_internal_test.go), [request credits](../internal/proxy/hosted_request_credit_summary_internal_test.go), and [provider acceptance](../internal/proxy/hosted_runtime_text_catalog_internal_test.go) |
| F068 | [Funds admission](../internal/proxy/hosted_funds.go), [settlement](../internal/proxy/hosted_funds_settlement.go), and [recovery](../internal/proxy/hosted_funds_recovery.go) | [Concurrent processes](../internal/proxy/hosted_funds_process_internal_test.go), [database restoration](../internal/proxy/hosted_funds_backup_internal_test.go), and [funded browser use](../tests/blackbox/hosted-service.spec.js) |
| F069 | [Payment runtime](../internal/proxy/hosted_payments_runtime.go), [verified credits](../internal/proxy/hosted_payments_processing.go), and [reconciliation](../internal/proxy/hosted_payments_reconciliation.go) | [Payment recovery](../internal/proxy/hosted_payments_credit_recovery_internal_test.go), [reconciliation recovery](../internal/proxy/hosted_payments_reconciliation_recovery_internal_test.go), and [browser payments](../tests/blackbox/hosted-payments.spec.js) |

On 2026-09-26, `make test-hosted-billing` passed all Go groups, client checks, and backup restoration.
Its four browser scenarios passed in 42.6 seconds after the advertised Responses image implementation.
These checks use controlled payment and provider protocols.

Final stack CI passed all 14 gates in 1442 seconds, with 100.0% Go coverage and zero uncovered statements across 21318 statements.
All 164 frontend tests and 11 authenticated browser tests passed.
The [provider measurement evidence](#remaining-provider-measurement-contracts) records the native sources and their limits.
The [launch decisions](#launch-decisions) record the production activation prerequisites.
The operator selected advertised pricing for Responses images. Admission requires complete priced quantities and combined price bounds.

F065 through F069 passed development acceptance before F070 closure.
Use controlled provider and processor protocols for repeatable development tests.
Run `make test-hosted-billing` for the complete controlled acceptance target.
This target runs hosted HTTP, exact rating, payments, official clients, database restoration, and authenticated browser checks.
It runs funds, payments, and the remaining hosted Go checks in separate package invocations with the standard timeout.
The groups preserve the complete test selection. Client, database restoration, and browser checks follow the Go groups.
The funded browser test uses the normal server, authentication, database, and Ledger with controlled Paddle and provider HTTP responses.
It verifies login, hosted model selection, a USD 5 credit, one provider call, and idempotent replay.
The browser shows a USD 0.01 provider cost and a USD 0.013 customer charge.
The account retains USD 4.99 and an exact USD 0.003 unsettled charge remainder.
The test also verifies the payment receipt, account isolation, suspension, and layouts at 1440, 390, and 320 pixels.
This scenario does not prove actual Paddle connectivity or acceptance for every provider operation.
The target also includes the combined funding, usage, approved correction, and refund workflow.
F087 owns sandbox resource setup and actual processor qualification. Neither is a gate for F069 or F070 development completion.
Record actual sandbox evidence separately from local protocol tests.
Use real HTTP entry points and automated browsers at desktop and mobile widths.
Restore one consistent database backup that contains all financial resources.
Prove account isolation, exact charges, bounded spending, and recovery through the public interfaces.

Production activation and live financial qualification require explicit operator authorization.
Development completion does not establish deployment, real payment acceptance, or provider invoice reconciliation.

## Operator Launch Checklist

This checklist controls production readiness and activation evidence. It does not authorize deployment or financial operations.
The tracked configuration enables hosted admission for the selected offerings. An operator activates prepaid provider access for a provider with its platform connection. Create none until the applicable prerequisites pass.
Record the source revision, configuration identity, date, and result for each check.

- [ ] Complete F065 through F070 development acceptance. Attach the `make test-hosted-billing` result for the selected source.
- [ ] Resolve the remaining [launch decisions](#launch-decisions).
- [ ] Create a qualified platform connection for each provider with enabled offerings. Follow the [prepaid provider access procedure](#prepaid-provider-access-procedure).
- [ ] Record commercial authorization and paid capacity for every selected offering.
- [ ] Qualify native usage, exact provider costs, and maximum authorized costs for every selected provider operation.
- [ ] Verify the advertised Responses image schedule. Keep absent cache measurements unknown and actual invoice costs separate.
- [ ] Complete the applicable [processor sandbox qualification](#processor-sandbox-qualification) under F087. Keep actual evidence separate from controlled protocol results.
- [ ] Examine the [payment runtime configuration](#payment-runtime-configuration), supplier identity, processor account, funding offers, webhook destination, and environment binding.
- [ ] Keep credentials in the configured private input. Make sure reports and customer responses contain no secret values.
- [ ] Restore a [consistent financial backup](#financial-backup-and-restore). Compare funds, exact remainders, reservations, payment receipts, and reconciliation records together.
- [ ] Configure [financial signals](#operational-financial-signals) and assign an operator for unresolved attempts, settlement delays, and reconciliation differences.
- [ ] Examine platform credentials, system-issued grants, prepaid access states, and provider assignments. Keep customer-owned provider access separate.
- [ ] Record explicit operator authorization before deployment, hosted activation, or actual payment acceptance.
- [ ] Verify signed delivery on the active Paddle destination with checkout closed before enabling live funding.
- [ ] At authorized activation, test funding, exact usage charges, receipts, idempotent replay, account isolation, and financial recovery through public interfaces.
- [ ] Use [audited financial resolution](#audited-financial-resolution) for uncertain outcomes. Keep their reservations until the recorded decision permits settlement or release.

An unsuccessful check leaves its offering or financial operation unqualified. Keep its cause and required corrective action in the activation record.

### Prepaid Provider Access Procedure

An operator enables prepaid provider access once for each provider. Tenant owners then select it without operator action.

1. Before the first deployment of F132, read the production database. Count the rows of `managed_journal_request_records`, and count the rows of `managed_platform_connection_records` for each provider. The [F065 startup step](#f065-resource-state) requires zero journal requests and at most one platform connection for each provider.
2. Sign in with an address in `management.admin_emails`.
3. Create the provider's platform connection with `POST /api/management/platform-connections`. Send an `Idempotency-Key` header and the `name`, `provider`, and `fields` values. The server verifies the credential with the provider before it stores the encrypted value. To rotate the credential, send `PUT /api/management/platform-connections/{platform_connection_id}` with `name`, `provider`, `fields`, and the current `version`.
4. The account owner funds the billing account and selects **Use prepaid balance** for the provider in the browser. The API equivalent is `PUT /api/management/tenants/{tenant_id}/connections/{provider}` with the body `{"kind": "prepaid_access"}`.
5. To suspend an account, send `PATCH /api/management/billing-accounts/{billing_account_id}/prepaid-access` with `state` set to `suspended`, the current `revision`, and `reason`. Send `state` set to `active` to restore it.

Check the provider’s text default against `hosted.offerings`. When the default lacks prepaid access, tenants select an enabled model in their profile or name it in each request.

## Application financial evidence

F091 exposes retained financial evidence to the tenant's API key.
The application can resolve one request by its idempotency key or retained request ID.
The resources appear in the [client protocol contract](client-protocols.md#hosted-financial-requests).

The reads use existing journal, reservation, price snapshot, and settlement records.
They do not dispatch provider work, reconcile execution, or change funds.
Each response retains the request digest, price digest, catalog revision, currency, and held maximum cents.
Only the owning tenant can read the response.
The API omits provider credentials, execution payloads, account owner identity, and account remainder values.

The original settlement receipt remains immutable.
Its exact customer charge and posted integer cents describe different financial boundaries.
Later credits and corrections remain separate records.
The receipt survives deletion of execution payload files.
Current financial reads do not establish a quote before execution.
F092 owns that additional contract.

## Mandatory quote contract

F092 adds [quoted hosted execution](client-protocols.md#quoted-hosted-execution) for application consumers.
Each quote binds the tenant, request, processing digest, grant, account, price snapshot, maximum, and expiry.
Quote creation and its ledger hold share one database transaction.
The journal uses explicit `quote_reserved` state before consumption.
Ordinary request keys cannot address the quoted journal namespace.

Consumption, explicit release, and expiry recovery use the same database writer fence.
Only consumption creates the native response or media operation identity.
It transfers the existing hold instead of reserving again.
The server checks current authority before each provider attempt.
The retained price snapshot enforces the cumulative attempt and quantity bounds.

The quote resource remains readable after payload deletion or grant revocation while the tenant's API key remains valid.
An explicit release returns durable `released` state.
Expiry recovery returns durable `expired` state.
Neither terminal state permits later consumption.
GET requests do not change those states.

Failed quoted work settles at zero under [Failed Work Settlement](#failed-work-settlement), without a result publication receipt.
The original exact charge and account cent effect remain separate.

The journal CHECK transition accepts only the exact predecessor schema.
Startup pins one connection and suspends its foreign keys before the migration transaction.
The database writer lock serializes migration with other instances.
The transaction preserves journal rows, indexes, triggers, financial receipts, and references.
It validates the current schema and requires an empty `foreign_key_check` result.

Startup restores and verifies foreign key enforcement after commit or rollback.
A restoration failure discards the connection and closes its pool before service publication.

Controlled HTTP, SDK, browser, migration, and provider protocol tests establish this implementation behavior.
They do not establish operational provider access, model quality, hosted account qualification, or production activation.
Those qualifications remain separate under the existing hosted activation contract.

// @ts-check

import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { load } from "js-yaml";
import {
  assertPublicDocumentShell,
  LOOPAWARE_PIXEL_URL,
  renderPublicFooter,
  renderPublicHeader,
  renderPublicShellHeadAssets,
} from "./public_site_shell.mjs";

const PUBLIC_ORIGIN = "https://llm-proxy.mprlab.com";
const RESOURCE_ROOT = "site/resources";
const REPORT_PATH = "docs/marketing/seo-resource-cluster-report.md";
const RESOURCE_PUBLISHED_DATE = "2026-07-06";
const RESOURCE_DEFAULT_MODIFIED_DATE = "2026-07-11";
const CONNECTION_DASHBOARD_MODIFIED_DATE = "2026-09-10";
const CURRENT_PUBLIC_CONTENT_MODIFIED_DATE = "2026-08-08";
const PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE = "2026-08-22";
const REQUEST_DISPOSITION_MODIFIED_DATE = "2026-09-03";
const CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE = "2026-12-04";
const TEXT_MODEL_SELECTION_STEP = "Call GET /v1/models with the tenant client key as a bearer credential. Choose a model record with llm_proxy_text_offering and set LLM_PROXY_MODEL to its id.";
const LANDING_MODIFIED_DATE = CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE;
const PRODUCT_NAME = "LLM Proxy";
const API_DOCUMENTATION_PATH = "/docs/";
const DEVELOPERS_PATH = "/developers/";
const DEVELOPER_DISCOVERY_MODIFIED_DATE = "2026-12-04";
const SDK_PARITY_MODIFIED_DATE = "2026-12-03";
const SWIFT_PREVIEW_SOURCE = Object.freeze({
  label: "Get the pinned Swift source from GitHub",
  href: "https://github.com/tyemirov/llm-proxy/tree/ae6cee49aa3752e1e6982610219737d1492bc04b",
});
const KOTLIN_PREVIEW_SOURCE = Object.freeze({
  label: "Get the v1.12.28 source from GitHub",
  href: "https://github.com/tyemirov/llm-proxy/tree/v1.12.28",
});
const CLIENT_AUTHENTICATION_RESOURCE_SLUG = "llm-proxy-client-authentication";
const OPENAI_PROTOCOL_RESOURCE_SLUG = "openai-compatible-provider-gateway";
const ANTHROPIC_PROTOCOL_RESOURCE_SLUG = "anthropic-claude-messages-proxy";
const SWIFT_SDK_RESOURCE_SLUG = "ios-swift-llm-proxy-client";
const KOTLIN_SDK_RESOURCE_SLUG = "android-kotlin-llm-proxy-client";
const NODE_SDK_RESOURCE_SLUG = "nodejs-llm-proxy-client";
const CURRENT_CONTRACT_DOCUMENTATION_MODIFIED_DATE = CURRENT_PUBLIC_CONTENT_MODIFIED_DATE;
const MIN_PAGE_COUNT = 40;
const MAX_PAGE_COUNT = 50;
const canonicalV2Contract = await readCanonicalV2Contract();

const evidence = Object.freeze({
  readme: "README.md",
  providerRouting: "docs/implementation/provider-routing-plan.md",
  dictation: "docs/implementation/dictation-endpoint-plan.md",
  campaign: "docs/marketing/social-media-60-day-campaign.md",
});

const pages = Object.freeze([
  evidencedPage({
    slug: "multi-provider-llm-proxy",
    category: "Provider routing",
    relatedSlugs: [
      "openai-claude-gemini-one-endpoint",
      "go-client-v2-only-llm-proxy",
      "python-client-v2-only-llm-proxy",
      "installable-llm-proxy-cli",
    ],
    primaryKeyword: "multi-provider LLM proxy",
    title: "Integrate once through one multi-provider LLM proxy",
    description: "Connect through one canonical API or official client, then select any supported text provider and model route without rebuilding the application integration.",
    audience: "AI-assisted builders, startups, product teams, and platform groups that need model choice without repeated provider integrations.",
    problem: "Adding a provider SDK, credential flow, payload mapper, and error parser for every model family turns model choice into application integration work.",
    solution: "LLM Proxy gives callers one tenant-secret-authenticated POST /v2 messages contract. Provider and model selection change the route while provider-specific credentials and wire formats stay behind the proxy.",
    steps: [
      "Choose direct HTTP, the official Go package, the official Python package, or the installable CLI.",
      "Authenticate the application with one tenant client key while provider API keys stay server-side.",
      "Send canonical messages through POST /v2 and omit provider or model when managed defaults should apply.",
      "Change provider and model selectors when the product needs another supported route; keep the integration contract unchanged.",
    ],
    features: [
      ["One canonical request", "Every bundled client sends the same POST /v2 messages shape.", "A prototype can begin with curl and move to Go or Python without adopting a provider payload."],
      ["Explicit route selection", "Provider and model values change routing instead of the client library.", "The same application request can target a supported Gemini, Anthropic, OpenAI, Meta, or compatible route."],
      ["Server-side adapters", "The proxy owns provider authentication, payload mapping, validation, and status translation.", "Product code does not parse separate OpenAI Responses, Anthropic Messages, and Gemini Interactions contracts."],
      ["Current capability catalog", "The public matrix comes from the validated registry used by request routing.", "A caller can verify image input, audio input, reasoning, web search, dictation, and output-limit support before selecting a route."],
    ],
    examples: [
      ["AI-assisted prototype", "Generated application code calls one documented endpoint and never receives an upstream provider key."],
      ["Product model comparison", "A startup sends the same transcript to supported OpenAI, Anthropic, and Gemini routes by changing only route selection."],
      ["Institutional application platform", "A platform team gives several applications separate client keys while managing provider credentials and route defaults centrally."],
    ],
    limitations: [
      "The public capability matrix defines the currently supported provider, model, and feature combinations.",
      "A configured server-side provider credential is required before that provider can serve a tenant request.",
      "Provider-specific capabilities remain route-specific and must be declared by the selected model.",
      "Provider lifecycle, model-onboarding, and hosted uptime commitments are outside the current catalog contract pending an approved support and SLA policy.",
    ],
    repoExample: {
      source: "README.md",
      verifiedOn: CURRENT_PUBLIC_CONTENT_MODIFIED_DATE,
      code: `curl -X POST \
  --header "Authorization: Bearer $LLM_PROXY_DEFAULT_TENANT_KEY" \
  "https://llm-proxy-api.mprlab.com/v2?provider=gemini" \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"Summarize this"}]}'`,
    },
    quickVerdict: "Use one canonical messages integration when provider and model choice should remain a routing decision instead of becoming application architecture.",
    faq: [
      {
        question: "What changes when an application switches providers?",
        answer: "The caller changes the provider selector and optionally the model. POST /v2, tenant client-key authentication, messages, response formatting, and proxy status behavior remain on the same contract.",
      },
      {
        question: "Which official LLM Proxy clients are available?",
        answer: "The repository supplies a typed Go package, a synchronous Python package, and an installable Go command-line client. Direct HTTP callers use the same canonical POST /v2 operation.",
      },
      {
        question: "Can every model use every capability?",
        answer: "No. The generated model matrix publishes the exact capabilities declared for each supported route, and the proxy rejects unsupported route-capability combinations before provider dispatch.",
      },
      {
        question: "Does the supported catalog include an uptime or model-addition SLA?",
        answer: "The catalog states the current implemented routing contract. Provider lifecycle, model-onboarding time, and hosted availability are outside that contract pending a separately approved support and SLA policy.",
      },
    ],
    cta: {
      heading: "Choose one integration surface",
      body: "Start with direct HTTP, Go, Python, or the command line, then use the live catalog to select a supported route.",
      label: "Compare integration options",
      href: "/#integrate",
    },
    publicationBrief: {
      allowedClaims: "One canonical POST /v2 contract, direct HTTP, official Go, Python, and CLI clients, explicit supported-route selection, server-side provider credentials, and a generated current capability matrix.",
      forbiddenClaims: "Universal upstream feature parity, automatic fallback, benchmark leadership, savings, provider longevity, model-onboarding time, or hosted uptime guarantees.",
      differentiation: "This is the integrate-once cornerstone: it explains how the client contract stays stable while provider and model routing change.",
    },
  }),
  page({
    slug: "server-side-provider-api-keys",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Security",
    relatedSlugs: [CLIENT_AUTHENTICATION_RESOURCE_SLUG],
    primaryKeyword: "server-side provider API keys",
    title: "Keep provider API keys server-side for LLM apps",
    description: "Use tenant secrets for clients while upstream provider credentials stay on the LLM Proxy server.",
    audience: "Internal-tool builders who need AI calls without distributing raw upstream keys.",
    problem: "Client apps, notebooks, browser utilities, and scripts can drift into storing raw OpenAI, Anthropic, Gemini, or xAI keys. Once those keys leave the backend, rotation and audit work become harder.",
    solution: "LLM Proxy rejects upstream-provider-key-like fields on public proxy requests and reads provider credentials only from authenticated tenant management storage.",
    steps: [
      "Save provider credentials in the authenticated management UI.",
      "Give clients only an llm-proxy tenant secret.",
      "Route text and dictation requests with Authorization: Bearer <tenant key>.",
      "Rotate provider keys in the backend without changing every client integration.",
    ],
    features: [
      ["Tenant secret authentication", "Clients authenticate to the proxy, not directly to provider APIs.", "A browser app can call the proxy without handling an OpenAI key."],
      ["Provider-key rejection", "Public endpoints reject provider key fields in query, JSON, and multipart input.", "A mistaken api_key field fails before the upstream call."],
      ["Managed provider storage", "Signed-in users can persist provider keys through authenticated management endpoints.", "Management responses contain masked credentials. Stored raw credentials remain on the server."],
    ],
    examples: [
      ["Browser dashboard", "A static Pages app can show copyable proxy examples without embedding upstream keys."],
      ["Notebook access", "A data notebook uses a tenant secret while provider credentials remain in the service boundary."],
      ["Provider rotation", "Ops updates the provider key once in backend state instead of touching each app."],
    ],
    limitations: [
      "A tenant secret is still sensitive and should be handled as an application credential.",
      "Encrypted-at-rest managed provider keys are not a zero-knowledge guarantee.",
      "Network controls are still recommended before exposing the service broadly.",
    ],
  }),
  page({
    slug: "tenant-secret-ai-gateway",
    category: "Security",
    relatedSlugs: [CLIENT_AUTHENTICATION_RESOURCE_SLUG],
    primaryKeyword: "tenant secret AI gateway",
    title: "Tenant-secret AI gateway for internal applications",
    description: "Give client apps one llm-proxy tenant secret while the service owns provider credentials and routing.",
    audience: "Teams building internal apps that need a single guarded AI service boundary.",
    problem: "When every app gets its own provider credential and routing rules, access control becomes difficult to reason about and providers become embedded in product code.",
    solution: "LLM Proxy keeps public proxy requests authenticated by Authorization: Bearer <tenant key>, then applies the tenant's configured defaults and server-side provider credentials.",
    steps: [
      "Create a tenant through the authenticated management UI.",
      "Create or replace the tenant client key for the application.",
      "Use the same key parameter across GET, POST, /v2, and /dictate.",
      "Replace the secret or delete its owning managed tenant when access should change.",
    ],
    features: [
      ["Single credential surface", "Apps call one proxy secret instead of many provider keys.", "The same secret can protect text and dictation traffic."],
      ["Tenant defaults", "Omitted provider and model values resolve through tenant defaults.", "A caller can stay simple until it needs a per-request override."],
      ["403 boundary", "Missing, invalid, or replaced tenant secrets return forbidden responses.", "Callers do not receive tenant discovery details."],
    ],
    examples: [
      ["Shared app platform", "A platform team provisions tenant secrets for several internal apps while keeping provider credentials central."],
      ["Key replacement", "Replacing a generated secret immediately stops the prior value from authenticating future proxy calls."],
      ["Dictation plus text", "The same tenant-secret model can protect voice transcription and LLM response generation."],
    ],
    limitations: [
      "Tenant secrets should not be placed in public client code without appropriate controls.",
      "Generated client keys use managed database state; persistence must be configured.",
      "This is not a full identity provider; it is the proxy authentication boundary.",
    ],
  }),
  evidencedPage({
    slug: "self-service-llm-key-management",
    category: "Management UI",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    primaryKeyword: "self-service LLM key management",
    title: "Self-service LLM key management for internal teams",
    description: "Sign in to create tenants, reuse provider connections, and select models from one dashboard.",
    audience: "Teams that want user-owned AI access without asking operators to edit YAML for every change.",
    problem: "Operator-provisioned AI access does not scale when each user or team needs provider keys, defaults, generated secrets, and examples updated separately.",
    solution: "The authenticated dashboard presents tenants, connections, and models. An account owns connections, while each tenant retains its access key, defaults, prompts, and usage.",
    steps: [
      "Configure TAuth, the management database, and provider-key encryption.",
      "Publish the static Pages UI and serve runtime config from the API backend.",
      "Sign in and select or create a tenant.",
      "Connect an existing provider connection or create one with verified credentials.",
    ],
    features: [
      ["TAuth-gated UI", "Management controls appear only after login.", "Unauthenticated users see the sign-in state, not tenant controls."],
      ["Explicit client access", "Create an API key from the selected tenant details.", "Tenant setup can continue later."],
      ["Reusable connections", "Connection cards show the provider, connection name, and assigned tenant count.", "Connect assigns one connection per provider to the selected tenant."],
      ["Copyable examples", "The text request example uses the saved default route and the generated-secret placeholder.", "Tenant access keeps the one-time key separate."],
    ],
    examples: [
      ["New team onboarding", "A user creates FamilyHome, connects an existing OpenAI connection, and saves a text default."],
      ["Provider update", "A user selects a DeepSeek model and explicitly saves the tenant default."],
      ["Usage review", "The user returns to the dashboard and selects all-time, 30-day, 7-day, or 1-day request and token summaries."],
    ],
    limitations: [
      "Management requires configured TAuth, CORS origins, database settings, and a provider-key encryption key.",
      "The backend serves management APIs and runtime config; the static Pages app is only the shell.",
      "The card shows only a generic saved-key mask and never retrieves the stored raw credential.",
    ],
    repoExample: {
      source: "docs/tenant-connections.md",
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
      code: `POST /api/management/connections
PUT /api/management/tenants/:tenant_id/connections/:provider
PUT /api/management/tenants/:tenant_id/defaults`,
    },
    quickVerdict: "Use this dashboard to manage tenant access and reusable provider connections.",
    faq: [
      {
        question: "How does first-run LLM Proxy setup begin?",
        answer: "After authentication, the dashboard opens with the selected tenant. The user can connect providers and create a tenant API key.",
      },
      {
        question: "Can tenant setup continue later?",
        answer: "Yes. The dashboard remains available when the tenant has no API key or provider connections.",
      },
      {
        question: "Where does a user enter a provider key?",
        answer: "Select Create connection, name the connection, choose its provider, and enter the required fields.",
      },
      {
        question: "Does onboarding change provider or model defaults?",
        answer: "Creating an API key or connecting a provider preserves existing defaults. Saving a model default requires a separate action.",
      },
    ],
  }),
  page({
    slug: "bring-your-own-provider-key-portal",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Management UI",
    primaryKeyword: "bring your own provider key portal",
    title: "Bring-your-own provider key portal for AI access",
    description: "Use account connections to manage provider credentials and tenant assignments.",
    audience: "Organizations where users or teams own their upstream provider accounts.",
    problem: "BYO provider keys can become risky when users paste keys into product apps, scripts, or support messages instead of a controlled backend surface.",
    solution: "The management UI accepts provider API keys only through authenticated management endpoints and keeps public proxy requests on the tenant-secret contract.",
    steps: [
      "Sign in through the configured MPR/TAuth shell.",
      "Select the tenant and create or choose a provider connection.",
      "Enter the required credentials and settings. Verification uses the catalog default text model.",
      "Use generated proxy examples that never include upstream provider credentials.",
    ],
    features: [
      ["Catalog provider choices", "Connection creation lists the supported providers from the catalog.", "The catalog defines each required credential and setting."],
      ["Masked credentials", "Connection details show saved credential masks and permit replacement.", "A shared connection edit identifies each affected tenant."],
      ["Tenant route example", "The text example identifies the saved provider and model.", "The tenant API key remains separate from the command placeholder."],
    ],
    examples: [
      ["Team-owned OpenAI account", "A team saves its own OpenAI key and uses the generated tenant secret in internal tools."],
      ["Specialized provider trial", "A user adds a Gemini key for one workflow while leaving default examples available."],
      ["Connection detachment", "A tenant can detach a connection while its usage and provider prompt remain. Other tenant assignments remain intact."],
    ],
    limitations: [
      "Users need an authenticated management session before saving provider keys.",
      "A provider without a key cannot serve requests for that tenant.",
      "Provider-key encryption protects storage exposure, not runtime operators from all access.",
    ],
  }),
  page({
    slug: "canonical-v2-chat-messages-api",
    category: "API contract",
    modifiedDate: CURRENT_CONTRACT_DOCUMENTATION_MODIFIED_DATE,
    primaryKeyword: "v2 chat messages API",
    title: "Canonical /v2 chat messages API for LLM calls",
    description: "Send ordered system, user, and assistant messages through one v2 endpoint before provider routing.",
    audience: "Developers who want a stable chat transcript contract instead of provider-specific payloads.",
    problem: "Chat transcript callers can end up building OpenAI, Anthropic, Gemini, and compatible-provider request bodies separately, with different message rules in each client.",
    solution: `LLM Proxy exposes ${canonicalV2Contract.path} as the canonical chat endpoint. Its artifact-defined request fields are ${canonicalV2Contract.fields.join(", ")}, and the proxy maps that shared request to the selected provider.`,
    steps: [
      "Send POST /v2 with messages[] and the tenant bearer header.",
      "Use system role messages for instructions rather than a body system_prompt.",
      "Provide order values only when every submitted message has a unique non-negative order.",
      "Let omitted model resolve to the tenant or selected-provider default.",
      "Omit reasoning_effort to retain the tenant default, or send a nonblank value declared by the exact resolved route.",
    ],
    features: [
      ["Messages-only input", "The canonical endpoint rejects prompt and body system_prompt fields.", "Ambiguous input fails before an upstream call."],
      ["Order support", "Messages can be sorted by explicit order when callers cannot rely on array position.", "Event-sourced transcripts can still route deterministically."],
      ["Route-bound reasoning effort", "A caller can override the tenant default only with a nonblank value declared by the exact resolved provider/model route.", "Blank, null, and unsupported values fail with 400 before an upstream call."],
      ["Provider mapping", "The proxy maps shared messages into OpenAI, Claude, Gemini, or compatible provider shapes.", "Client code does not need a provider SDK."],
    ],
    examples: [
      ["Chat transcript", "A support tool sends system, user, and assistant messages to /v2 with provider omitted."],
      ["Provider experiment", "The same /v2 body is sent with provider=anthropic for a Claude trial."],
      ["Ordered events", "A caller sends order values from persisted event IDs so the proxy sorts the transcript."],
    ],
    limitations: [
      "POST /v2 requires at least one user message.",
      "Unsupported roles, duplicate order values, and mixed prompt fields return 400.",
      "Reasoning effort is not a global option list; a value unsupported by the resolved route returns 400.",
      "Server-injected tenant default system prompts are sent upstream but not echoed in response metadata.",
    ],
  }),
  page({
    slug: "large-prompt-json-post",
    category: "API contract",
    primaryKeyword: "large prompt JSON POST",
    title: "Large prompt JSON POST for LLM requests",
    description: "Use JSON POST bodies when prompts are too large or structured for query-string requests.",
    audience: "Developers moving from quick prompt calls to large documents or generated prompt bodies.",
    problem: "GET query strings are convenient for small prompts, but large or non-ASCII prompts need a request body and clear size validation.",
    solution: "LLM Proxy supports compatibility POST / with JSON prompt or messages input and canonical POST /v2 for messages-only chat transcripts.",
    steps: [
      "Choose POST / for a prompt field or compatibility messages[] body.",
      "Choose POST /v2 for the canonical messages-only contract.",
      "Send the tenant key in the Authorization bearer header and provider in the query.",
      "Let max_prompt_bytes enforce request size before provider routing.",
    ],
    features: [
      ["JSON body support", "Large prompts can move out of the URL without changing authentication.", "The tenant key is carried in the Authorization bearer header."],
      ["Prompt size cap", "Oversized bodies fail with 413 before upstream provider calls.", "Operators can set max_prompt_bytes in config."],
      ["Conflict checks", "Conflicting query/body model values return 400.", "The proxy rejects ambiguous request shapes early."],
    ],
    examples: [
      ["Document summarization", "A backend sends a long document as JSON prompt text instead of URL encoding it."],
      ["Generated transcript", "A workflow posts messages[] with explicit order values through /v2."],
      ["Controlled token cap", "A caller includes max_tokens to limit one generation."],
    ],
    limitations: [
      "POST /v2 does not accept prompt or body system_prompt.",
      "JSON bodies still need the tenant secret in the Authorization header.",
      "The proxy validates request size, but callers must still handle provider errors and timeouts.",
    ],
  }),
  page({
    slug: "audio-transcription-proxy-api",
    category: "Dictation",
    primaryKeyword: "audio transcription proxy API",
    title: "Audio transcription proxy API behind tenant secrets",
    description: "Route multipart audio transcription through /dictate using the same tenant-secret boundary as text.",
    audience: "Teams adding voice input or dictation to internal tools without a separate provider credential path.",
    problem: "Dictation integrations often grow a separate security and provider configuration path from text generation, even when the same apps need both.",
    solution: "LLM Proxy exposes POST /dictate for multipart audio and routes dictation-capable providers behind the same tenant-secret authentication model.",
    steps: [
      "Send multipart/form-data to /dictate with audio or file as the audio part.",
      "Authenticate with Authorization: Bearer <tenant key> in the Authorization header.",
      "Omit provider and model for tenant defaults or select a dictation-capable provider.",
      "Receive JSON with the transcribed text.",
    ],
    features: [
      ["/dictate endpoint", "Audio transcription has a public contract separate from text but shares authentication.", "The success response is JSON with a text field."],
      ["Dictation model catalogs", "OpenAI, SiliconFlow, Z.AI, and Grok/xAI dictation models are configured explicitly.", "Unknown dictation models fail at the edge."],
      ["Audio size limit", "max_input_audio_bytes protects the upstream call boundary.", "Oversized audio returns a client error before routing."],
    ],
    examples: [
      ["Voice note ingestion", "An internal app uploads recording.webm to /dictate and receives a transcript."],
      ["Provider-specific transcription", "A caller selects provider=siliconflow when that tenant has a configured key."],
      ["Shared governance", "Text and voice traffic use one tenant-secret model and shared usage metadata rules."],
    ],
    limitations: [
      "Only providers with implemented dictation adapters are available through /dictate.",
      "The audio part is required; missing or invalid multipart forms return 400.",
      "Not all provider text models are dictation models.",
    ],
  }),
  evidencedPage({
    slug: "openai-claude-gemini-one-endpoint",
    category: "Provider routing",
    relatedSlugs: [
      "multi-provider-llm-proxy",
      "per-request-provider-model-selection",
      "model-catalog-configuration",
    ],
    primaryKeyword: "OpenAI Claude Gemini one endpoint",
    title: "Switch OpenAI, Claude, and Gemini behind one endpoint",
    description: "Send one canonical messages request to supported OpenAI, Anthropic, or Gemini models while LLM Proxy owns each provider's native API contract.",
    audience: "Startups and product teams comparing native model families without maintaining three product integrations.",
    problem: "OpenAI Responses, Anthropic Messages, and Gemini Interactions use different authentication, payload, model-limit, lifecycle, and response contracts.",
    solution: "LLM Proxy maps the same authenticated POST /v2 messages request into the selected native provider adapter and returns provider-neutral status and usage behavior to the caller.",
    steps: [
      "Configure and verify the required provider credentials behind LLM Proxy.",
      "Integrate the application once through POST /v2 or one of the official clients.",
      "Select provider=openai, provider=anthropic, or provider=gemini while keeping the messages body unchanged.",
      "Use the capability matrix to choose an exact supported model and any route-specific options.",
    ],
    features: [
      ["Native provider adapters", "The backend handles OpenAI Responses, Anthropic Messages, and Gemini Interactions differences.", "Gemini messages become interaction steps; Claude system messages use Anthropic's system field."],
      ["One blocking caller contract", "Provider resource lifecycles remain internal while the caller waits for one final response.", "The product does not add OpenAI or Gemini polling code."],
      ["Common status mapping", "Provider errors, timeouts, rate limits, and invalid inputs map to documented proxy statuses.", "Callers do not parse three provider error formats."],
      ["Model validation", "Model IDs are checked against configured provider catalogs.", "A Gemini model is not accepted under Anthropic routing."],
    ],
    examples: [
      ["Claude writing pass", "A team sends an existing /v2 transcript with provider=anthropic for editorial output."],
      ["Gemini summarization pass", "The same transcript shape routes to provider=gemini for a long summary workflow."],
      ["OpenAI web search task", "The caller selects an OpenAI model marked for web search and includes web_search=true."],
    ],
    limitations: [
      "Provider-specific capabilities remain provider-specific; web search is currently exposed only for configured OpenAI models.",
      "The generated catalog is authoritative for the currently supported model routes and capabilities.",
      "The endpoint is shared, but the selected provider still controls upstream behavior and availability.",
    ],
    repoExample: {
      source: "README.md",
      verifiedOn: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
      code: `for provider in openai anthropic gemini; do
  curl -X POST \
    --header "Authorization: Bearer $LLM_PROXY_DEFAULT_TENANT_KEY" \
    "https://llm-proxy-api.mprlab.com/v2?provider=$provider" \
    -H "Content-Type: application/json" \
    -d '{"messages":[{"role":"user","content":"Summarize this"}]}'
done`,
    },
    quickVerdict: "Use one endpoint when model evaluation should change provider routing without introducing OpenAI, Anthropic, and Gemini contracts into product code.",
    faq: [
      {
        question: "Does the request body change between OpenAI, Claude, and Gemini?",
        answer: "The canonical POST /v2 messages body stays the same. LLM Proxy maps it into OpenAI Responses, Anthropic Messages, or Gemini Interactions according to the selected provider and model route.",
      },
      {
        question: "Can the application omit the model?",
        answer: "Yes. An omitted model uses the tenant default when provider is omitted or the selected provider's configured default when provider is explicit.",
      },
      {
        question: "Are capabilities identical across these providers?",
        answer: "No. Image input, audio input, web search, reasoning, output limits, and other capabilities remain exact to the selected catalog route.",
      },
      {
        question: "Where can a team compare the supported models?",
        answer: "The public landing page renders the complete current matrix from the same validated provider registry used by request routing.",
      },
    ],
    cta: {
      heading: "Compare the current native-provider routes",
      body: "Search the generated model matrix by provider, model, capability, contract, reasoning level, default, or output limit.",
      label: "Explore supported models",
      href: "/#models",
    },
    publicationBrief: {
      allowedClaims: "One canonical messages body, native OpenAI Responses, Anthropic Messages, and Gemini Interactions adapters, explicit route selection, blocking caller behavior, and current catalog validation.",
      forbiddenClaims: "Identical upstream behavior, identical capabilities, provider performance rankings, automatic fallback, availability guarantees, or universal model access.",
      differentiation: "This page is a concrete three-provider comparison for product teams. It explains which contract stays shared and which behavior remains route-specific.",
    },
  }),
  page({
    slug: "openai-background-response-polling",
    category: "Reliability",
    primaryKeyword: "OpenAI background response polling",
    title: "OpenAI background response polling without client loops",
    description: "Let LLM Proxy own OpenAI Responses background mode and return the final answer in one REST call.",
    audience: "Backend teams with long OpenAI prompts that should not require client polling logic.",
    problem: "Long OpenAI Responses work can push polling, resume tokens, or streaming complexity into every caller if the gateway does not own the lifecycle.",
    solution: "LLM Proxy sends stored OpenAI background requests upstream and polls server-side until the answer is terminal or the configured request deadline expires.",
    steps: [
      "Call GET, POST, or /v2 as a normal blocking proxy request.",
      "Let the OpenAI adapter use background: true and store: true internally.",
      "Wait for the same HTTP response to return the final formatted answer.",
      "Treat 504 as the proxy deadline expiring, not as a prompt to poll llm-proxy.",
    ],
    features: [
      ["One-shot REST contract", "Clients do not stream, poll, or follow resume endpoints.", "The final answer arrives in the original response."],
      ["Server-side polling", "The backend polls stored OpenAI response IDs internally.", "Provider lifecycle details stay out of product code."],
      ["Timeout ownership", "Each request can select a bounded proxy work budget; omission uses server.request_timeout_seconds.", "A budget expiry becomes a canonical 504."],
    ],
    examples: [
      ["Semantic review", "A workflow sends a long JSON-only review prompt and waits on one proxy request."],
      ["CLI caller", "The bundled CLI can stay a simple v2 transport without polling support."],
      ["Backend integration", "A service keeps its existing synchronous request path while the proxy handles OpenAI background work."],
    ],
    limitations: [
      "The client still blocks until the proxy returns or times out.",
      "OpenAI-specific background behavior does not imply other providers support the same upstream mode.",
      "Very long provider work must fit within the configured request timeout.",
    ],
  }),
  page({
    slug: "upstream-worker-queue-limits",
    category: "Reliability",
    modifiedDate: "2026-09-19",
    primaryKeyword: "upstream worker queue limits",
    title: "Upstream worker and queue limits for LLM traffic",
    description: "Set explicit capacity for each upstream origin, tenant, account, and work class.",
    audience: "Operators who need predictable capacity limits for provider HTTP calls.",
    problem: "A slow upstream origin can occupy capacity that other origins need. Media traffic also needs bounded capacity and reserved interactive capacity.",
    solution: "LLM Proxy uses server.upstream_capacity to allocate capacity by origin. The scheduler applies server.upstream_rate_limits when each HTTP request starts.",
    steps: [
      "Set server.upstream_capacity.global ceilings for active and admitted HTTP requests.",
      "Declare active and queued capacity for each exact upstream origin.",
      "Set tenant, account, media, status, and transfer limits. Set an interactive reserve.",
      "Set server.upstream_rate_limits for the call budget of each upstream origin.",
      "Close each response body before the next poll. Handle HTTP 503 overload and HTTP 504 timeout responses.",
    ],
    features: [
      ["Origin allocation", "Each origin has an explicit admission allocation.", "A slow origin cannot consume another origin's queue allocation."],
      ["Interactive reserve", "Bulk media work leaves reserved capacity for interactive requests.", "Text can proceed during media saturation."],
      ["Response ownership", "An active request holds capacity until its response body closes.", "Poll sleeps do not hold active HTTP capacity."],
    ],
    examples: [
      ["Local deployment", "The configuration declares each local provider origin before startup."],
      ["Shared account", "Tenants that use one saved connection share its account limit within each origin."],
      ["Operation telemetry", "Admission events carry a request ID or an operation ID without credentials or prompts."],
    ],
    limitations: [
      "Accepted durable jobs have separate capacity limits.",
      "Provider rate limits also apply.",
      "Transports that use the same exact origin share its capacity and rate budget.",
    ],
  }),
  page({
    slug: "model-catalog-configuration",
    category: "Configuration",
    modifiedDate: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
    primaryKeyword: "LLM model catalog configuration",
    title: "LLM provider catalog configuration in providers.yml",
    description: "Keep exact models, provider offerings, transports, capabilities, and prices in one validated YAML catalog.",
    audience: "Operators maintaining provider model availability without changing application code.",
    problem: "Model lists change faster than client release cycles. Hardcoded model IDs in callers make provider updates brittle.",
    solution: "LLM Proxy keeps publishers, families, exact models, providers, transports, offerings, capabilities, and prices in configs/providers.yml.",
    steps: [
      "Declare each publisher, family, exact model, provider, transport, and offering in providers.yml.",
      "Declare operation defaults on provider offerings.",
      "Add request profiles, web_search flags, and limits only to supported offerings.",
      "Add one price record for each offering operation.",
      "Restart the service after changing the provider catalog.",
    ],
    features: [
      ["Normalized identity", "Exact models remain independent from provider-native identifiers.", "One exact model can have multiple provider offerings."],
      ["Startup validation", "Duplicate routes, dangling references, and missing defaults fail startup.", "Bad catalogs are caught before serving traffic."],
      ["Offering metadata", "Output token limits and OpenAI request profiles are explicit.", "Known ceilings can be rejected before upstream calls."],
    ],
    examples: [
      ["Gemini catalog update", "An operator adds a Gemini exact model and provider offering to providers.yml."],
      ["Claude default change", "A tenant selects a configured Claude default without changing client calls."],
      ["OpenAI web-search gate", "Only OpenAI model entries marked with web_search expose that request option."],
    ],
    limitations: [
      "Adding a provider that has no adapter still requires code work.",
      "Config changes require restart to take effect.",
      "Unknown YAML keys fail startup under the current strict config contract.",
    ],
  }),
  page({
    slug: "provider-default-model-selection",
    category: "Configuration",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    primaryKeyword: "provider default model selection",
    title: "Provider default model selection for omitted models",
    description: "Let omitted model fields resolve through tenant defaults or selected-provider configured defaults.",
    audience: "Client developers and operators who want explicit defaults without hardcoding a model in every request.",
    problem: "If clients omit model, each provider route needs a clear rule. Otherwise requests can accidentally inherit a stale model from the wrong provider.",
    solution: "LLM Proxy resolves omitted model through the tenant default when provider is omitted, otherwise through the selected provider's configured default.",
    steps: [
      "Mark one text offering as the default for each provider in providers.yml.",
      "Set tenant defaults for omitted-provider requests.",
      "Send provider only when a request needs a provider override.",
      "Omit model in bundled clients when the caller wants provider defaults.",
    ],
    features: [
      ["Provider-scoped defaults", "A Gemini request without model uses Gemini's configured default.", "It does not inherit an OpenAI model name."],
      ["Client omission support", "Go, CLI, and Python v2 clients omit model when no model is specified.", "Provider default behavior stays server-owned."],
      ["Startup guardrails", "A keyed provider must have a valid configured text default model.", "Invalid defaults fail before traffic starts."],
    ],
    examples: [
      ["Provider trial", "A caller sets provider=gemini and omits model to use gemini-3.6-flash from config."],
      ["Default route", "A client omits provider and model to use the tenant default OpenAI route."],
      ["Managed provider settings", "A user explicitly saves a text default in the tenant dashboard."],
    ],
    limitations: [
      "Omitted model behavior depends on current config and management state.",
      "A provider selected with an invalid model still returns 400.",
      "Dictation has separate provider and model defaults.",
    ],
  }),
  page({
    slug: "openai-web-search-guardrails",
    category: "API contract",
    modifiedDate: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
    primaryKeyword: "OpenAI web search guardrails",
    title: "OpenAI web search guardrails in an LLM proxy",
    description: "Expose web_search only when the selected OpenAI model is configured to support it.",
    audience: "Teams that need controlled search-enabled model calls without making web search a universal flag.",
    problem: "A generic web_search flag can be misleading when only some providers and models support a search tool.",
    solution: "LLM Proxy accepts web_search per request but enables it only for OpenAI model catalog entries marked with web_search support.",
    steps: [
      "Mark supported OpenAI offerings with web_search: true in providers.yml.",
      "Send exact web_search=true only when the selected route supports it.",
      "Expect unsupported provider/model combinations to fail before an upstream call.",
      "Keep non-OpenAI providers on normal text routing.",
    ],
    features: [
      ["Exact boolean contract", "GET / accepts only web_search=true or web_search=false.", "Other supplied spellings return 400 instead of silently disabling search."],
      ["Model-aware flag", "The request option is checked against provider and model metadata.", "DeepSeek with web_search returns a client error instead of a hidden fallback."],
      ["Config-owned support", "OpenAI web-search support is explicit in the model catalog.", "Operators can see which model entries expose the capability."],
      ["Early rejection", "Unsupported combinations fail before provider spend.", "Callers get a clear request error."],
    ],
    examples: [
      ["Research prompt", "A caller selects gpt-6.2-sol with web_search=true for a search-enabled answer."],
      ["Non-search provider", "A Gemini request with web_search does not silently pretend to search."],
      ["Default model check", "If the tenant default model lacks web search, the request must choose a supporting OpenAI model."],
    ],
    limitations: [
      "Web search is currently exposed only for configured OpenAI model entries.",
      "The proxy does not claim provider-side search for providers without an implemented search adapter.",
      "Search-enabled answers are still provider outputs and should be evaluated by the caller.",
    ],
  }),
  page({
    slug: "normalized-token-usage-metadata",
    category: "Usage",
    primaryKeyword: "normalized token usage metadata",
    title: "Normalized token usage metadata across providers",
    description: "Expose request, response, and total token counts through common headers and JSON fields.",
    audience: "Teams that need operational usage signals without parsing every provider's response shape.",
    problem: "Providers report usage differently, and response format choices can make token accounting disappear from caller code.",
    solution: "LLM Proxy normalizes upstream token usage into common response headers and JSON usage fields when providers return token metadata.",
    steps: [
      "Call GET, POST, or /v2 with the desired response format.",
      "Read X-LLM-Proxy-Request-Tokens, X-LLM-Proxy-Response-Tokens, and X-LLM-Proxy-Total-Tokens when present.",
      "Use JSON format when the caller wants usage inside the response body.",
      "Review management usage dashboards for managed tenant aggregates.",
    ],
    features: [
      ["Common headers", "Token counts stay available for plain text, CSV, and XML bodies.", "The body format does not erase usage metadata."],
      ["JSON usage object", "JSON responses include normalized request, response, and total counts.", "Callers can store one shape."],
      ["Managed usage aggregation", "Usage events record normalized token counts without storing prompts or responses.", "Dashboards can show token totals for the selected all-time, 30-day, 7-day, or 1-day interval."],
    ],
    examples: [
      ["Plain text caller", "A CLI reads the text body and token headers separately."],
      ["Dashboard metric", "The management UI shows request and token graphs for the signed-in tenant."],
      ["Provider comparison", "A team compares usage by provider and model using authenticated management metadata."],
    ],
    limitations: [
      "Usage metadata appears only when the upstream provider returns token information.",
      "Normalized counts are operational signals, not pricing calculations.",
      "Management usage stores metadata and excludes prompts, transcripts, responses, provider keys, and tenant secrets.",
    ],
  }),
  evidencedPage({
    slug: "managed-tenant-usage-dashboard",
    category: "Usage",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    primaryKeyword: "managed tenant usage dashboard",
    title: "Account-wide managed tenant usage dashboard for LLMs",
    description: "See execution usage across owned tenants and inspect failed and rejected requests separately without exposing secrets or request content.",
    audience: "Teams giving users self-service AI access while keeping usage visible.",
    problem: "A multi-tenant key-management portal is incomplete when its default dashboard hides every tenant except one or implies that selecting a tenant activates it.",
    solution: "LLM Proxy's authenticated Usage Overview defaults to account-wide execution aggregates across every owned tenant. It reports requests rejected before provider dispatch separately from failed executions. Independent chart toggles control the provider and model breakdowns. Requests and Tokens have distinct UTC and per-bucket quantity axes.",
    quickVerdict: "Usage keeps impossible requests visible as rejections without counting them as executions or proxy failures. Every tenant remains independently routable, and local chart choices change no request or persisted setting.",
    steps: [
      "Create managed tenants and their generated client keys.",
      "Send proxy requests through any owned tenant's generated secret; each tenant remains operational independently.",
      "Record one rejected, succeeded, or failed disposition with canonical outcome metadata and no request or provider-error content.",
      "Select a tenant for its usage or select Account usage for combined totals.",
      "Use each breakdown card's icon button to switch that card between ranked bars and a count-and-percentage donut.",
      "Read Requests and Tokens against their visible UTC and zero-based per-hour or per-day axes.",
      "Read account-wide totals from GET /api/management/usage or one tenant from GET /api/management/tenants/:tenant_id/usage.",
      "When failures exist, open N failed requests; account-wide rows include safe tenant context and tenant-scoped rows do not repeat it.",
      "When rejections exist, open N rejected requests to inspect requests that did not reach provider dispatch.",
    ],
    features: [
      ["Explicit account usage", "Account usage shows combined requests, tokens, success rate, providers, models, statuses, and time buckets.", "The selected tenant has its own usage view."],
      ["One tenant context", "The selected tenant controls configuration, model defaults, and tenant usage.", "Account usage is a separate, labeled view."],
      ["Independent request breakdowns", "Each card has one keyboard-operable icon button that switches only that card between bars and a donut.", "Both views derive from the same ordered aggregate request counts without another management request."],
      ["Explicit time-series axes", "Requests and Tokens each show UTC X ticks and a zero-based integer Y scale for the canonical hour or day bucket.", "The charts do not imply one shared numeric scale or an exact event time."],
      ["Separate dispositions", "Execution metrics contain only succeeded and failed requests, while rejected_requests reports requests that could not dispatch.", "Invalid input or missing provider configuration does not reduce the proxy success rate."],
      ["Safe detail reports", "Failure rows contain attempted execution errors; rejection rows contain invalid_request, payload_too_large, or provider_not_configured.", "Both reports expose bounded metadata without raw error content."],
      ["Scope-bound pagination", "Newest-first cursors remain bound to All tenants or one exact tenant.", "Prompts, responses, provider bodies, free-form errors, and credentials never enter the dialog."],
    ],
    examples: [
      ["Portfolio overview", "A user sees the combined request and token totals for every owned tenant without making one browser request per tenant."],
      ["Tenant investigation", "Selecting Research shows its connections, defaults, usage, and request details."],
      ["Scope-safe failure review", "Changing from All tenants to one tenant invalidates the old dialog request so stale rows and cursors cannot cross scopes."],
      ["Impossible request review", "A request for a recognized provider without a saved tenant credential appears as provider_not_configured in the rejection report and never reaches provider dispatch."],
    ],
    limitations: [
      "Usage is recorded for managed tenants using generated secrets.",
      "The donut is a request-share view, not a token-share or provider-performance comparison.",
      "Every provider and model category stays separate; the donut does not create an Other tail.",
      "The charts are client-side presentations of existing aggregates, not billing, provider-key, exact-event-time, or new management-API features.",
      "Failure and rejection rows are operational metadata, not reconstructed provider error messages or a billing system.",
      "Administrators receive aggregate summaries only; per-event rows remain owner-only.",
    ],
    repoExample: {
      source: "README.md",
      code: `GET /api/management/usage?interval=30d
GET /api/management/tenants/:tenant_id/usage?interval=30d
GET /api/management/usage/failures?interval=30d
GET /api/management/usage/rejections?interval=30d`,
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
    },
    faq: [
      {
        question: "Does selecting a tenant activate or deactivate it?",
        answer: "Each tenant remains routable through its API key. Dashboard selection changes the visible context.",
      },
      {
        question: "What does Usage Overview show by default?",
        answer: "It shows the selected tenant and the 30-day interval. Account usage combines all owned tenants.",
      },
      {
        question: "Does changing a breakdown chart request new usage data?",
        answer: "No. Each independent chart toggle changes one local presentation of the same request aggregates.",
      },
      {
        question: "Does tenant selection change the usage view?",
        answer: "Yes. Selecting a tenant shows its configuration and usage. Select Account usage to examine combined totals.",
      },
      {
        question: "What tenant data appears in account-wide failure rows?",
        answer: "Only the safe opaque tenant ID and current display name are added. Credentials, prompts, responses, provider bodies, and free-form errors remain excluded.",
      },
      {
        question: "Does an unconfigured provider count as a proxy failure?",
        answer: "No. The proxy rejects the request before provider dispatch, increments rejected_requests, and exposes provider_not_configured only in the rejection report.",
      },
    ],
    cta: {
      heading: "Inspect managed usage contracts",
      body: "Review the account-wide and tenant-scoped usage endpoints before you inspect their aggregates in Usage Overview.",
      label: "Open API reference",
      href: "/docs/",
    },
    publicationBrief: {
      allowedClaims: "Account-wide and tenant-scoped execution aggregates, separate safe failure and rejection reports, independent local provider and model chart toggles, and visible UTC axes.",
      forbiddenClaims: "Billing, provider performance, token-share donuts, exact event times, provider-key status, persisted chart choices, or complete audit logging.",
      differentiation: "This is the managed usage guide. It explains request dispositions, safe diagnostics, independent local breakdown controls, explicit chart axes, and tenant scope.",
    },
  }),
  page({
    slug: "admin-usage-visibility-without-secrets",
    category: "Usage",
    primaryKeyword: "admin usage visibility without secrets",
    title: "Admin usage visibility without exposing secrets",
    description: "Let configured administrators inspect managed users and 30-day usage without raw keys or prompts.",
    audience: "Operators who need oversight of managed AI access without turning dashboards into sensitive data exports.",
    problem: "Admin views can become dangerous if they show generated secrets, provider keys, prompts, transcripts, or model responses.",
    solution: "LLM Proxy exposes admin-only user and usage summaries while explicitly excluding provider API keys, masked key strings, generated secrets, secret digests, prompts, responses, audio names, and transcripts.",
    steps: [
      "Configure administrator emails in management.admin_emails.",
      "Authenticate through TAuth with a matching email.",
      "Open the Admin item from the avatar menu.",
      "Review tenant facts and 30-day usage summaries for managed users.",
    ],
    features: [
      ["Config-owned admins", "Admin status comes from validated TAuth email and config.", "There is no hidden browser-only admin toggle."],
      ["Admin API", "GET /api/management/admin/users returns managed user and usage facts.", "Non-admin sessions receive 403."],
      ["No secret leakage", "Admin responses omit raw and masked provider keys plus generated secrets.", "Oversight stays operational."],
    ],
    examples: [
      ["Support triage", "An admin checks whether a user has a tenant secret and recent usage before asking for logs."],
      ["Traffic review", "An operator reviews user-level request counts and token totals."],
      ["Access check", "A non-admin user cannot call the admin endpoint successfully."],
    ],
    limitations: [
      "Admin emails must be configured exactly in runtime config.",
      "The admin dashboard summarizes usage; it does not expose prompt content.",
      "The API depends on valid TAuth session cookies.",
    ],
  }),
  page({
    slug: "api-served-runtime-config-for-static-ui",
    category: "Deployment",
    primaryKeyword: "API-served runtime config static UI",
    title: "API-served runtime config for a static LLM UI",
    description: "Keep the Pages frontend static while the backend serves current runtime config at /config-ui.yaml.",
    audience: "Teams deploying a split-origin static management UI and backend API.",
    problem: "Static frontends can accidentally ship stale API origins, OAuth values, or runtime config if those values are rendered into the artifact.",
    solution: "LLM Proxy's Pages app fetches backend-owned /config-ui.yaml at runtime, and the Pages artifact contains no static config-ui.yaml or llm-proxy-config.json.",
    steps: [
      "Publish the static UI from site/ to GitHub Pages.",
      "Run the backend with management config loaded from config.yml.",
      "Serve /config-ui.yaml from the API origin with allowed frontend CORS.",
      "Let the browser use that YAML for management API origin, proxy origin, MPR UI, and TAuth bootstrap.",
    ],
    features: [
      ["Single browser config surface", "The API backend projects runtime config into /config-ui.yaml.", "Pages does not own a duplicate JSON config."],
      ["Split-origin support", "managementApiOrigin and proxyOrigin are served to the browser.", "The UI can call llm-proxy-api while hosted on llm-proxy."],
      ["Publish validation", "The Pages publisher rejects forbidden static config artifacts.", "Stale config files are removed from the rendered artifact."],
    ],
    examples: [
      ["Production Pages host", "llm-proxy.mprlab.com serves the static UI while llm-proxy-api.mprlab.com serves config and APIs."],
      ["Local preview", "A test server can serve /config-ui.yaml for browser checks without editing the static HTML."],
      ["Config rotation", "Updating backend runtime config changes browser config without rebuilding the Pages artifact."],
    ],
    limitations: [
      "The static UI needs the backend config endpoint to load fully.",
      "CORS and TAuth origins must match the hosted profile.",
      "Do not publish static config files as a fallback.",
    ],
  }),
  page({
    slug: "tauth-protected-management-api",
    category: "Management UI",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    primaryKeyword: "TAuth protected management API",
    title: "TAuth-protected management API for LLM Proxy",
    description: "Gate account, tenant, provider key, defaults, usage, and admin APIs behind validated TAuth sessions.",
    audience: "Teams adopting the MPR/TAuth shell for authenticated AI self-service.",
    problem: "Key management APIs need a stronger boundary than a public static page. They must know who is signed in and which tenant that user owns.",
    solution: "LLM Proxy validates configured TAuth session cookies on /api/management/* and returns unauthenticated or forbidden responses for invalid sessions.",
    steps: [
      "Configure TAuth URL, tenant ID, session cookie name, issuer, and signing key.",
      "Serve browser-facing MPR UI/TAuth config through /config-ui.yaml.",
      "Require authenticated sessions before returning account, tenant, provider, default, secret, usage, or admin data.",
      "Use the shared MPR header, user menu, and footer in the static UI.",
    ],
    features: [
      ["Session validation", "Management APIs validate TAuth session cookies server-side.", "Unauthenticated requests return 401."],
      ["Tenant ownership", "Signed-in users manage one or more personal tenants, each with isolated secrets, provider keys, defaults, examples, and usage.", "Foreign tenant ids return 404 without disclosure."],
      ["Admin derivation", "Admin status is derived from configured emails and authenticated session data.", "Admin APIs return 403 for non-admin users."],
    ],
    examples: [
      ["Account load", "The static app calls /api/management/account after TAuth reports authentication, then loads /api/management/tenants/:tenant_id for the selected tenant."],
      ["Management mutation", "Provider key saves and secret generation require JSON content and the public origin."],
      ["Admin dashboard", "A configured admin receives an Admin menu item after profile load."],
    ],
    limitations: [
      "TAuth tenant and cookie settings must match the deployment profile.",
      "The public proxy endpoints still use tenant-secret authentication, not TAuth sessions.",
      "Serve /config-ui.yaml and load mpr-ui-config.js so MPR UI owns every browser authentication request and session transition.",
    ],
  }),
  evidencedPage({
    slug: "generated-secret-rotation",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Security",
    primaryKeyword: "generated LLM proxy secret rotation",
    title: "Rotate generated LLM Proxy client keys with confidence",
    description: "Create a tenant API key explicitly, copy its one-time value, and confirm replacement when access must change.",
    audience: "Teams that want self-service client access without permanent retrievable secrets.",
    problem: "Long-lived client secrets become harder to control when users can retrieve old raw values or when rotation requires operator edits.",
    solution: "LLM Proxy generates tenant secrets, returns them once, stores only SHA-256 digests, and replaces a current value through one authenticated management operation.",
    steps: [
      "Select a tenant and open API access in its details.",
      "Select Create API key and copy the one-time value.",
      "Use the generated secret in public proxy request examples.",
      "Confirm Replace key when access should change, then copy the one-time replacement.",
    ],
    features: [
      ["One-time display", "Generated secrets are shown once after creation.", "The database stores only their digest."],
      ["Immediate replacement", "The prior secret stops authenticating as soon as its replacement is stored.", "Access can be rotated without provider-key rotation."],
      ["Secret-safe examples", "Request examples retain the <generated-secret> placeholder after creation.", "Raw client keys remain confined to the one-time Key field."],
    ],
    examples: [
      ["New app secret", "A developer creates a tenant API key and substitutes its value for the /v2 example placeholder."],
      ["Compromised client", "A user confirms replacement, copies the new secret once, and updates the authorized client."],
      ["Provider key unchanged", "Rotating the tenant secret does not require changing the saved provider API key."],
    ],
    limitations: [
      "If the one-time value is lost, the user must generate a new secret.",
      "Tenant secrets remain application credentials and need normal secret handling.",
      "A client key cannot be deleted independently; delete the owning non-final tenant when the whole tenant should be removed.",
    ],
    repoExample: {
      source: "site/assets/llm-proxy/js/core/backendClient.js",
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
      code: `POST /api/management/tenants/:tenant_id/secrets`,
    },
    quickVerdict: "Create a tenant API key explicitly. Confirm replacement when access changes.",
    faq: [
      {
        question: "When does LLM Proxy create a client key?",
        answer: "Select Create API key in tenant API access. Signing in does not create a key.",
      },
      {
        question: "Can the raw generated client key be retrieved later?",
        answer: "The raw value appears once in a read-only field. The backend stores its authentication digest.",
      },
      {
        question: "What does replacing the client key affect?",
        answer: "Replacement immediately stops the prior client key from authenticating public proxy requests. It does not remove or rotate separately stored upstream provider credentials.",
      },
      {
        question: "Do request examples embed the generated key?",
        answer: "No. Examples retain the <generated-secret> placeholder so the one-time raw value does not enter page markup or copied example commands.",
      },
    ],
  }),
  page({
    slug: "encrypted-provider-key-storage",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Security",
    primaryKeyword: "encrypted provider key storage",
    title: "Encrypted provider key storage for managed tenants",
    description: "Store account-owned provider API keys with AES-GCM encryption at rest and honest security wording.",
    audience: "Teams evaluating how LLM Proxy stores account-owned provider credentials.",
    problem: "Provider API keys are high-value secrets. The management database must store encrypted provider credentials.",
    solution: "LLM Proxy requires a base64 32-byte provider-key encryption key and encrypts managed provider API keys at rest with AES-GCM and row-bound associated data.",
    steps: [
      "Generate a base64 32-byte management.provider_key_encryption_key.",
      "Configure it as a backend deployment secret.",
      "Save provider API keys through authenticated management endpoints.",
      "Let startup migrate existing plaintext rows into encrypted records.",
    ],
    features: [
      ["AES-GCM storage", "Provider keys are encrypted before database persistence.", "Database dumps and direct storage access do not expose raw values."],
      ["Startup migration", "Existing plaintext rows are encrypted and cleared on management startup.", "The bridge is bounded to current schema migration."],
      ["Honest guarantee", "Docs describe encrypted-at-rest storage, not zero-knowledge storage.", "The runtime decrypts keys when routing upstream."],
    ],
    examples: [
      ["SQLite local profile", "A local management database stores encrypted provider key rows."],
      ["SQLite hosted profile", "A hosted management database at the configured path uses the same encrypted key contract."],
      ["Storage exposure reduction", "A database backup does not contain raw provider API keys."],
    ],
    limitations: [
      "The backend must decrypt provider keys to call upstream APIs.",
      "Losing the encryption key can break access to stored provider keys.",
      "This does not remove the need for secure deployment secret handling.",
    ],
  }),
  page({
    slug: "reject-client-provider-key-leaks",
    category: "Security",
    primaryKeyword: "reject client provider key leaks",
    title: "Reject client-supplied provider key leaks",
    description: "Fail public proxy requests that try to send upstream provider API keys in query, JSON, or multipart input.",
    audience: "Security-conscious teams that want mistakes to fail before provider credentials spread.",
    problem: "A caller may accidentally include an OpenAI or provider api_key field in a proxy request body, query string, or multipart form.",
    solution: "LLM Proxy public endpoints reject provider-key-like fields so upstream credentials stay in only authenticated tenant management storage.",
    steps: [
      "Keep upstream provider credentials out of public proxy requests.",
      "Authenticate clients only with Authorization: Bearer <tenant key>.",
      "Use management APIs for provider key save/update/removal.",
      "Treat rejected provider-key fields as integration bugs to remove.",
    ],
    features: [
      ["Query rejection", "Provider-key-like query fields fail at the public endpoint.", "A leaked api_key parameter is not forwarded."],
      ["JSON rejection", "Text request bodies cannot carry upstream provider keys.", "Prompt payloads stay separate from provider credentials."],
      ["Multipart rejection", "Dictation forms reject provider-key-like fields too.", "Audio upload paths follow the same boundary."],
    ],
    examples: [
      ["Frontend mistake", "A form accidentally posts provider_api_key and receives a client error."],
      ["Notebook cleanup", "A notebook migration removes OPENAI_API_KEY from request bodies and uses the tenant secret instead."],
      ["Dictation upload", "A multipart /dictate request includes only audio and proxy authentication."],
    ],
    limitations: [
      "This catches provider-key-like request fields; it does not inspect arbitrary prompt text for secrets.",
      "Tenant secrets must still be protected by client teams.",
      "Provider credentials belong only in authenticated tenant management storage.",
    ],
  }),
  page({
    slug: "strict-yaml-config-placeholders",
    category: "Configuration",
    modifiedDate: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
    primaryKeyword: "strict YAML config placeholders",
    title: "Strict YAML config placeholders for LLM Proxy",
    description: "Use config.yml for service settings, providers.yml for provider definitions, and env only for declared values.",
    audience: "Operators who want predictable startup behavior and no hidden runtime defaults.",
    problem: "Services that merge flags, env, defaults, and files can start with surprising configuration. Missing secrets may appear only when traffic arrives.",
    solution: "LLM Proxy reads service settings from config.yml and provider definitions from providers.yml. It expands declared environment values and rejects unknown YAML keys.",
    steps: [
      "Put service configuration in config.yml.",
      "Put provider definitions and environment bindings in providers.yml.",
      "Use process environment or a sibling .env only to satisfy placeholders.",
      "Avoid ${NAME:-default}; the loader supports plain ${NAME}.",
      "Let startup fail when required placeholders or unknown keys are present.",
    ],
    features: [
      ["Explicit YAML owners", "Runtime code receives one validated service config and one validated provider catalog.", "Flags and env are not alternate schema sources."],
      ["Strict placeholders", "Missing placeholders fail startup.", "Configuration errors are visible before traffic."],
      ["Unknown-key rejection", "Stale or misspelled YAML keys fail instead of being ignored.", "Forward-only config stays clean."],
    ],
    examples: [
      ["Hosted profile", "Deployment secrets provide LLM_PROXY_MANAGEMENT_* placeholder values."],
      ["Local profile", "configs/.env supplies SQLite management database values for local runs."],
      ["Obsolete credential field", "A provider api_key field is rejected because provider credentials are tenant-managed state."],
    ],
    limitations: [
      "Changing config requires restart.",
      "Client keys and provider API keys are saved through authenticated tenant management.",
      "This is a config discipline feature, not a secrets manager.",
    ],
  }),
  evidencedPage({
    slug: "multi-tenant-ownership-migration",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Configuration",
    primaryKeyword: "multi-tenant ownership migration",
    title: "Transactional multi-tenant account ownership migration",
    description: "Upgrade one-tenant-per-user state into explicit TAuth accounts and isolated personal tenants without changing opaque tenant ids.",
    audience: "Operators upgrading an existing management database to the multi-tenant ownership schema.",
    problem: "The earlier persistence shape coupled one tenant row to one user, so one TAuth subject could not own multiple isolated tenants.",
    solution: "LLM Proxy preflights the complete legacy dataset, then atomically creates explicit user and tenant records, preserves tenant ids and usage, and rebinds encrypted provider keys to tenant ownership.",
    steps: [
      "Drain old service instances and take an operator-owned database backup.",
      "Exercise the SQLite migration scenario through the repository test targets.",
      "Start one new instance so preflight and the bounded schema-version transaction run once.",
      "Verify account, tenant, secret, provider, routing, and usage isolation before adding capacity.",
    ],
    features: [
      ["Fail-closed preflight", "Missing tables, static owners, duplicates, malformed secrets, orphan rows, plaintext keys, corrupt ciphertext, and invalid routing data stop startup before mutation.", "Invalid data never becomes a partial migration."],
      ["SQLite index continuity", "Colliding legacy GORM index names move inside the same transaction before current tables are created.", "Preserved volumes migrate without deleting tenant or usage data."],
      ["Tenant and usage continuity", "Opaque tenant ids, secret digests, routing defaults, timestamps, and every usage event are preserved.", "Existing client secrets continue to identify the same tenant."],
      ["Provider key re-encryption", "Provider ciphertext is decrypted under the prior user binding and re-encrypted with the preserved tenant id as AES-GCM associated data.", "The current migration then encrypts each key with its new connection identity."],
    ],
    examples: [
      ["SQLite verification", "A disposable legacy database migrates and reopens with explicit user and tenant tables."],
      ["Configured path verification", "The real startup path opens and migrates a disposable SQLite database at the supplied location."],
      ["Rollback", "An injected failure at any rename, create, verify, version, or drop stage leaves the legacy schema untouched."],
    ],
    limitations: [
      "Unclaimed static-config owners must be resolved before this migration.",
      "Plaintext or corrupt provider keys are rejected rather than repaired.",
      "Old and new service versions must not run concurrently against the migration database.",
    ],
    repoExample: {
      source: "internal/proxy/management_store.go",
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
      code: `dataset, preflightError := preflightLegacyManagedTenantSchema(database, providerKeyCipher, providers)
if preflightError != nil {
\treturn preflightError
}
return database.Transaction(func(transaction *gorm.DB) error {`,
    },
    quickVerdict: "Use this bounded startup migration when an existing one-tenant-per-user database must become explicit account and tenant ownership without changing tenant identities or usage history.",
    faq: [
      {
        question: "What happens before the ownership migration writes data?",
        answer: "LLM Proxy preflights the complete legacy dataset and rejects missing, duplicate, orphaned, plaintext, corrupt, or non-canonical records before opening the mutation transaction.",
      },
      {
        question: "Which values remain stable through the migration?",
        answer: "The transaction preserves opaque tenant ids, secret digests, routing defaults, timestamps, and usage events while moving ownership into explicit account and tenant records.",
      },
      {
        question: "What makes the ownership update atomic?",
        answer: "Schema renames, current-table creation, record copies, verification, versioning, and legacy-table removal run in one database transaction. A failed stage rolls back and prevents startup.",
      },
      {
        question: "Can old and new service versions run concurrently?",
        answer: "No. Drain old instances, take a database backup, exercise the repository migration scenario, and start one new instance before adding capacity.",
      },
    ],
    cta: {
      heading: "Run the bounded ownership migration",
      body: "Follow the repository runbook to back up the database, exercise the exact SQLite scenario, start one new instance, and verify tenant isolation before adding capacity.",
      label: "Read the migration runbook",
      href: "https://github.com/tyemirov/llm-proxy#self-service-management-ui",
    },
    publicationBrief: {
      allowedClaims: "Bounded preflight, atomic migration, preserved tenant ids and usage, and connection-bound provider-key re-encryption.",
      forbiddenClaims: "Performance, pricing, compliance, benchmark, and zero-downtime claims.",
      differentiation: "Operator runbook for the one-tenant-per-user ownership upgrade, distinct from general GORM persistence guidance.",
    },
  }),
  page({
    slug: "gorm-managed-tenant-persistence",
    category: "Configuration",
    modifiedDate: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
    primaryKeyword: "GORM managed tenant persistence",
    title: "GORM-managed tenant persistence for LLM Proxy",
    description: "Persist TAuth accounts, isolated tenants, provider settings, generated secret digests, defaults, and usage through GORM.",
    audience: "Backend operators deciding how tenant management state is stored.",
    problem: "Self-service management needs persistent tenant state without mutating runtime config files or adding raw SQL paths.",
    solution: "LLM Proxy stores TAuth users, their personal tenants, provider keys, defaults, generated secret digests, and usage events in a GORM-managed database.",
    steps: [
      "Configure management.database_path with the SQLite database location.",
      "Run the service with the required provider-key encryption key.",
      "Let GORM model APIs own signup, provider, defaults, secret, and usage state.",
    ],
    features: [
      ["SQLite through GORM", "Hosted and local management profiles choose the database location with one path.", "The pure-Go SQLite driver keeps CGO_DISABLED builds valid."],
      ["No runtime config mutation", "User signup and provider enablement update database state, not config.yml.", "Configuration stays operator-owned."],
      ["Usage event persistence", "Managed request metadata is stored with tenant isolation.", "Dashboards survive restarts."],
    ],
    examples: [
      ["Local development", "A developer supplies the path to a local ignored SQLite database file."],
      ["Hosted deployment", "The service receives its persistent SQLite database path through deployment configuration."],
      ["Usage dashboard", "The dashboard reads aggregate usage from persisted events."],
    ],
    limitations: [
      "The current persistence engine is SQLite; other database engines are outside the contract.",
      "Storage access failures can affect management state and dashboard access.",
      "Provider transports and model definitions live in providers.yml.",
    ],
  }),
  evidencedPage({
    slug: CLIENT_AUTHENTICATION_RESOURCE_SLUG,
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Clients",
    publishedDate: CURRENT_CONTRACT_DOCUMENTATION_MODIFIED_DATE,
    relatedSlugs: [
      "tenant-secret-ai-gateway",
      "server-side-provider-api-keys",
      "canonical-v2-chat-messages-api",
    ],
    primaryKeyword: "LLM Proxy client authentication",
    title: "Authenticate an LLM Proxy client with a tenant secret",
    description: "Configure a client with a tenant secret, send canonical /v2 requests, and keep management sessions and provider keys on separate boundaries.",
    audience: "Developers connecting an application, script, or command-line workflow to LLM Proxy.",
    problem: "A client integration can confuse three different credentials: the tenant secret that authorizes proxy requests, the TAuth session that authorizes management actions, and upstream provider API keys that must stay server-side.",
    solution: "LLM Proxy authenticates public client requests with Authorization: Bearer <tenant key>. The bundled text clients send canonical POST /v2 messages, while the TAuth-protected management UI creates or manages client access and provider settings separately.",
    steps: [
      "A signed-in management user creates or replaces the tenant client key and receives its value once.",
      "Give the client a proxy base URL and tenant secret through its application configuration; the installable CLI accepts flags or LLM_PROXY_BASE_URL and LLM_PROXY_DEFAULT_TENANT_KEY.",
      "Send canonical POST /v2 messages with the tenant key in the Authorization bearer header.",
      "Omit provider and model to use the authenticated tenant default, or select a configured provider when the request needs an override.",
      "Confirm replacement when the client key must change; future proxy requests with the prior, missing, or invalid key return 403.",
    ],
    features: [
      ["One public client credential", "The client authenticates to LLM Proxy with a tenant secret instead of an upstream provider key.", "A script sends Authorization: Bearer mysecret to /v2 while OpenAI, Gemini, or other provider credentials remain on the server."],
      ["Separate management authentication", "TAuth/MPR UI sessions authorize management APIs. Public proxy requests use the tenant API key.", "A signed-in user can create or replace a client key, then the application uses that key on its own proxy calls."],
      ["Explicit client configuration", "The installable CLI reads flags or environment values; it has no user-level or system-level YAML lookup.", "An application can use the optional JSON model profile only when it owns per-user provider/model selection."],
    ],
    examples: [
      ["Backend integration", "A service stores its tenant secret in its deployment-owned configuration and sends messages through /v2."],
      ["Management onboarding", "A user signs in through the shared MPR UI, copies the one-time client key, and saves a provider key before using generated request examples."],
      ["Provider-default request", "A caller omits provider and model so the authenticated tenant's configured route decides the upstream provider and model."],
    ],
    limitations: [
      "Backend SDKs send the tenant key. Swift and Kotlin send an application access token to the app backend.",
      "A tenant secret is still sensitive application access material and is not an upstream provider API key.",
      "The optional application-owned model profile is JSON only and cannot be combined with competing provider or model inputs.",
    ],
    repoExample: {
      source: "README.md",
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
      code: `curl -X POST \\
  -H "Content-Type: application/json" \\
  --data '{"messages":[{"role":"user","content":"Summarize this","order":2},{"role":"system","content":"Be concise.","order":1}],"model":"deepseek-flash","max_tokens":4096}' \\
  --header "Authorization: Bearer mysecret" \
  "http://localhost:8080/v2?provider=deepseek"`,
    },
    quickVerdict: "Use the tenant secret on client-to-proxy calls; use the TAuth management session only to obtain or manage access, and never substitute an upstream provider API key for either one.",
    faq: [
      {
        question: "Does the LLM Proxy client load user-level or system-level YAML?",
        answer: "No. The client uses explicit flags or LLM_PROXY_BASE_URL and LLM_PROXY_DEFAULT_TENANT_KEY. Its optional file input is an application-owned JSON model profile. config.yml and providers.yml belong to the service runtime.",
      },
      {
        question: "What authenticates a public text request?",
        answer: "GET, POST, and POST /v2 requests authenticate with the tenant key in the Authorization bearer header. The bundled text clients add that header while sending the request body to canonical /v2.",
      },
      {
        question: "What authenticates management operations?",
        answer: "The management UI relies on the configured MPR UI and TAuth session for management APIs. That browser session is separate from the tenant secret used by public proxy requests.",
      },
      {
        question: "Where do provider API keys belong?",
        answer: "Provider API keys belong only in authenticated tenant management storage. Public proxy requests reject provider-key-like fields instead of forwarding them upstream.",
      },
      {
        question: "What happens when the client key is missing, invalid, or replaced?",
        answer: "The public proxy request returns 403 before it reaches an upstream provider.",
      },
    ],
  }),
  page({
    slug: "go-client-v2-only-llm-proxy",
    category: "Clients",
    modifiedDate: DEVELOPER_DISCOVERY_MODIFIED_DATE,
    primaryKeyword: "Go LLM proxy client v2",
    title: "Send native v2 messages with the Go LLM Proxy client",
    description: "Install the LLM Proxy Go module and send native v2 messages from your backend with a tenant client key and its default model.",
    audience: "Go developers integrating application backends with LLM Proxy.",
    problem: "Reusable clients can expose too many legacy request shapes and force callers to choose between prompt JSON and chat messages.",
    solution: "The Go package under pkg/llmproxyclient exposes the canonical MessagesRequest and Client.PostMessages path for text requests.",
    steps: [
      "Add github.com/tyemirov/llm-proxy/pkg/llmproxyclient from the tagged Go module using the Go quickstart.",
      "Configure the LLM Proxy API origin and load the tenant client key from the backend environment.",
      "Build a MessagesRequest with NewMessagesRequest and send it with Client.PostMessages.",
      "Omit the model to use the tenant's default route.",
      "Set MessagesRequestInput.ReasoningEffort only for a nonblank value the resolved route declares.",
      "Set MessagesRequestInput.RequestTimeoutSeconds only when this request needs a specific proxy work budget.",
    ],
    features: [
      ["Native messages", "The reusable messages helper sends the canonical conversation shape.", "Callers send messages through POST /v2."],
      ["Provider query preservation", "Base URLs can include non-payload query parameters such as provider.", "Provider-selected requests still use the canonical body."],
      ["Omitted-model behavior", "The client omits model unless the caller specifies it.", "Server-side defaults remain authoritative."],
      ["Reasoning-effort override", "MessagesRequestInput serializes an optional nonblank ReasoningEffort value.", "The proxy validates the exact model capability."],
      ["Per-request work budget", "RequestTimeoutSeconds serializes the canonical timeout header.", "Go context cancellation remains separate and caller-owned."],
    ],
    examples: [
      ["Backend service", "A Go service sends system and user messages through Client.PostMessages."],
      ["Provider-specific base URL", "The base URL includes ?provider=gemini while the request body omits model."],
      ["Max-token override", "A caller adds max_tokens for one request without changing provider defaults."],
      ["Long review", "A caller requests a larger bounded proxy work budget without changing the HTTP client's total timeout."],
    ],
    limitations: [
      "The native messages helper covers POST /v2. Use generated operations for multipart dictation, media, and other application operations.",
      "The proxy owns upstream OpenAI background polling.",
    ],
    repoExample: {
      source: "docs/client-guide.md",
      verifiedOn: DEVELOPER_DISCOVERY_MODIFIED_DATE,
      code: `requestTimeoutSeconds := 900
request, err := llmproxyclient.NewMessagesRequest(llmproxyclient.MessagesRequestInput{
    Messages: []llmproxyclient.MessageInput{
        {Role: "user", Content: "Summarize this"},
    },
    RequestTimeoutSeconds: &requestTimeoutSeconds,
})
if err != nil {
    return err
}
text, err := client.PostMessages(ctx, request)`,
    },
    cta: {
      heading: "Send your first Go request",
      body: "Install the tagged module, load your tenant key, and run a complete Go example.",
      label: "Install and try the Go client",
      href: `${DEVELOPERS_PATH}#go-install`,
    },
  }),
  page({
    slug: "python-client-v2-only-llm-proxy",
    category: "Clients",
    modifiedDate: DEVELOPER_DISCOVERY_MODIFIED_DATE,
    primaryKeyword: "Python LLM proxy client v2",
    title: "Python LLM Proxy client with v2 messages",
    description: "Install the tagged LLM Proxy Python client with pip and send native v2 messages from a script or service using your tenant key.",
    audience: "Python workflow authors and service developers standardizing on the /v2 messages contract.",
    problem: "Python callers often start with raw requests and then duplicate provider-specific payload details in scripts.",
    solution: "The Python package exposes ClientMessagesRequest and Client.post_messages for native v2 text, alongside generated application operations.",
    steps: [
      "Install the client from the GitHub release tag in the Python quickstart using Python 3.11 or later.",
      "Create ClientConfig with base_url and secret.",
      "Build ClientMessagesRequest with one or more ClientMessage values.",
      "Set reasoning_effort only for a nonblank value declared by the resolved route, or omit it to retain the tenant default.",
      "Set request_timeout_seconds only when this request needs a specific proxy work budget.",
      "Call post_messages and let the proxy route provider details.",
    ],
    features: [
      ["Messages request object", "Callers send system, user, and assistant messages in one typed request shape.", "Chat workflows avoid ad hoc JSON."],
      ["Optional order", "Messages can include order values when array order is not enough.", "The proxy sorts before routing."],
      ["Reasoning-effort override", "ClientMessagesRequest serializes an optional nonblank reasoning_effort value.", "The proxy validates it against the exact resolved provider/model capability."],
      ["Per-request work budget", "ClientMessagesRequest serializes request_timeout_seconds as the canonical timeout header.", "The default urllib transport adds no unrelated total-response deadline."],
      ["Transport context", "Python client errors include non-secret provider, model, and timeout context.", "Debugging avoids leaking credentials."],
    ],
    examples: [
      ["Scripted summary", "A Python script sends one user message to a configured provider default."],
      ["Transcript replay", "A workflow sends ordered chat messages for review."],
      ["Reasoning route", "The client selects gpt-6.2-sol with reasoning_effort=high."],
    ],
    limitations: [
      "Use typed application operations for multipart dictation, media, and recovery.",
      "Provider API keys stay on the proxy.",
    ],
    repoExample: {
      source: "README.md",
      verifiedOn: CURRENT_CONTRACT_DOCUMENTATION_MODIFIED_DATE,
      code: `from llm_proxy_client import Client, ClientConfig, ClientMessagesRequest, ClientMessage

client = Client(
    ClientConfig(
        base_url="http://localhost:8080/?provider=openai",
        secret="mysecret",
    )
)

text = client.post_messages(
    ClientMessagesRequest(
        messages=(ClientMessage(role="user", content="Summarize this"),),
        model="gpt-6.2-sol",
        max_tokens=512,
        reasoning_effort="high",
        request_timeout_seconds=900,
    )
)`,
    },
    cta: {
      heading: "Send your first Python request",
      body: "Use the tagged pip install command and run a complete Python example with your tenant key.",
      label: "Install and try the Python client",
      href: `${DEVELOPERS_PATH}#python-install`,
    },
  }),
  evidencedPage({
    slug: SWIFT_SDK_RESOURCE_SLUG,
    category: "Clients",
    publishedDate: DEVELOPER_DISCOVERY_MODIFIED_DATE,
    relatedSlugs: [KOTLIN_SDK_RESOURCE_SLUG, CLIENT_AUTHENTICATION_RESOURCE_SLUG],
    primaryKeyword: "LLM Proxy Swift client for iOS",
    title: "LLM Proxy Swift client for iOS with Swift Package Manager",
    description: "Add the LLM Proxy Swift source preview in Xcode and send an authenticated request from an iOS 16 or later app through your application backend.",
    audience: "iOS developers integrating a Swift app with an existing app session and backend.",
    problem: "An iOS app needs to make model requests on behalf of a signed-in user. The app backend needs to identify that user and select the gateway tenant for the request.",
    solution: "Add the LLMProxyClient package from the pinned source revision in Xcode. The Swift client uses URLSession to call the application backend and obtains its access token from an async callback.",
    quickVerdict: "Use the Swift source preview with iOS 16 or later. The app supplies its current session token and the backend holds the tenant client key.",
    setupLinks: [SWIFT_PREVIEW_SOURCE],
    steps: [
      "Check out the linked LLM Proxy revision. In Xcode, add the checkout root that contains Package.swift as a local package dependency.",
      "Link the LLMProxyClient product to your iOS target. Use a Swift 6 toolchain and set the app deployment target to iOS 16 or later.",
      "Mount the Go application adapter at /api/llm/ on your backend. Authenticate the app access token and authorize the requested operation for the caller's tenant.",
      "Pass the app backend origin and an async callback for the current app access token to Client. The binding adds the /api/llm prefix.",
      "Await postV2Messages with a user message. The sample reads the text result and retains the completion metadata.",
    ],
    features: [
      ["Swift package product", "Xcode resolves the library and its packaged resources from the checkout.", "Link LLMProxyClient to the existing iOS target."],
      ["Async session token", "Each client call obtains an access token through the app's session flow.", "Use the callback to return the current token after session refresh."],
      ["Typed response", "The response includes the declared representation and completion metadata.", "Read status200TextPlain and the resolved route when available."],
    ],
    examples: [
      ["Run a message request from a Swift task", "Use the signed-in session callback and display the text response in the app."],
      ["Cancel a view's request", "Cancel the Swift task when the view closes. For accepted media work, issue a separate cancellation request when the user asks to stop it."],
    ],
    limitations: [
      "The Swift client is a source preview installed as a local Swift package from the pinned revision.",
      "Your app backend supplies session validation, operation authorization, and the tenant client key.",
    ],
    repoExample: {
      source: "sdk/swift/README.md",
      verifiedOn: DEVELOPER_DISCOVERY_MODIFIED_DATE,
      code: `import Foundation
import LLMProxyClient

let client = try Client(
    applicationURL: URL(string: configuration.applicationOrigin)!,
    accessToken: { try await applicationSession.accessToken() }
)
let result = try await client.postV2Messages(.init(
    body: .applicationJson(V2Request(messages: [
        .v2UserChatMessage(.init(role: .user, content: "Summarize this."))
    ]))
))
if case .status200TextPlain(let text) = result.representation {
    print(text)
}
let completion = result.response.completion`,
    },
    faq: [
      { question: "Which folder do I add in Xcode?", answer: "Add the repository root that contains Package.swift and link its LLMProxyClient product to your target." },
      { question: "Which URL and key does the Swift app use?", answer: "Pass the origin of your application backend and a callback that returns the app access token. The backend holds the tenant client key and authorizes the call." },
      { question: "What iOS deployment target does the package require?", answer: "The manifest declares iOS 16 as the minimum deployment target and Swift 6.0 as the package tools version." },
      { question: "What does cancelling a Swift task stop?", answer: "Task cancellation stops the local URLSession request or wait. Request cancellation of an accepted media operation through its own operation endpoint." },
    ],
    cta: {
      heading: "Set up the backend for your iOS app",
      body: "Use the application adapter to validate the session token and authorize the first operation.",
      label: "Configure the iOS app backend",
      href: `${DEVELOPERS_PATH}#mobile-backend`,
    },
    publicationBrief: {
      allowedClaims: "Swift source preview, local Swift package, iOS 16 minimum, Swift 6 tools, URLSession, async app access token, and typed Swift results.",
      forbiddenClaims: "Swift Package Index listing, a prebuilt iOS artifact, direct mobile access with a tenant key, and automatic server cancellation.",
      differentiation: "Xcode package-product setup, a typed message request in a Swift task, and URLSession cancellation.",
    },
  }),
  evidencedPage({
    slug: KOTLIN_SDK_RESOURCE_SLUG,
    category: "Clients",
    publishedDate: DEVELOPER_DISCOVERY_MODIFIED_DATE,
    relatedSlugs: [SWIFT_SDK_RESOURCE_SLUG, CLIENT_AUTHENTICATION_RESOURCE_SLUG],
    primaryKeyword: "LLM Proxy Kotlin client for Android",
    title: "Install the LLM Proxy Kotlin client in an Android app",
    description: "Build the Android AAR from the LLM Proxy source preview, add the Kotlin client with Gradle, and authenticate requests through your app backend.",
    audience: "Android developers integrating a Kotlin app that uses Gradle and coroutines.",
    problem: "An Android app needs a Gradle dependency and a way to authorize model requests using the existing app session. The app backend needs to hold the tenant key and associate each request with the caller.",
    solution: "Build the Kotlin library into a local Maven repository. The Android app imports the AAR, creates a client for its backend origin, and provides its session token through a suspending callback.",
    quickVerdict: "Build the Android source preview with JDK 17 and Android SDK 36. The app uses the local Maven artifact with Android API 26 or later.",
    setupLinks: [KOTLIN_PREVIEW_SOURCE],
    steps: [
      "Check out the tagged LLM Proxy source. With JDK 17, Android SDK 36, and Node.js 22 or later installed, run make node-dependencies from the checkout root.",
      "From sdk/android, run bash gradlew :library:publishReleasePublicationToConformanceRepository to generate the bindings and build the AAR.",
      "Add the checkout's sdk/android/build/repository directory to your app's Gradle repositories. In the app module, add implementation(\"com.mprlab:llm-proxy-client:1.0.0\").",
      "Use Android API 26 or later and give the app internet access. Mount the Go application adapter at /api/llm/ and authorize the app session on the backend.",
      "Construct Client with the app backend origin and its session-token callback. Call the messages operation from a coroutine and read the text response.",
    ],
    features: [
      ["Local Maven artifact", "Gradle installs the generated Kotlin client and its dependency metadata together.", "Build the AAR from the tagged source and use the published local coordinates in a separate app."],
      ["Suspending requests", "Android code can execute requests in its coroutine scope.", "Load the current app access token inside the client callback."],
      ["Cancellation and recovery", "The caller can stop the local connection and retain the accepted operation identity.", "Let the app reconcile the original operation when a screen is reopened."],
    ],
    examples: [
      ["Send a prompt from an Android app", "Call the messages operation with the signed-in app session and use the returned text."],
      ["Read asset metadata", "Use getTenantAsset with the app-scoped asset ID and handle the typed HTTP status."],
    ],
    limitations: [
      "The Android library is a source preview built as a local Maven AAR from the selected tag.",
      "The app backend owns the tenant client key and authorizes the operation for the signed-in user.",
    ],
    repoExample: {
      source: "site/developers/index.html#android",
      verifiedOn: DEVELOPER_DISCOVERY_MODIFIED_DATE,
      code: `import com.mprlab.llmproxy.sdk.Client
import com.mprlab.llmproxy.sdk.ClientConfig
import com.mprlab.llmproxy.sdk.Operation
import com.mprlab.llmproxy.sdk.SDKRequest
import org.json.JSONObject

suspend fun greet(origin: String, accessToken: suspend () -> String): String {
    val client = Client(ClientConfig(origin, accessToken))
    val body = JSONObject(
        """{"messages":[{"role":"user","content":"Reply with Hello."}]}"""
    )
    val request = SDKRequest.json(body, query = mapOf("format" to "text/plain"))
    return client.call(Operation.POST_V2_MESSAGES, request).text()
}`,
    },
    faq: [
      { question: "Which Gradle repository and dependency do I use?", answer: "Add the local sdk/android/build/repository directory and depend on com.mprlab:llm-proxy-client:1.0.0 from your app module." },
      { question: "Which Android SDK levels are required?", answer: "Build the library with Android SDK 36 and JDK 17. The minimum Android API level in the resulting library is 26." },
      { question: "Which token does the Kotlin app send?", answer: "The callback supplies the signed-in app user's access token. The app backend checks it and selects the tenant client key from its own configuration." },
      { question: "What happens when Android cancels the coroutine?", answer: "The default transport disconnects its HTTP request. The app can reconcile retained work by the original identity or send a separate media cancellation request." },
    ],
    cta: {
      heading: "Set up the backend for your Android app",
      body: "Connect your app session to the Go application adapter before running the Kotlin request.",
      label: "Configure the Android app backend",
      href: `${DEVELOPERS_PATH}#mobile-backend`,
    },
    publicationBrief: {
      allowedClaims: "Kotlin source preview, Gradle AAR with local Maven metadata, Android API 26 minimum, app access-token callback, and coroutine cancellation.",
      forbiddenClaims: "A Maven Central release, direct mobile access with a tenant key, and automatic server cancellation.",
      differentiation: "Gradle build and dependency coordinates, Android compilation requirements, and lifecycle handling for a coroutine request.",
    },
  }),
  page({
    slug: NODE_SDK_RESOURCE_SLUG,
    category: "Clients",
    publishedDate: SDK_PARITY_MODIFIED_DATE,
    modifiedDate: DEVELOPER_DISCOVERY_MODIFIED_DATE,
    relatedSlugs: [CLIENT_AUTHENTICATION_RESOURCE_SLUG, "canonical-v2-chat-messages-api"],
    primaryKeyword: "Node.js LLM Proxy client",
    title: "LLM Proxy client for Node.js and TypeScript",
    description: "Build the LLM Proxy Node.js source preview, install the ESM tarball, and call typed operations from a JavaScript or TypeScript backend.",
    audience: "Node.js backend developers connecting a service to LLM Proxy.",
    problem: "A backend that builds service requests by hand must track wire types, response representations, and request recovery.",
    solution: "The Node.js SDK uses built-in Fetch and generated TypeScript declarations for the same application operations as the other LLM Proxy SDKs.",
    steps: [
      "Use the tagged source and run make node-sdk-artifacts. Install the resulting ESM tarball from node/dist in the backend.",
      "Construct Client with the proxy origin and tenant client key from backend configuration.",
      "Call the selected operation and handle its typed status and content type.",
    ],
    features: [
      ["Typed operations", "Inputs and results follow OpenAPI.", "Use callTyped with a generated operation ID."],
      ["Bounded recovery", "Read the original request or resource identity with a caller-owned deadline.", "Keep the last observed result when the wait ends."],
    ],
    examples: [
      ["Native messages", "Send an ordered conversation through POST /v2 using the tenant default route."],
      ["Asset retrieval", "Read asset metadata and download the binary content through the typed client."],
    ],
    limitations: [
      "Use Node.js 22 or later in a backend that owns the tenant key.",
    ],
    repoExample: {
      source: "node/README.md",
      verifiedOn: SDK_PARITY_MODIFIED_DATE,
      code: `import { Client, ClientConfig, Operation } from "llm-proxy-client";

const client = new Client(new ClientConfig({
  baseURL: configuration.baseURL,
  secret: configuration.tenantKey,
}));
const result = await client.callTyped(Operation.PostV2Messages, {
  query: { format: "text/plain" },
  body: { json: { messages: [{ role: "user", content: "Summarize this." }] } },
});`,
    },
    cta: {
      heading: "Send your first Node.js request",
      body: "Build the source-preview tarball, install it in a Node.js backend, and run a native messages request.",
      label: "Build and try the Node.js client",
      href: `${DEVELOPERS_PATH}#nodejs-install`,
    },
  }),
  page({
    slug: "installable-llm-proxy-cli",
    category: "Clients",
    modifiedDate: CURRENT_CONTRACT_DOCUMENTATION_MODIFIED_DATE,
    primaryKeyword: "installable LLM proxy CLI",
    title: "Installable LLM Proxy CLI for prompt workflows",
    description: "Use llm-proxy-client to send prompt text as canonical /v2 messages from the command line.",
    audience: "Developers who want a simple shell client for tenant-secret authenticated LLM calls.",
    problem: "Curl is useful, but repeated prompt workflows need a small client that understands the proxy's canonical text contract.",
    solution: "The installable Go CLI reads prompt text from flags, files, or stdin, maps it into a v2 user message, and sends POST /v2 through the reusable Go client.",
    steps: [
      "Install with go install github.com/tyemirov/llm-proxy/llm-proxy-client@latest.",
      "Set --base-url and --secret, or use LLM_PROXY_BASE_URL and LLM_PROXY_DEFAULT_TENANT_KEY.",
      "Send --prompt, --prompt-file, or stdin content.",
      "Optionally include --system-prompt, --model, --max-tokens, --reasoning-effort, or --request-timeout-seconds; keep provider in the base URL.",
    ],
    features: [
      ["Canonical POST /v2", "The CLI sends prompt input as v2 messages.", "CLI behavior matches reusable client behavior."],
      ["Environment support", "Base URL and secret can come from env for shell workflows.", "Prompt content can flow from stdin."],
      ["Reasoning-effort flag", "The CLI serializes --reasoning-effort in the v2 JSON body.", "The server validates it against the resolved route rather than accepting a global option list."],
      ["Request-timeout flag", "The CLI serializes --request-timeout-seconds as the canonical proxy work-budget header.", "Omission selects the server default without a hidden CLI deadline."],
      ["Payload/query cleanup", "The client strips body-owned query fields and preserves non-payload query parameters.", "Provider selection can stay in the base URL."],
    ],
    examples: [
      ["Quick summary", "Pipe text into llm-proxy-client with a configured base URL and secret."],
      ["Provider route", "Use a base URL with ?provider=gemini to test Gemini without changing the body."],
      ["System instruction", "Pass --system-prompt so the CLI sends a v2 system message."],
      ["Long request", "Pass --request-timeout-seconds for a bounded proxy budget chosen for that prompt."],
    ],
    limitations: [
      "The CLI is a text client; it does not upload audio to /dictate.",
      "It still requires a valid tenant secret.",
      "It is not a provider SDK and does not bypass proxy validation.",
    ],
    repoExample: {
      source: "README.md",
      verifiedOn: CURRENT_CONTRACT_DOCUMENTATION_MODIFIED_DATE,
      code: `llm-proxy-client \\
  --base-url "http://localhost:8080/?provider=openai" \\
  --secret "$LLM_PROXY_DEFAULT_TENANT_KEY" \\
  --model "gpt-6.2-sol" \\
  --reasoning-effort "high" \\
  --request-timeout-seconds 900 \\
  --prompt "Summarize this"`,
    },
  }),
  page({
    slug: "llm-response-formats-json-xml-csv-text",
    category: "API contract",
    primaryKeyword: "LLM response formats JSON XML CSV text",
    title: "LLM response formats: JSON, XML, CSV, and text",
    description: "Choose response formatting through format or Accept without changing the provider route.",
    audience: "Developers integrating proxy responses into scripts, services, and data pipelines.",
    problem: "Different callers need different output shapes. A shell script may want text while an application wants JSON with request and usage metadata.",
    solution: "LLM Proxy supports plain text by default and can return JSON, XML, or CSV through the format query parameter or Accept header.",
    steps: [
      "Send a normal authenticated text request.",
      "Omit format for text/plain or request application/json, application/xml, or text/csv.",
      "Read token usage headers when upstream usage is available.",
      "Use JSON when the caller needs request, response, choices, messages, and usage fields together.",
    ],
    features: [
      ["Format negotiation", "Callers choose output shape without changing provider selection.", "The same route can serve scripts and apps."],
      ["JSON metadata", "JSON responses include request, response, object, model, choices, messages, and usage when available.", "Apps get structured context."],
      ["Usage headers", "Token headers remain separate from body format.", "Plain text callers can still read usage counts."],
    ],
    examples: [
      ["Shell output", "A CLI caller accepts text/plain for direct terminal display."],
      ["Structured app", "A backend requests application/json to store response and token metadata."],
      ["CSV export", "A workflow asks for text/csv when it wants one escaped cell."],
    ],
    limitations: [
      "Response formatting does not change provider behavior.",
      "Usage appears only when the upstream provider reports usage.",
      "XML and CSV are formatting conveniences, not provider-native response shapes.",
    ],
  }),
  page({
    slug: "llm-proxy-status-code-map",
    category: "Reliability",
    modifiedDate: REQUEST_DISPOSITION_MODIFIED_DATE,
    primaryKeyword: "LLM proxy status code map",
    title: "LLM Proxy status code map for callers",
    description: "Handle missing keys, bad inputs, unconfigured provider routes, rate limits, queue pressure, timeouts, and upstream failures consistently.",
    audience: "Developers who need predictable error handling around LLM and dictation calls.",
    problem: "Provider errors can be inconsistent. Callers need to know whether a request failed because of authentication, validation, capacity, provider rate limits, or upstream failure.",
    solution: "LLM Proxy maps public errors to documented HTTP status codes across text and dictation routes.",
    steps: [
      "Treat 400 as invalid request parameters or unsupported provider/model/capability.",
      "Treat 403 as missing or invalid tenant secret.",
      "Treat 413 as prompt or audio payload too large.",
      "Handle 409, 429, 503, 504, and 502 according to unconfigured-route, rate-limit, queue, timeout, and upstream-failure meanings.",
    ],
    features: [
      ["Client validation errors", "Bad provider/model choices and ambiguous bodies return 400.", "Callers can fix request shape."],
      ["Authentication boundary", "Missing or invalid key returns 403.", "The proxy does not reveal tenant internals."],
      ["Routing and capacity signals", "409, 429, 503, 504, and 502 communicate distinct runtime conditions.", "Retry behavior can be more precise."],
    ],
    examples: [
      ["Unconfigured provider", "A recognized provider route without a tenant API key returns 409 provider_not_configured before dispatch."],
      ["Long provider work", "A request exceeding its accepted proxy work budget returns the canonical request_timeout 504 envelope."],
      ["Provider outage", "A non-rate-limit upstream provider failure maps to bad gateway behavior."],
    ],
    limitations: [
      "The status map does not guarantee provider recovery.",
      "Callers should still log request context without secrets.",
      "Provider-specific error details may be normalized or wrapped by the proxy.",
    ],
  }),
  page({
    slug: "dictation-provider-routing",
    category: "Dictation",
    modifiedDate: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
    primaryKeyword: "dictation provider routing",
    title: "Dictation provider routing for OpenAI, Z.AI, Grok, and SiliconFlow",
    description: "Select dictation-capable providers through /dictate while catalog transports keep provider endpoints server-side.",
    audience: "Teams testing transcription providers behind one proxy endpoint.",
    problem: "Speech providers use different URLs, models, and multipart details. Client apps should not carry those differences.",
    solution: "LLM Proxy resolves each dictation route through the provider catalog while preserving one /dictate endpoint.",
    steps: [
      "Declare dictation transports and offerings in providers.yml.",
      "Send multipart audio to /dictate with Authorization: Bearer <tenant key>.",
      "Omit provider/model for tenant defaults or select a dictation-capable provider and model.",
      "Receive JSON text output from the proxy.",
    ],
    features: [
      ["Dictation catalogs", "Supported providers declare default dictation models and model lists.", "Unknown models fail at the request edge."],
      ["Catalog transport", "Each dictation-capable provider owns an explicit transport endpoint.", "Client apps do not hardcode provider STT URLs."],
      ["Provider-specific multipart handling", "The backend handles details such as whether a model field is sent.", "Grok/xAI STT omits the multipart model field."],
    ],
    examples: [
      ["OpenAI default dictation", "A caller omits provider and model to use tenant dictation defaults."],
      ["Z.AI transcription", "A caller chooses provider=zai when that tenant has GLM-ASR configured."],
      ["xAI STT", "The proxy routes provider=xai to the configured xAI STT endpoint."],
    ],
    limitations: [
      "Text-only providers do not support /dictate through the proxy.",
      "Upstream products may expose other speech APIs that are not wired here.",
      "Audio payload size is still capped by max_input_audio_bytes.",
    ],
  }),
  evidencedPage({
    slug: OPENAI_PROTOCOL_RESOURCE_SLUG,
    category: "Provider routing",
    relatedSlugs: [CLIENT_AUTHENTICATION_RESOURCE_SLUG, ANTHROPIC_PROTOCOL_RESOURCE_SLUG],
    primaryKeyword: "OpenAI-compatible API gateway",
    title: "OpenAI-compatible Chat Completions and Responses proxy",
    description: "Use the OpenAI SDK with LLM Proxy for Chat Completions or Responses. Configure the base URL, tenant key, and model ID for your requests.",
    audience: "Developers moving an existing OpenAI Chat Completions or Responses integration to a multi-provider gateway.",
    problem: "Your application already calls the OpenAI API. You need a different model or provider while keeping the same SDK calls.",
    solution: "LLM Proxy exposes OpenAI-compatible Chat Completions and Responses endpoints. Requests use an exact model ID, and the gateway routes each request through an eligible provider offering.",
    quickVerdict: "Keep using your OpenAI SDK. Set the LLM Proxy base URL ending in /v1, use a tenant client key, and select a text model ID from the tenant model list.",
    setupLinks: [
      { label: "OpenAI Chat Completions reference", href: "https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create" },
      { label: "OpenAI Responses reference", href: "https://developers.openai.com/api/reference/resources/responses/methods/create" },
    ],
    steps: [
      "Connect a provider to your tenant and create an LLM Proxy tenant client key.",
      "Set the OpenAI SDK base URL to https://llm-proxy-api.mprlab.com/v1 and use the tenant client key as the API key.",
      TEXT_MODEL_SELECTION_STEP,
      "Use chat.completions.create with messages or responses.create with input. Check the supported fields for your operation and the capabilities of the selected offering.",
    ],
    features: [
      ["Chat Completions", "Send role-based messages and read the completion from choices.", "Keep an existing client.chat.completions.create call."],
      ["Responses", "Send text or supported input items and read the response output.", "Keep an existing client.responses.create call."],
      ["Tenant model discovery", "The model list covers offerings available to the authenticated tenant.", "Use the ID of an eligible text model in either operation."],
    ],
    examples: [
      ["Existing chat application", "Keep the messages array and read choices[0].message.content. Update the SDK base URL, key, and model ID."],
      ["Responses workflow", "Send input to responses.create and include the conversation history the next request needs."],
      ["Route comparison", "Send the same text request to a second eligible provider/model ID returned for your tenant."],
    ],
    limitations: [
      "Use the fields listed in the LLM Proxy contract. The selected offering determines support for caller tools and structured output.",
      "Send the conversation history in each request. Streaming produces buffered events after generation.",
      "Supply a stable idempotency key for hosted text requests. The example uses an account-owned provider connection.",
    ],
    repoExample: {
      source: "docs/client-protocols.md",
      verifiedOn: CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE,
      code: `import OpenAI from "openai";

const client = new OpenAI({
  baseURL: "https://llm-proxy-api.mprlab.com/v1",
  apiKey: process.env.LLM_PROXY_CLIENT_KEY,
});

const result = await client.chat.completions.create({
  model: process.env.LLM_PROXY_MODEL,
  messages: [{ role: "user", content: "Reply with Hello." }],
});
console.log(result.choices[0].message.content);`,
    },
    faq: [
      { question: "What base URL does the OpenAI SDK use?", answer: "Use https://llm-proxy-api.mprlab.com/v1. The SDK adds the operation path." },
      { question: "Which OpenAI text operations can I call?", answer: "Use POST /v1/chat/completions for Chat Completions and POST /v1/responses for Responses. Consult the LLM Proxy operation reference for the accepted fields." },
      { question: "Where do I find a model ID for my application?", answer: "Call GET /v1/models with your tenant client key. Copy the id of a record with llm_proxy_text_offering." },
      { question: "When should I use an LLM Proxy SDK?", answer: "Use it for typed native and media operations or when you need opt-in recovery of eligible work by its original request key or operation ID." },
    ],
    cta: {
      heading: "Configure your OpenAI SDK",
      body: "Get your tenant key and model ID, then copy a JavaScript or Python example.",
      label: "Open the OpenAI quickstart",
      href: `${DEVELOPERS_PATH}#openai-client`,
    },
    publicationBrief: {
      allowedClaims: "Compatible Chat Completions and Responses, tenant model discovery, and supported SDK calls",
      forbiddenClaims: "Full OpenAI API parity, live token streaming, or blanket support for provider controls",
      differentiation: "Existing OpenAI SDK configuration and the messages versus input request shapes",
    },
  }),
  evidencedPage({
    slug: "gemini-interactions-proxy",
    category: "Provider routing",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    primaryKeyword: "Gemini Interactions proxy",
    title: "Gemini Interactions proxy for stored 3.x model calls",
    description: "Route two registered Gemini 3.x models through stored Interactions with provider-configured visibility retries, cleanup, and one blocking proxy request.",
    audience: "Developers adding Gemini as a provider without bringing Gemini-specific payloads into every app.",
    problem: "Stored Gemini Interactions require polling and cleanup, which shared proxy callers must not have to coordinate.",
    solution: "LLM Proxy polls and cleans up registered Gemini 3.x resources while callers keep one blocking request.",
    steps: [
      "Keep the Gemini transport and offerings in providers.yml. Create a Gemini connection and connect the tenant.",
      "Select provider=gemini or set Gemini as a tenant default.",
      "Send canonical messages through /v2 or compatibility text requests.",
      "Keep max_tokens within configured Gemini output limits.",
    ],
    features: [
      ["Native adapter", "The backend maps user messages into Gemini interaction steps.", "System instructions use Gemini's system_instruction shape, and assistant history is invalid."],
      ["Resource lifecycle", "The proxy polls queued and in-progress Gemini 3.x interactions server-side.", "Active resources are cancelled and every stored interaction is deleted on exit."],
      ["Tenant defaults", "Omitted model uses the tenant's saved Gemini text model.", "Client code can omit the model while tenant settings remain authoritative."],
      ["Output limit contract", "Gemini max_tokens values above configured limits return 400 before upstream calls.", "An incomplete interaction returns a provider error without replay."],
    ],
    examples: [
      ["Gemini summary", "A service sends provider=gemini and omits model to use the configured default."],
      ["Long user input", "A /v2 request routes user messages through Gemini without a Gemini SDK."],
      ["Limit check", "A caller sets max_tokens inside the configured Gemini limit."],
    ],
    limitations: [
      "Gemini dictation is not exposed through /dictate in this repo.",
      "Web search is not marked supported for Gemini in the current proxy catalog.",
      "Each Gemini Interactions route rejects assistant history.",
      "The Gemini model list must be maintained in providers.yml.",
    ],
    repoExample: {
      source: "configs/providers.yml",
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
      code: `resource_visibility:
  retry_interval_milliseconds: 5000
  retry_limit: 6
  retry_status_codes:
    - 400
    - 403
    - 404`,
    },
    quickVerdict: "Use this route for two registered Gemini 3.x models when the proxy must own stored-resource polling, visibility retries, and cleanup.",
    faq: [
      {
        question: "Which Gemini models does this route register?",
        answer: "The catalog registers Gemini 3.5 Flash and Gemini 3 Flash Preview.",
      },
      {
        question: "Can a Gemini request contain assistant history?",
        answer: "No. Each Gemini Interactions route rejects an assistant message before it sends an upstream request.",
      },
      {
        question: "What happens when Gemini returns an incomplete interaction?",
        answer: "The proxy cleans up the stored interaction and returns a provider error. It does not replay the partial output.",
      },
      {
        question: "How does the proxy handle delayed Gemini resource visibility?",
        answer: "The Gemini transport declares six retries at five-second intervals for HTTP 400, 403, and 404 responses after creation.",
      },
    ],
  }),
  evidencedPage({
    slug: ANTHROPIC_PROTOCOL_RESOURCE_SLUG,
    category: "Provider routing",
    relatedSlugs: [CLIENT_AUTHENTICATION_RESOURCE_SLUG, OPENAI_PROTOCOL_RESOURCE_SLUG],
    primaryKeyword: "Anthropic Messages API proxy",
    title: "Anthropic Messages API proxy for existing Claude SDKs",
    description: "Use the Anthropic SDK with LLM Proxy for Claude and other supported models. Configure the base URL, tenant key, and Messages API version.",
    audience: "Developers whose application already calls Anthropic Messages and needs to route requests through LLM Proxy.",
    problem: "Your application uses Anthropic message blocks, a Messages API version, and an output limit. Moving to a gateway should preserve that supported request shape.",
    solution: "LLM Proxy accepts POST /v1/messages with an Anthropic Messages request and returns an Anthropic Message or buffered event stream. The exact model ID selects an eligible provider and model.",
    quickVerdict: "Use your existing Anthropic SDK with the proxy API origin and tenant key. Set anthropic-version to 2023-06-01 and send messages with an exact model ID and max_tokens.",
    setupLinks: [
      { label: "Anthropic Messages API reference", href: "https://platform.claude.com/docs/en/api/messages/create" },
    ],
    steps: [
      "Connect a provider to your tenant and create an LLM Proxy tenant client key.",
      "Set the Anthropic SDK base URL to https://llm-proxy-api.mprlab.com. The SDK appends /v1/messages. Supply your tenant key and set anthropic-version to 2023-06-01.",
      TEXT_MODEL_SELECTION_STEP,
      "Call messages.create with the model, a positive max_tokens value, and the conversation in messages.",
    ],
    features: [
      ["Messages content blocks", "Read text and supported tool calls from the Message content array.", "Keep an existing messages.create call."],
      ["Offering-specific controls", "Inspect the offering before sending images, tools, or sampling controls.", "Pick a route that advertises caller tools for an existing tool loop."],
      ["Buffered Messages events", "Clients can assemble the documented events after generation completes.", "Use the Anthropic stream helper and await finalMessage."],
    ],
    examples: [
      ["Claude assistant", "Use the Anthropic SDK with the Claude model ID from the tenant model list."],
      ["Provider comparison", "Select another eligible provider/model ID and keep the supported Messages request shape."],
      ["Tool round trip", "Run the declared tool in your application and send a tool_result with the matching identifier on a route that supports caller tools."],
    ],
    limitations: [
      "Send the full conversation on each request and keep max_tokens within the selected offering's limit.",
      "Use the supported API version and the fields in the LLM Proxy Messages contract.",
      "Supply a stable idempotency key for hosted text requests. The example uses an account-owned provider connection.",
    ],
    repoExample: {
      source: "docs/client-protocols.md",
      verifiedOn: CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE,
      code: `import Anthropic from "@anthropic-ai/sdk";

const client = new Anthropic({
  baseURL: "https://llm-proxy-api.mprlab.com",
  apiKey: process.env.LLM_PROXY_CLIENT_KEY,
  defaultHeaders: { "anthropic-version": "2023-06-01" },
});

const request = {
  model: process.env.LLM_PROXY_MODEL,
  max_tokens: 256,
  messages: [{ role: "user", content: "Reply with Hello." }],
};
const message = await client.messages.create(request);
console.log(message.content);`,
    },
    faq: [
      { question: "What base URL does the Anthropic SDK use?", answer: "Use https://llm-proxy-api.mprlab.com. The SDK adds /v1/messages to the API origin." },
      { question: "Can Anthropic Messages route to another provider?", answer: "Select any eligible text offering from your tenant model list. The route supports the inputs and controls declared by that offering." },
      { question: "What does stream: true return?", answer: "The proxy returns buffered Anthropic Messages server-sent events after generation. The SDK can assemble them into the final Message." },
      { question: "Can I use Claude through the LLM Proxy native API?", answer: "Yes. Use POST /v2 with a supported Claude model or your tenant's saved Claude default." },
    ],
    cta: {
      heading: "Configure your Anthropic SDK",
      body: "Get the correct base URL and version header, then send a Messages request.",
      label: "Open the Anthropic quickstart",
      href: `${DEVELOPERS_PATH}#anthropic-client`,
    },
    publicationBrief: {
      allowedClaims: "Compatible Anthropic Messages, qualified model IDs, supported content blocks, and buffered streaming",
      forbiddenClaims: "Full Claude API parity, live token streaming, or blanket support for provider controls",
      differentiation: "Existing Anthropic SDK setup with the Messages version header, max_tokens, and content blocks",
    },
  }),
  page({
    slug: "per-request-provider-model-selection",
    category: "API contract",
    primaryKeyword: "per-request provider model selection",
    title: "Per-request provider and model selection",
    description: "Use provider and model parameters only when a request should override tenant or provider defaults.",
    audience: "Application developers who want simple defaults plus controlled overrides for special tasks.",
    problem: "A single application may need mostly default routing but occasional provider or model changes for a specific workflow.",
    solution: "LLM Proxy accepts provider and model on public endpoints while preserving omitted-provider and omitted-model default behavior.",
    steps: [
      "Omit provider and model for the authenticated tenant default route.",
      "Set provider when a request needs a different provider.",
      "Set model only when a request needs a specific configured model.",
      "Let query/body model conflict checks protect ambiguous JSON POST requests.",
    ],
    features: [
      ["Provider query parameter", "GET, POST, /v2, and /dictate accept provider where supported.", "A caller can override route per request."],
      ["Model request field", "Model can be set in query or JSON body according to endpoint rules.", "Unknown models return 400."],
      ["Default resolution", "Omitted values use tenant defaults or selected-provider defaults.", "Simple clients stay simple."],
    ],
    examples: [
      ["Default call", "An app sends only prompt and key to use tenant defaults."],
      ["Gemini experiment", "One endpoint call includes provider=gemini and omits model."],
      ["Specific OpenAI model", "A request includes model=gpt-5 when the task needs that configured model."],
    ],
    limitations: [
      "Model identifiers are provider-scoped.",
      "POST /v2 rejects prompt and body system_prompt even when provider/model are valid.",
      "Unsupported provider capabilities fail before provider calls.",
    ],
  }),
  page({
    slug: "system-prompt-handling",
    category: "API contract",
    primaryKeyword: "LLM system prompt handling",
    title: "System prompt handling without ambiguous inputs",
    description: "Keep system instructions explicit across prompt bodies, v2 messages, tenant defaults, and provider settings.",
    audience: "Developers who need predictable system-instruction behavior across providers.",
    problem: "System instructions can collide when a request sends both a body system_prompt and a system role message, or when tenant defaults also exist.",
    solution: "LLM Proxy validates ambiguous system prompt inputs and applies tenant or provider system prompts only when request-level instructions are absent.",
    steps: [
      "Use body system_prompt only on compatibility POST / prompt-style requests.",
      "Use system role messages on POST /v2.",
      "Avoid sending both body system_prompt and a system message.",
      "Configure tenant defaults or provider-specific system prompts for omitted request instructions.",
    ],
    features: [
      ["Ambiguity rejection", "Bodies that combine system_prompt with system messages return 400.", "The proxy avoids guessing instruction precedence."],
      ["Tenant default prompt", "A tenant default system prompt can be prepended when submitted messages lack a system message.", "Default behavior is server-owned."],
      ["Provider-specific prompt", "Managed provider settings can store a system prompt for provider-selected requests.", "Provider context travels with the saved provider."],
    ],
    examples: [
      ["Canonical /v2", "A chat app sends a system role message and no body system_prompt."],
      ["Managed provider route", "A request selects provider=deepseek and omits system instructions, so the saved provider prompt can apply."],
      ["Conflict cleanup", "A migration removes duplicate system_prompt from bodies that already contain system messages."],
    ],
    limitations: [
      "Server-injected system prompts are not echoed in response metadata.",
      "POST /v2 rejects body system_prompt by design.",
      "Provider-specific prompt behavior applies to managed provider-selected requests when request-level instructions are omitted.",
    ],
  }),
  page({
    slug: "max-tokens-provider-limit-validation",
    category: "API contract",
    primaryKeyword: "max tokens provider limit validation",
    title: "max_tokens validation across LLM providers",
    description: "Map max_tokens to provider-specific fields and reject known invalid token caps before upstream calls.",
    audience: "Developers and operators who need predictable output caps without provider-specific client code.",
    problem: "Output-token fields differ across OpenAI, compatible chat providers, Anthropic, and Gemini, and some providers have known ceilings.",
    solution: "LLM Proxy accepts max_tokens and maps it to the selected provider's expected field while validating known Gemini and Claude limits at the request edge.",
    steps: [
      "Send max_tokens as a positive integer on supported text endpoints.",
      "Let the proxy map it to max_output_tokens, max_tokens, or generationConfig.maxOutputTokens.",
      "Keep Gemini and Claude requests within configured output limits.",
      "Omit max_tokens to use provider defaults, except Anthropic where the proxy supplies configured limits.",
    ],
    features: [
      ["Shared request field", "Callers use one max_tokens input across providers.", "Provider payload mapping stays backend-owned."],
      ["Known ceiling checks", "Gemini and Claude limits are validated before upstream calls.", "Invalid caps return 400."],
      ["Anthropic requirement handling", "The proxy sends required Claude max_tokens from config when omitted.", "Clients do not need to know that Anthropic requires the field."],
    ],
    examples: [
      ["Short answer", "A caller sets max_tokens=512 for a concise response."],
      ["Gemini guard", "A Gemini request above 65536 is rejected before provider traffic."],
      ["Claude default", "A Claude request omits max_tokens and the proxy uses the configured model output limit."],
    ],
    limitations: [
      "A dash in documentation means the proxy only validates positive values and lets upstream enforce provider-side limits.",
      "Provider output behavior still depends on the selected upstream model.",
      "max_tokens affects one request, not tenant-level quota enforcement.",
    ],
  }),
  page({
    slug: "usage-metadata-without-prompts",
    category: "Usage",
    modifiedDate: REQUEST_DISPOSITION_MODIFIED_DATE,
    primaryKeyword: "usage metadata without prompts",
    title: "Usage metadata without storing prompts or responses",
    description: "Track managed-tenant usage signals while excluding prompt, transcript, audio, response, and secret content.",
    audience: "Teams that need AI usage visibility without making the usage store a sensitive content log.",
    problem: "Usage dashboards can accidentally become stores of prompts, transcripts, uploaded audio names, model responses, provider keys, or generated secrets.",
    solution: "LLM Proxy records operational metadata for managed-tenant usage while excluding raw content and secret material.",
    steps: [
      "Authenticate managed proxy requests with generated tenant secrets.",
      "Record endpoint, resolved route, status, request disposition, canonical outcome code, latency, and token counts.",
      "Exclude prompts, audio, transcripts, responses, tenant secrets, and provider keys from usage events.",
      "Expose execution aggregates to users and admins, and separate safe failure and rejection metadata only to the owning user.",
    ],
    features: [
      ["Canonical dispositions", "Every event is rejected, succeeded, or failed and has one matching bounded outcome code.", "Dashboards do not persist raw error strings."],
      ["Tenant isolation", "Signed-in owners can inspect their own safe failure and rejection rows.", "Admins remain aggregate-only and foreign tenant ids return the same not-found response."],
      ["Bounded diagnostic rows", "Failure and rejection pages contain only occurred_at, endpoint, provider, model, status_code, outcome_code, and latency_ms.", "Operational investigation does not become content export."],
    ],
    examples: [
      ["Privacy-conscious dashboard", "A user sees request counts and token totals but no prompt body."],
      ["Admin overview", "An admin sees tenant facts and usage summaries without generated secrets."],
      ["Historical migration", "Existing status codes receive normalized outcome codes without reconstructing old provider messages."],
    ],
    limitations: [
      "Metadata can still be operationally sensitive and should be protected.",
      "The dashboard is not a complete audit log.",
      "Usage recording applies to managed tenants using generated-secret routing.",
    ],
  }),
  evidencedPage({
    slug: "copyable-llm-curl-examples",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    category: "Management UI",
    relatedSlugs: [CLIENT_AUTHENTICATION_RESOURCE_SLUG],
    primaryKeyword: "copyable LLM curl examples",
    title: "Copyable LLM curl examples from current profile data",
    description: "Render copyable LLM curl examples from live profile data while keeping the one-time raw client key out of page markup and copied commands.",
    audience: "Users onboarding themselves to LLM Proxy through the management UI.",
    problem: "Docs and examples drift when they hardcode hosts, provider choices, or secret placeholders that do not match the signed-in user's state.",
    solution: "Tenant API access provides a text request example from the saved default route. The example contains a key placeholder.",
    steps: [
      "Select a tenant and save its text default.",
      "Open API access in the tenant details.",
      "Create a tenant API key and copy its one-time value.",
      "Copy the text request example and replace its key placeholder outside the dashboard.",
    ],
    features: [
      ["Generated-secret placeholder", "Examples use <generated-secret>, including after explicit API key creation.", "Raw client keys never enter example markup."],
      ["Separate one-time key", "The newly created key appears in a read-only field with a copy action.", "Users substitute it for the placeholder outside the page."],
      ["Saved route context", "The text example includes the saved provider and model.", "The API reference documents other request forms."],
    ],
    examples: [
      ["First run", "A user connects a provider, saves a text default, creates a tenant API key, and copies the request example."],
      ["After creation", "The example still contains <generated-secret> so the raw client key is not copied implicitly."],
      ["Default change", "Saving a DeepSeek text default changes the provider and model in the next request example."],
    ],
    limitations: [
      "Examples are for proxy calls, not direct provider API calls.",
      "The generated secret is shown once; copy it when created.",
      "Examples depend on the API-served profile and config payloads.",
    ],
    repoExample: {
      source: "docs/tenant-connections.md",
      verifiedOn: CONNECTION_DASHBOARD_MODIFIED_DATE,
      code: `Examples use the <generated-secret> placeholder.`,
    },
    quickVerdict: "Copy the request shape with its placeholder, then supply the one-time client key separately so raw access material never enters example markup.",
    faq: [
      {
        question: "What do copied curl examples use for the client key?",
        answer: "Every example uses the <generated-secret> placeholder. The user supplies the separately copied one-time client key when preparing the real request.",
      },
      {
        question: "Where do example hosts and provider choices come from?",
        answer: "The dashboard uses the runtime configuration for the proxy origin and the tenant profile for the saved default route.",
      },
      {
        question: "Can copying an example expose the raw generated key?",
        answer: "No. The generated value stays in its dedicated read-only field, while example markup and clipboard actions use only the placeholder.",
      },
      {
        question: "Where are dictation request examples documented?",
        answer: "The API reference documents dictation requests. Tenant API access shows the saved text route example.",
      },
    ],
  }),
  page({
    slug: "provider-specific-system-prompts",
    category: "Management UI",
    modifiedDate: CONNECTION_DASHBOARD_MODIFIED_DATE,
    primaryKeyword: "provider-specific system prompts",
    title: "Provider-specific system prompts in the tenant dashboard",
    description: "Store each provider's text model and system prompt with its managed provider configuration.",
    audience: "Users who need different instructions for different upstream providers.",
    problem: "A single global system prompt can be too blunt when different providers are used for different jobs or when provider-selected requests need their own context.",
    solution: "LLM Proxy stores text model and provider-specific system prompt settings with each managed provider profile.",
    steps: [
      "Select a tenant and one of its connected providers.",
      "Open the connection details below the map.",
      "Enter the tenant provider prompt.",
      "Select Save provider prompt. Save a default model through its separate action.",
    ],
    features: [
      ["Tenant provider profiles", "The model and prompt belong to the tenant provider profile.", "Sharing credentials preserves separate tenant prompts."],
      ["Runtime injection", "Managed provider-selected requests can use the saved model and prompt when request fields are omitted.", "Callers can stay concise."],
      ["Preserved profiles", "Detaching a connection preserves the tenant provider prompt and model.", "Dependent default routes require explicit clearing during detachment."],
    ],
    examples: [
      ["Concise OpenAI answers", "A user stores an OpenAI system prompt that asks for concise responses."],
      ["DeepSeek default model", "A user saves a DeepSeek model for provider-selected requests."],
      ["Provider cleanup", "A user detaches a trial connection. Its other tenant assignments remain intact."],
    ],
    limitations: [
      "Request-level system instructions take precedence over server-injected defaults.",
      "Provider settings are scoped to the selected tenant owned by the authenticated TAuth subject.",
      "Connection responses contain masked credentials. The provider prompt remains a tenant property.",
    ],
  }),
  page({
    slug: "local-and-hosted-llm-proxy-config-profiles",
    category: "Deployment",
    modifiedDate: PROVIDER_CATALOG_RESOURCE_MODIFIED_DATE,
    primaryKeyword: "local and hosted LLM proxy config",
    title: "Local and hosted LLM Proxy config profiles",
    description: "Use the same strict config contract locally and in hosted split-origin deployments.",
    audience: "Operators who need local development and production profiles to stay aligned.",
    problem: "Local profiles often accumulate defaults, fallback values, or alternate config paths that do not match hosted runtime behavior.",
    solution: "LLM Proxy uses config.yml with a sibling providers.yml for local and hosted profiles. Ignored .env values supply environment-specific values.",
    steps: [
      "Keep config.yml as the canonical service configuration.",
      "Keep providers.yml as the canonical provider catalog.",
      "Use configs/.env locally for ignored placeholder values.",
      "Use deployment secrets for hosted LLM_PROXY_MANAGEMENT_* values.",
      "Run repo Makefile targets to validate config and tests.",
    ],
    features: [
      ["Same loader", "Local and hosted profiles pass through the same config loader.", "There is no separate Pages config expansion path."],
      ["Ignored local DB", "SQLite management files are ignored for local runs.", "State does not enter git."],
      ["Hosted split origins", "Production separates Pages frontend, API backend, and TAuth backend origins.", "CORS and runtime config stay explicit."],
    ],
    examples: [
      ["Local UI preview", "A developer serves site/ and mocks /config-ui.yaml for browser tests."],
      ["Hosted backend", "Production provides real management database and encryption key through deployment secrets."],
      ["Provider smoke", "Live provider smoke tests load available API keys from LIVE_ENV_FILE."],
    ],
    limitations: [
      "Do not commit configs/.env, SQLite databases, or OAuth client secrets.",
      "Hosted deployment still requires gateway and DNS setup.",
      "Local validation does not replace live provider smoke tests when real provider behavior matters.",
    ],
  }),
  page({
    slug: "github-pages-llm-management-ui",
    category: "Deployment",
    primaryKeyword: "GitHub Pages LLM management UI",
    title: "GitHub Pages management UI for LLM Proxy",
    description: "Publish the static management frontend from site/ while the backend owns API and runtime config.",
    audience: "Teams deploying the self-service management UI as a static site.",
    problem: "Serving the management frontend from the API backend couples static hosting, runtime config, and proxy endpoints in one deployment surface.",
    solution: "LLM Proxy keeps the frontend in site/ for GitHub Pages and keeps the Go backend responsible for /config-ui.yaml, /api/management/*, /, /v2, and /dictate.",
    steps: [
      "Run make release to render and package site/ as an immutable Pages release asset.",
      "Run make publish to upload that prepared asset without changing the live site.",
      "Run make deploy to activate the published asset on gh-pages.",
      "Configure GitHub Pages branch publishing and the custom domain.",
      "Point llm-proxy-api at the backend gateway route.",
      "Keep browser runtime config served only by the backend API origin.",
    ],
    features: [
      ["Pages-owned static UI", "llm-proxy.mprlab.com belongs to GitHub Pages.", "The backend does not serve management HTML."],
      ["Makefile lifecycle", "Release prepares, publish uploads, and deploy activates Pages.", "GitHub Actions does not own production deployment."],
      ["Artifact checks", "The rendered Pages artifact is checked for forbidden static config files.", "The static shell stays config-free."],
    ],
    examples: [
      ["Pages preparation", "make release renders the validated Pages archive locally."],
      ["Artifact publication", "make publish uploads the exact prepared image and Pages artifacts."],
      ["Backend deploy", "make deploy rolls out the backend and then activates the published Pages archive."],
    ],
    limitations: [
      "Production deploy still requires operator-controlled gateway work.",
      "GitHub Pages custom domain and HTTPS settings must be configured.",
      "The static UI needs the backend API host available at runtime.",
    ],
  }),
  page({
    slug: "live-provider-smoke-tests",
    category: "Validation",
    primaryKeyword: "live provider smoke tests",
    title: "Live provider smoke tests for LLM Proxy",
    description: "Run paid-provider smoke checks separately from CI when real upstream behavior needs verification.",
    audience: "Operators validating provider credentials and hosted provider routes after config or deployment changes.",
    problem: "CI should be deterministic and avoid paid provider calls, but some changes still need live confirmation against real upstream providers.",
    solution: "LLM Proxy keeps live provider smoke tests outside make ci, parses provider keys from a dotenv file without executing shell code, and saves them into an isolated temporary managed tenant.",
    steps: [
      "Put provider API keys in an ignored env file.",
      "Run make test-live-providers LIVE_ENV_FILE=configs/.env.",
      "Limit the provider set with LLM_PROXY_LIVE_PROVIDERS when needed.",
      "Use --write-config to inspect the isolated temporary contract without making a provider call.",
      "Use model overrides only when debugging a specific provider/model pair.",
    ],
    features: [
      ["Separate from CI", "Live provider smoke tests are not part of make ci.", "Routine validation stays deterministic."],
      ["Provider discovery and isolation", "The dynamic target runs providers whose keys are available through an isolated temporary managed tenant.", "Missing keys and hosted management state do not affect unrelated smoke checks."],
      ["Default model path", "By default, smoke requests omit model so provider configured defaults are tested.", "The test exercises the default-selection contract."],
    ],
    examples: [
      ["OpenAI smoke", "Run LLM_PROXY_LIVE_PROVIDERS=openai with a live env file."],
      ["Gemini wrapper", "Use make test-live-gemini to accept the exact Gemini 3.6 and 3.7 candidates before testing registered Gemini routes."],
      ["Post-deploy check", "After publishing, run selected live smokes for providers touched by config changes."],
    ],
    limitations: [
      "Live smoke tests can call paid APIs.",
      "They depend on secret availability and provider uptime.",
      "They are complementary to, not replacements for, black-box CI tests.",
    ],
  }),
  evidencedPage({
    slug: "internal-ai-gateway-for-product-tools",
    category: "Use cases",
    relatedSlugs: [
      "multi-provider-llm-proxy",
      "server-side-provider-api-keys",
      "managed-tenant-usage-dashboard",
      "llm-proxy-client-authentication",
    ],
    primaryKeyword: "internal AI gateway",
    title: "Internal AI gateway for durable product integrations",
    description: "Give institutional teams one AI integration while platform engineering centralizes provider credentials, routing, validation, and usage signals.",
    audience: "Institutional engineering and platform teams standardizing AI access across multiple applications and product groups.",
    problem: "Applications that adopt provider SDKs independently create duplicated credential handling, inconsistent route validation, provider-specific failures, and fragmented usage visibility.",
    solution: "LLM Proxy becomes one tenant-client-key boundary for applications while platform engineering owns upstream credentials, supported routes, managed defaults, request validation, and usage metadata centrally.",
    steps: [
      "Run LLM Proxy as the shared API boundary and configure the supported provider registry centrally.",
      "Give each application its own tenant client key instead of upstream provider credentials.",
      "Standardize new product integrations on POST /v2 or an official client and use managed route defaults where appropriate.",
      "Review requests, tokens, provider, model, and status metadata without persisting prompt or response bodies.",
    ],
    features: [
      ["Shared integration contract", "Applications use canonical messages instead of provider SDKs.", "A product team can change an approved route without rebuilding its AI boundary."],
      ["Credential separation", "Client applications receive tenant keys while upstream provider credentials stay server-side.", "Provider-key rotation does not require distributing a replacement key to every application."],
      ["Central route policy", "Validated provider catalogs and managed defaults define the available routes.", "Unsupported model and capability combinations fail before upstream dispatch."],
      ["Usage visibility", "Managed dashboards summarize requests, tokens, provider, model, and status without storing content.", "Platform teams can inspect operational patterns across account or tenant scopes."],
    ],
    examples: [
      ["Product portfolio", "Several product backends use separate client keys and one canonical messages contract while platform engineering maintains supported provider routes."],
      ["Engineering automation", "Internal scripts use the official CLI instead of distributing provider keys to developer machines."],
      ["Managed model change", "A tenant owner changes the default route in the app and model-omitting client requests follow that route without an application deployment."],
    ],
    limitations: [
      "The proxy is not a full policy engine for every AI governance need.",
      "Provider spend and availability still depend on upstream accounts.",
      "Network controls are recommended before public exposure.",
    ],
    repoExample: {
      source: "README.md",
      verifiedOn: CURRENT_PUBLIC_CONTENT_MODIFIED_DATE,
      code: `curl -X POST \
  --header "Authorization: Bearer $PRODUCT_TOOL_CLIENT_KEY" \
  "https://llm-proxy-api.mprlab.com/v2" \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"Summarize this"}]}'`,
    },
    quickVerdict: "Use LLM Proxy as an internal AI gateway when platform engineering should own provider complexity and product teams should own only one supported application contract.",
    faq: [
      {
        question: "What credential does an internal application receive?",
        answer: "The application receives an LLM Proxy tenant client key. Upstream provider API keys remain in authenticated tenant management storage.",
      },
      {
        question: "Can platform teams change a tenant's default model centrally?",
        answer: "Yes. When an official client omits provider and model, the next request follows that tenant's saved routing default without an application code or deployment change.",
      },
      {
        question: "What usage data does the management app expose?",
        answer: "It summarizes request counts, token usage, provider, model, status, and time buckets. The documented managed-usage contract excludes prompt, audio, transcript, and response bodies.",
      },
      {
        question: "Does the gateway replace every governance control?",
        answer: "No. It provides the documented integration, credential, routing, validation, failure, and usage boundary. Organizations still own their wider network, identity, procurement, data, and policy controls.",
      },
    ],
    cta: {
      heading: "Standardize the first application request",
      body: "Use the authentication guide to separate the application client key, management session, and upstream provider credentials.",
      label: "Read the authentication guide",
      href: "/resources/llm-proxy-client-authentication/",
    },
    publicationBrief: {
      allowedClaims: "One tenant-client-key boundary, canonical messages integration, server-side provider keys, managed routing defaults, route validation, official clients, and content-free usage summaries.",
      forbiddenClaims: "Complete AI governance, compliance certification, data residency, procurement guarantees, hosted availability, or replacement of organizational security controls.",
      differentiation: "This page addresses institutional ownership and operating boundaries across many applications rather than provider comparison or individual developer setup.",
    },
  }),
  page({
    slug: "provider-overload-timeout-handling",
    category: "Reliability",
    modifiedDate: REQUEST_DISPOSITION_MODIFIED_DATE,
    primaryKeyword: "LLM provider overload timeout handling",
    title: "Provider overload and timeout handling for LLM calls",
    description: "Use clear 503 and 504 behavior for queue pressure and provider work that exceeds the proxy deadline.",
    audience: "Developers building retry and alerting behavior around LLM Proxy.",
    problem: "Errors are harder to handle when overload, provider timeout, missing credentials, and upstream failures collapse into one generic exception.",
    solution: "LLM Proxy separates rejected unconfigured routes, request queue pressure, upstream provider rate limits, gateway timeout, and provider failures through documented status codes.",
    steps: [
      "Use 409 provider_not_configured for a recognized route that cannot dispatch without its tenant credential.",
      "Use 503 request queue full as the proxy capacity signal.",
      "Use 504 as the overall proxy request deadline expiring.",
      "Use server.upstream_rate_limits to pace calls at actual upstream admission for each configured origin.",
      "Use 429 for upstream provider rate limits.",
      "Use 502 for other upstream provider API failures.",
    ],
    features: [
      ["Queue status", "The shared upstream operation queue returns service-unavailable behavior when full.", "Callers can back off before adding more pressure."],
      ["Deadline status", "Long requests that exceed their accepted proxy work budget return a canonical 504.", "Clients should not poll llm-proxy after a timeout."],
      ["Provider error mapping", "Rate limits and provider failures map to distinct statuses.", "Retry logic can be status-aware."],
    ],
    examples: [
      ["Capacity alert", "A spike in queue-full responses points to proxy capacity tuning."],
      ["Long prompt timeout", "A semantic-review request returns 504 when provider work exceeds the configured deadline."],
      ["Unconfigured provider", "A selected provider without an API key returns 409 provider_not_configured before dispatch."],
    ],
    limitations: [
      "Status codes do not guarantee safe automatic retries for every prompt.",
      "Provider-side behavior may still vary by upstream service.",
      "Waiting for a server.upstream_rate_limits slot remains bounded by the request deadline and can therefore end as 504.",
    ],
  }),
]);

if (pages.length < MIN_PAGE_COUNT || pages.length > MAX_PAGE_COUNT) {
  throw new Error(`seo_resource_page_count_out_of_range: count=${pages.length}`);
}

const uniqueSlugs = new Set(pages.map((resourcePage) => resourcePage.slug));
if (uniqueSlugs.size !== pages.length) {
  throw new Error("seo_resource_duplicate_slug");
}

await rm(RESOURCE_ROOT, { force: true, recursive: true });
await mkdir(RESOURCE_ROOT, { recursive: true });

for (const resourcePage of pages) {
  const pageDirectory = join(RESOURCE_ROOT, resourcePage.slug);
  await mkdir(pageDirectory, { recursive: true });
  await writeFile(join(pageDirectory, "index.html"), renderResourcePage(resourcePage), "utf8");
}

await writeFile(join(RESOURCE_ROOT, "index.html"), renderHub(), "utf8");
await writeFile("site/sitemap.xml", renderSitemap(), "utf8");
await writeFile("site/robots.txt", renderRobots(), "utf8");
await writeFile(REPORT_PATH, renderReport(), "utf8");

console.log(`generated ${pages.length} SEO resource pages`);

/**
 * @param {{
 *   slug: string,
 *   publishedDate?: string,
 *   modifiedDate?: string,
 *   category: string,
 *   relatedSlugs?: string[],
 *   primaryKeyword: string,
 *   title: string,
 *   description: string,
 *   audience: string,
 *   problem: string,
 *   solution: string,
 *   steps: string[],
 *   features: [string, string, string][],
 *   examples: [string, string][],
 *   limitations: string[],
 *   setupLinks?: { label: string, href: string }[],
 *   repoExample?: { source: string, code: string, verifiedOn: string },
 *   quickVerdict?: string,
 *   faq?: { question: string, answer: string }[],
 *   cta?: { heading: string, body: string, label: string, href: string },
 *   publicationBrief?: { allowedClaims: string, forbiddenClaims: string, differentiation: string },
 * }} input
 */
function page(input) {
  return Object.freeze({
    ...input,
    publishedDate: input.publishedDate || RESOURCE_PUBLISHED_DATE,
    modifiedDate: input.modifiedDate || RESOURCE_DEFAULT_MODIFIED_DATE,
    path: `/resources/${input.slug}/`,
    canonical: `${PUBLIC_ORIGIN}/resources/${input.slug}/`,
  });
}

/**
 * Generates a resource whose current claims have direct, dated repository evidence.
 *
 * @param {Parameters<typeof page>[0] & {
 *   repoExample: { source: string, code: string, verifiedOn: string },
 *   quickVerdict: string,
 *   faq: { question: string, answer: string }[],
 * }} input
 */
function evidencedPage(input) {
  if (input.title.length < 50 || input.title.length > 60) {
    throw new Error(`seo_resource_title_length_out_of_range: slug=${input.slug} length=${input.title.length}`);
  }
  if (!input.quickVerdict.trim()) {
    throw new Error(`seo_resource_quick_verdict_missing: slug=${input.slug}`);
  }
  if (!input.repoExample.source.trim() || !input.repoExample.code.trim()) {
    throw new Error(`seo_resource_repository_evidence_missing: slug=${input.slug}`);
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(input.repoExample.verifiedOn)) {
    throw new Error(`seo_resource_evidence_date_invalid: slug=${input.slug}`);
  }
  if (input.faq.length < 4 || input.faq.some((item) => !item.question.trim() || !item.answer.trim())) {
    throw new Error(`seo_resource_faq_count_too_small: slug=${input.slug}`);
  }
  return page({
    ...input,
    modifiedDate: input.repoExample.verifiedOn,
  });
}

/**
 * @param {ReturnType<typeof page>} resourcePage
 * @returns {string}
 */
function renderResourcePage(resourcePage) {
  const relatedPages = relatedFor(resourcePage);
  const faq = faqFor(resourcePage, relatedPages[0]);
  const apiAction = { label: "Open API reference", href: API_DOCUMENTATION_PATH };
  const cta = resourcePage.cta || {
    heading: "Use this pattern in LLM Proxy",
    body: "Start from the canonical API reference, then use the management surface when the workflow needs tenant or provider configuration.",
    ...apiAction,
  };
  const clientQuickstart = (resourcePage.category === "Clients" ||
    resourcePage.cta?.href.startsWith(`${DEVELOPERS_PATH}#`)) && resourcePage.cta;
  const heroAction = clientQuickstart || apiAction;
  const maintainerLink = '<a href="https://github.com/tyemirov" rel="author">Tyemirov on GitHub</a>';
  const byline = clientQuickstart
    ? `Maintained by ${maintainerLink}. Updated ${resourcePage.modifiedDate}.`
    : `Reviewed ${resourcePage.modifiedDate} by ${maintainerLink}.`;
  const articleJsonLd = {
    "@context": "https://schema.org",
    "@type": "Article",
    headline: resourcePage.title,
    description: resourcePage.description,
    url: resourcePage.canonical,
    datePublished: resourcePage.publishedDate,
    dateModified: resourcePage.modifiedDate,
    mainEntityOfPage: resourcePage.canonical,
    about: [PRODUCT_NAME, resourcePage.category, resourcePage.primaryKeyword],
    author: {
      "@type": "Person",
      name: "Tyemirov",
      url: "https://github.com/tyemirov",
    },
  };
  const breadcrumbJsonLd = {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: [
      { "@type": "ListItem", position: 1, name: "Home", item: `${PUBLIC_ORIGIN}/` },
      { "@type": "ListItem", position: 2, name: "Resources", item: `${PUBLIC_ORIGIN}/resources/` },
      { "@type": "ListItem", position: 3, name: resourcePage.title, item: resourcePage.canonical },
    ],
  };
  const faqJsonLd = {
    "@context": "https://schema.org",
    "@type": "FAQPage",
    mainEntity: faq.map((item) => ({
      "@type": "Question",
      name: item.question,
      acceptedAnswer: {
        "@type": "Answer",
        text: item.answer,
      },
    })),
  };

  return htmlDocument({
    title: resourcePage.title,
    description: resourcePage.description,
    canonical: resourcePage.canonical,
    bodyClass: "resource-page",
    jsonLd: [articleJsonLd, breadcrumbJsonLd, faqJsonLd],
    body: `
${renderPublicHeader()}
      <main class="resource-shell resource-article">
        <nav class="breadcrumbs" aria-label="Breadcrumb">
          <a href="/">Home</a>
          <span>/</span>
          <a href="/resources/">Resources</a>
          <span>/</span>
          <span>${escapeHTML(resourcePage.title)}</span>
        </nav>
        <article>
          <header class="resource-hero">
            <p class="eyebrow">${escapeHTML(resourcePage.category)}</p>
            <h1>${escapeHTML(resourcePage.title)}</h1>
            <p class="resource-deck">${escapeHTML(resourcePage.description)}</p>
            <p class="resource-audience">${escapeHTML(resourcePage.audience)}</p>
            <p class="resource-byline">${byline}</p>${resourcePage.quickVerdict ? `
            <aside class="resource-verdict" aria-label="Quick verdict">
              <strong>Quick verdict</strong>
              <p>${escapeHTML(resourcePage.quickVerdict)}</p>
            </aside>` : ""}
            <div class="resource-actions">
              <a class="resource-button" href="${escapeHTML(heroAction.href)}">${escapeHTML(heroAction.label)}</a>
              <a class="resource-link" href="/resources/">Browse all resources</a>
            </div>
          </header>

          <section>
            <h2>The problem</h2>
            <p>${escapeHTML(resourcePage.problem)}</p>
          </section>

          <section>
            <h2>How LLM Proxy helps</h2>
            <p>${escapeHTML(resourcePage.solution)}</p>
          </section>

          <section>
            <h2>How it works</h2>${(resourcePage.setupLinks || []).map((link) => `
            <p><a href="${escapeHTML(link.href)}">${escapeHTML(link.label)}</a></p>`).join("")}
            <ol class="resource-steps">
              ${resourcePage.steps.map((step) => `<li>${escapeHTML(step)}</li>`).join("\n")}
            </ol>
          </section>

          <section>
            <h2>Feature-to-benefit table</h2>
            <div class="resource-table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Feature</th>
                    <th>Why it matters here</th>
                    <th>Example</th>
                  </tr>
                </thead>
                <tbody>
                  ${resourcePage.features
                    .map(
                      ([feature, benefit, example]) => `
                        <tr>
                          <td>${escapeHTML(feature)}</td>
                          <td>${escapeHTML(benefit)}</td>
                          <td>${escapeHTML(example)}</td>
                        </tr>
                      `,
                    )
                    .join("\n")}
                </tbody>
              </table>
            </div>
          </section>

          <section>
            <h2>Use-case examples</h2>
            <div class="resource-card-grid">
              ${resourcePage.examples
                .map(
                  ([title, body]) => `
                    <section class="resource-card">
                      <h3>${escapeHTML(title)}</h3>
                      <p>${escapeHTML(body)}</p>
                    </section>
                  `,
                )
                .join("\n")}
            </div>
          </section>

          <section>
            <h2>Objections and limitations</h2>
            <ul class="resource-list">
              ${resourcePage.limitations.map((limitation) => `<li>${escapeHTML(limitation)}</li>`).join("\n")}
            </ul>
          </section>${resourcePage.repoExample ? `

          <section>
            <h2>Repository evidence</h2>
            <pre class="usage-snippet"><code>${escapeHTML(resourcePage.repoExample.code)}</code></pre>
            <p>Verified ${resourcePage.repoExample.verifiedOn}${clientQuickstart ? "" : ` by ${maintainerLink}`} against <code>${escapeHTML(resourcePage.repoExample.source)}</code>.</p>
          </section>` : ""}

          <section>
            <h2>FAQ</h2>
            <div class="resource-faq">
              ${faq
                .map(
                  (item) => `
                    <details>
                      <summary>${escapeHTML(item.question)}</summary>
                      <p>${escapeHTML(item.answer)}</p>
                    </details>
                  `,
                )
                .join("\n")}
            </div>
          </section>

          <section>
            <h2>Related resources</h2>
            <div class="resource-related-grid">
              ${relatedPages
                .map(
                  (relatedPage) => `
                    <a class="resource-related" href="${relatedPage.path}">
                      <span>${escapeHTML(relatedPage.category)}</span>
                      <strong>${escapeHTML(relatedPage.title)}</strong>
                    </a>
                  `,
                )
                .join("\n")}
            </div>
          </section>

          <section class="resource-final-cta">
            <h2>${escapeHTML(cta.heading)}</h2>
            <p>${escapeHTML(cta.body)}</p>
            <a class="resource-button" href="${escapeHTML(cta.href)}">${escapeHTML(cta.label)}</a>
          </section>
        </article>
      </main>
${renderPublicFooter()}
    `,
  });
}

/**
 * @returns {string}
 */
function renderHub() {
  const categories = [...new Set(pages.map((resourcePage) => resourcePage.category))];
  const description = "Connect an OpenAI or Anthropic SDK, install an LLM Proxy client, and find guides for model routing, opt-in recovery, and tenant credentials.";
  const collectionJsonLd = {
    "@context": "https://schema.org",
    "@type": "CollectionPage",
    name: "LLM Proxy Resources",
    description,
    url: `${PUBLIC_ORIGIN}/resources/`,
    mainEntity: pages.map((resourcePage) => ({
      "@type": "Article",
      headline: resourcePage.title,
      url: resourcePage.canonical,
    })),
  };
  const breadcrumbJsonLd = {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: [
      { "@type": "ListItem", position: 1, name: "Home", item: `${PUBLIC_ORIGIN}/` },
      { "@type": "ListItem", position: 2, name: "Resources", item: `${PUBLIC_ORIGIN}/resources/` },
    ],
  };

  return htmlDocument({
    title: "LLM Proxy Resources | API and SDK Integration Guides",
    description,
    canonical: `${PUBLIC_ORIGIN}/resources/`,
    ogType: "website",
    bodyClass: "resource-page resource-hub-page",
    jsonLd: [collectionJsonLd, breadcrumbJsonLd],
    body: `
${renderPublicHeader()}
      <main class="resource-shell resource-hub">
        <section class="resource-hero">
          <p class="eyebrow">Integrate once</p>
          <h1>Keep your model options open.</h1>
          <p class="resource-deck">Keep your OpenAI or Anthropic SDK for supported text calls. Use the LLM Proxy clients for native operations, opt-in retries, and request recovery.</p>
          <div class="resource-actions">
            <a class="resource-button" href="${DEVELOPERS_PATH}">OpenAI, Anthropic, and LLM Proxy quickstarts</a>
            <a class="resource-link" href="/#models">Explore supported models</a>
            <a class="resource-link" href="${API_DOCUMENTATION_PATH}">Open API reference</a>
          </div>
        </section>

        <section class="resource-guide" aria-labelledby="resource-integrations-title">
          <header class="section-header compact">
            <div>
              <p class="eyebrow">Integration surfaces</p>
              <h2 id="resource-integrations-title">Start with the interface your stack already speaks.</h2>
            </div>
          </header>
          <div class="resource-guide-grid resource-guide-grid--integrations">
            <a class="resource-guide-card" href="/resources/${OPENAI_PROTOCOL_RESOURCE_SLUG}/">
              <span>OpenAI-compatible API</span>
              <strong>Chat Completions and Responses</strong>
              <p>Connect your existing OpenAI SDK with a base URL, tenant client key, and model ID.</p>
            </a>
            <a class="resource-guide-card" href="/resources/${ANTHROPIC_PROTOCOL_RESOURCE_SLUG}/">
              <span>Anthropic-compatible API</span>
              <strong>Anthropic Messages</strong>
              <p>Configure the Anthropic SDK for Claude and other supported text models.</p>
            </a>
            <a class="resource-guide-card" href="${API_DOCUMENTATION_PATH}#operation-postV2Messages">
              <span>HTTP API</span>
              <strong>Canonical JSON from any language</strong>
              <p>Use POST /v2 directly with one tenant client key.</p>
            </a>
            <a class="resource-guide-card" href="/resources/go-client-v2-only-llm-proxy/">
              <span>Official Go client</span>
              <strong>Typed messages and media</strong>
              <p>Construct validated requests and preserve typed failures.</p>
            </a>
            <a class="resource-guide-card" href="/resources/python-client-v2-only-llm-proxy/">
              <span>Official Python client</span>
              <strong>Small synchronous transport</strong>
              <p>Send canonical messages from scripts and services.</p>
            </a>
            <a class="resource-guide-card" href="/resources/${NODE_SDK_RESOURCE_SLUG}/">
              <span>Node.js source preview</span>
              <strong>JavaScript and TypeScript</strong>
              <p>Build the ESM tarball and call typed operations from your backend.</p>
            </a>
            <a class="resource-guide-card" href="/resources/${SWIFT_SDK_RESOURCE_SLUG}/">
              <span>Swift source preview</span>
              <strong>iOS and Xcode</strong>
              <p>Add the local Swift package and use your app session to make requests.</p>
            </a>
            <a class="resource-guide-card" href="/resources/${KOTLIN_SDK_RESOURCE_SLUG}/">
              <span>Kotlin source preview</span>
              <strong>Android and Gradle</strong>
              <p>Build a local Maven artifact and call your app backend from a coroutine.</p>
            </a>
            <a class="resource-guide-card" href="/resources/installable-llm-proxy-cli/">
              <span>Official CLI</span>
              <strong>Prompt workflows from the shell</strong>
              <p>Pipe text from scripts without a provider SDK.</p>
            </a>
          </div>
        </section>

        <section class="resource-guide" aria-labelledby="resource-audiences-title">
          <header class="section-header compact">
            <div>
              <p class="eyebrow">Choose your path</p>
              <h2 id="resource-audiences-title">Use the guide closest to the way your team ships.</h2>
            </div>
          </header>
          <div class="resource-guide-grid">
            <a class="resource-guide-card" href="/resources/copyable-llm-curl-examples/">
              <span>AI-assisted builders</span>
              <strong>Start from one copyable request</strong>
              <p>Give prototypes and coding agents a durable API boundary.</p>
            </a>
            <a class="resource-guide-card" href="/resources/openai-claude-gemini-one-endpoint/">
              <span>Startups and product teams</span>
              <strong>Compare model fit behind one endpoint</strong>
              <p>Change provider routing without multiplying product integrations.</p>
            </a>
            <a class="resource-guide-card" href="/resources/internal-ai-gateway-for-product-tools/">
              <span>Platform and engineering teams</span>
              <strong>Standardize access across applications</strong>
              <p>Centralize credentials, supported routes, and usage signals.</p>
            </a>
          </div>
        </section>

        <section class="resource-guide resource-guide--cornerstone" aria-labelledby="resource-cornerstone-title">
          <header class="section-header compact">
            <div>
              <p class="eyebrow">Start here</p>
              <h2 id="resource-cornerstone-title">Understand the integrate-once contract.</h2>
            </div>
          </header>
          <a class="resource-cornerstone" href="/resources/multi-provider-llm-proxy/">
            <span>Multi-provider LLM proxy</span>
            <strong>Integrate once through one multi-provider LLM proxy</strong>
            <p>See what stays stable, what changes per route, which clients are available, and where the current support boundary lives.</p>
          </a>
        </section>
        ${categories
          .map((category) => {
            const categoryPages = pages.filter((resourcePage) => resourcePage.category === category);
            return `
              <section class="resource-category">
                <header class="section-header compact">
                  <div>
                    <p class="eyebrow">${escapeHTML(category)}</p>
                    <h2>${escapeHTML(category)} resources</h2>
                  </div>
                </header>
                <div class="resource-card-grid">
                  ${categoryPages
                    .map(
                      (resourcePage) => `
                        <a class="resource-index-card" href="${resourcePage.path}">
                          <span>${escapeHTML(resourcePage.primaryKeyword)}</span>
                          <strong>${escapeHTML(resourcePage.title)}</strong>
                          <p>${escapeHTML(resourcePage.description)}</p>
                        </a>
                      `,
                    )
                    .join("\n")}
                </div>
              </section>
            `;
          })
          .join("\n")}
      </main>
${renderPublicFooter()}
    `,
  });
}

/**
 * @param {{
 *   title: string,
 *   description: string,
 *   canonical: string,
 *   ogType?: string,
 *   bodyClass: string,
 *   body: string,
 *   jsonLd: object[],
 * }} input
 * @returns {string}
 */
function htmlDocument(input) {
  const document = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>${escapeHTML(input.title)}</title>
    <meta name="description" content="${escapeHTML(input.description)}">
    <link rel="canonical" href="${input.canonical}">
    <meta property="og:title" content="${escapeHTML(input.title)}">
    <meta property="og:description" content="${escapeHTML(input.description)}">
    <meta property="og:type" content="${escapeHTML(input.ogType || "article")}">
    <meta property="og:url" content="${input.canonical}">
    <meta name="twitter:card" content="summary">
    <meta name="theme-color" content="#0076c3">
    <link rel="icon" type="image/svg+xml" href="/assets/llm-proxy/img/favicon.svg">
    <link rel="apple-touch-icon" href="/assets/llm-proxy/img/llm-proxy-icon.svg">
${renderPublicShellHeadAssets()}
    <link rel="stylesheet" href="/assets/llm-proxy/styles.css">
    <link rel="stylesheet" href="/assets/llm-proxy/resources.css">
    <script defer src="/assets/llm-proxy/js/googleAnalytics.js"></script>
    ${input.jsonLd.map((schema) => `<script type="application/ld+json">${JSON.stringify(schema)}</script>`).join("\n    ")}
    <script defer src="${LOOPAWARE_PIXEL_URL}"></script>
  </head>
  <body class="${input.bodyClass}">
${input.body}
  </body>
</html>
`;
  const normalizedDocument = document.replace(/[ \t]+$/gm, "");
  assertPublicDocumentShell(normalizedDocument, input.canonical);
  return normalizedDocument;
}

/**
 * @param {ReturnType<typeof page>} resourcePage
 * @returns {ReturnType<typeof page>[]}
 */
function relatedFor(resourcePage) {
  const explicitlyRelatedPages = (resourcePage.relatedSlugs || []).map((relatedSlug) => {
    const explicitlyRelatedPage = pages.find((candidate) => candidate.slug === relatedSlug);
    if (!explicitlyRelatedPage || explicitlyRelatedPage.slug === resourcePage.slug) {
      throw new Error(`seo_resource_related_page_missing: slug=${resourcePage.slug} related_slug=${relatedSlug}`);
    }
    return explicitlyRelatedPage;
  });
  const sameCategory = pages.filter((candidate) => candidate.category === resourcePage.category && candidate.slug !== resourcePage.slug);
  const currentIndex = pages.findIndex((candidate) => candidate.slug === resourcePage.slug);
  const adjacent = [
    pages[(currentIndex + 1) % pages.length],
    pages[(currentIndex + pages.length - 1) % pages.length],
  ].filter((candidate) => candidate.slug !== resourcePage.slug);
  return uniquePages([...explicitlyRelatedPages, ...sameCategory.slice(0, 2), ...adjacent]).slice(0, 4);
}

/**
 * @param {ReturnType<typeof page>[]} resourcePages
 * @returns {ReturnType<typeof page>[]}
 */
function uniquePages(resourcePages) {
  const seen = new Set();
  return resourcePages.filter((resourcePage) => {
    if (seen.has(resourcePage.slug)) {
      return false;
    }
    seen.add(resourcePage.slug);
    return true;
  });
}

/**
 * @param {ReturnType<typeof page>} resourcePage
 * @param {ReturnType<typeof page>} relatedPage
 * @returns {{ question: string, answer: string }[]}
 */
function faqFor(resourcePage, relatedPage) {
  const pageSpecificFAQ = resourcePage.faq || [
    {
      question: `What is the main job of ${resourcePage.primaryKeyword}?`,
      answer: resourcePage.solution,
    },
    {
      question: `Who should read this ${resourcePage.category.toLowerCase()} resource?`,
      answer: resourcePage.audience,
    },
    {
      question: "Does this page claim provider performance or pricing advantages?",
      answer: "No. The supported claim is about LLM Proxy's documented routing, configuration, management, security, usage, and deployment contracts. Provider cost, speed, rankings, and benchmark claims are not made here.",
    },
    {
      question: "Where should setup details come from?",
      answer: `Use the main README and implementation notes for current command, config, and endpoint details. This page summarizes the workflow without replacing ${PRODUCT_NAME} documentation.`,
    },
  ];
  return [
    ...pageSpecificFAQ,
    {
      question: "What should I read next?",
      answer: `A closely related resource is ${relatedPage.title}, which covers ${relatedPage.primaryKeyword}.`,
    },
  ];
}

/**
 * @returns {string}
 */
function latestResourceModifiedDate() {
  return pages.reduce(
    (latestDate, resourcePage) => resourcePage.modifiedDate > latestDate ? resourcePage.modifiedDate : latestDate,
    RESOURCE_DEFAULT_MODIFIED_DATE,
  );
}

/**
 * @returns {string}
 */
function renderSitemap() {
  const urls = [
    { loc: `${PUBLIC_ORIGIN}/`, lastmod: LANDING_MODIFIED_DATE },
    { loc: `${PUBLIC_ORIGIN}/resources/`, lastmod: CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE },
    { loc: `${PUBLIC_ORIGIN}${API_DOCUMENTATION_PATH}`, lastmod: CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE },
    { loc: `${PUBLIC_ORIGIN}${DEVELOPERS_PATH}`, lastmod: CLIENT_PROTOCOL_DISCOVERY_MODIFIED_DATE },
    { loc: `${PUBLIC_ORIGIN}/privacy/`, lastmod: CURRENT_PUBLIC_CONTENT_MODIFIED_DATE },
    { loc: `${PUBLIC_ORIGIN}/terms/`, lastmod: CURRENT_PUBLIC_CONTENT_MODIFIED_DATE },
    ...pages.map((resourcePage) => ({ loc: resourcePage.canonical, lastmod: resourcePage.modifiedDate })),
  ];
  return `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${urls
  .map(
    (url) => `  <url>
    <loc>${url.loc}</loc>
    <lastmod>${url.lastmod}</lastmod>
  </url>`,
  )
  .join("\n")}
</urlset>
`;
}

/**
 * @returns {string}
 */
function renderRobots() {
  return `User-agent: *
Allow: /

Sitemap: ${PUBLIC_ORIGIN}/sitemap.xml
`;
}

/**
 * @returns {string}
 */
function renderReport() {
  const currentResourceModifiedDate = latestResourceModifiedDate();
  const positioningCornerstoneSlugs = new Set([
    "multi-provider-llm-proxy",
    "openai-claude-gemini-one-endpoint",
    "internal-ai-gateway-for-product-tools",
  ]);
  const pageRows = pages
    .map((resourcePage, index) => {
      const recommendation = positioningCornerstoneSlugs.has(resourcePage.slug) ? "Refresh as cornerstone" : "Maintain existing resource";
      return `| ${index + 1} | ${resourcePage.title} | ${resourcePage.audience} | ${resourcePage.problem} | ${resourcePage.primaryKeyword} | ${resourcePage.category} | /resources/${resourcePage.slug}/ | Low | ${recommendation} |`;
    })
    .join("\n");
  const categoryRows = [...new Set(pages.map((resourcePage) => resourcePage.category))]
    .map((category) => `| ${category} | ${pages.filter((resourcePage) => resourcePage.category === category).length} | Distinct workflow and examples within this category. |`)
    .join("\n");
  const publicationBriefRows = pages
    .filter((resourcePage) => resourcePage.publicationBrief)
    .map((resourcePage) => {
      const publicationBrief = resourcePage.publicationBrief;
      const repoExample = resourcePage.repoExample;
      const cta = resourcePage.cta;
      if (!publicationBrief || !repoExample || !cta) {
        throw new Error(`seo_resource_publication_brief_incomplete: slug=${resourcePage.slug}`);
      }
      return `| ${resourcePage.title} | ${publicationBrief.allowedClaims} | ${publicationBrief.forbiddenClaims} | ${publicationBrief.differentiation} | ${repoExample.source}, verified ${repoExample.verifiedOn} | ${cta.label} | ${resourcePage.path} | ${resourcePage.modifiedDate} |`;
    })
    .join("\n");

  return `# LLM Proxy SEO Resource Cluster Report

Generated: ${currentResourceModifiedDate}

## Repo Analysis Report

### Source Files Reviewed

| File | Type | Why reviewed | Key findings | Confidence |
|---|---|---|---|---|
| ${evidence.readme} | Required product docs | Primary product description, REST contract, config, public landing, management UI, clients, deployment, and security wording | LLM Proxy is a lightweight HTTP proxy for text and dictation providers with tenant-secret auth, server-side credentials, a public capability landing page, a TAuth management app at /app/, usage dashboards, provider routing, and strict config loading. | High |
| ${evidence.providerRouting} | Implementation notes | Provider routing, config ownership, management, error contract, and adapter notes | Multi-provider routing, model catalogs, omitted-model behavior, split-origin management, usage storage, and provider-key security are implemented contracts. | High |
| ${evidence.dictation} | Implementation notes | Dictation endpoint contract | /dictate accepts multipart audio with key auth and returns JSON text; dictation routing is implemented for supported providers in the current README. | High |
| ${evidence.campaign} | Marketing copy | Existing audience and claim framing | Existing public claims emphasize server-side provider keys, multi-provider routing, dictation, usage dashboards, API-served config, and careful encrypted-at-rest wording. | Medium |

### Product Summary

- Product name: LLM Proxy
- Product category: Multi-provider LLM integration layer with direct HTTP, official clients, a public capability catalog, and a self-service management app.
- One-sentence description: LLM Proxy lets applications integrate once through one authenticated messages contract, then select supported providers and models while the proxy owns upstream credentials and provider-specific APIs.
- Primary users: AI-assisted builders, startups and product teams, institutional platform and engineering teams, and internal-tool developers.
- Secondary users: Managed end users who sign in, receive a client key, save provider keys, copy request examples, and inspect usage.
- Primary job-to-be-done: Keep one durable application integration while provider and model choice changes behind a validated routing boundary.
- Installation or usage model: The Go backend reads config.yml and its sibling providers.yml. The static site publishes landing and authenticated pages. Clients call GET /, POST /, POST /v2, or POST /dictate with Authorization: Bearer <tenant key>.
- Current maturity: Implemented repo contract with Go/Python/frontend validation and documented release/deploy workflows.

### Product Capabilities

| Capability | Description | Evidence source | Confidence | Current / roadmap / unclear | Safe for page copy? |
|---|---|---|---|---|---|
| Multi-provider text routing | Routes OpenAI Responses, Meta Muse Spark and other OpenAI-compatible providers, Anthropic Messages, Gemini Interactions, and Grok/xAI text. | README provider matrix, provider routing notes | High | Current | Yes |
| Dictation endpoint | Routes multipart audio through /dictate for supported dictation providers. | README dictation section, dictation plan | High | Current | Yes |
| Tenant-secret auth | Public proxy endpoints require Authorization: Bearer <tenant key>. | README REST and security sections | High | Current | Yes |
| Server-side provider credentials | Public requests must not send upstream provider keys; credentials stay server-side. | README security, provider routing notes | High | Current | Yes |
| TAuth management UI | Static noindex Pages app at /app/ with authenticated profile, provider key, generated secret, settings, usage, and admin views. | README management UI section | High | Current | Yes |
| Encrypted-at-rest managed provider keys | AES-GCM storage with base64 32-byte key and honest non-zero-knowledge wording. | README management UI section | High | Current | Yes, with caution wording |
| Usage dashboard | Selectable all-time, 30-day, 7-day, and 1-day usage summaries by request, token, provider, model, status, and time bucket. | README management UI section | High | Current | Yes |
| API-served runtime config | Browser config comes from backend /config-ui.yaml, not a static Pages config artifact. | README hosted split-origin section | High | Current | Yes |
| Bundled v2-only clients | Go package, Go CLI, and Python package send canonical /v2 messages for text. | README clients section | High | Current | Yes |
| Public-page telemetry | Public static pages load Google Analytics and LoopAware page-view scripts. | site/index.html, resource generator | High | Current | Yes, with privacy caveat |
| Upstream capacity | server.upstream_capacity bounds active and admitted requests by origin, tenant, account, and work class. | README REST contract and config section | High | Current | Yes |

### Non-Capabilities, Limits, and Cautions

| Item | Why it matters | Evidence | Copywriting rule |
|---|---|---|---|
| No zero-knowledge guarantee | Backend decrypts provider keys to call upstream providers. | README management UI | Say encrypted at rest for storage/backups/dumps, not user-only decryption. |
| Not every upstream feature is exposed | Provider adapters define current capabilities. | README provider and dictation matrices | Do not claim universal provider feature parity. |
| Meta support is text-only | Muse Spark 1.1 and 1.2 use the shared Chat Completions adapter. | README provider-specific details | Do not imply Meta dictation, web search, tools, multimodal inputs, or Responses fallback. |
| Web search limited to configured OpenAI models | Other providers are marked unsupported. | README provider-specific details | Do not imply search across all providers. |
| Third-party static-page telemetry | Public static pages load Google Analytics and LoopAware scripts. | site/index.html, resource generator | Do not claim collection, retention, consent, or opt-out behavior without approved legal or provider documentation. |
| Live provider tests can spend money | Live smoke tests are not part of CI. | README local automation | Do not present live tests as routine CI. |
| Management requires TAuth/database config | Self-service UI needs several hosted values. | README management UI and split-origin setup | Do not imply zero-config hosted management. |

### Safe Claims

- LLM Proxy exposes GET /, POST /, POST /v2, and POST /dictate behind tenant-secret authentication.
- Direct HTTP, the official Go package, the official Python package, and the installable CLI converge on canonical POST /v2 messages for text.
- Provider and model selection can change the supported route without replacing the application's canonical messages integration.
- It routes text to OpenAI, both Meta Muse Spark models, and other supported providers as documented in the provider matrix.
- It routes dictation through /dictate for OpenAI, SiliconFlow, Z.AI, and Grok/xAI as documented.
- It keeps upstream provider API keys server-side and rejects provider-key-like fields on public proxy requests.
- Its authenticated dashboard manages tenants, reusable provider connections, explicit model defaults, and tenant API keys.
- Managed provider keys are encrypted at rest with AES-GCM; this protects storage/backups/dumps and is not a zero-knowledge guarantee.
- Browser runtime config is served by the backend /config-ui.yaml endpoint.

### Unsupported Claims Excluded

- Customer logos, testimonials, case studies, revenue impact, benchmark results, search volume, pricing savings, provider-longevity promises, model-onboarding targets, uptime guarantees, compliance certifications, or named competitor comparisons.

## Positioning Opportunity Decisions

| Opportunity | Decision | Reason | Public path |
|---|---|---|---|
| Integrate once across supported models | Refresh one evidence-backed cornerstone | It is the primary product job and can own the shared contract, clients, route choice, limits, and proof without an audience swap. | /resources/multi-provider-llm-proxy/ |
| AI-assisted builder page | Serve through the hub and copyable-request guide | A standalone audience page would substantially repeat the HTTP/client quick start. The existing guide provides the concrete request this audience needs. | /resources/copyable-llm-curl-examples/ |
| Startup-specific LLM proxy page | Serve through the hub and native-provider comparison | A standalone startup page would repeat provider comparison and model-selection content. The existing comparison is a distinct product-team job. | /resources/openai-claude-gemini-one-endpoint/ |
| Institutional engineering page | Refresh the existing internal-gateway resource | This audience has a distinct ownership, credential, routing-default, usage, and operating-boundary job. | /resources/internal-ai-gateway-for-product-tools/ |

## Use-Case Opportunity List

| Priority | Page idea | Audience | Problem | Primary keyword candidate | Category | Public URL | Doorway risk | Recommendation |
|---:|---|---|---|---|---|---|---|---|
${pageRows}

## Category Mix

| Category | Page count | Doorway safety note |
|---|---:|---|
${categoryRows}

## Page-Specific Publication Briefs

| Page | Allowed claims | Forbidden claims | Differentiation | Repository evidence | CTA | Canonical path | Significant update |
|---|---|---|---|---|---|---|---|
${publicationBriefRows}

## Site Integration And Discoverability

- The main page links to integration guides, audience resources, /docs/, the generated model matrix, and /resources/ through crawlable anchors; the shared MPR header owns authenticated entry to /app/.
- The homepage, Resources, API reference, and repository README link to /developers/. The developer hub links to all five client guides and shows the OpenAI SDK setup, Anthropic SDK setup, and opt-in LLM Proxy SDK recovery.
- The Resources page links to the two client protocol guides, HTTP, Go, Python, Node.js, Swift, Kotlin, and CLI guides. The protocol guides link to the corresponding quickstart and upstream API references. The language guides link to their install steps or app backend setup.
- Each resource page carries author attribution and links to related resources. The API reference provides the canonical OpenAPI schema in HTML and as a download.
- sitemap.xml lists /, /docs/, /developers/, /resources/, /privacy/, /terms/, and all ${pages.length} resource URLs with the same trailing-slash canonical form used in internal links.
- robots.txt allows crawling and references the sitemap.

## Developer Promotion And Search Verification

- Use the established Go and Python guide URLs for tagged installs. The Node.js guide walks through building and installing the source-preview tarball. Use /developers/#openai-client for developers who already use the OpenAI Python or JavaScript SDK.
- Use the Swift and Kotlin guide URLs for source previews. The Swift guide covers the Xcode package product and async session token. The Kotlin guide covers the Gradle AAR, local Maven setup, and coroutine cancellation. Both guide readers through the authenticated application backend.
- After the Pages deployment, verify the affected sitemap URLs return HTTP 200 directly and match their canonical and Open Graph URLs. Confirm the repository-derived sitemap dates describe the published content and that robots.txt advertises sitemap.xml.
- In the dedicated llm-proxy.mprlab.com Search Console property, submit https://llm-proxy.mprlab.com/sitemap.xml and run URL Inspection for /developers/ and the Node.js, Swift, and Kotlin guides. Request indexing for eligible URLs after the live test. Use the indexed status and search impressions by URL to follow discovery.

## Evaluation Report

Independent quality and risk evaluation of the original resource cluster: 2026-12-03

| Category | Score | Notes |
|---|---:|---|
| Repo grounding | 5 | API, client, routing, credential, capability, usage, and lifecycle claims trace to README and implementation contracts. |
| Use-case specificity | 4 | Builder, product-team, and institutional paths have distinct problems, workflows, examples, and CTAs. |
| Doorway-page safety | 5 | Audience-swapped pages were rejected; existing concrete guides serve each path. |
| SEO metadata quality | 4 | Unique titles, descriptions, canonicals, Open Graph, Twitter metadata, and appropriate schema are present. |
| Keyword naturalness | 5 | Integrate-once and provider terms read as product language rather than keyword insertion. |
| Factual integrity | 5 | Current capabilities are repository-supported, route-specific limits are disclosed, and no unapproved SLA or proof claim is current copy. |
| Conversion clarity | 5 | Landing, hub, and cornerstone pages lead to integration selection, model comparison, or authentication guidance. |
| Duplicate-content risk | 4 | Shared structure remains, but cornerstone workflows, evidence, examples, limitations, FAQ, and CTAs differ materially. |
| Site integration and discoverability | 5 | Landing, hub, headers, related links, breadcrumbs, categories, sitemap, and robots form complete crawlable paths. |
| Google indexing readiness | 4 | Canonicals, sitemap URLs, lastmod, schema dates, verification dates, and robots align; post-deploy Search Console validation remains. |
| Subagent handoff quality | 5 | The report preserves source analysis, excluded claims, opportunity decisions, publication briefs, differentiation, dates, and canonical paths. |

Highest-risk copy was qualified to supported text routes so the promoted POST /v2 clients cannot be read as covering dictation-only models. Future SLA publication language was also reduced to the exact current-contract boundary.

Final decision: Pass. All binding thresholds are met, including factual integrity at 5.

### Developer Client Guides

The December 4 independent review checked the original Swift and Kotlin installation steps against the v1.12.28 source, verified each guide's links and dates, and confirmed that the Xcode and Gradle workflows support distinct guides. The review added direct links to the tagged source and separated maintainer attribution from verification dates. Use the post-deployment steps above to verify indexing.

The v1.12.28 Swift package rejected the \`string_list\` control kind in both typed catalog operations. The Swift guide and developer hub now use a pinned source revision. A Swift 6.4.2 consumer decoded the \`stop_sequences\` control through \`getPublicCapabilities\` and \`listClientModels\` against a local HTTP fixture. [Swift preview source](${SWIFT_PREVIEW_SOURCE.href})

| Category | Predeployment score out of 5 |
|---|---:|
| Repository grounding | 5 |
| Use-case specificity | 5 |
| Doorway-page safety | 5 |
| Metadata quality | 4 |
| Keyword naturalness | 4 |
| Factual integrity | 5 |
| Conversion clarity | 4 |
| Duplicate-content safety | 4 |
| Site integration and discoverability | 5 |
| Indexing readiness | 4 |
| Review handoff | 5 |
`;
}

/**
 * @returns {Promise<{ path: string, fields: string[] }>}
 */
async function readCanonicalV2Contract() {
  const rawDocument = load(await readFile("docs/openapi.yaml", "utf8"));
  const document = openAPIObject(rawDocument, "document");
  const paths = openAPIObject(document.paths, "paths");
  for (const [path, rawPathItem] of Object.entries(paths)) {
    const pathItem = openAPIObject(rawPathItem, `paths.${path}`);
    for (const rawOperation of Object.values(pathItem)) {
      if (typeof rawOperation !== "object" || rawOperation === null || Array.isArray(rawOperation)) {
        continue;
      }
      const operation = openAPIObject(rawOperation, `operation ${path}`);
      if (operation.operationId !== "postV2Messages") {
        continue;
      }
      const requestBody = resolveOpenAPIReference(document, openAPIObject(operation.requestBody, "postV2Messages.requestBody"));
      const content = openAPIObject(requestBody.content, "postV2Messages.requestBody.content");
      const jsonMedia = openAPIObject(content["application/json"], "postV2Messages application/json");
      const schema = resolveOpenAPIReference(document, openAPIObject(jsonMedia.schema, "postV2Messages schema"));
      const properties = openAPIObject(schema.properties, "postV2Messages properties");
      const fields = Object.keys(properties);
      if (!fields.includes("reasoning_effort")) {
        throw new Error("seo_resource_openapi_reasoning_effort_missing");
      }
      return { path, fields };
    }
  }
  throw new Error("seo_resource_openapi_v2_operation_missing");
}

/**
 * @param {Record<string, unknown>} document
 * @param {Record<string, unknown>} value
 * @returns {Record<string, unknown>}
 */
function resolveOpenAPIReference(document, value) {
  const reference = value.$ref;
  if (reference === undefined) {
    return value;
  }
  if (typeof reference !== "string" || !reference.startsWith("#/")) {
    throw new Error(`seo_resource_openapi_reference_invalid: ${String(reference)}`);
  }
  /** @type {unknown} */
  let resolved = document;
  for (const encodedSegment of reference.slice(2).split("/")) {
    const segment = encodedSegment.replaceAll("~1", "/").replaceAll("~0", "~");
    resolved = openAPIObject(resolved, `reference ${reference}`)[segment];
  }
  return openAPIObject(resolved, `reference ${reference}`);
}

/**
 * @param {unknown} value
 * @param {string} context
 * @returns {Record<string, unknown>}
 */
function openAPIObject(value, context) {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error(`seo_resource_openapi_object_required: ${context}`);
  }
  return /** @type {Record<string, unknown>} */ (value);
}

/**
 * @param {string} value
 * @returns {string}
 */
function escapeHTML(value) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

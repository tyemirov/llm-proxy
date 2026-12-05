// @ts-check

import { PROVIDER_RESOURCE_LABELS } from "../constants.js?v=20261202reflow";

const PUBLIC_CATALOG_TIMEOUT_MS = 10_000;

/** @typedef {{ok: false, status: number} | {ok: true, status: number, catalog: unknown}} PublicCatalogResponse */

/** @param {string} url @returns {Promise<PublicCatalogResponse>} */
export async function fetchPublicCapabilityCatalog(url) {
  const response = await fetch(url, {
    method: "GET",
    credentials: "omit",
    redirect: "error",
    signal: AbortSignal.timeout(PUBLIC_CATALOG_TIMEOUT_MS),
  });
  if (!response.ok) return { ok: false, status: response.status };

  const catalog = await response.json();
  parseCapabilityCatalog(catalog);
  return { ok: true, status: response.status, catalog };
}

export const capabilityDefinitions = Object.freeze([
  { identifier: "typed_decision", label: "Typed decisions", routeLabel: "Decisions", className: "capability-badge--info" },
  { identifier: "video_lipsync", label: "Video lip sync", routeLabel: "Video lip sync", className: "capability-badge--info" },
  { identifier: "video_translation", label: "Video translation", routeLabel: "Video translation", className: "capability-badge--info" },
  { identifier: "avatar_creation", label: "Avatar creation", routeLabel: "Avatar creation", className: "capability-badge--info" },
  { identifier: "avatar_video_generation", label: "Avatar video generation", routeLabel: "Avatar video generation", className: "capability-badge--info" },

  { identifier: "text", label: "Text generation", routeLabel: "Text", className: "capability-badge--primary" },
  { identifier: "image_generation", label: "Image generation", routeLabel: "Generate images", className: "capability-badge--info" },
  { identifier: "image_editing", label: "Image editing", routeLabel: "Edit images", className: "capability-badge--info" },
  { identifier: "dictation", label: "Dictation", routeLabel: "Dictation", className: "capability-badge--info" },
  { identifier: "video_generation", label: "Video generation", routeLabel: "Video", className: "capability-badge--info" },
  { identifier: "audio_transcription", label: "Audio transcription", routeLabel: "Transcription", className: "capability-badge--info" },
  { identifier: "audio_diarization", label: "Audio diarization", routeLabel: "Diarization", className: "capability-badge--info" },
  { identifier: "pronunciation_dictionary_creation", label: "Pronunciation dictionary", routeLabel: "Dictionary", className: "capability-badge--info" },
  { identifier: "audio_alignment", label: "Audio alignment", routeLabel: "Alignment", className: "capability-badge--info" },
  { identifier: "subtitle_creation", label: "Subtitle creation", routeLabel: "Subtitles", className: "capability-badge--info" },
  { identifier: "speech_conversion", label: "Voice conversion", routeLabel: "Voice conversion", className: "capability-badge--info" },
  { identifier: "speech_generation", label: "Speech generation", routeLabel: "Speech", className: "capability-badge--info" },
  { identifier: "voice_extraction", label: "Voice extraction", routeLabel: "Voice", className: "capability-badge--info" },
  { identifier: "image_input", label: "Image input", routeLabel: "Image input", className: "capability-badge--info" },
  { identifier: "audio_input", label: "Audio message input", routeLabel: "Audio", className: "capability-badge--info" },
  { identifier: "caller_tools", label: "Caller tools", routeLabel: "Tools", className: "capability-badge--success" },
  { identifier: "structured_output", label: "Structured JSON", routeLabel: "JSON Schema", className: "capability-badge--success" },
  { identifier: "web_search", label: "Web search", routeLabel: "Web search", className: "capability-badge--success" },
  { identifier: "reasoning", label: "Reasoning", routeLabel: "Reasoning", className: "capability-badge--success" },
]);
export const capabilityDefinitionsByIdentifier = new Map(
  capabilityDefinitions.map((definition) => [definition.identifier, definition]),
);
const modelOperationIdentifiers = new Set([
  "typed_decision",
  "video_lipsync", "video_translation", "avatar_creation", "avatar_video_generation",
  "text", "dictation", "image_generation", "image_editing", "video_generation", "audio_transcription", "audio_diarization",
  "pronunciation_dictionary_creation", "audio_alignment", "subtitle_creation", "speech_generation", "speech_conversion", "voice_extraction",
]);
const providerCredentialKinds = new Set(["api_key", "deployment"]);
const providerResourceKinds = new Set(Object.keys(PROVIDER_RESOURCE_LABELS));
const capabilityDomainIdentifiers = new Set(["text", "transcription", "speech", "image", "video", "decision"]);
const executionLifecycleIdentifiers = new Set(["synchronous_completion", "pollable_resource", "asynchronous_job"]);
export const weightAccessDefinitions = Object.freeze([
  { identifier: "proprietary", label: "Proprietary" },
  { identifier: "open_weights", label: "Open weights" },
]);
const weightAccessDefinitionsByIdentifier = new Map(
  weightAccessDefinitions.map((definition) => [definition.identifier, definition]),
);

/** @typedef {{id: string, input_artifacts: string[], output_artifacts: string[]}} PublicModelOperation */
/** @typedef {{identifier: string, label: string, credential_kinds: string[], resources: string[], services: PublicProviderService[]}} PublicProviderCapability */
/** @typedef {{identifier: string, label: string, model_count: number}} PublicModelPublisher */
/** @typedef {{identifier: string, publisher: string, label: string, weight_access: string}} PublicModelFamily */
/**
 * @typedef {{
 *   identifier: string,
 *   publisher: string,
 *   family: string,
 *   version: string,
 *   operations: string[],
 *   media_inputs: string[],
 *   capabilities: string[],
 *   domains: string[],
 *   provider_offerings: string[],
 * }} PublicExactModelCapability
 */
/**
 * @typedef {{
 *   identifier: string,
 *   provider: string,
 *   model: string,
 *   capabilities: string[],
 *   domains: string[],
 *   wire_contract: string,
 *   execution_lifecycle: string,
 *   media_execution_lifecycle: string,
 *   output_token_limit: number,
 *   reasoning_efforts: string[],
 *   controls: PublicCatalogControl[],
 *   limits: PublicCatalogLimit[],
 *   media_limits: PublicCatalogMediaLimit[],
 *   image_mime_types?: string[],
 * }} PublicProviderOffering
 */
/** @typedef {{automatic: boolean, dimension_multiple: number, maximum_edge: number, minimum_pixels: number, maximum_pixels: number, maximum_aspect_ratio: number}} PublicImageSizeConstraints */
/** @typedef {{id: string, kind: string, values: string[], minimum: number | null, maximum: number | null, account_dependent: boolean, image_size?: PublicImageSizeConstraints}} PublicCatalogControl */
/** @typedef {{id: string, value: number | null, unit: string, account_dependent: boolean}} PublicCatalogLimit */
/** @typedef {{id: string, media_type: string, transport: string, status: string, value: number | null, unit: string, scope: string, source: string, last_verified: string}} PublicCatalogMediaLimit */
/** @typedef {{input_tokens: {minimum:string,maximum_exclusive:string,unresolved_reason:string},cache_class:string,service_tier:string,region:string,effective_from:string,effective_until:string,resolution: string, generated_audio: string, input_media: string, output_media: string, duration: string, quantity: string, quality: string, mode: string, api_version: string, avatar_type: string, billing_mode: string, billing_outcome: string}} PublicPriceConditions */
/** @typedef {{component: string, currency: string, rate: string, unit: string, conditions: PublicPriceConditions}} PublicPriceRate */
/** @typedef {{currency: string, amount: string, unit: string}} PublicMinimumCharge */
/** @typedef {{provider: string, model: string, operation: string, available: boolean, rates: PublicPriceRate[], minimum_charge: PublicMinimumCharge | null, source: string, last_verified: string, unavailable_reason: string}} PublicPriceDescriptor */
/**
 * @typedef {{
 *   providers: number,
 *   model_publishers: number,
 *   model_families: number,
 *   exact_models: number,
 *   provider_offerings: number,
 * }} PublicCapabilityCounts
 */
/**
 * @typedef {{
 *   revision: string,
 *   operations: PublicModelOperation[],
 *   providers: PublicProviderCapability[],
 *   publishers: PublicModelPublisher[],
 *   families: PublicModelFamily[],
 *   models: PublicExactModelCapability[],
 *   offerings: PublicProviderOffering[],
 *   prices: PublicPriceDescriptor[],
 *   counts: PublicCapabilityCounts,
 *   max_prompt_bytes: number,
 *   max_input_audio_bytes: number,
 *   max_request_timeout_seconds: number,
 * }} PublicCapabilityCatalog
 */

/**
 * @typedef {{identifier: string, label: string, routeLabel: string, className: string}} CapabilityDefinition
 */

/**
 * @param {unknown} rawCatalog
 * @returns {PublicCapabilityCatalog}
 */
export function parseCapabilityCatalog(rawCatalog) {
  const catalog = requiredRecord(rawCatalog, "catalog");
  requireExactKeys(catalog, [
    "revision",
    "operations",
    "providers",
    "publishers",
    "families",
    "models",
    "offerings",
    "prices",
    "counts",
    "max_prompt_bytes",
    "max_input_audio_bytes",
    "max_request_timeout_seconds",
  ], "catalog");

  const operations = requiredNonemptyArray(catalog.operations, "catalog.operations").map((rawOperation, operationIndex) => {
    const field = `catalog.operations[${operationIndex}]`;
    const operation = requiredRecord(rawOperation, field);
    requireExactKeys(operation, ["id", "input_artifacts", "output_artifacts"], field);
    const identifier = requiredString(operation.id, `${field}.id`);
    if (!modelOperationIdentifiers.has(identifier)) {
      throw new Error(`public_capabilities_invalid: ${field}.id value=${identifier}`);
    }
    return {
      id: identifier,
      input_artifacts: parseArtifactKinds(operation.input_artifacts, `${field}.input_artifacts`),
      output_artifacts: parseArtifactKinds(operation.output_artifacts, `${field}.output_artifacts`),
    };
  });

  const providers = requiredNonemptyArray(catalog.providers, "catalog.providers").map((rawProvider, providerIndex) => {
    const field = `catalog.providers[${providerIndex}]`;
    const provider = requiredRecord(rawProvider, field);
    requireExactKeys(provider, ["identifier", "label", "credential_kinds", "resources", "services"], field);
    const resources = requiredStringArray(provider.resources, `${field}.resources`);
    if (new Set(resources).size !== resources.length || resources.some((kind) => !providerResourceKinds.has(kind))) {
      throw new Error(`public_capabilities_invalid: ${field}.resources`);
    }
    const credentialKinds = requiredNonemptyStringArray(provider.credential_kinds, `${field}.credential_kinds`);
    if (credentialKinds.length !== 1 || !providerCredentialKinds.has(credentialKinds[0])) {
      throw new Error(`public_capabilities_invalid: ${field}.credential_kinds`);
    }
    return {
      identifier: requiredString(provider.identifier, `${field}.identifier`),
      label: requiredString(provider.label, `${field}.label`),
      credential_kinds: credentialKinds,
      resources,
      services: requiredArray(provider.services, `${field}.services`).map((service,index)=>parseProviderService(service, `${field}.services[${index}]`)),
    };
  });

  const publishers = requiredNonemptyArray(catalog.publishers, "catalog.publishers").map((rawPublisher, publisherIndex) => {
    const field = `catalog.publishers[${publisherIndex}]`;
    const publisher = requiredRecord(rawPublisher, field);
    requireExactKeys(publisher, ["identifier", "label", "model_count"], field);
    return {
      identifier: requiredString(publisher.identifier, `${field}.identifier`),
      label: requiredString(publisher.label, `${field}.label`),
      model_count: requiredPositiveInteger(publisher.model_count, `${field}.model_count`),
    };
  });

  const families = requiredNonemptyArray(catalog.families, "catalog.families").map((rawFamily, familyIndex) => {
    const field = `catalog.families[${familyIndex}]`;
    const family = requiredRecord(rawFamily, field);
    requireExactKeys(family, ["identifier", "publisher", "label", "weight_access"], field);
    const weightAccess = requiredString(family.weight_access, `${field}.weight_access`);
    if (!weightAccessDefinitionsByIdentifier.has(weightAccess)) {
      throw new Error(`public_capabilities_invalid: ${field}.weight_access value=${weightAccess}`);
    }
    return {
      identifier: requiredString(family.identifier, `${field}.identifier`),
      publisher: requiredString(family.publisher, `${field}.publisher`),
      label: requiredString(family.label, `${field}.label`),
      weight_access: weightAccess,
    };
  });

  const models = requiredNonemptyArray(catalog.models, "catalog.models").map((rawModel, modelIndex) => {
    const field = `catalog.models[${modelIndex}]`;
    const model = requiredRecord(rawModel, field);
    requireExactKeys(model, [
      "identifier", "publisher", "family", "version", "operations", "media_inputs", "capabilities", "domains", "provider_offerings",
    ], field);
    const operations = requiredNonemptyStringArray(model.operations, `${field}.operations`);
    for (const operation of operations) {
      if (!modelOperationIdentifiers.has(operation)) {
        throw new Error(`public_capabilities_invalid: ${field}.operations value=${operation}`);
      }
    }
    const mediaInputs = requiredStringArray(model.media_inputs, `${field}.media_inputs`);
    for (const mediaInput of mediaInputs) {
      if (mediaInput !== "image" && mediaInput !== "audio") {
        throw new Error(`public_capabilities_invalid: ${field}.media_inputs value=${mediaInput}`);
      }
    }
    return {
      identifier: requiredString(model.identifier, `${field}.identifier`),
      publisher: requiredString(model.publisher, `${field}.publisher`),
      family: requiredString(model.family, `${field}.family`),
      version: requiredString(model.version, `${field}.version`),
      operations,
      media_inputs: mediaInputs,
      capabilities: parseCapabilities(model.capabilities, `${field}.capabilities`),
      domains: parseCapabilityDomains(model.domains, `${field}.domains`),
      provider_offerings: requiredNonemptyStringArray(model.provider_offerings, `${field}.provider_offerings`),
    };
  });

  const offerings = requiredNonemptyArray(catalog.offerings, "catalog.offerings").map((rawOffering, offeringIndex) => {
    const field = `catalog.offerings[${offeringIndex}]`;
    const offering = requiredRecord(rawOffering, field);
    const capabilities = parseCapabilities(offering.capabilities, `${field}.capabilities`);
    const hasMedia = capabilities.includes("image_input") || capabilities.includes("audio_input");
    const offeringKeys = [
      "identifier", "provider", "model", "capabilities", "domains", "wire_contract", "execution_lifecycle",
      "output_token_limit", "reasoning_efforts", "controls", "limits", "media_limits",
    ];
    if (hasMedia) {
      offeringKeys.push("media_execution_lifecycle");
    }
    if (Object.hasOwn(offering, "image_mime_types")) { offeringKeys.push("image_mime_types"); }
    requireExactKeys(offering, offeringKeys, field);
    if (Object.hasOwn(offering, "image_mime_types")) {
      const formats = requiredStringArray(offering.image_mime_types, `${field}.image_mime_types`);
      if (!capabilities.includes("image_input") || formats.length === 0 || new Set(formats).size !== formats.length
          || formats.some((format) => !["image/jpeg", "image/png", "image/webp"].includes(format))) {
        throw new Error(`public_capabilities_invalid: ${field}.image_mime_types`);
      }
    }

    return {
      identifier: requiredString(offering.identifier, `${field}.identifier`),
      provider: requiredString(offering.provider, `${field}.provider`),
      model: requiredString(offering.model, `${field}.model`),
      capabilities,
      domains: parseCapabilityDomains(offering.domains, `${field}.domains`),
      ...(Object.hasOwn(offering, "image_mime_types") ? {image_mime_types: requiredStringArray(offering.image_mime_types, `${field}.image_mime_types`)} : {}),
      wire_contract: requiredString(offering.wire_contract, `${field}.wire_contract`, true),
      execution_lifecycle: requiredExecutionLifecycle(offering.execution_lifecycle, `${field}.execution_lifecycle`),
      media_execution_lifecycle: hasMedia ? requiredExecutionLifecycle(offering.media_execution_lifecycle, `${field}.media_execution_lifecycle`) : "",
      output_token_limit: requiredNonnegativeInteger(offering.output_token_limit, `${field}.output_token_limit`),
      reasoning_efforts: requiredStringArray(offering.reasoning_efforts, `${field}.reasoning_efforts`),
      controls: requiredArray(offering.controls, `${field}.controls`).map((control, controlIndex) => parseCatalogControl(control, `${field}.controls[${controlIndex}]`)),
      limits: requiredArray(offering.limits, `${field}.limits`).map((limit, limitIndex) => parseCatalogLimit(limit, `${field}.limits[${limitIndex}]`)),
      media_limits: requiredArray(offering.media_limits, `${field}.media_limits`).map((limit, limitIndex) => parseCatalogMediaLimit(limit, `${field}.media_limits[${limitIndex}]`)),
    };
  });

  const prices = requiredNonemptyArray(catalog.prices, "catalog.prices").map((price, priceIndex) => (
    parsePriceDescriptor(price, `catalog.prices[${priceIndex}]`)
  ));

  const countsRecord = requiredRecord(catalog.counts, "catalog.counts");
  requireExactKeys(countsRecord, [
    "providers", "model_publishers", "model_families", "exact_models", "provider_offerings",
  ], "catalog.counts");
  const counts = {
    providers: requiredPositiveInteger(countsRecord.providers, "catalog.counts.providers"),
    model_publishers: requiredPositiveInteger(countsRecord.model_publishers, "catalog.counts.model_publishers"),
    model_families: requiredPositiveInteger(countsRecord.model_families, "catalog.counts.model_families"),
    exact_models: requiredPositiveInteger(countsRecord.exact_models, "catalog.counts.exact_models"),
    provider_offerings: requiredPositiveInteger(countsRecord.provider_offerings, "catalog.counts.provider_offerings"),
  };

  const providersByIdentifier = uniqueByIdentifier(providers, "catalog.providers");
  const operationsByIdentifier = uniqueByIdentifier(operations.map((operation) => ({ identifier: operation.id })), "catalog.operations");
  const publishersByIdentifier = uniqueByIdentifier(publishers, "catalog.publishers");
  const familiesByIdentifier = uniqueByIdentifier(families, "catalog.families");
  const modelsByIdentifier = uniqueByIdentifier(models, "catalog.models");
  const offeringsByIdentifier = uniqueByIdentifier(offerings, "catalog.offerings");
  for (const family of families) {
    requireReference(publishersByIdentifier, family.publisher, `family=${family.identifier} publisher`);
  }
  const actualModelCounts = new Map(publishers.map((publisher) => [publisher.identifier, 0]));
  const referencedOfferings = new Set();
  for (const model of models) {
    requireReference(publishersByIdentifier, model.publisher, `model=${model.identifier} publisher`);
    const family = requireReference(familiesByIdentifier, model.family, `model=${model.identifier} family`);
    if (family.publisher !== model.publisher) {
      throw new Error(`public_capabilities_invalid: model=${model.identifier} family_publisher_mismatch`);
    }
    actualModelCounts.set(model.publisher, (actualModelCounts.get(model.publisher) ?? 0) + 1);
    for (const operation of model.operations) {
      requireReference(operationsByIdentifier, operation, `model=${model.identifier} operation`);
    }
    for (const offeringIdentifier of model.provider_offerings) {
      const offering = requireReference(offeringsByIdentifier, offeringIdentifier, `model=${model.identifier} offering`);
      if (offering.model !== model.identifier || referencedOfferings.has(offeringIdentifier)) {
        throw new Error(`public_capabilities_invalid: model=${model.identifier} offering=${offeringIdentifier}`);
      }
      referencedOfferings.add(offeringIdentifier);
    }
  }
  for (const publisher of publishers) {
    if (publisher.model_count !== actualModelCounts.get(publisher.identifier)) {
      throw new Error(`public_capabilities_invalid: publisher=${publisher.identifier} model_count=${publisher.model_count}`);
    }
  }
  for (const offering of offerings) {
    requireReference(providersByIdentifier, offering.provider, `offering=${offering.identifier} provider`);
    requireReference(modelsByIdentifier, offering.model, `offering=${offering.identifier} model`);
    if (offering.identifier !== `${offering.provider}:${offering.model}` || !referencedOfferings.has(offering.identifier)) {
      throw new Error(`public_capabilities_invalid: offering=${offering.identifier} route_identity`);
    }
  }
  const priceIdentifiers = new Set();
  for (const price of prices) {
    requireReference(providersByIdentifier, price.provider, `price provider`);
    requireReference(modelsByIdentifier, price.model, `price model`);
    requireReference(operationsByIdentifier, price.operation, `price operation`);
    const priceIdentifier = `${price.provider}:${price.model}:${price.operation}`;
    if (priceIdentifiers.has(priceIdentifier) || !offeringsByIdentifier.has(`${price.provider}:${price.model}`)) {
      throw new Error(`public_capabilities_invalid: price=${priceIdentifier}`);
    }
    priceIdentifiers.add(priceIdentifier);
  }
  requireCount(counts.providers, providers.length, "catalog.counts.providers");
  requireCount(counts.model_publishers, publishers.length, "catalog.counts.model_publishers");
  requireCount(counts.model_families, families.length, "catalog.counts.model_families");
  requireCount(counts.exact_models, models.length, "catalog.counts.exact_models");
  requireCount(counts.provider_offerings, offerings.length, "catalog.counts.provider_offerings");

  return {
    revision: requiredString(catalog.revision, "catalog.revision"),
    operations,
    providers,
    publishers,
    families,
    models,
    offerings,
    prices,
    counts,
    max_prompt_bytes: requiredPositiveInteger(catalog.max_prompt_bytes, "catalog.max_prompt_bytes"),
    max_input_audio_bytes: requiredPositiveInteger(catalog.max_input_audio_bytes, "catalog.max_input_audio_bytes"),
    max_request_timeout_seconds: requiredPositiveInteger(
      catalog.max_request_timeout_seconds,
      "catalog.max_request_timeout_seconds",
    ),
  };
}

/**
 * @param {unknown} rawCapabilities
 * @param {string} field
 * @returns {string[]}
 */
function parseCapabilities(rawCapabilities, field) {
  const capabilities = requiredNonemptyStringArray(rawCapabilities, field);
  for (const capability of capabilities) {
    if (!capabilityDefinitionsByIdentifier.has(capability)) {
      throw new Error(`public_capabilities_invalid: ${field} value=${capability}`);
    }
  }
  return capabilities;
}

/**
 * @param {unknown} rawArtifacts
 * @param {string} field
 */
function parseArtifactKinds(rawArtifacts, field) {
  const artifacts = requiredNonemptyStringArray(rawArtifacts, field);
  for (const artifact of artifacts) {
    if (artifact !== "json" && artifact !== "text" && artifact !== "image" && artifact !== "audio" && artifact !== "video") {
      throw new Error(`public_capabilities_invalid: ${field} value=${artifact}`);
    }
  }
  return artifacts;
}

/**
 * @param {unknown} rawLifecycle
 * @param {string} field
 */
function requiredExecutionLifecycle(rawLifecycle, field) {
  const lifecycle = requiredString(rawLifecycle, field);
  if (!executionLifecycleIdentifiers.has(lifecycle)) {
    throw new Error(`public_capabilities_invalid: ${field} value=${lifecycle}`);
  }
  return lifecycle;
}

/**
 * @param {unknown} rawControl
 * @param {string} field
 * @returns {PublicCatalogControl}
 */
function parseCatalogControl(rawControl, field) {
  const control = requiredRecord(rawControl, field);
  const kind = requiredString(control.kind, `${field}.kind`);
  const keys = ["id", "kind", "values", "minimum", "maximum", "account_dependent"];
  if (kind === "image_size") keys.push("image_size");
  requireExactKeys(control, keys, field);
  if (kind !== "enum" && kind !== "integer" && kind !== "boolean" && kind !== "image_size" && kind !== "number" && kind !== "string_list") {
    throw new Error(`public_capabilities_invalid: ${field}.kind value=${kind}`);
  }
  const minimum = kind === "number" ? requiredFiniteNumber(control.minimum, `${field}.minimum`) : nullableNonnegativeInteger(control.minimum, `${field}.minimum`);
  const maximum = kind === "number" ? requiredFiniteNumber(control.maximum, `${field}.maximum`) : nullableNonnegativeInteger(control.maximum, `${field}.maximum`);
  const values = requiredStringArray(control.values, `${field}.values`);
  if ((kind === "number" || kind === "integer") && (minimum === null || maximum === null || minimum > maximum || values.length !== 0)) {
    throw new Error(`public_capabilities_invalid: ${field} has invalid numeric bounds`);
  }
  if (kind === "string_list" && (minimum !== null || maximum !== null || values.length !== 0)) {
    throw new Error(`public_capabilities_invalid: ${field} has invalid string list metadata`);
  }
  return {
    id: requiredString(control.id, `${field}.id`),
    kind,
    values,
    minimum,
    maximum,
    account_dependent: requiredBoolean(control.account_dependent, `${field}.account_dependent`),
    ...(kind === "image_size" ? { image_size: parseImageSizeConstraints(control.image_size, `${field}.image_size`) } : {}),
  };
}

/**
 * @param {unknown} rawConstraints
 * @param {string} field
 * @returns {PublicImageSizeConstraints}
 */
function parseImageSizeConstraints(rawConstraints, field) {
  const size = requiredRecord(rawConstraints, field);
  requireExactKeys(size, ["automatic", "dimension_multiple", "maximum_edge", "minimum_pixels", "maximum_pixels", "maximum_aspect_ratio"], field);
  return {
    automatic: requiredBoolean(size.automatic, `${field}.automatic`),
    dimension_multiple: requiredPositiveInteger(size.dimension_multiple, `${field}.dimension_multiple`),
    maximum_edge: requiredPositiveInteger(size.maximum_edge, `${field}.maximum_edge`),
    minimum_pixels: requiredPositiveInteger(size.minimum_pixels, `${field}.minimum_pixels`),
    maximum_pixels: requiredPositiveInteger(size.maximum_pixels, `${field}.maximum_pixels`),
    maximum_aspect_ratio: requiredPositiveInteger(size.maximum_aspect_ratio, `${field}.maximum_aspect_ratio`),
  };
}

/**
 * @param {unknown} rawLimit
 * @param {string} field
 * @returns {PublicCatalogLimit}
 */
function parseCatalogLimit(rawLimit, field) {
  const limit = requiredRecord(rawLimit, field);
  requireExactKeys(limit, ["id", "value", "unit", "account_dependent"], field);
  return {
    id: requiredString(limit.id, `${field}.id`),
    value: nullableNonnegativeInteger(limit.value, `${field}.value`),
    unit: requiredString(limit.unit, `${field}.unit`),
    account_dependent: requiredBoolean(limit.account_dependent, `${field}.account_dependent`),
  };
}

/**
 * @param {unknown} rawLimit
 * @param {string} field
 * @returns {PublicCatalogMediaLimit}
 */
function parseCatalogMediaLimit(rawLimit, field) {
  const limit = requiredRecord(rawLimit, field);
  requireExactKeys(limit, [
    "id", "media_type", "transport", "status", "value", "unit", "scope", "source", "last_verified",
  ], field);
  const mediaType = requiredString(limit.media_type, `${field}.media_type`);
  const transport = requiredString(limit.transport, `${field}.transport`);
  const status = requiredString(limit.status, `${field}.status`);
  const unit = requiredString(limit.unit, `${field}.unit`);
  const scope = requiredString(limit.scope, `${field}.scope`);
  const value = nullableNonnegativeInteger(limit.value, `${field}.value`);
  if (!new Set(["all", "image", "audio"]).has(mediaType)
      || !new Set(["any", "inline", "file"]).has(transport)
      || !new Set(["bounded", "unbounded", "unknown"]).has(status)
      || !new Set(["bytes", "files", "pixels"]).has(unit)
      || !new Set(["attachment", "attachment_encoded_bytes", "attachment_data_uri_bytes", "request", "request_encoded_bytes"]).has(scope)
      || (status === "bounded" ? value === null || value === 0 : value !== null)) {
    throw new Error(`public_capabilities_invalid: ${field} media limit`);
  }
  const dimension = limit.id === "image_width_pixels" || limit.id === "image_height_pixels";
  if ((dimension || unit === "pixels") && (!dimension || mediaType !== "image" || transport !== "any" || unit !== "pixels" || scope !== "attachment")) {
    throw new Error(`public_capabilities_invalid: ${field} image dimension`);
  }
  const source = requiredString(limit.source, `${field}.source`);
  try {
    if (new URL(source).protocol !== "https:") {
      throw new Error("source protocol");
    }
  } catch {
    throw new Error(`public_capabilities_invalid: ${field}.source`);
  }
  const lastVerified = requiredString(limit.last_verified, `${field}.last_verified`);
  if (!/^\d{4}-\d{2}-\d{2}$/u.test(lastVerified)) {
    throw new Error(`public_capabilities_invalid: ${field}.last_verified`);
  }
  return {
    id: requiredString(limit.id, `${field}.id`),
    media_type: mediaType,
    transport,
    status,
    value,
    unit,
    scope,
    source,
    last_verified: lastVerified,
  };
}

/**
 * @param {unknown} rawPrice
 * @param {string} field
 * @returns {PublicPriceDescriptor}
 */
function parsePriceDescriptor(rawPrice, field) {
 const price = requiredRecord(rawPrice, field);
 requireExactKeys(price, ["provider", "model", "operation", "available", "rates", "minimum_charge", "source", "last_verified", "unavailable_reason"], field);
 const {provider,model,...values} = price;
 return {provider: requiredString(provider, `${field}.provider`), model: requiredString(model, `${field}.model`), ...parsePriceValues(values,field)};
}

/** @typedef {{operation:string, controls:PublicCatalogControl[], limits:PublicCatalogLimit[], price:Omit<PublicPriceDescriptor,"provider"|"model">}} PublicProviderService */
/** @param {unknown} raw @param {string} field @returns {PublicProviderService} */
function parseProviderService(raw,field) {
 const service=requiredRecord(raw,field);
 requireExactKeys(service,["operation","controls","limits","price"],field);
 const operation=requiredString(service.operation,`${field}.operation`);
 const price=parsePriceValues(service.price,`${field}.price`);
 if(!modelOperationIdentifiers.has(operation) || price.operation!==operation) throw new Error(`public_capabilities_invalid: ${field}.operation`);
 return {operation,price,controls:requiredArray(service.controls,`${field}.controls`).map((item,index)=>parseCatalogControl(item,`${field}.controls[${index}]`)),limits:requiredArray(service.limits,`${field}.limits`).map((item,index)=>parseCatalogLimit(item,`${field}.limits[${index}]`))};
}
/** @param {unknown} rawPrice @param {string} field @returns {Omit<PublicPriceDescriptor,"provider"|"model">} */
function parsePriceValues(rawPrice,field) {
 const price=requiredRecord(rawPrice,field);
 requireExactKeys(price,["operation", "available", "rates", "minimum_charge", "source", "last_verified", "unavailable_reason"],field);
  const rates = requiredArray(price.rates, `${field}.rates`).map((rawRate, rateIndex) => {
    const rateField = `${field}.rates[${rateIndex}]`;
    const rate = requiredRecord(rawRate, rateField);
    requireExactKeys(rate, ["component", "currency", "rate", "unit", "conditions"], rateField);
    return {
      component: requiredString(rate.component, `${rateField}.component`),
      currency: requiredString(rate.currency, `${rateField}.currency`),
      rate: requiredExactDecimal(rate.rate, `${rateField}.rate`),
      unit: requiredString(rate.unit, `${rateField}.unit`),
      conditions: parsePriceConditions(rate.conditions, `${rateField}.conditions`),
    };
  });
  let minimumCharge = null;
  if (price.minimum_charge !== null) {
    const minimum = requiredRecord(price.minimum_charge, `${field}.minimum_charge`);
    requireExactKeys(minimum, ["currency", "amount", "unit"], `${field}.minimum_charge`);
    minimumCharge = {
      currency: requiredString(minimum.currency, `${field}.minimum_charge.currency`),
      amount: requiredExactDecimal(minimum.amount, `${field}.minimum_charge.amount`),
      unit: requiredString(minimum.unit, `${field}.minimum_charge.unit`),
    };
  }
  return {
    operation: requiredString(price.operation, `${field}.operation`),
    available: requiredBoolean(price.available, `${field}.available`),
    rates,
    minimum_charge: minimumCharge,
    source: requiredString(price.source, `${field}.source`),
    last_verified: requiredString(price.last_verified, `${field}.last_verified`),
    unavailable_reason: requiredString(price.unavailable_reason, `${field}.unavailable_reason`, true),
  };
}

/**
 * @param {unknown} rawConditions
 * @param {string} field
 * @returns {PublicPriceConditions}
 */
function parsePriceConditions(rawConditions, field) {
  const conditions = requiredRecord(rawConditions, field);
  const strings = [
    "resolution", "generated_audio", "input_media", "output_media", "duration", "quantity",
    "quality", "mode", "api_version", "avatar_type", "billing_mode", "billing_outcome",
    "cache_class", "service_tier", "region", "effective_from", "effective_until",
  ];
  requireExactKeys(conditions, [...strings,"input_tokens"], field);
  const range = requiredRecord(conditions.input_tokens, `${field}.input_tokens`);
  requireExactKeys(range,["minimum","maximum_exclusive","unresolved_reason"],`${field}.input_tokens`);
  const minimum = requiredTokenBoundary(range.minimum,`${field}.input_tokens.minimum`);
  const maximum = requiredTokenBoundary(range.maximum_exclusive,`${field}.input_tokens.maximum_exclusive`);
  const unresolved = requiredString(range.unresolved_reason,`${field}.input_tokens.unresolved_reason`,true);
  if ((maximum!=="0" && BigInt(minimum)>=BigInt(maximum)) || (unresolved!=="" && (minimum!=="0" || maximum!=="0"))) {
    throw new Error(`public_capabilities_invalid: ${field}.input_tokens`);
  }
  return /** @type {PublicPriceConditions} */ ({
    ...Object.fromEntries(strings.map(key=>[key,requiredString(conditions[key],`${field}.${key}`,true)])),
    input_tokens:{minimum,maximum_exclusive:maximum,unresolved_reason:unresolved},
  });
}

/** @param {unknown} value @param {string} field */
function requiredTokenBoundary(value,field) {
  if (typeof value!=="string" || !/^(0|[1-9][0-9]*)$/.test(value) || value.length>20 || BigInt(value)>18446744073709551615n) {
    throw new Error(`public_capabilities_invalid: ${field} must be an exact token boundary`);
  }
  return value;
}

/**
 * @param {unknown} value
 * @param {string} field
 * @returns {Record<string, unknown>}
 */
function requiredRecord(value, field) {
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    throw new Error(`public_capabilities_invalid: ${field} must be an object`);
  }
  return /** @type {Record<string, unknown>} */ (value);
}

/**
 * @param {unknown} value
 * @param {string} field
 * @returns {unknown[]}
 */
function requiredArray(value, field) {
  if (!Array.isArray(value)) {
    throw new Error(`public_capabilities_invalid: ${field} must be an array`);
  }
  return value;
}

/**
 * @param {unknown} value
 * @param {string} field
 * @returns {unknown[]}
 */
function requiredNonemptyArray(value, field) {
  const entries = requiredArray(value, field);
  if (entries.length === 0) {
    throw new Error(`public_capabilities_invalid: ${field} must not be empty`);
  }
  return entries;
}

/**
 * @param {unknown} value
 * @param {string} field
 * @param {boolean} [allowEmpty]
 */
function requiredString(value, field, allowEmpty = false) {
  if (typeof value !== "string" || (!allowEmpty && !value.trim())) {
    throw new Error(`public_capabilities_invalid: ${field} must be ${allowEmpty ? "a string" : "a nonempty string"}`);
  }
  return value;
}

/**
 * @param {unknown} value
 * @param {string} field
 * @returns {string[]}
 */
function requiredStringArray(value, field) {
  return requiredArray(value, field).map((entry, index) => requiredString(entry, `${field}[${index}]`));
}

/**
 * @param {unknown} value
 * @param {string} field
 * @returns {string[]}
 */
function requiredNonemptyStringArray(value, field) {
  const entries = requiredStringArray(value, field);
  if (entries.length === 0) {
    throw new Error(`public_capabilities_invalid: ${field} must not be empty`);
  }
  return entries;
}

/**
 * @param {unknown} value
 * @param {string} field
 * @returns {string[]}
 */
function parseCapabilityDomains(value, field) {
  const domains = requiredNonemptyStringArray(value, field);
  if (new Set(domains).size !== domains.length || domains.some((domain) => !capabilityDomainIdentifiers.has(domain))) {
    throw new Error(`public_capabilities_invalid: ${field}`);
  }
  return domains;
}

/**
 * @param {unknown} value
 * @param {string} field
 */
function requiredPositiveInteger(value, field) {
  const integer = requiredNonnegativeInteger(value, field);
  if (integer === 0) {
    throw new Error(`public_capabilities_invalid: ${field} must be positive`);
  }
  return integer;
}

/**
 * @param {unknown} value
 * @param {string} field
 */
function requiredNonnegativeInteger(value, field) {
  if (!Number.isSafeInteger(value) || Number(value) < 0) {
    throw new Error(`public_capabilities_invalid: ${field} must be a nonnegative integer`);
  }
  return Number(value);
}

/**
 * @param {unknown} value
 * @param {string} field
 */
function nullableNonnegativeInteger(value, field) {
  if (value === null) {
    return null;
  }
  return requiredNonnegativeInteger(value, field);
}

/**
 * @param {unknown} value
 * @param {string} field
 */
function requiredFiniteNumber(value, field) {
  if (typeof value !== "number" || !Number.isFinite(value)) {
    throw new Error(`public_capabilities_invalid: ${field} must be a finite number`);
  }
  return value;
}

/**
 * @param {unknown} value
 * @param {string} field
 */
function requiredExactDecimal(value, field) {
  if (typeof value !== "string" || value.length > 128 || !/^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$/.test(value)) {
    throw new Error(`public_capabilities_invalid: ${field} must be an exact decimal string`);
  }
  return value;
}

/**
 * @param {unknown} value
 * @param {string} field
 */
function requiredBoolean(value, field) {
  if (typeof value !== "boolean") {
    throw new Error(`public_capabilities_invalid: ${field} must be a boolean`);
  }
  return value;
}

/**
 * @param {Record<string, unknown>} value
 * @param {string[]} expectedKeys
 * @param {string} field
 */
function requireExactKeys(value, expectedKeys, field) {
  const actualKeys = Object.keys(value).sort();
  const sortedExpectedKeys = [...expectedKeys].sort();
  if (actualKeys.length !== sortedExpectedKeys.length || actualKeys.some((key, index) => key !== sortedExpectedKeys[index])) {
    throw new Error(`public_capabilities_invalid: ${field} keys=${actualKeys.join(",")}`);
  }
}

/**
 * @template {{identifier: string}} Entry
 * @param {Entry[]} entries
 * @param {string} field
 * @returns {Map<string, Entry>}
 */
function uniqueByIdentifier(entries, field) {
  const indexedEntries = new Map();
  for (const entry of entries) {
    if (indexedEntries.has(entry.identifier)) {
      throw new Error(`public_capabilities_invalid: ${field} duplicate=${entry.identifier}`);
    }
    indexedEntries.set(entry.identifier, entry);
  }
  return indexedEntries;
}

/**
 * @template Value
 * @param {Map<string, Value>} entries
 * @param {string} identifier
 * @param {string} field
 * @returns {Value}
 */
export function requireReference(entries, identifier, field) {
  const entry = entries.get(identifier);
  if (!entry) {
    throw new Error(`public_capabilities_invalid: ${field}=${identifier} dangling_reference`);
  }
  return entry;
}

/**
 * @param {number} declared
 * @param {number} actual
 * @param {string} field
 */
function requireCount(declared, actual, field) {
  if (declared !== actual) {
    throw new Error(`public_capabilities_invalid: ${field}=${declared} actual=${actual}`);
  }
}

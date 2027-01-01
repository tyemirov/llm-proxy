// @ts-check

import {
  APP_INTEGRITY_ERROR,
  COPY,
  PROVIDER_CAPABILITY_LABELS,
  PROVIDER_RESOURCE_LABELS,
  ROUTING_DEFAULTS_INVALID_ERROR,
} from "../constants.js?v=20261216i378";

const EMPTY_STRING = "";
const TENANT_NAME_MAXIMUM_CHARACTERS = 80;

/** @returns {import("../types.d.js").TenantDefaults} */
export function emptyDefaults() {
  return {
    provider: EMPTY_STRING,
    model: EMPTY_STRING,
    transcription_provider: EMPTY_STRING,
    transcription_model: EMPTY_STRING,
    speech_provider: EMPTY_STRING,
    speech_model: EMPTY_STRING,
    system_prompt: EMPTY_STRING,
    reasoning_effort: EMPTY_STRING,
  };
}

/**
 * @param {import("../types.d.js").ManagementTenantProfile} profile
 * @returns {import("../types.d.js").TenantDefaults}
 */
export function createAppRoutingDefaults(profile) {
  const tenant = profile && typeof profile.tenant === "object" ? profile.tenant : null;
  const defaults = tenant && typeof tenant.defaults === "object" ? tenant.defaults : null;
  const providers = Array.isArray(profile && profile.providers) ? profile.providers : null;
  if (!defaults || !providers || !routingDefaultsAreStrings(defaults) || Object.hasOwn(profile, "reasoning_effort_options")) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  for (const provider of providers) {
    assertProviderCatalog(provider);
  }
  const keyedTextProviders = providers.filter((provider) => provider.configured && provider.text_models.length > 0);
  let textModel = null;
  if (defaults.provider === EMPTY_STRING || keyedTextProviders.length === 0) {
    if (defaults.provider !== EMPTY_STRING || defaults.model !== EMPTY_STRING || defaults.reasoning_effort !== EMPTY_STRING) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
  } else {
    const textProvider = profileProvider(keyedTextProviders, defaults.provider);
    textModel = textProvider.text_models.find((model) => model.id === defaults.model) || null;
    if (!textModel) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
  }
  const dictationProviders = providers.filter((provider) => provider.configured && provider.supports_dictation);
  if (defaults.transcription_provider === EMPTY_STRING || dictationProviders.length === 0) {
    if (defaults.transcription_provider !== EMPTY_STRING || defaults.transcription_model !== EMPTY_STRING) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
  } else {
    const dictationProvider = profileProvider(dictationProviders, defaults.transcription_provider);
    if (!dictationProvider.transcription_models.includes(defaults.transcription_model)) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
  }
  const speechProviders = providers.filter((provider) => provider.configured && provider.supports_speech);
  if (defaults.speech_provider === EMPTY_STRING) {
    if (defaults.speech_model !== EMPTY_STRING) throw new Error(APP_INTEGRITY_ERROR);
  } else {
    const speechProvider = profileProvider(speechProviders, defaults.speech_provider);
    if (!speechProvider.speech_models.includes(defaults.speech_model)) throw new Error(APP_INTEGRITY_ERROR);
  }
  if (
    defaults.reasoning_effort !== EMPTY_STRING &&
    (!textModel || !reasoningEffortOptionsForTextModel(textModel).includes(defaults.reasoning_effort))
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  return {
    provider: defaults.provider,
    model: defaults.model,
    transcription_provider: defaults.transcription_provider,
    transcription_model: defaults.transcription_model,
    speech_provider: defaults.speech_provider,
    speech_model: defaults.speech_model,
    system_prompt: defaults.system_prompt,
    reasoning_effort: defaults.reasoning_effort,
  };
}

/**
 * @param {import("../types.d.js").ProviderProfile[]} providers
 * @param {string} providerID
 * @returns {import("../types.d.js").ProviderProfile}
 */
export function profileProvider(providers, providerID) {
  const provider = providers.find((candidateProvider) => candidateProvider.id === providerID);
  if (!provider) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  return provider;
}

/**
 * @param {import("../types.d.js").ManagementAccount | null} account
 * @param {import("../types.d.js").ManagementTenantSummary[]} tenants
 * @returns {import("../types.d.js").ManagementAccount}
 */
export function managementAccountWithTenants(account, tenants) {
  if (!account) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  return { ...account, tenants };
}

/** @param {import("../types.d.js").ManagementAccount} account */
export function assertManagementAccount(account) {
  if (
    !account ||
    !account.user ||
    typeof account.user.id !== "string" ||
    account.user.id === EMPTY_STRING ||
    typeof account.user.is_admin !== "boolean" ||
    !Array.isArray(account.tenants) ||
    account.tenants.length === 0
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  const tenantIDs = new Set();
  const tenantNames = new Set();
  for (const tenant of account.tenants) {
    if (
      !tenant ||
      typeof tenant.id !== "string" ||
      tenant.id === EMPTY_STRING ||
      typeof tenant.name !== "string" ||
      tenant.name === EMPTY_STRING ||
      typeof tenant.has_secret !== "boolean" ||
      typeof tenant.created_at !== "string" ||
      typeof tenant.updated_at !== "string" ||
      tenantIDs.has(tenant.id) ||
      tenantNames.has(tenant.name.toLocaleLowerCase("en-US"))
    ) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
    tenantIDs.add(tenant.id);
    tenantNames.add(tenant.name.toLocaleLowerCase("en-US"));
  }
}

/**
 * @param {import("../types.d.js").ManagementTenantProfile} profile
 * @param {string} [tenantID]
 */
export function assertManagementTenantProfile(profile, tenantID) {
  if (
    !profile ||
    !profile.tenant ||
    typeof profile.tenant.id !== "string" ||
    !profile.tenant.id ||
    (tenantID !== undefined && profile.tenant.id !== tenantID) ||
    typeof profile.tenant.name !== "string" ||
    profile.tenant.name === EMPTY_STRING ||
    typeof profile.tenant.has_secret !== "boolean" ||
    typeof profile.tenant.created_at !== "string" ||
    typeof profile.tenant.updated_at !== "string" ||
    !Array.isArray(profile.providers) ||
    !profile.proxy ||
    typeof profile.proxy.text_path !== "string" ||
    typeof profile.proxy.v2_path !== "string" ||
    typeof profile.proxy.dictation_path !== "string"
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  createAppRoutingDefaults(profile);
}

/**
 * @param {import("../types.d.js").ManagementTenantProfile} profile
 * @returns {import("../types.d.js").ManagementTenantSummary}
 */
export function tenantSummaryFromProfile(profile) {
  return {
    id: profile.tenant.id,
    name: profile.tenant.name,
    has_secret: profile.tenant.has_secret,
    created_at: profile.tenant.created_at,
    updated_at: profile.tenant.updated_at,
  };
}

/**
 * @param {string} value
 * @returns {string}
 */
export function validatedTenantName(value) {
  const name = value.trim();
  if (
    name === EMPTY_STRING ||
    Array.from(name).length > TENANT_NAME_MAXIMUM_CHARACTERS ||
    /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(name)
  ) {
    throw new Error("managed_tenant_name_invalid");
  }
  return name;
}

/**
 * @param {unknown} requestError
 * @returns {boolean}
 */
export function isAbortError(requestError) {
  return requestError instanceof DOMException && requestError.name === "AbortError";
}

/**
 * @param {unknown} requestError
 * @returns {string}
 */
export function profileFailureMessage(requestError) {
  if (
    requestError instanceof Error &&
    (requestError.message === APP_INTEGRITY_ERROR || requestError.message.includes(ROUTING_DEFAULTS_INVALID_ERROR))
  ) {
    return COPY.appIntegrityError;
  }
  return COPY.requestFailed;
}

/**
 * @param {import("../types.d.js").TenantDefaults} defaults
 * @returns {boolean}
 */
function routingDefaultsAreStrings(defaults) {
  return (
    typeof defaults.provider === "string" &&
    typeof defaults.model === "string" &&
    typeof defaults.transcription_provider === "string" &&
    typeof defaults.transcription_model === "string" &&
    typeof defaults.speech_provider === "string" &&
    typeof defaults.speech_model === "string" &&
    !Object.hasOwn(defaults, "dictation_provider") &&
    !Object.hasOwn(defaults, "dictation_model") &&
    typeof defaults.system_prompt === "string" &&
    typeof defaults.reasoning_effort === "string"
  );
}

/** @param {import("../types.d.js").ProviderProfile} provider */
export function assertProviderCatalog(provider) {
  if (
    !provider ||
    typeof provider.id !== "string" ||
    !provider.id ||
    typeof provider.label !== "string" ||
    !provider.label ||
    typeof provider.api_service_label !== "string" ||
    !provider.api_service_label ||
    typeof provider.key_acquisition_url !== "string" ||
    !provider.key_acquisition_url.startsWith("https://") ||
    !Array.isArray(provider.capabilities) ||
    !Array.isArray(provider.services) ||
    !provider.services.every(service => service && Object.hasOwn(PROVIDER_CAPABILITY_LABELS,service.operation) && Array.isArray(service.controls) && Array.isArray(service.limits) && service.price && typeof service.price === "object") ||
    new Set(provider.services.map(service=>service.operation)).size !== provider.services.length ||
    !Array.isArray(provider.resources) ||
    !provider.resources.every((kind) => Object.hasOwn(PROVIDER_RESOURCE_LABELS, kind)) ||
    new Set(provider.resources).size !== provider.resources.length ||
    (provider.capabilities.length === 0 && provider.resources.length === 0 && provider.services.length === 0) ||
    !provider.capabilities.every((capability) => Object.hasOwn(PROVIDER_CAPABILITY_LABELS, capability)) ||
    !Array.isArray(provider.model_families) ||
    (provider.capabilities.length > 0 && provider.model_families.length === 0) ||
    typeof provider.configured !== "boolean" ||
    !Array.isArray(provider.fields) ||
    provider.fields.length === 0 ||
    !Array.isArray(provider.text_models) ||
    typeof provider.supports_speech !== "boolean" ||
    !Array.isArray(provider.speech_models) ||
    (provider.text_models.length === 0
      ? provider.text_default_model !== EMPTY_STRING || provider.text_model !== EMPTY_STRING || provider.system_prompt !== EMPTY_STRING
      : !provider.text_models.some((model) => model && model.id === provider.text_default_model) ||
        !provider.text_models.some((model) => model && model.id === provider.text_model))
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  assertCatalogIdentityList(provider.model_families);
  const fieldIDs = new Set();
  for (const field of provider.fields) {
    assertProviderField(field);
    if (fieldIDs.has(field.id)) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
    fieldIDs.add(field.id);
  }
  if (Object.hasOwn(provider, "reasoning_effort")) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  for (const model of provider.text_models) {
    if (!model || typeof model.id !== "string" || !model.id) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
    assertReasoningEffortCapability(model.reasoning_effort);
  }
  if (
    provider.supports_dictation &&
    (!Array.isArray(provider.transcription_models) ||
      typeof provider.transcription_default_model !== "string" ||
      !provider.transcription_models.includes(provider.transcription_default_model))
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  // A tenant can use a speech model while the catalog default is outside its grant.
  if ((provider.supports_speech && !provider.speech_models.length) ||
      (Object.hasOwn(provider, "speech_default_model") &&
        (typeof provider.speech_default_model !== "string" || !provider.speech_models.includes(provider.speech_default_model)))) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  if (!Array.isArray(provider.prepaid_offerings)) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  for (const offering of provider.prepaid_offerings) {
    if (
      !offering ||
      (offering.model !== undefined && (typeof offering.model !== "string" || !offering.model || offering.model !== offering.model.trim())) ||
      !Array.isArray(offering.operations) ||
      !offering.operations.length ||
      !offering.operations.every((operation) => typeof operation === "string" && operation.length > 0)
    ) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
  }
}

/** @param {import("../types.d.js").CatalogIdentityProfile[]} identities */
function assertCatalogIdentityList(identities) {
  const identifiers = new Set();
  for (const identity of identities) {
    if (!identity || typeof identity.id !== "string" || !identity.id || typeof identity.label !== "string" || !identity.label || identifiers.has(identity.id)) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
    identifiers.add(identity.id);
  }
}

/** @param {import("../types.d.js").ProviderFieldProfile} field */
export function assertProviderField(field) {
  if (
    !field ||
    typeof field.id !== "string" ||
    field.id === EMPTY_STRING ||
    typeof field.label !== "string" ||
    field.label === EMPTY_STRING ||
    !["credential", "setting"].includes(field.kind) ||
    !["opaque", "url", "grpc_target", "boolean"].includes(field.type) ||
    typeof field.required !== "boolean" ||
    typeof field.default !== "string" ||
    typeof field.secret !== "boolean" ||
    !field.validation ||
    typeof field.validation !== "object" ||
    typeof field.configured !== "boolean"
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  if (field.secret) {
    if (Object.hasOwn(field, "value") || (field.configured && typeof field.masked_value !== "string")) {
      throw new Error(APP_INTEGRITY_ERROR);
    }
    return;
  }
  if (typeof field.value !== "string" || Object.hasOwn(field, "masked_value")) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
}

/**
 * @param {import("../types.d.js").TextModelProfile} model
 * @returns {string[]}
 */
function reasoningEffortOptionsForTextModel(model) {
  return model.reasoning_effort ? model.reasoning_effort.efforts : [];
}

/** @param {unknown} capability */
function assertReasoningEffortCapability(capability) {
  if (capability === undefined) {
    return;
  }
  if (!capability || typeof capability !== "object") {
    throw new Error(APP_INTEGRITY_ERROR);
  }
  const candidate = /** @type {Record<string, unknown>} */ (capability);
  const efforts = candidate.efforts;
  if (
    typeof candidate.adapter !== "string" ||
    candidate.adapter === EMPTY_STRING ||
    candidate.adapter !== candidate.adapter.trim() ||
    !Array.isArray(efforts) ||
    efforts.length === 0 ||
    new Set(efforts).size !== efforts.length ||
    !efforts.every((/** @type {unknown} */ effort) => typeof effort === "string" && effort !== EMPTY_STRING && effort === effort.trim())
  ) {
    throw new Error(APP_INTEGRITY_ERROR);
  }
}

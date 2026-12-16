// @ts-check

/** @typedef {import("../types.d.js").TenantDefaults} TenantDefaults */
/** @typedef {"text" | "transcription" | "speech"} DefaultDomain */

/** @type {ReadonlyArray<{domain: DefaultDomain, provider: keyof TenantDefaults, model: keyof TenantDefaults}>} */
const DEFAULT_ROUTES = Object.freeze([
  { domain: "text", provider: "provider", model: "model" },
  { domain: "transcription", provider: "transcription_provider", model: "transcription_model" },
  { domain: "speech", provider: "speech_provider", model: "speech_model" },
]);

/**
 * List the capabilities that a tenant routes to one provider model by default.
 *
 * @param {TenantDefaults} defaults
 * @param {string} provider
 * @param {string} model
 * @returns {DefaultDomain[]}
 */
export function tenantDefaultDomains(defaults, provider, model) {
  return DEFAULT_ROUTES
    .filter(route => defaults[route.provider] === provider && defaults[route.model] === model)
    .map(route => route.domain);
}

/**
 * Describe the tenant defaults that a provider assignment set.
 *
 * @param {TenantDefaults} before Tenant defaults before the assignment.
 * @param {TenantDefaults} after Tenant defaults the assignment returned.
 * @returns {string} A notice sentence, or an empty string when no default changed.
 */
export function assignedDefaultsNotice(before, after) {
  const assigned = DEFAULT_ROUTES
    .filter(route => after[route.model] !== "" &&
      (before[route.provider] !== after[route.provider] || before[route.model] !== after[route.model]))
    .map(route => `${route.domain} ${after[route.model]}`);
  return assigned.length ? `Defaults set: ${assigned.join(", ")}.` : "";
}

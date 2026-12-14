// @ts-check

/** @typedef {import("../types.d.js").TenantDefaults} TenantDefaults */

/** @type {ReadonlyArray<{label: string, provider: keyof TenantDefaults, model: keyof TenantDefaults}>} */
const DEFAULT_ROUTES = Object.freeze([
  { label: "text", provider: "provider", model: "model" },
  { label: "transcription", provider: "transcription_provider", model: "transcription_model" },
  { label: "speech", provider: "speech_provider", model: "speech_model" },
]);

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
    .map(route => `${route.label} ${after[route.model]}`);
  return assigned.length ? `Defaults set: ${assigned.join(", ")}.` : "";
}

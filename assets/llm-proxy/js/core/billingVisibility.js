// @ts-check

/** Views of the prepaid provider access panel. */
export const PREPAID_ACCESS_VIEWS = Object.freeze({
  /** The account has no billing account: offer prepaid setup. */
  SETUP: "setup",
  /** Providers accept prepaid balance, or access failed: show the provider panel. */
  PROVIDERS: "providers",
  /** No provider accepts prepaid balance: show one status line. */
  STATUS: "status",
});

/**
 * Select the prepaid provider access view that applies to the account and tenant.
 *
 * @param {boolean} hasBillingAccount
 * @param {number} prepaidProviderCount Providers that accept prepaid balance or that the tenant uses prepaid balance for.
 * @param {string} failure Access failure message, or an empty string.
 * @returns {string}
 */
export function prepaidAccessView(hasBillingAccount, prepaidProviderCount, failure) {
  if (!hasBillingAccount) return PREPAID_ACCESS_VIEWS.SETUP;
  return prepaidProviderCount > 0 || failure !== "" ? PREPAID_ACCESS_VIEWS.PROVIDERS : PREPAID_ACCESS_VIEWS.STATUS;
}

/**
 * Report whether a billing record panel applies: it has records or a failure to report.
 *
 * @param {number} recordCount
 * @param {string} failure Failure message, or an empty string.
 * @returns {boolean}
 */
export function showsRecordPanel(recordCount, failure) {
  return recordCount > 0 || failure !== "";
}

// @ts-check

/** First automatic retry delay after a retryable application load failure. */
export const LOAD_RECOVERY_BASE_DELAY_MS = 5000;
/** Upper bound for the automatic retry delay while the page stays open. */
export const LOAD_RECOVERY_MAX_DELAY_MS = 300000;

const RETRYABLE_STATUSES = new Set([408, 429]);
const SERVER_FAILURE_MIN_STATUS = 500;
const SERVER_FAILURE_MAX_STATUS = 599;

/**
 * Report whether a failed application load can succeed on a later attempt.
 * Network failures and HTTP 408, 429, and 5xx responses are retryable.
 *
 * @param {unknown} error
 * @returns {boolean}
 */
export function isRetryableLoadFailure(error) {
  if (error instanceof TypeError) return true;
  if (!(error instanceof Error) || !("status" in error) || typeof error.status !== "number") return false;
  return RETRYABLE_STATUSES.has(error.status) ||
    (error.status >= SERVER_FAILURE_MIN_STATUS && error.status <= SERVER_FAILURE_MAX_STATUS);
}

/**
 * Return the delay before the next automatic attempt: bounded exponential backoff that never
 * precedes the server's retry deadline.
 *
 * @param {number} consecutiveFailures Failed attempts since the last successful load, at least 1.
 * @param {number} retryAt Server retry deadline in epoch milliseconds, or 0 without one.
 * @param {number} now Current epoch milliseconds.
 * @returns {number}
 */
export function loadRecoveryBackoffDelay(consecutiveFailures, retryAt, now) {
  const backoff = Math.min(LOAD_RECOVERY_MAX_DELAY_MS, LOAD_RECOVERY_BASE_DELAY_MS * 2 ** (consecutiveFailures - 1));
  return Math.max(backoff, retryAt - now);
}

/**
 * Return the delay for an attempt caused by focus, visibility, or reconnection: only the server's
 * retry deadline applies.
 *
 * @param {number} retryAt Server retry deadline in epoch milliseconds, or 0 without one.
 * @param {number} now Current epoch milliseconds.
 * @returns {number}
 */
export function loadRecoveryEventDelay(retryAt, now) {
  return Math.max(0, retryAt - now);
}

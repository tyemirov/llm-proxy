// @ts-check

const UTC_TIMESTAMP_FORMAT = new Intl.DateTimeFormat("en-US", { dateStyle: "medium", timeStyle: "long", timeZone: "UTC" });

/**
 * Format a validated RFC 3339 timestamp for display in UTC.
 * @param {string} value
 * @returns {string}
 */
export function formatUTCTimestamp(value) {
  return UTC_TIMESTAMP_FORMAT.format(new Date(value));
}

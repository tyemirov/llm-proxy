// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  LOAD_RECOVERY_BASE_DELAY_MS,
  LOAD_RECOVERY_MAX_DELAY_MS,
  isRetryableLoadFailure,
  loadRecoveryBackoffDelay,
  loadRecoveryEventDelay,
} from "./loadRecovery.js";

/** @param {number} status */
function statusError(status) {
  return Object.assign(new Error("failed"), { status });
}

describe("isRetryableLoadFailure", () => {
  const cases = [
    { name: "network failure", error: new TypeError("Failed to fetch"), retryable: true },
    { name: "request timeout", error: statusError(408), retryable: true },
    { name: "rate limit", error: statusError(429), retryable: true },
    { name: "server failure", error: statusError(500), retryable: true },
    { name: "gateway timeout", error: statusError(504), retryable: true },
    { name: "conflict", error: statusError(409), retryable: false },
    { name: "forbidden", error: statusError(403), retryable: false },
    { name: "invalid configuration", error: new Error("frontend_config_invalid"), retryable: false },
    { name: "non-error value", error: "failed", retryable: false },
  ];
  for (const testCase of cases) {
    it(`classifies ${testCase.name}`, () => {
      assert.equal(isRetryableLoadFailure(testCase.error), testCase.retryable);
    });
  }
});

describe("loadRecoveryBackoffDelay", () => {
  const now = 1_000_000;
  const cases = [
    { name: "first failure", failures: 1, retryAt: 0, delay: LOAD_RECOVERY_BASE_DELAY_MS },
    { name: "second failure doubles", failures: 2, retryAt: 0, delay: LOAD_RECOVERY_BASE_DELAY_MS * 2 },
    { name: "later failures stop at the bound", failures: 30, retryAt: 0, delay: LOAD_RECOVERY_MAX_DELAY_MS },
    { name: "a later server deadline wins", failures: 1, retryAt: now + 6000, delay: 6000 },
    { name: "an earlier server deadline yields to backoff", failures: 2, retryAt: now + 6000, delay: LOAD_RECOVERY_BASE_DELAY_MS * 2 },
  ];
  for (const testCase of cases) {
    it(`delays the ${testCase.name}`, () => {
      assert.equal(loadRecoveryBackoffDelay(testCase.failures, testCase.retryAt, now), testCase.delay);
    });
  }
});

describe("loadRecoveryEventDelay", () => {
  it("retries at once without a server deadline", () => {
    assert.equal(loadRecoveryEventDelay(0, 5000), 0);
  });
  it("waits for a pending server deadline", () => {
    assert.equal(loadRecoveryEventDelay(9000, 5000), 4000);
  });
  it("retries at once after a passed server deadline", () => {
    assert.equal(loadRecoveryEventDelay(4000, 5000), 0);
  });
});

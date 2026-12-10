// @ts-check
import { describe, it, beforeEach } from "node:test";
import assert from "node:assert/strict";

const dispatched = [];
globalThis.window = /** @type {any} */ ({ dispatchEvent: (/** @type {Event} */ event) => dispatched.push(event.type) });
const { requestFundingResume, takeFundingResume, cancelFundingResume } = await import("./fundingResume.js");
const { FUNDING_RESUME_EVENT } = await import("../constants.js");

describe("funding resume handoff", () => {
  beforeEach(() => {
    cancelFundingResume();
    dispatched.length = 0;
  });
  it("announces the request so the application can show the dashboard", () => {
    requestFundingResume("billing-1", "funding-1");
    assert.deepEqual(dispatched, [FUNDING_RESUME_EVENT]);
  });
  it("hands the requested order to the checkout of the same account once", () => {
    requestFundingResume("billing-1", "funding-1");
    assert.equal(takeFundingResume("billing-1"), "funding-1");
    assert.equal(takeFundingResume("billing-1"), "");
  });
  it("drops a request that belongs to another account", () => {
    requestFundingResume("billing-1", "funding-1");
    assert.equal(takeFundingResume("billing-2"), "");
    assert.equal(takeFundingResume("billing-1"), "");
  });
  it("keeps only the latest request", () => {
    requestFundingResume("billing-1", "funding-1");
    requestFundingResume("billing-1", "funding-2");
    assert.equal(takeFundingResume("billing-1"), "funding-2");
  });
  it("drops a request that no checkout took when it is canceled", () => {
    requestFundingResume("billing-1", "funding-1");
    cancelFundingResume();
    assert.equal(takeFundingResume("billing-1"), "");
  });
});

// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { PREPAID_ACCESS_VIEWS, prepaidAccessView } from "./billingVisibility.js";

describe("prepaidAccessView", () => {
  const cases = [
    { name: "an account without a billing account sees the setup offer", hasBillingAccount: false, prepaidProviderCount: 2, failure: "", view: PREPAID_ACCESS_VIEWS.SETUP },
    { name: "a setup offer keeps an access failure visible", hasBillingAccount: false, prepaidProviderCount: 0, failure: "Request failed", view: PREPAID_ACCESS_VIEWS.SETUP },
    { name: "an account without prepaid providers sees one status line", hasBillingAccount: true, prepaidProviderCount: 0, failure: "", view: PREPAID_ACCESS_VIEWS.STATUS },
    { name: "an account with prepaid providers sees the provider panel", hasBillingAccount: true, prepaidProviderCount: 2, failure: "", view: PREPAID_ACCESS_VIEWS.PROVIDERS },
    { name: "an access failure shows the provider panel", hasBillingAccount: true, prepaidProviderCount: 0, failure: "Request failed", view: PREPAID_ACCESS_VIEWS.PROVIDERS },
  ];
  for (const testCase of cases) {
    it(testCase.name, () => {
      assert.equal(prepaidAccessView(testCase.hasBillingAccount, testCase.prepaidProviderCount, testCase.failure), testCase.view);
    });
  }
});

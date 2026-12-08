// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { PREPAID_ACCESS_VIEWS, prepaidAccessView, showsRecordPanel } from "./billingVisibility.js";

describe("prepaidAccessView", () => {
  const cases = [
    { name: "an account without a billing account sees the setup offer", hasBillingAccount: false, tenantGrantCount: 0, failure: "", view: PREPAID_ACCESS_VIEWS.SETUP },
    { name: "a setup offer keeps an access failure visible", hasBillingAccount: false, tenantGrantCount: 0, failure: "Request failed", view: PREPAID_ACCESS_VIEWS.SETUP },
    { name: "a funded account without grants sees one status line", hasBillingAccount: true, tenantGrantCount: 0, failure: "", view: PREPAID_ACCESS_VIEWS.STATUS },
    { name: "a funded account with tenant grants sees the grant panel", hasBillingAccount: true, tenantGrantCount: 2, failure: "", view: PREPAID_ACCESS_VIEWS.GRANTS },
    { name: "an access failure shows the grant panel", hasBillingAccount: true, tenantGrantCount: 0, failure: "Request failed", view: PREPAID_ACCESS_VIEWS.GRANTS },
  ];
  for (const testCase of cases) {
    it(testCase.name, () => {
      assert.equal(prepaidAccessView(testCase.hasBillingAccount, testCase.tenantGrantCount, testCase.failure), testCase.view);
    });
  }
});

describe("showsRecordPanel", () => {
  it("hides a panel without records or a failure", () => {
    assert.equal(showsRecordPanel(0, ""), false);
  });
  it("shows a panel with records", () => {
    assert.equal(showsRecordPanel(1, ""), true);
  });
  it("shows a panel with a failure", () => {
    assert.equal(showsRecordPanel(0, "Request failed"), true);
  });
});

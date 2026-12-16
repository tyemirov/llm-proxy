// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { formatUTCTimestamp } from "./timestamps.js";

describe("formatUTCTimestamp", () => {
  it("formats an RFC 3339 timestamp in UTC", () => {
    assert.equal(formatUTCTimestamp("2026-12-02T10:05:09Z"), "Dec 2, 2026, 10:05:09 AM UTC");
  });
  it("converts an offset timestamp to UTC", () => {
    assert.equal(formatUTCTimestamp("2026-12-02T23:30:00-05:00"), "Dec 3, 2026, 4:30:00 AM UTC");
  });
  it("keeps fractional seconds out of the display", () => {
    assert.equal(formatUTCTimestamp("2026-12-02T10:05:09.123456Z"), "Dec 2, 2026, 10:05:09 AM UTC");
  });
});

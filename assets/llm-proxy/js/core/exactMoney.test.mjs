// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { formatExactUSD } from "./exactMoney.js";

describe("formatExactUSD", () => {
  const cases = [
    { name: "zero as whole cents", numerator: "0", denominator: "1", display: "$0.00" },
    { name: "whole dollars with cents", numerator: "5", denominator: "1", display: "$5.00" },
    { name: "one cent", numerator: "1", denominator: "100", display: "$0.01" },
    { name: "a tenth of a cent", numerator: "13", denominator: "1000", display: "$0.013" },
    { name: "a reduced fraction", numerator: "3", denominator: "250", display: "$0.012" },
    { name: "one micro-dollar", numerator: "1", denominator: "1000000", display: "$0.000001" },
    { name: "an amount above the safe integer range", numerator: "9007199254740993", denominator: "100", display: "$90071992547409.93" },
    { name: "a repeating fraction as an approximation", numerator: "1", denominator: "3", display: "≈$0.333333" },
    { name: "a repeating fraction above a dollar", numerator: "10", denominator: "3", display: "≈$3.333333" },
    { name: "a positive amount below one micro-dollar", numerator: "1", denominator: "10000000", display: "Less than $0.000001" },
  ];
  for (const testCase of cases) {
    it(`formats ${testCase.name}`, () => {
      assert.equal(formatExactUSD({ numerator: testCase.numerator, denominator: testCase.denominator }), testCase.display);
    });
  }
});

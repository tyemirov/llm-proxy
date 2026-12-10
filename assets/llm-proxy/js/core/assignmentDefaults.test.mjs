// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { assignedDefaultsNotice } from "./assignmentDefaults.js";

/** @param {Partial<import("../types.d.js").TenantDefaults>} values @returns {import("../types.d.js").TenantDefaults} */
function defaults(values) {
  return {
    provider: "", model: "", reasoning_effort: "", system_prompt: "",
    transcription_provider: "", transcription_model: "",
    speech_provider: "", speech_model: "",
    ...values,
  };
}

describe("assignedDefaultsNotice", () => {
  it("names each default the assignment set", () => {
    const before = defaults({});
    const after = defaults({ provider: "openai", model: "gpt-5.6", transcription_provider: "openai", transcription_model: "whisper-1" });
    assert.equal(assignedDefaultsNotice(before, after), "Defaults set: text gpt-5.6, transcription whisper-1.");
  });
  it("names a speech default", () => {
    const after = defaults({ speech_provider: "elevenlabs", speech_model: "eleven_v3" });
    assert.equal(assignedDefaultsNotice(defaults({}), after), "Defaults set: speech eleven_v3.");
  });
  it("omits defaults that were already set", () => {
    const before = defaults({ provider: "anthropic", model: "claude-sonnet-4-6" });
    const after = defaults({ provider: "anthropic", model: "claude-sonnet-4-6", transcription_provider: "openai", transcription_model: "whisper-1" });
    assert.equal(assignedDefaultsNotice(before, after), "Defaults set: transcription whisper-1.");
  });
  it("returns an empty notice when no default changed", () => {
    const before = defaults({ provider: "anthropic", model: "claude-sonnet-4-6" });
    assert.equal(assignedDefaultsNotice(before, before), "");
  });
});

// @ts-check
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { assignedDefaultsNotice, tenantDefaultDomains } from "./assignmentDefaults.js";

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

describe("tenantDefaultDomains", () => {
  const saved = defaults({
    provider: "vertex", model: "gemini-3.8-flash",
    transcription_provider: "vertex", transcription_model: "gemini-3.5-transcribe",
    speech_provider: "elevenlabs", speech_model: "eleven_v3",
  });
  it("names the capability each saved default serves", () => {
    assert.deepEqual(tenantDefaultDomains(saved, "vertex", "gemini-3.8-flash"), ["text"]);
    assert.deepEqual(tenantDefaultDomains(saved, "vertex", "gemini-3.5-transcribe"), ["transcription"]);
    assert.deepEqual(tenantDefaultDomains(saved, "elevenlabs", "eleven_v3"), ["speech"]);
  });
  it("names every capability that shares one model", () => {
    const shared = defaults({ provider: "vertex", model: "gemini-3.8-flash", transcription_provider: "vertex", transcription_model: "gemini-3.8-flash" });
    assert.deepEqual(tenantDefaultDomains(shared, "vertex", "gemini-3.8-flash"), ["text", "transcription"]);
  });
  it("ignores the same model on another provider and models that are not defaults", () => {
    assert.deepEqual(tenantDefaultDomains(saved, "gemini", "gemini-3.8-flash"), []);
    assert.deepEqual(tenantDefaultDomains(saved, "vertex", "gemini-3.5-flash"), []);
  });
});

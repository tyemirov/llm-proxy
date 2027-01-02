// @ts-check
import { expect, test } from "@playwright/test";
import { startLocalManagementStack } from "./localManagementStack.mjs";

test("local TAuth provisioning keeps an unchanged tenant and activates a changed one", async () => {
  const stack = await startLocalManagementStack();
  try {
    const revision = await stack.configureTAuthTenant("LLM Proxy");
    expect(await stack.configureTAuthTenant("LLM Proxy")).toBe(revision);
    const changed = await stack.configureTAuthTenant("LLM Proxy renamed");
    expect(changed).toBeGreaterThan(revision);
    expect(await stack.configureTAuthTenant("LLM Proxy renamed")).toBe(changed);
  } finally {
    await stack.stop();
  }
});

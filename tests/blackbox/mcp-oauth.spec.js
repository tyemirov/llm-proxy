// @ts-check
import { expect, test } from "@playwright/test";
import { createHash, randomBytes } from "node:crypto";
import { spawn } from "node:child_process";
import { mkdtemp, writeFile, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { stripVTControlCharacters } from "node:util";
import { createInterface } from "node:readline";
import { localManagementProfile, startLocalManagementStack } from "./localManagementStack.mjs";

test("MCP OAuth login, consent, generation, refresh, and revocation", async ({ page, context }) => {
  const stack = await startLocalManagementStack();
  try {
    const endpoint = `${stack.llmProxyOrigin}/mcp`;
    const challengeResponse = await context.request.post(endpoint, {
      data: { jsonrpc: "2.0", id: 1, method: "initialize", params: {} },
    });
    expect(challengeResponse.status()).toBe(401);
    const metadataURL = `${stack.llmProxyOrigin}/.well-known/oauth-protected-resource/mcp`;
    expect(challengeResponse.headers()["www-authenticate"]).toBe(`Bearer resource_metadata="${metadataURL}", scope="llm-proxy:use"`);
    const metadataResponse = await context.request.get(metadataURL);
    expect(metadataResponse.status()).toBe(200);
    const metadata = await metadataResponse.json();
    expect(metadata.resource).toBe(endpoint);
    expect(metadata.authorization_servers).toEqual([stack.tAuthOrigin]);
    expect(metadata.scopes_supported).toEqual(["llm-proxy:use"]);
    // Native clients serialize the discovered resource as a URL before reconnecting.
    const resource = new URL(metadata.resource).href;
    expect(resource).toBe(endpoint);
    const callback = `${stack.frontendOrigin}/oauth/callback`;
    await page.route(`${callback}**`, (route) => route.fulfill({ status: 200, contentType: "text/html", body: "Authorization complete" }));
    const verifier = randomBytes(32).toString("base64url");
    const challenge = createHash("sha256").update(verifier).digest("base64url");
    const authorization = new URL(`${stack.tAuthOrigin}/oauth/authorize`);
    authorization.search = new URLSearchParams({ response_type: "code", client_id: "local-mcp-client", redirect_uri: callback, resource, scope: "llm-proxy:use", code_challenge: challenge, code_challenge_method: "S256", state: "local-acceptance" }).toString();
    await page.goto(authorization.href);
    await page.getByLabel("Email", { exact: true }).fill(localManagementProfile.operatorEmail);
    await page.getByLabel("Password", { exact: true }).fill(localManagementProfile.operatorPassword);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page.getByText("Local MCP Client", { exact: true })).toBeVisible();
    await page.locator('button[value="deny"]').click();
    await page.waitForURL(`${callback}**`);
    expect(new URL(page.url()).searchParams.get("error")).toBe("access_denied");
    await page.goto(authorization.href);
    await expect(page.getByText("Local MCP Client", { exact: true })).toBeVisible();
    await page.locator('button[value="approve"]').click();
    await page.waitForURL(`${callback}**`);
    const redirect = new URL(page.url());
    expect(redirect.searchParams.get("state")).toBe("local-acceptance");
    expect(redirect.searchParams.get("iss")).toBe(stack.tAuthOrigin);
    const tokenResponse = await context.request.post(`${stack.tAuthOrigin}/oauth/token`, { form: { grant_type: "authorization_code", client_id: "local-mcp-client", code: redirect.searchParams.get("code") || "", redirect_uri: callback, resource, code_verifier: verifier } });
    expect(tokenResponse.status()).toBe(200);
    const tokens = await tokenResponse.json();
    const accountResponse = await context.request.get(`${stack.llmProxyOrigin}/api/management/account`, { headers: { Origin: stack.frontendOrigin } });
    expect(accountResponse.status()).toBe(200);
    const account = await accountResponse.json();
    const tenantID = account.tenants[0].id;
    const created = await context.request.post(`${stack.llmProxyOrigin}/api/management/connections`, { headers: { Origin: stack.frontendOrigin, "Idempotency-Key": "mcp-fixture-connection" }, data: { name: "MCP fixture", provider: "openai", fields: { api_key: "local-mcp-provider-fixture" } } });
    expect(created.status()).toBe(201);
    const connection = await created.json();
    const assigned = await context.request.put(`${stack.llmProxyOrigin}/api/management/tenants/${tenantID}/connections/openai`, { headers: { Origin: stack.frontendOrigin }, data: { kind: 'account_connection', resource_id: connection.id } });
    expect(assigned.status()).toBe(200);
    const defaults = await context.request.put(`${stack.llmProxyOrigin}/api/management/tenants/${tenantID}/defaults`, { headers: { Origin: stack.frontendOrigin }, data: { provider: "openai", model: "gpt-6.2-sol", transcription_provider: "", transcription_model: "", system_prompt: "", reasoning_effort: "" } });
    expect(defaults.status()).toBe(200);
    await officialClient(stack.clientEnvironment, { endpoint, token: tokens.access_token, tenant_id: tenantID });
    await inspectorClient(stack.clientEnvironment, endpoint, tokens.access_token, tenantID);
    if (process.env.MCP_CODEX_BINARY) await codexClient(stack.clientEnvironment, endpoint, tokens.access_token, tenantID);
    const refreshResponse = await context.request.post(`${stack.tAuthOrigin}/oauth/token`, { form: { grant_type: "refresh_token", refresh_token: tokens.refresh_token, client_id: "local-mcp-client", resource } });
    expect(refreshResponse.status()).toBe(200);
    const refreshed = await refreshResponse.json();
    expect(refreshed.refresh_token !== tokens.refresh_token).toBe(true);
    await officialClient(stack.clientEnvironment, { endpoint, token: refreshed.access_token, tenant_id: tenantID });
    const revoke = await context.request.post(`${stack.tAuthOrigin}/oauth/revoke`, { form: { token: refreshed.refresh_token, token_type_hint: "refresh_token", client_id: "local-mcp-client" } });
    expect(revoke.status()).toBe(200);
    const rejectedRefresh = await context.request.post(`${stack.tAuthOrigin}/oauth/token`, { form: { grant_type: "refresh_token", refresh_token: refreshed.refresh_token, client_id: "local-mcp-client", resource } });
    expect(rejectedRefresh.status()).toBe(400);
    // TAuth access tokens remain valid until expiry after grant revocation.
    await officialClient(stack.clientEnvironment, { endpoint, token: refreshed.access_token, tenant_id: tenantID });
  } finally {
    await stack.stop();
  }
});

/** @param {NodeJS.ProcessEnv} environment @param {string} endpoint @param {string} token @param {string} tenantID */
async function inspectorClient(environment, endpoint, token, tenantID) {
  const directory = await mkdtemp(path.join(os.tmpdir(), "llm-proxy-inspector-"));
  try {
    const config = path.join(directory, "servers.json");
    await writeFile(config, JSON.stringify({ mcpServers: { local: { type: "http", url: endpoint, protocolEra: "modern", headers: { Authorization: `Bearer ${token}` } } } }));
    for (const method of ["tools/list", "tools/call", "resources/read"]) {
      const args = ["--cli", "--config", config, "--server", "local", "--method", method, "--format", "json", "--stored-auth-only"];
      if (method === "tools/call") args.push("--tool-name", "llm_proxy.generate_text", "--tool-args-json", JSON.stringify({tenant_id: tenantID, messages: [{role: "user", content: "Inspector acceptance"}]}));
      if (method === "resources/read") args.push("--uri", `llm-proxy://tenants/${tenantID}/routes`);
      const child = spawn("node_modules/.bin/mcp-inspector", args, { env: { ...environment, MCP_CLIENT_CONFIG_PATH: path.join(directory, "client.json"), MCP_OAUTH_STATE_FILE: path.join(directory, "oauth.json") }, stdio: ["ignore", "pipe", "pipe"] });
      let output = "";
      child.stdout.on("data", chunk => { output += chunk.toString(); });
      child.stderr.on("data", chunk => { output += chunk.toString(); });
      const status = await new Promise((resolve, reject) => { child.once("error", reject); child.once("exit", resolve); });
      expect(status, output.replaceAll(token, "[redacted]")).toBe(0);
      expect(output).toContain(method === "tools/call" ? "Local MCP answer" : method === "tools/list" ? "llm_proxy.list_tenants" : "routes");
    }
    const openCodeConfig = path.join(directory, "opencode.json");
    await writeFile(openCodeConfig, JSON.stringify({ mcp: { local: { type: "remote", url: endpoint, headers: { Authorization: `Bearer ${token}` }, oauth: false } } }));
    const architecture = process.arch === "x64" ? "x64" : process.arch;
    const binary = path.resolve(`node_modules/opencode-${process.platform}-${architecture}/bin/opencode`);
    const child = spawn(binary, ["mcp", "list"], { cwd: directory, env: { ...environment, OPENCODE_CONFIG: openCodeConfig, XDG_CONFIG_HOME: path.join(directory, "config"), XDG_DATA_HOME: path.join(directory, "data"), XDG_CACHE_HOME: path.join(directory, "cache"), OPENCODE_DISABLE_AUTOUPDATE: "true", OPENCODE_DISABLE_MODELS_FETCH: "true", OPENCODE_DISABLE_DEFAULT_PLUGINS: "true" }, stdio: ["ignore", "pipe", "pipe"] });
    let output = "";
    child.stdout.on("data", chunk => { output += chunk.toString(); });
    child.stderr.on("data", chunk => { output += chunk.toString(); });
    const status = await new Promise((resolve, reject) => { child.once("error", reject); child.once("exit", resolve); });
    expect(status, output.replaceAll(token, "[redacted]")).toBe(0);
    expect(stripVTControlCharacters(output).replaceAll(token, "[redacted]")).toContain("local connected");
  } finally { await rm(directory, {recursive: true, force: true}); }
}

/** @param {NodeJS.ProcessEnv} environment @param {{endpoint: string, token: string, tenant_id: string}} input */
async function officialClient(environment, input) {
  const child = spawn("go", ["run", "./tests/mcp-client"], { env: environment, stdio: ["pipe", "pipe", "pipe"] });
  let output = "";
  child.stdout.on("data", (chunk) => { output += chunk.toString(); });
  child.stderr.on("data", (chunk) => { output += chunk.toString(); });
  child.stdin.end(JSON.stringify(input));
  const status = await new Promise((resolve, reject) => {
    child.once("error", reject);
    child.once("exit", resolve);
  });
  expect(status, output).toBe(0);
  expect(output).toContain("MCP OAuth discovery and generation passed");
}

/** @param {NodeJS.ProcessEnv} environment @param {string} endpoint @param {string} token @param {string} tenantID */
async function codexClient(environment, endpoint, token, tenantID) {
  const directory = await mkdtemp(path.join(os.tmpdir(), "llm-proxy-codex-"));
  const config = `mcp_servers={local={url=${JSON.stringify(endpoint)},bearer_token_env_var="MCP_ACCEPTANCE_TOKEN"}}`;
  const child = spawn(process.env.MCP_CODEX_BINARY, ["-c", config, "app-server", "--stdio"], {
    cwd: directory, env: { ...environment, MCP_ACCEPTANCE_TOKEN: token }, stdio: ["pipe", "pipe", "pipe"],
  });
  const lines = createInterface({ input: child.stdout });
  let diagnostics = "";
  child.stderr.on("data", (chunk) => { diagnostics += chunk.toString(); });
  const pending = new Map();
  let sequence = 0;
  lines.on("line", (line) => {
    const message = JSON.parse(line);
    const request = pending.get(message.id);
    if (request) {
      pending.delete(message.id);
      if (message.error) request.reject(new Error(JSON.stringify(message.error).replaceAll(token, "[redacted]")));
      else request.resolve(message.result);
    }
  });
  const rejectPending = (error) => { for (const request of pending.values()) request.reject(error); pending.clear(); };
  child.once("error", rejectPending);
  const exited = new Promise((resolve) => child.once("exit", (status) => {
    rejectPending(new Error(`Codex exited ${status}: ${diagnostics.replaceAll(token, "[redacted]")}`));
    resolve(status);
  }));
  const rpc = (method, params) => new Promise((resolve, reject) => {
    const id = ++sequence;
    pending.set(id, { resolve, reject });
    child.stdin.write(`${JSON.stringify({ id, method, params })}\n`);
  });
  try {
    await rpc("initialize", { clientInfo: { name: "llm-proxy-acceptance", version: "1" }, capabilities: { experimentalApi: true } });
    child.stdin.write(`${JSON.stringify({ method: "initialized", params: {} })}\n`);
    const session = await rpc("thread/start", { ephemeral: true, cwd: directory });
    const threadId = session.thread.id;
    const inventory = await rpc("mcpServerStatus/list", { threadId, limit: 100 });
    const local = inventory.data.find((server) => server.name === "local");
    expect(local?.runtimeStatus, diagnostics.replaceAll(token, "[redacted]")).toBe("connected");
    const call = (tool, args) => rpc("mcpServer/tool/call", { threadId, server: "local", tool, arguments: args });
    const tenants = await call("llm_proxy.list_tenants", {});
    expect(tenants.isError).not.toBe(true);
    expect(tenants.structuredContent.tenants.map((tenant) => tenant.id)).toContain(tenantID);
    const routes = await rpc("mcpServer/resource/read", { threadId, server: "local", uri: `llm-proxy://tenants/${tenantID}/routes` });
    expect(JSON.stringify(routes)).toContain("openai");
    const generated = await call("llm_proxy.generate_text", { tenant_id: tenantID, messages: [{role: "user", content: "Codex acceptance"}] });
    expect(generated.isError).not.toBe(true);
    expect(generated.structuredContent.text).toBe("Local MCP answer");
    expect(generated.structuredContent.request_id).toBeTruthy();
  } finally {
    child.kill("SIGTERM");
    await exited;
    lines.close();
    await rm(directory, { recursive: true, force: true });
  }
}

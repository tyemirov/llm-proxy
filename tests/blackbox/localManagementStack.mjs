// @ts-check
import * as yaml from "js-yaml";
import { spawn } from "node:child_process";
import { generateKeyPairSync, randomBytes } from "node:crypto";
import { createReadStream } from "node:fs";
import { mkdtemp, readFile, rename, rm, stat, writeFile } from "node:fs/promises";
import http from "node:http";
import https from "node:https";
import os from "node:os";
import path from "node:path";
import tls from "node:tls";
import { fileURLToPath } from "node:url";
import { createPasswordAccount, localConsole, provisionTenant, resolvePlaceholders, signInOwner, startVerificationInbox } from "../../scripts/local_tauth_tenant.mjs";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const siteRoot = path.join(repoRoot, "site");
const protocolRoot = path.join(repoRoot, "tests/testdata/protocol");
const tAuthModulePath = "github.com/tyemirov/tauth";
const tAuthModulePackage = `${tAuthModulePath}/cmd/server`;
const localHost = "localhost";
const inboxHost = "127.0.0.1";
// TAuth requires account email links on a public domain and a tenant origin. The tests read only the tokens.
const accountLinkOrigin = "https://llm-proxy-accounts.invalid";
const sessionCookieName = "app_session_llm_proxy";
const refreshCookieName = "app_refresh_llm_proxy";
const tenantID = "llm-proxy";
const operatorEmail = "operator@example.com";
const secondOperatorEmail = "second-operator@example.com";
const operatorPassword = "llm-proxy-local-password";
const jwtSigningKey = "llm-proxy-local-blackbox-signing-key-2026-07-13";
const googleClientID = "local-blackbox.apps.googleusercontent.com";
const providerKeyEncryptionKey = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=";
const tAuthConsoleOwner = Object.freeze({ email: "owner@tauth-console.invalid", password: "llm-proxy-blackbox-owner", displayName: "Black-box owner" });
// Each stack adds its own authority to this set, so an earlier one with the same name does not stay.
const systemCertificates = Object.freeze(tls.getCACertificates("default"));
const startupTimeoutMilliseconds = 30000;
const processExitTimeoutMilliseconds = 5000;

const mimeTypes = Object.freeze({
  ".css": "text/css",
  ".html": "text/html",
  ".js": "application/javascript",
  ".json": "application/json",
  ".svg": "image/svg+xml",
  ".txt": "text/plain",
  ".xml": "application/xml",
  ".yaml": "application/yaml",
});

export const localManagementProfile = Object.freeze({
  tenantID,
  sessionCookieName,
  refreshCookieName,
  operatorEmail,
  secondOperatorEmail,
  operatorPassword,
});

export async function startLocalManagementStack(authRouting = "frontend", {adminEmails = [], payments, hosted, configureCatalog, responses} = {}) {
  if (!["frontend", "direct"].includes(authRouting)) throw new Error(`auth_routing_invalid:${authRouting}`);
  const temporaryDirectory = await mkdtemp(path.join(os.tmpdir(), "llm-proxy-management-blackbox-"));
  const tAuthBinaryPath = path.join(temporaryDirectory, "tauth");
  const llmProxyBinaryPath = path.join(temporaryDirectory, "llm-proxy");
  const serviceProcesses = [];
  const portLeases = [];
  const edgeServers = [];
  let inbox;

  try {
    await buildTAuthBinary(tAuthBinaryPath, temporaryDirectory);
    await buildBinary(llmProxyBinaryPath, "./cmd/cli");

    const certificate = await createLocalCertificate(path.join(temporaryDirectory, "tls"));
    const frontend = await startFrontendServer(certificate, responses);
    edgeServers.push(frontend.server);
    const tAuthLease = await reserveLocalPort();
    portLeases.push(tAuthLease);
    const llmProxyLease = await reserveLocalPort();
    portLeases.push(llmProxyLease);
    const tAuthPort = tAuthLease.port;
    const llmProxyPort = llmProxyLease.port;
    const tAuthServiceOrigin = `http://${localHost}:${tAuthPort}`;
    const llmProxyServiceOrigin = `http://${localHost}:${llmProxyPort}`;
    const tAuthEdge = await startEdgeServer(certificate, tAuthServiceOrigin);
    edgeServers.push(tAuthEdge.server);
    const llmProxyEdge = await startEdgeServer(certificate, llmProxyServiceOrigin);
    edgeServers.push(llmProxyEdge.server);
    const frontendOrigin = `https://${localHost}:${frontend.port}`;
    const tAuthOrigin = `https://${localHost}:${tAuthEdge.port}`;
    const llmProxyOrigin = `https://${localHost}:${llmProxyEdge.port}`;
    frontend.setManagementAPIOrigin(llmProxyServiceOrigin);
    frontend.setTAuthOrigin(tAuthServiceOrigin);

    inbox = await startVerificationInbox({ host: inboxHost, port: 0 });
    const tAuthConfigPath = path.join(temporaryDirectory, "tauth-config.yaml");
    await writeFile(tAuthConfigPath, await tAuthServiceConfig(tAuthPort, inbox.port, temporaryDirectory), { mode: 0o600 });
    const tAuthEnvironment = tAuthEnvironmentValues(frontendOrigin, llmProxyOrigin);

    const protocolConfig = await readFile(path.join(protocolRoot, "config.yml"), "utf8");
    let llmProxyConfig = protocolConfig.replace("  port: 8080\n", `  port: ${llmProxyPort}\n`);
    if (llmProxyConfig === protocolConfig) {
      throw new Error("llm_proxy_blackbox_port_contract_missing");
    }
    const capacityConfig = yaml.load(llmProxyConfig);
    capacityConfig.server.asset_store_path = path.join(temporaryDirectory, "assets");
    capacityConfig.payments = payments ?? null;
    if (hosted) capacityConfig.hosted = hosted;
    capacityConfig.server.upstream_capacity.origins = capacityConfig.server.upstream_capacity.origins.filter(rule => rule.origin !== "https://api.fal.ai");
    capacityConfig.server.upstream_capacity.origins.push({origin: frontendOrigin, active: 4, queued: 24});
    llmProxyConfig = yaml.dump(capacityConfig);
    const protocolCatalog = await readFile(path.join(protocolRoot, "providers.yml"), "utf8");
    const providerCatalog = protocolCatalog.replace(
      "            default_base_url: https://api.openai.com/v1\n            path: /responses\n",
      `            default_base_url: ${frontendOrigin}/v1\n            path: /responses\n`,
    );
    if (providerCatalog === protocolCatalog) {
      throw new Error("llm_proxy_blackbox_openai_transport_contract_missing");
    }
    const speechCatalog = yaml.load(providerCatalog);
    speechCatalog.providers.find(provider => provider.id === "fal").transports.find(transport => transport.id === "account").endpoint.default_base_url = frontendOrigin;
    speechCatalog.providers.find(provider => provider.id === "elevenlabs").transports.find(transport => transport.id === "subscription").endpoint.default_base_url = frontendOrigin;
    const speechProvider = structuredClone(speechCatalog.providers.find(provider => provider.id === "dictator"));
    const transcription = speechProvider.offerings.find(offering =>
      offering.operations.includes("audio_transcription") && !offering.default_operations?.includes("audio_transcription")
    );
    const speechModel = structuredClone(speechCatalog.models.find(model => model.id === transcription.model));
    speechProvider.id = "speech-fixture";
    speechProvider.label = "Second speech provider";
    speechProvider.api_service_label = "Second speech service";
    speechModel.id = "speech-fixture-v1";
    for (const field of speechProvider.fields) {
      if (field.id === "grpc_address") { field.id = "speech_endpoint"; field.label = "Speech endpoint"; }
      if (field.id === "grpc_auth_token") { field.id = "speech_bearer"; field.label = "Speech bearer credential"; }
    }
    speechProvider.transports[0].endpoint.setting_field = "speech_endpoint";
    speechProvider.transports[0].components.authentication.field = "speech_bearer";
    // Only the Dictator provider accepts Higgs control tokens.
    for (const control of speechProvider.offerings.flatMap(offering => offering.controls ?? [])) {
      if (control.id === "text_format") control.values = ["plain"];
    }
    // A second provider can choose its own public identifier for the same native engine.
    transcription.model = speechModel.id;
    speechCatalog.models.push(speechModel);
    speechCatalog.providers.push(speechProvider);
    const resourceProvider = structuredClone(speechProvider);
    resourceProvider.id = "resource-fixture";
    resourceProvider.label = "Resource fixture";
    resourceProvider.offerings = [];
    speechCatalog.providers.push(resourceProvider);
    const mediaProvider = structuredClone(speechCatalog.providers.find(provider => provider.id === "xai"));
    mediaProvider.id = "media-fixture";
    mediaProvider.label = "Media fixture";
    mediaProvider.api_service_label = "Media fixture API";
    mediaProvider.aliases = [];
    mediaProvider.fields = [mediaProvider.fields[0]];
    mediaProvider.fields[0].id = "media_token";
    mediaProvider.fields[0].label = "Media account token";
    delete mediaProvider.fields[0].environment;
    mediaProvider.offerings = mediaProvider.offerings.filter(offering => offering.operations.includes("video_generation"));
    mediaProvider.transports = mediaProvider.transports.filter(transport => transport.id === mediaProvider.offerings[0].transport);
    mediaProvider.transports[0].components.authentication.field = "media_token";
    mediaProvider.transports.push({
      id: "account",
      endpoint: {protocol: "http", method: "GET", default_base_url: frontendOrigin, path: "/provider-account"},
      components: {
        request_codec: {id: "json_resource"}, response_codec: {id: "json_resource"},
        authentication: {kind: "header", field: "media_token", header: "X-Media-Token", prefix: ""},
        execution: {id: "read_only"},
      },
    });
    mediaProvider.verification = {transport: "account"};
    speechCatalog.providers.push(mediaProvider);
    if (configureCatalog) configureCatalog(speechCatalog);
    const llmProxyConfigPath = path.join(temporaryDirectory, "llm-proxy-config.yml");
    await writeFile(llmProxyConfigPath, llmProxyConfig, { mode: 0o600 });
    await writeFile(path.join(temporaryDirectory, "providers.yml"), yaml.dump(speechCatalog), { mode: 0o600 });

    await runCommand(
      tAuthBinaryPath,
      ["--config", tAuthConfigPath, "console-bootstrap", "--tenant-file", path.join(repoRoot, "configs/tauth.console.local.yml")],
      repoRoot,
      tAuthEnvironment,
    );
    await tAuthLease.release();
    const tAuthProcess = startService("tauth", tAuthBinaryPath, ["--config", tAuthConfigPath], tAuthEnvironment);
    serviceProcesses.push(tAuthProcess);
    await waitForHTTP(`${tAuthServiceOrigin}/auth/session`, {
      Origin: localConsole.origin,
      "X-Requested-With": "XMLHttpRequest",
      "X-TAuth-Tenant": localConsole.tenantID,
    }, tAuthProcess);
    const ownerHeaders = await signInOwner({ tauthOrigin: tAuthOrigin, owner: tAuthConsoleOwner, inbox });
    const configureTAuthTenant = async (displayName) => provisionTenant({
      tauthOrigin: tAuthOrigin,
      ownerHeaders,
      contribution: await tAuthTenantContribution(frontendOrigin, tAuthEnvironment, displayName),
    });
    await configureTAuthTenant("LLM Proxy");
    const operatorAvatarURL = `${frontendOrigin}/assets/llm-proxy/img/llm-proxy-icon.svg`;
    for (const [email, displayName] of [[operatorEmail, "Local Operator"], [secondOperatorEmail, "Second Local Operator"]]) {
      await createPasswordAccount({
        tauthOrigin: tAuthOrigin,
        tenant: { tenantID, origin: frontendOrigin },
        account: { email, password: operatorPassword, displayName, avatarURL: operatorAvatarURL },
        inbox,
      });
    }

    await llmProxyLease.release();
    const llmProxyProcess = startService(
      "llm-proxy",
      llmProxyBinaryPath,
      ["--config", llmProxyConfigPath],
      {...llmProxyEnvironment(frontendOrigin, authRouting === "frontend" ? frontendOrigin : tAuthOrigin, llmProxyOrigin, temporaryDirectory), ...certificate.trustEnvironment, LLM_PROXY_MANAGEMENT_ADMIN_EMAILS: JSON.stringify(adminEmails)},
    );
    serviceProcesses.push(llmProxyProcess);
    await waitForHTTP(`${llmProxyServiceOrigin}/config-ui.yaml`, {}, llmProxyProcess, 200);

    return {
      frontendOrigin,
      providerRequests: frontend.providerRequests,
      tAuthOrigin: authRouting === "frontend" ? frontendOrigin : tAuthOrigin,
      llmProxyOrigin,
      clientEnvironment: { ...process.env, ...certificate.trustEnvironment },
      serviceOutput: () => llmProxyProcess.output.value(),
      configureTAuthTenant,
      async stop() {
        await stopStack(edgeServers, serviceProcesses, temporaryDirectory, portLeases, inbox);
      },
    };
  } catch (error) {
    await stopStack(edgeServers, serviceProcesses, temporaryDirectory, portLeases, inbox);
    throw error;
  }
}

async function buildBinary(outputPath, packagePath) {
  await runCommand("go", ["build", "-o", outputPath, packagePath], repoRoot);
}

async function buildTAuthBinary(outputPath, temporaryDirectory) {
  const installDirectory = path.join(temporaryDirectory, "tauth-install");
  const version = (await runCommand("go", ["list", "-m", "-f", "{{.Version}}", tAuthModulePath], repoRoot)).trim();
  await runCommand(
    "go",
    ["install", `${tAuthModulePackage}@${version}`],
    repoRoot,
    { ...process.env, GOBIN: installDirectory },
  );
  await rename(path.join(installDirectory, "server"), outputPath);
}

async function runCommand(command, argumentsList, workingDirectory, environment = process.env) {
  const childProcess = spawn(command, argumentsList, {
    cwd: workingDirectory,
    env: environment,
    stdio: ["ignore", "pipe", "pipe"],
  });
  const output = collectOutput(childProcess);
  const exitCode = await new Promise((resolve, reject) => {
    childProcess.once("error", reject);
    childProcess.once("exit", resolve);
  });
  if (exitCode !== 0) {
    throw new Error(`${command}_failed: exit=${exitCode}\n${output.value()}`);
  }
  return output.value();
}

function startService(name, binaryPath, argumentsList, environment = process.env) {
  const childProcess = spawn(binaryPath, argumentsList, {
    cwd: repoRoot,
    env: environment,
    stdio: ["ignore", "pipe", "pipe"],
  });
  const output = collectOutput(childProcess);
  childProcess.once("error", (error) => {
    output.append(`${name}_spawn_error: ${error.message}`);
  });
  return { name, childProcess, output };
}

function collectOutput(childProcess) {
  let bufferedOutput = "";
  const append = (chunk) => {
    bufferedOutput = `${bufferedOutput}${String(chunk)}`.slice(-20000);
  };
  childProcess.stdout.on("data", append);
  childProcess.stderr.on("data", append);
  return {
    append,
    value: () => bufferedOutput,
  };
}

async function waitForHTTP(url, headers, serviceProcess, expectedStatus) {
  const deadline = Date.now() + startupTimeoutMilliseconds;
  let lastError = "service_not_ready";
  while (Date.now() < deadline) {
    if (serviceProcess.childProcess.exitCode !== null) {
      throw new Error(
        `${serviceProcess.name}_exited_before_ready: exit=${serviceProcess.childProcess.exitCode}\n${serviceProcess.output.value()}`,
      );
    }
    try {
      const response = await fetch(url, { headers });
      if (expectedStatus === undefined || response.status === expectedStatus) {
        return;
      }
      lastError = `status=${response.status}`;
    } catch (error) {
      lastError = error instanceof Error ? error.message : String(error);
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(`${serviceProcess.name}_startup_timeout: ${lastError}\n${serviceProcess.output.value()}`);
}

async function reserveLocalPort() {
  const server = http.createServer();
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, resolve);
  });
  const address = server.address();
  if (!address || typeof address === "string") {
    await closeHTTPServer(server);
    throw new Error("local_port_reservation_failed");
  }
  const { port } = address;
  return { port, release: () => closeHTTPServer(server) };
}

// Uses the certificate function of make up. This process trusts the result, and child processes get it in their environment.
async function createLocalCertificate(directory) {
  const script = path.join(repoRoot, "scripts/local_orchestration.sh");
  await runCommand("bash", ["-c", 'set -euo pipefail; source "$1"; local_orchestration_prepare_certificate "$2"', "local-certificate", script, directory], repoRoot);
  const authorityPath = path.join(directory, "local-ca.pem");
  tls.setDefaultCACertificates([...systemCertificates, await readFile(authorityPath, "utf8")]);
  return {
    cert: await readFile(path.join(directory, "localhost.pem")),
    key: await readFile(path.join(directory, "localhost.key")),
    trustEnvironment: {
      NODE_EXTRA_CA_CERTS: authorityPath,
      SSL_CERT_FILE: authorityPath,
      // Go 1.26 modules ignore SSL_CERT_FILE on macOS without this setting.
      GODEBUG: "x509sslcertoverrideplatform=1",
    },
  };
}

async function listenTLS({ cert, key }, handler) {
  const server = https.createServer({ cert, key }, handler);
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, () => resolve(undefined));
  });
  const address = server.address();
  if (!address || typeof address === "string") throw new Error("edge_server_address_missing");
  return { server, port: address.port };
}

// Terminates HTTPS in front of one service, as Caddy does in configs/Caddyfile.local.
function startEdgeServer(certificate, serviceOrigin) {
  return listenTLS(certificate, (request, response) => {
    proxyRequest(request, response, serviceOrigin).catch(() => response.writeHead(502).end("Bad Gateway"));
  });
}

async function startFrontendServer(certificate, responses) {
  let managementAPIOrigin = "";
  let tAuthOrigin = "";
  const providerRequests = [];
  const { server, port } = await listenTLS(certificate, (request, response) => {
    void handleFrontendRequest(request, response, managementAPIOrigin, tAuthOrigin, responses, providerRequests);
  });
  return {
    server,
    providerRequests,
    port,
    setManagementAPIOrigin(origin) {
      managementAPIOrigin = origin;
    },
    setTAuthOrigin(origin) {
      tAuthOrigin = origin;
    },
  };
}

async function handleFrontendRequest(request, response, managementAPIOrigin, tAuthOrigin, responses, providerRequests) {
  try {
    const requestURL = new URL(request.url || "/", "http://localhost");
    if (requestURL.pathname === "/assets/llm-proxy/js/brandIconMappings.json") {
      const mappings = JSON.parse(await readFile(path.join(protocolRoot, "brandIconMappings.json"), "utf8"));
      response.writeHead(200, {"content-type": "application/json"});
      response.end(JSON.stringify({
        families: mappings.families,
        providers: { ...mappings.providers, "speech-fixture": null, "media-fixture": null, "resource-fixture": null },
      }));
      return;
    }
    if (requestURL.pathname === "/config-ui.yaml") {
      if (!managementAPIOrigin) {
        throw new Error("management_api_origin_not_ready");
      }
      const upstreamResponse = await fetch(`${managementAPIOrigin}/config-ui.yaml`);
      response.writeHead(upstreamResponse.status, {
        "content-type": upstreamResponse.headers.get("content-type") || mimeTypes[".yaml"],
      });
      response.end(Buffer.from(await upstreamResponse.arrayBuffer()));
      return;
    }
    if (requestURL.pathname === "/auth" || requestURL.pathname.startsWith("/auth/") || requestURL.pathname === "/me" || requestURL.pathname.startsWith("/oauth/") || requestURL.pathname.startsWith("/.well-known/")) {
      if (!tAuthOrigin) {
        throw new Error("tauth_origin_not_ready");
      }
      await proxyRequest(request, response, tAuthOrigin);
      return;
    }
    if (requestURL.pathname === "/v1/models/pricing") {
      response.writeHead(request.headers.authorization === "Key local-fal-key" ? 200 : 401, {"Content-Type": "application/json"});
      response.end(JSON.stringify({prices: []}));
      return;
    }
    if (requestURL.pathname === "/v1/user/subscription") {
      const accepted = request.method === "GET" && request.headers["xi-api-key"] === "local-eleven-key";
      response.writeHead(accepted ? 200 : 401, {"Content-Type": "application/json"});
      response.end(JSON.stringify({tier: "creator", status: "active"}));
      return;
    }
    if (requestURL.pathname === "/provider-account") {
      const accepted = request.method === "GET" && request.headers["x-media-token"] === "browser-media-token";
      response.writeHead(accepted ? 200 : 401, { "content-type": mimeTypes[".json"] });
      response.end(accepted ? '{"subscription":"active"}' : '{}');
      return;
    }
    if (request.method === "POST" && requestURL.pathname === "/v1/responses") {
      const chunks=[];
      for await (const chunk of request) chunks.push(chunk);
      providerRequests.push({authorization:request.headers.authorization,body:JSON.parse(Buffer.concat(chunks).toString('utf8'))});
      response.writeHead(200, { "content-type": mimeTypes[".json"] });
      response.end(JSON.stringify(responses || { id: "resp_local_provider_key_verification", status: "completed", output_text: "Local MCP answer", usage: { input_tokens: 2, output_tokens: 3, total_tokens: 5 } }));
      return;
    }

    const requestedPath = decodeURIComponent(requestURL.pathname);
    const relativePath = requestedPath === "/" ? "index.html" : requestedPath.slice(1);
    let filePath = path.resolve(siteRoot, relativePath);
    if (filePath !== siteRoot && !filePath.startsWith(`${siteRoot}${path.sep}`)) {
      response.writeHead(403);
      response.end("Forbidden");
      return;
    }
    const fileStats = await stat(filePath);
    if (fileStats.isDirectory()) {
      filePath = path.join(filePath, "index.html");
    }
    const extension = path.extname(filePath);
    response.writeHead(200, { "content-type": mimeTypes[extension] || "application/octet-stream" });
    createReadStream(filePath).pipe(response);
  } catch (error) {
    const statusCode = error && typeof error === "object" && "code" in error && error.code === "ENOENT" ? 404 : 502;
    response.writeHead(statusCode);
    response.end(statusCode === 404 ? "Not Found" : "Bad Gateway");
  }
}

async function proxyRequest(request, response, upstreamOrigin) {
  const upstreamURL = new URL(request.url || "/", upstreamOrigin);
  await new Promise((resolve, reject) => {
    const upstreamRequest = http.request(upstreamURL, {
      method: request.method,
      headers: {
        ...request.headers,
        "x-forwarded-proto": "https",
      },
    }, (upstreamResponse) => {
      response.writeHead(upstreamResponse.statusCode || 502, upstreamResponse.headers);
      upstreamResponse.pipe(response);
      upstreamResponse.once("end", resolve);
    });
    upstreamRequest.once("error", reject);
    request.pipe(upstreamRequest);
  });
}

async function tAuthServiceConfig(port, inboxPort, temporaryDirectory) {
  const config = yaml.load(await readFile(path.join(repoRoot, "configs/tauth.local.yml"), "utf8"));
  config.server.listen_addr = `:${port}`;
  config.server.database_url = `sqlite://${path.join(temporaryDirectory, "tauth.db")}`;
  config.server.trusted_proxy_hosts = [localHost];
  config.email_delivery.server_address = `${inboxHost}:${inboxPort}`;
  return yaml.dump(config);
}

function tAuthEnvironmentValues(frontendOrigin, llmProxyOrigin) {
  const oauthKey = generateKeyPairSync("ec", { namedCurve: "prime256v1" }).privateKey.export({ type: "pkcs8", format: "pem" });
  return {
    ...process.env,
    TAUTH_TENANT_ENCRYPTION_KEY: randomBytes(32).toString("base64"),
    TAUTH_CONSOLE_JWT_SIGNING_KEY: randomBytes(32).toString("hex"),
    TAUTH_OAUTH_ES256_PRIVATE_KEY_BASE64: Buffer.from(oauthKey).toString("base64"),
    LLM_PROXY_MANAGEMENT_PUBLIC_ORIGIN: frontendOrigin,
    LLM_PROXY_MANAGEMENT_PROXY_ORIGIN: llmProxyOrigin,
    LLM_PROXY_MANAGEMENT_TAUTH_TENANT_ID: tenantID,
    LLM_PROXY_MANAGEMENT_GOOGLE_CLIENT_ID: googleClientID,
    LLM_PROXY_MANAGEMENT_JWT_SIGNING_KEY: jwtSigningKey,
    LLM_PROXY_MANAGEMENT_SESSION_COOKIE_NAME: sessionCookieName,
    LLM_PROXY_LOCAL_TAUTH_REFRESH_COOKIE_NAME: refreshCookieName,
  };
}

// The browser tests add password accounts and one native OAuth client to the local tenant.
async function tAuthTenantContribution(frontendOrigin, environment, displayName) {
  const template = JSON.parse(await readFile(path.join(repoRoot, "configs/tauth.tenant.local.json"), "utf8"));
  const contribution = resolvePlaceholders(template, environment);
  const { tenant } = contribution.desired;
  tenant.display_name = displayName;
  tenant.origins.push(accountLinkOrigin);
  tenant.password_auth = { enabled: true };
  tenant.account_management = {
    enabled: true,
    password_signup: { enabled: true },
    email_verification_ttl: "30m",
    email_delivery: {
      api_key: { resource: "private", output: "email-delivery-api-key" },
      email_verification_url: `${accountLinkOrigin}/verify-email`,
      password_reset_url: `${accountLinkOrigin}/reset-password`,
      password_link_url: `${accountLinkOrigin}/link-password`,
    },
    password_reset_ttl: "15m",
  };
  contribution.outputs["email-delivery-api-key"] = { value: "local-only" };
  tenant.oauth.clients = [{
    id: "local-mcp-client",
    display_name: "Local MCP Client",
    application_type: "native",
    redirect_uris: [`${frontendOrigin}/oauth/callback`],
    grants: [{ resource: tenant.oauth.resources[0].identifier, scopes: ["llm-proxy:use"] }],
  }];
  return contribution;
}

function llmProxyEnvironment(frontendOrigin, tAuthOrigin, llmProxyOrigin, temporaryDirectory) {
  return {
    ...process.env,
    LLM_PROXY_QUALIFICATION_BUDGET: "null",
    LLM_PROXY_MANAGEMENT_PUBLIC_ORIGIN: frontendOrigin,
    LLM_PROXY_MANAGEMENT_LOOPBACK_ORIGIN: frontendOrigin,
    LLM_PROXY_MANAGEMENT_LOCALHOST_ORIGIN: frontendOrigin,
    LLM_PROXY_MANAGEMENT_UI_DESCRIPTION: "Local black-box",
    LLM_PROXY_MANAGEMENT_ADMIN_EMAILS: "[]",
    LLM_PROXY_MANAGEMENT_TAUTH_URL: tAuthOrigin,
    LLM_PROXY_MANAGEMENT_TAUTH_TENANT_ID: tenantID,
    LLM_PROXY_MANAGEMENT_GOOGLE_CLIENT_ID: googleClientID,
    LLM_PROXY_MANAGEMENT_TAUTH_LOGIN_PATH: "/auth/google",
    LLM_PROXY_MANAGEMENT_TAUTH_LOGOUT_PATH: "/auth/logout",
    LLM_PROXY_MANAGEMENT_TAUTH_NONCE_PATH: "/auth/nonce",
    LLM_PROXY_MANAGEMENT_TAUTH_SESSION_PATH: "/auth/session",
    LLM_PROXY_MANAGEMENT_JWT_SIGNING_KEY: jwtSigningKey,
    LLM_PROXY_MANAGEMENT_JWT_ISSUER: "tauth",
    LLM_PROXY_MANAGEMENT_SESSION_COOKIE_NAME: sessionCookieName,
    LLM_PROXY_MANAGEMENT_DATABASE_PATH: path.join(temporaryDirectory, "management.sqlite"),
    LLM_PROXY_MANAGEMENT_PROVIDER_KEY_ENCRYPTION_KEY: providerKeyEncryptionKey,
    LLM_PROXY_MANAGEMENT_API_ORIGIN: llmProxyOrigin,
    LLM_PROXY_MANAGEMENT_PROXY_ORIGIN: llmProxyOrigin,
  };
}

async function stopStack(edgeServers, serviceProcesses, temporaryDirectory, portLeases, inbox) {
  const leaseResults = await Promise.allSettled(portLeases.map(lease => lease.release()));
  for (const server of edgeServers) {
    server.closeAllConnections();
    await closeHTTPServer(server);
  }
  for (const serviceProcess of [...serviceProcesses].reverse()) {
    await stopService(serviceProcess);
  }
  if (inbox) await inbox.close();
  await rm(temporaryDirectory, { force: true, recursive: true });
  const failedLease = leaseResults.find(result => result.status === "rejected");
  if (failedLease) throw failedLease.reason;
}

async function stopService(serviceProcess) {
  const { childProcess } = serviceProcess;
  if (childProcess.exitCode !== null) {
    return;
  }
  childProcess.kill("SIGTERM");
  const exited = await Promise.race([
    new Promise((resolve) => childProcess.once("exit", () => resolve(true))),
    new Promise((resolve) => setTimeout(() => resolve(false), processExitTimeoutMilliseconds)),
  ]);
  if (!exited && childProcess.exitCode === null) {
    childProcess.kill("SIGKILL");
    await new Promise((resolve) => childProcess.once("exit", resolve));
  }
}

async function closeHTTPServer(server) {
  if (!server.listening) {
    return;
  }
  await new Promise((resolve, reject) => {
    server.close((error) => {
      if (error) {
        reject(error);
        return;
      }
      resolve();
    });
  });
}

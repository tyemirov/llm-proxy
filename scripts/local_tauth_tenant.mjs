// @ts-check
// Creates or updates the local LLM Proxy tenant through the TAuth management API.
// Node built-in modules only: the local Compose stack runs this file without node_modules.
import { randomUUID } from "node:crypto";
import { readFile } from "node:fs/promises";
import http2 from "node:http2";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const consoleTenantID = "tauth-console";
const consoleSessionCookie = "tauth_console_session";
const appName = "LLM Proxy local";
const credentialOperations = Object.freeze(["read", "configure", "activate"]);
const paths = Object.freeze({
  login: "/auth/password/login",
  signup: "/auth/password/signup",
  verifyEmail: "/auth/password/verify-email",
  owner: "/api/management/owner-account",
  apps: "/api/management/apps",
  credentials: "/api/management/provisioning-credentials",
  tenants: "/api/management/tenants",
});
const sendNotificationPath = "/pingwin.NotificationService/SendNotification";
const grpcHeaderBytes = 5;
// NotificationResponse { status: SENT } in one uncompressed gRPC message.
const sentNotification = Buffer.from([0, 0, 0, 0, 2, 0x30, 1]);
const notificationFields = Object.freeze({ recipient: 2, message: 4 });

/**
 * @typedef {{ email: string, password: string, displayName: string, avatarURL?: string }} PasswordAccount
 * @typedef {{ port: number, token: (recipient: string) => string, close: () => Promise<void> }} VerificationInbox
 * @typedef {{ tenantID: string, origin: string }} AuthenticationTenant
 * @typedef {{ status: number, body: any, headers: Headers }} TAuthResponse
 * @typedef {Record<string, any> & { desired: { tenant: { id: string, display_name: string } } }} TenantContribution
 */

/** The reserved console in configs/tauth.console.local.yml. @type {Readonly<AuthenticationTenant>} */
export const localConsole = Object.freeze({ tenantID: consoleTenantID, origin: "https://tauth-console.invalid" });

/**
 * Replaces each `${NAME}` in the string values of a JSON document.
 * @param {any} document
 * @param {NodeJS.Dict<string>} values
 * @returns {any}
 */
export function resolvePlaceholders(document, values) {
  if (typeof document === "string") {
    return document.replace(/\$\{([^}]+)\}/g, (_match, name) => {
      const value = values[name];
      if (!value) throw new Error(`local_tauth_input_missing: ${name}`);
      return value;
    });
  }
  if (Array.isArray(document)) return document.map((entry) => resolvePlaceholders(entry, values));
  if (document && typeof document === "object") {
    return Object.fromEntries(Object.entries(document).map(([name, entry]) => [name, resolvePlaceholders(entry, values)]));
  }
  return document;
}

/**
 * Reads the length-delimited fields of one protobuf message. Later values replace earlier ones.
 * @param {Buffer} message
 * @returns {Map<number, Buffer>}
 */
function protobufFields(message) {
  const fields = new Map();
  let offset = 0;
  const varint = () => {
    let value = 0;
    for (let scale = 1; ; scale *= 128) {
      if (offset >= message.length) throw new Error("local_tauth_notification_invalid");
      const byte = message[offset++];
      value += (byte & 127) * scale;
      if (byte < 128) return value;
    }
  };
  while (offset < message.length) {
    const key = varint();
    const wireType = key % 8;
    if (wireType === 0) {
      varint();
      continue;
    }
    if (wireType !== 2) throw new Error("local_tauth_notification_invalid");
    const length = varint();
    if (offset + length > message.length) throw new Error("local_tauth_notification_invalid");
    fields.set(Math.floor(key / 8), message.subarray(offset, offset + length));
    offset += length;
  }
  return fields;
}

/**
 * Receives the verification email that TAuth sends through its Pingwin gRPC client.
 * @param {{ host: string, port: number }} address
 * @returns {Promise<VerificationInbox>}
 */
export async function startVerificationInbox({ host, port }) {
  /** @type {Map<string, string>} */
  const tokens = new Map();
  /** @type {Set<http2.ServerHttp2Session>} */
  const sessions = new Set();
  const server = http2.createServer();
  server.on("session", (session) => {
    sessions.add(session);
    session.once("close", () => sessions.delete(session));
  });
  server.on("stream", (/** @type {http2.ServerHttp2Stream} */ stream, headers) => {
    /** @type {Buffer[]} */
    const chunks = [];
    stream.on("data", (chunk) => chunks.push(Buffer.from(chunk)));
    stream.once("end", () => {
      let status = "0";
      try {
        if (headers[":path"] !== sendNotificationPath) throw new Error("local_tauth_notification_method_invalid");
        const fields = protobufFields(Buffer.concat(chunks).subarray(grpcHeaderBytes));
        const recipient = fields.get(notificationFields.recipient)?.toString("utf8") ?? "";
        const token = fields.get(notificationFields.message)?.toString("utf8").match(/#token=([^\s&]+)/)?.[1];
        if (!recipient || !token) throw new Error("local_tauth_notification_invalid");
        tokens.set(recipient, decodeURIComponent(token));
      } catch {
        status = "3"; // INVALID_ARGUMENT. TAuth reports the failed delivery to the signup request.
      }
      stream.respond({ ":status": 200, "content-type": "application/grpc" }, { waitForTrailers: true });
      stream.once("wantTrailers", () => stream.sendTrailers({ "grpc-status": status }));
      stream.end(status === "0" ? sentNotification : undefined);
    });
  });
  await new Promise((ready, reject) => {
    server.once("error", reject);
    server.listen(port, host, () => ready(undefined));
  });
  const address = server.address();
  if (!address || typeof address === "string") throw new Error("local_tauth_inbox_address_missing");
  return {
    port: address.port,
    token(recipient) {
      const token = tokens.get(recipient);
      if (!token) throw new Error(`local_tauth_verification_email_missing: ${recipient}`);
      return token;
    },
    async close() {
      const closed = new Promise((done) => server.close(() => done(undefined)));
      for (const session of sessions) session.destroy();
      await closed;
    },
  };
}

/**
 * @param {string} tauthOrigin
 * @param {string} method
 * @param {string} path
 * @param {{ headers: Record<string, string>, body?: unknown, accept: readonly number[] }} request
 * @returns {Promise<TAuthResponse>}
 */
async function requestTAuth(tauthOrigin, method, path, { headers, body, accept }) {
  const response = await fetch(`${tauthOrigin}${path}`, {
    method,
    headers: body === undefined ? headers : { ...headers, "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await response.text();
  const payload = text && response.headers.get("content-type")?.includes("json") ? JSON.parse(text) : {};
  if (!accept.includes(response.status)) {
    throw new Error(`local_tauth_request_failed: ${method} ${path} returned ${response.status} ${payload.code ?? payload.error ?? ""}`.trim());
  }
  return { status: response.status, body: payload, headers: response.headers };
}

/** @param {AuthenticationTenant} tenant */
function authenticationHeaders({ tenantID, origin }) {
  return { Origin: origin, "X-Requested-With": "XMLHttpRequest", "X-TAuth-Tenant": tenantID };
}

/**
 * Creates one verified password account.
 * @param {{ tauthOrigin: string, tenant: AuthenticationTenant, account: PasswordAccount, inbox: VerificationInbox }} options
 * @returns {Promise<TAuthResponse>} The signed-in verification response.
 */
export async function createPasswordAccount({ tauthOrigin, tenant, account, inbox }) {
  const headers = authenticationHeaders(tenant);
  await requestTAuth(tauthOrigin, "POST", paths.signup, {
    headers,
    body: { email: account.email, password: account.password, display_name: account.displayName, avatar_url: account.avatarURL ?? "" },
    accept: [202],
  });
  return requestTAuth(tauthOrigin, "POST", paths.verifyEmail, { headers, body: { token: inbox.token(account.email) }, accept: [200] });
}

/**
 * Signs in the console owner. The first run creates the owner.
 * @param {{ tauthOrigin: string, owner: PasswordAccount, inbox: VerificationInbox }} options
 * @returns {Promise<Record<string, string>>} The headers of an owner request.
 */
export async function signInOwner({ tauthOrigin, owner, inbox }) {
  const login = await requestTAuth(tauthOrigin, "POST", paths.login, {
    headers: authenticationHeaders(localConsole),
    body: { email: owner.email, password: owner.password },
    accept: [200, 401],
  });
  const session = login.status === 200
    ? login
    : await createPasswordAccount({ tauthOrigin, tenant: localConsole, account: owner, inbox });
  const cookie = session.headers.getSetCookie().find((entry) => entry.startsWith(`${consoleSessionCookie}=`));
  if (!cookie) throw new Error("local_tauth_console_session_missing");
  const headers = { Origin: localConsole.origin, Cookie: cookie.split(";", 1)[0], "X-TAuth-CSRF": "1" };
  await requestTAuth(tauthOrigin, "PUT", paths.owner, { headers, accept: [200, 201] });
  return headers;
}

/**
 * Saves the contribution and activates its revision. An unchanged contribution keeps the active revision.
 * @param {{ tauthOrigin: string, headers: Record<string, string>, contribution: TenantContribution, exists: boolean }} options
 * @returns {Promise<number>} The active revision.
 */
async function configureTenant({ tauthOrigin, headers, contribution, exists }) {
  const { id, display_name: name } = contribution.desired.tenant;
  const tenantPath = `${paths.tenants}/${id}`;
  const configurationPath = `${tenantPath}/configuration`;
  if (!exists) {
    await requestTAuth(tauthOrigin, "POST", paths.tenants, {
      headers: { ...headers, "Idempotency-Key": randomUUID() }, body: { id, name }, accept: [201],
    });
  }
  const current = await requestTAuth(tauthOrigin, "GET", configurationPath, { headers, accept: [200] });
  /** @param {number} generation @param {readonly number[]} accept */
  const save = (generation, accept) => requestTAuth(tauthOrigin, "PUT", configurationPath, {
    headers: { ...headers, "If-Match": current.headers.get("etag") ?? "" },
    body: { provisioning: { generation, contribution } },
    accept,
  });
  const generation = current.body.provisioning?.generation ?? 1;
  let saved = await save(generation, [200, 409]);
  if (saved.status === 409) saved = await save(generation + 1, [200, 409]);
  if (saved.status === 409) {
    throw new Error(`local_tauth_tenant_conflict: ${saved.body.code}. Restore the earlier local values, or remove the local TAuth volume.`);
  }
  const { revision } = saved.body;
  const tenant = await requestTAuth(tauthOrigin, "GET", tenantPath, { headers, accept: [200] });
  if (tenant.body.active_revision !== revision) {
    const activation = await requestTAuth(tauthOrigin, "POST", `${tenantPath}/activations`, {
      headers: { ...headers, "If-Match": saved.headers.get("etag") ?? "", "Idempotency-Key": randomUUID() },
      body: { revision },
      accept: [201],
    });
    if (activation.body.state !== "succeeded") throw new Error(`local_tauth_activation_failed: ${activation.body.error_code}`);
  }
  return revision;
}

/**
 * Creates or updates one tenant with a provisioning credential that lasts for this call.
 * @param {{ tauthOrigin: string, ownerHeaders: Record<string, string>, contribution: TenantContribution }} options
 * @returns {Promise<number>} The active revision.
 */
export async function provisionTenant({ tauthOrigin, ownerHeaders: headers, contribution }) {
  const apps = await requestTAuth(tauthOrigin, "GET", paths.apps, { headers, accept: [200] });
  const app = apps.body.items.find((/** @type {{ name: string }} */ item) => item.name === appName)
    ?? (await requestTAuth(tauthOrigin, "POST", paths.apps, {
      headers: { ...headers, "Idempotency-Key": randomUUID() }, body: { name: appName }, accept: [201],
    })).body;
  const tenantID = contribution.desired.tenant.id;
  const existing = await requestTAuth(tauthOrigin, "GET", `${paths.tenants}/${tenantID}`, { headers, accept: [200, 404] });
  const exists = existing.status === 200;
  const credential = (await requestTAuth(tauthOrigin, "POST", paths.credentials, {
    headers: { ...headers, "Idempotency-Key": randomUUID() },
    body: { app_id: app.id, name: "Local provisioning", operations: credentialOperations, tenant_ids: exists ? [tenantID] : [], allow_create: !exists },
    accept: [201],
  })).body;
  try {
    return await configureTenant({ tauthOrigin, headers: { Authorization: `Bearer ${credential.token}` }, contribution, exists });
  } finally {
    await requestTAuth(tauthOrigin, "DELETE", `${paths.credentials}/${credential.id}`, { headers, accept: [204] });
  }
}

/** @param {NodeJS.Dict<string>} environment */
async function main(environment) {
  const settings = resolvePlaceholders({
    tauthOrigin: "${TAUTH_ORIGIN}",
    contributionFile: "${TAUTH_TENANT_FILE}",
    inboxPort: "${TAUTH_VERIFICATION_INBOX_PORT}",
    ownerPassword: "${TAUTH_CONSOLE_OWNER_PASSWORD}",
  }, environment);
  const contribution = resolvePlaceholders(JSON.parse(await readFile(settings.contributionFile, "utf8")), environment);
  const inbox = await startVerificationInbox({ host: "0.0.0.0", port: Number(settings.inboxPort) });
  try {
    const ownerHeaders = await signInOwner({
      tauthOrigin: settings.tauthOrigin,
      owner: { email: "owner@tauth-console.invalid", password: settings.ownerPassword, displayName: "LLM Proxy local owner" },
      inbox,
    });
    const revision = await provisionTenant({ tauthOrigin: settings.tauthOrigin, ownerHeaders, contribution });
    console.log(`Local TAuth tenant ${contribution.desired.tenant.id} is active at revision ${revision}.`);
  } finally {
    await inbox.close();
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  await main(process.env);
}

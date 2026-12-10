// @ts-check

import { expect, test } from "@playwright/test";
import { prepareManagementPage } from "./authenticatedManagementPage.mjs";
import {
  localManagementProfile,
  startLocalManagementStack,
} from "./localManagementStack.mjs";
import { APPLICATION_PATH } from "../../site/assets/llm-proxy/js/constants.js";

const httpOK = 200;
const httpNoContent = 204;
const httpUnauthorized = 401;
const httpNotFound = 404;
const applicationPath = APPLICATION_PATH;
const landingHeading = "Integrate once. Use the model that fits.";

let stack;

test.beforeAll(async () => {
  stack = await startLocalManagementStack();
});

test.afterAll(async () => {
  if (stack) {
    await stack.stop();
  }
});

test("public Log In opens the app, the TAuth session survives navigation, reload, and refresh, another account is refused, and sign out ends the session", async ({ browser, context, page }) => {
  page.setDefaultTimeout(10000);
  await prepareManagementPage(page, context, stack);
  await installAuthStateHistory(page);
  const accountURL = `${stack.llmProxyOrigin}/api/management/account`;
  const managementHeaders = { Origin: stack.frontendOrigin };

  expect((await context.request.get(accountURL, { headers: managementHeaders })).status()).toBe(httpUnauthorized);

  // Without a TAuth session the app sends the visitor back to the public page.
  await page.goto(`${stack.frontendOrigin}${applicationPath}`);
  await expectSignedOutLanding(page);

  const loginResponsePromise = page.waitForResponse(
    (response) => response.url() === `${stack.tAuthOrigin}/auth/google` && response.request().method() === "POST",
  );
  const restoredSessionResponsePromise = waitForSessionRestore(page);
  const accountResponsePromise = page.waitForResponse(
    (response) => response.url() === accountURL && response.request().method() === "GET",
  );
  await page.getByRole("button", { name: "Sign in with Google", exact: true }).click();
  expect((await loginResponsePromise).status()).toBe(httpOK);
  await expect(page).toHaveURL(`${stack.frontendOrigin}${applicationPath}`);
  expect((await restoredSessionResponsePromise).status()).toBe(httpOK);
  const accountResponse = await accountResponsePromise;
  expect(accountResponse.status()).toBe(httpOK);
  const account = await accountResponse.json();
  expect(account).toMatchObject({
    user: { email: localManagementProfile.operatorEmail, display_name: "Local Operator" },
    tenants: [{ name: "Default" }],
  });
  const tenantID = account.tenants[0].id;
  await expectCookies(context, { session: true, refresh: true });
  await expectAuthenticatedApp(page);
  await expectNoSignedOutStateAfterAuthentication(page);

  // An authenticated visit to the public page restores the session and returns to the app.
  const landingSessionResponsePromise = waitForSessionRestore(page);
  await page.goto(`${stack.frontendOrigin}/`);
  expect((await landingSessionResponsePromise).status()).toBe(httpOK);
  await expect(page).toHaveURL(`${stack.frontendOrigin}${applicationPath}`);
  await expectAuthenticatedApp(page);
  await expectNoSignedOutState(page);

  const secondUserContext = await browser.newContext();
  try {
    const secondUserLoginResponse = await secondUserContext.request.post(`${stack.tAuthOrigin}/auth/password/login`, {
      headers: {
        Origin: stack.frontendOrigin,
        "X-Requested-With": "XMLHttpRequest",
        "X-TAuth-Tenant": localManagementProfile.tenantID,
      },
      data: {
        email: localManagementProfile.secondOperatorEmail,
        password: localManagementProfile.operatorPassword,
      },
    });
    expect(secondUserLoginResponse.status()).toBe(httpOK);
    const secondUserAccountResponse = await secondUserContext.request.get(accountURL, { headers: managementHeaders });
    expect(secondUserAccountResponse.status()).toBe(httpOK);
    const secondUserAccount = await secondUserAccountResponse.json();
    expect(secondUserAccount.user.email).toBe(localManagementProfile.secondOperatorEmail);
    expect(secondUserAccount.tenants).toHaveLength(1);
    expect(secondUserAccount.tenants[0].id).not.toBe(tenantID);
    const foreignTenantURL = `${stack.llmProxyOrigin}/api/management/tenants/${tenantID}`;
    expect((await secondUserContext.request.get(foreignTenantURL, { headers: managementHeaders })).status()).toBe(httpNotFound);
    const foreignRenameResponse = await secondUserContext.request.put(foreignTenantURL, {
      headers: managementHeaders,
      data: { name: "Forbidden rename" },
    });
    expect(foreignRenameResponse.status()).toBe(httpNotFound);
  } finally {
    await secondUserContext.close();
  }

  const reloadSessionResponsePromise = waitForSessionRestore(page);
  await page.reload();
  expect((await reloadSessionResponsePromise).status()).toBe(httpOK);
  await expectAuthenticatedApp(page);
  await expectNoSignedOutState(page);

  // The refresh cookie restores an expired session cookie on the next visit.
  await context.clearCookies({ name: localManagementProfile.sessionCookieName });
  await expectCookies(context, { session: false, refresh: true });
  const refreshedSessionResponsePromise = waitForSessionRestore(page);
  await page.goto(`${stack.frontendOrigin}/`);
  expect((await refreshedSessionResponsePromise).status()).toBe(httpOK);
  await expectAuthenticatedApp(page);
  await expectNoSignedOutState(page);
  await expectCookies(context, { session: true, refresh: true });

  await page.locator('[data-mpr-user="trigger"]').click();
  const logoutResponsePromise = page.waitForResponse(
    (response) => response.url() === `${stack.tAuthOrigin}/auth/logout` && response.request().method() === "POST",
  );
  await page.getByRole("menuitem", { name: "Sign out" }).click();
  expect((await logoutResponsePromise).status()).toBe(httpNoContent);
  await expectSignedOutLanding(page);
  await expectCookies(context, { session: false, refresh: false });
  const signedOutSessionResponse = await context.request.get(`${stack.tAuthOrigin}/auth/session`, {
    headers: { "X-TAuth-Tenant": localManagementProfile.tenantID },
  });
  expect(signedOutSessionResponse.status()).toBe(httpNoContent);
  expect((await context.request.get(accountURL, { headers: managementHeaders })).status()).toBe(httpUnauthorized);
});

async function expectSignedOutLanding(page) {
  await expect(page).toHaveURL(`${stack.frontendOrigin}/`);
  await expect(page.getByRole("heading", { name: landingHeading })).toBeVisible();
  await expect(page.locator("llm-proxy-management-application")).toHaveCount(0);
  await expect(page.locator("mpr-header")).toHaveAttribute("data-mpr-auth-status", "unauthenticated");
}

async function expectAuthenticatedApp(page) {
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
  await expect(page.locator("mpr-user")).toHaveAttribute("data-user-email", localManagementProfile.operatorEmail);
  await expect(page.locator('[data-mpr-user="trigger"]')).toHaveAttribute("aria-label", "Local Operator");
  await expect(page.locator('connection-dashboard [data-tenant][aria-pressed="true"]')).toContainText("Default");
}

async function expectNoSignedOutState(page) {
  const authStateHistory = await page.evaluate(() => Reflect.get(window, "__llmProxyAuthStateHistory"));
  expect(authStateHistory).toContain("authenticated");
  expect(authStateHistory).not.toContain("unauthenticated");
}

async function expectNoSignedOutStateAfterAuthentication(page) {
  const authStateHistory = await page.evaluate(() => Reflect.get(window, "__llmProxyAuthStateHistory"));
  const authenticatedStateIndex = authStateHistory.indexOf("authenticated");
  expect(authenticatedStateIndex).toBeGreaterThanOrEqual(0);
  expect(authStateHistory.slice(authenticatedStateIndex)).not.toContain("unauthenticated");
}

/** Assert which TAuth cookies exist and that each present cookie keeps its HttpOnly scope. */
async function expectCookies(context, expected) {
  const cookies = await context.cookies();
  for (const [name, present, cookiePath] of [
    [localManagementProfile.sessionCookieName, expected.session, "/"],
    [localManagementProfile.refreshCookieName, expected.refresh, "/auth"],
  ]) {
    const cookie = cookies.find((candidate) => candidate.name === name);
    if (!present) {
      expect(cookie, `${name} cleared`).toBeUndefined();
      continue;
    }
    expect(cookie, name).toMatchObject({ domain: "localhost", httpOnly: true, path: cookiePath, secure: false });
  }
}

function waitForSessionRestore(page) {
  return page.waitForResponse(
    (response) => response.url() === `${stack.tAuthOrigin}/auth/session` && response.request().method() === "GET",
  );
}

async function installAuthStateHistory(page) {
  await page.addInitScript(() => {
    const authStates = [];
    Reflect.set(window, "__llmProxyAuthStateHistory", authStates);
    const recordAuthState = () => {
      const authState = document.querySelector("llm-proxy-management-application")?.getAttribute("data-auth-state");
      if (authState && authStates.at(-1) !== authState) {
        authStates.push(authState);
      }
    };
    new MutationObserver(recordAuthState).observe(document, {
      attributes: true,
      attributeFilter: ["data-auth-state"],
      childList: true,
      subtree: true,
    });
  });
}

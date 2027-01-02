// @ts-check

import { expect, test } from "@playwright/test";
import { load as loadYAML } from "js-yaml";
import { execFile, spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import { cp, mkdtemp, readFile, rm, stat } from "node:fs/promises";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { capabilityBinaryEnvironment } from "./globalSetup.js";
import { readBrandIconManifest } from "../../scripts/brand_icon_validation.mjs";
import {
  assertPublicDocumentShell,
  LOOPAWARE_PIXEL_URL,
  PUBLIC_FOOTER_COMPACT_MAX_HEIGHT,
  renderLandingHeader,
  renderPublicHeader,
} from "../../scripts/public_site_shell.mjs";
import {
  APPLICATION_PATH,
  LANDING_AUTHENTICATED_REDIRECT_ATTRIBUTE,
} from "../../site/assets/llm-proxy/js/constants.js";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const siteSourceRoot = path.join(repoRoot, "site");
const protocolRoot = path.join(repoRoot, "tests/testdata/protocol");
const brandMappingsPath = "assets/llm-proxy/js/brandIconMappings.json";
const executeFile = promisify(execFile);
const canonicalOpenAPIFile = path.join(repoRoot, "docs/openapi.yaml");
const configPath = "/config-ui.yaml";
const applicationPath = APPLICATION_PATH;
const landingAuthRouteModuleRevision = "20260808b113";
const removedApplicationPath = "/manage/";
const defaultTenantID = "tenant_1";
const managementDefaultTenantPath = `/api/management/tenants/${defaultTenantID}`;
const faviconPath = "/assets/llm-proxy/img/favicon.svg";
const appIconPath = "/assets/llm-proxy/img/llm-proxy-icon.svg";
const appleTouchIconPath = "/assets/llm-proxy/img/apple-touch-icon.png";
const resourcesPath = "/resources/";
const developersPath = "/developers/";
const privacyPath = "/privacy/";
const termsPath = "/terms/";
const representativeResourcePath = "/resources/multi-provider-llm-proxy/";
const clientAuthenticationResourcePath = "/resources/llm-proxy-client-authentication/";
const openAIProtocolResourcePath = "/resources/openai-compatible-provider-gateway/";
const anthropicProtocolResourcePath = "/resources/anthropic-claude-messages-proxy/";
const goSDKResourcePath = "/resources/go-client-v2-only-llm-proxy/";
const pythonSDKResourcePath = "/resources/python-client-v2-only-llm-proxy/";
const nodeSDKResourcePath = "/resources/nodejs-llm-proxy-client/";
const swiftSDKResourcePath = "/resources/ios-swift-llm-proxy-client/";
const kotlinSDKResourcePath = "/resources/android-kotlin-llm-proxy-client/";
const clientGuidePaths = Object.freeze([
  [goSDKResourcePath, "go-install"],
  [pythonSDKResourcePath, "python-install"],
  [nodeSDKResourcePath, "nodejs-install"],
  [swiftSDKResourcePath, "mobile-backend"],
  [kotlinSDKResourcePath, "mobile-backend"],
]);
const sitemapPath = "/sitemap.xml";
const robotsPath = "/robots.txt";
const apiDocumentationPath = "/docs/";
const openAPIPath = "/openapi.yaml";
const openAPISchemaViewerPath = `${apiDocumentationPath}#openapi-schema`;
const openAPIDownloadFilename = "llm-proxy-openapi.yaml";
const applicationModuleRevision = "20270102f140";
const applicationModuleFiles = Object.freeze([
  "alpineRuntime.js",
  "app.js",
  "brandIconElement.js",
  "brandIconManifest.js",
  "brandIcons.js",
  "constants.js",
  "startupGuard.js",
  "core/backendClient.js",
  "core/paymentContinuation.js",
  "core/paddleCheckout.js",
  "ui/fundingCheckout.js",
  "core/automaticUpdates.js",
  "core/managementProfile.js",
  "core/mprShell.js",
  "core/runtimeTransition.js",
  "ui/adminDashboard.js",
  "ui/applicationStartup.js",
  "ui/authenticationLifecycle.js",
  "ui/dialogFocus.js",
  "ui/managementApplication.js",
  "ui/connectionDashboard.js",
  "ui/connectionContext.js",
  "ui/managementApplicationState.js",
  "ui/notifications.js",
  "ui/runtimeFailure.js",
  "ui/usageDashboard.js",
  "ui/usageFailurePresentation.js",
  "ui/usagePresentation.js",
]);
const applicationForbiddenTAuthFragments = Object.freeze([
  "/auth/google",
  "/auth/logout",
  "/auth/nonce",
  "/auth/session",
  "document.cookie",
  "localStorage",
]);
const repositoryURL = "https://github.com/tyemirov/llm-proxy";
const taggedSDKSourceURL = `${repositoryURL}/tree/v1.12.28`;
const swiftSDKSourceURL = `${repositoryURL}/tree/ae6cee49aa3752e1e6982610219737d1492bc04b`;
const swiftSDKSourceLabel = "Get the pinned Swift source from GitHub";
const mprUICSSURL = "https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui.css";
const mprUIConfigURL = "https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui-config.js";
const mprUIBundleURL = "https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui.js";
const forbiddenTAuthBrowserClientURL = "https://tauth.mprlab.com/tauth.js";
const catalogColumnCount = 3;
const httpOK = 200;
const httpNotFound = 404;
const httpInternalServerError = 500;
const routingConnectorEndpointRadius = 6;
const publicCapabilitiesPath = "/api/public/capabilities";
const capabilityShutdownProbeTimeoutMilliseconds = 1_000;

/**
 * @param {import("@playwright/test").Locator} routingTree
 */
async function expectSelectedRoutingFanEndpoints(routingTree) {
  const endpointEvidence = await routingTree.evaluate((tree, endpointRadius) => {
    const canvas = tree.querySelector("[data-route-canvas]");
    const product = tree.querySelector("[data-route-product]");
    const proxy = tree.querySelector("[data-route-proxy]");
    const selectedFamily = tree.querySelector('[data-route-family][aria-pressed="true"]');
    const selectedModel = tree.querySelector('[data-route-model-group]:not([hidden]) [data-route-model][aria-pressed="true"]');
    const selectedProvider = tree.querySelector('[data-route-provider-group]:not([hidden]) [data-route-provider][aria-pressed="true"]');
    if (
      !(canvas instanceof HTMLCanvasElement)
      || !(product instanceof HTMLElement)
      || !(proxy instanceof HTMLElement)
      || !(selectedFamily instanceof HTMLElement)
      || !(selectedModel instanceof HTMLElement)
      || !(selectedProvider instanceof HTMLElement)
    ) {
      throw new Error("routing_tree_selected_connector_endpoint_missing");
    }
    const drawingContext = canvas.getContext("2d", { willReadFrequently: true });
    if (!drawingContext) {
      throw new Error("routing_tree_canvas_context_missing");
    }
    const canvasBounds = canvas.getBoundingClientRect();
    const productBounds = product.getBoundingClientRect();
    const proxyBounds = proxy.getBoundingClientRect();
    const familyBounds = selectedFamily.getBoundingClientRect();
    const providerBounds = selectedProvider.getBoundingClientRect();
    const modelBounds = selectedModel.getBoundingClientRect();
    const canvasScaleHorizontal = canvas.width / canvasBounds.width;
    const canvasScaleVertical = canvas.height / canvasBounds.height;
    const hasPaintedPixel = (pageHorizontal, pageVertical) => {
      const centerHorizontal = Math.round((pageHorizontal - canvasBounds.left) * canvasScaleHorizontal);
      const centerVertical = Math.round((pageVertical - canvasBounds.top) * canvasScaleVertical);
      const scaledRadius = Math.ceil(endpointRadius * Math.max(canvasScaleHorizontal, canvasScaleVertical));
      const sampleLeft = Math.max(0, centerHorizontal - scaledRadius);
      const sampleTop = Math.max(0, centerVertical - scaledRadius);
      const sampleRight = Math.min(canvas.width, centerHorizontal + scaledRadius + 1);
      const sampleBottom = Math.min(canvas.height, centerVertical + scaledRadius + 1);
      const pixelChannels = drawingContext.getImageData(
        sampleLeft,
        sampleTop,
        sampleRight - sampleLeft,
        sampleBottom - sampleTop,
      ).data;
      for (let channelOffset = 0; channelOffset < pixelChannels.length; channelOffset += 4) {
        if (pixelChannels[channelOffset + 3] > 0) {
          return true;
        }
      }
      return false;
    };
    return {
      productOutgoingEndpoint: hasPaintedPixel(productBounds.right, productBounds.top + productBounds.height / 2),
      proxyIncomingEndpoint: hasPaintedPixel(proxyBounds.left, proxyBounds.top + proxyBounds.height / 2),
      proxyOutgoingEndpoint: hasPaintedPixel(proxyBounds.right, proxyBounds.top + proxyBounds.height / 2),
      familyIncomingEndpoint: hasPaintedPixel(familyBounds.left, familyBounds.top + familyBounds.height / 2),
      familyOutgoingEndpoint: hasPaintedPixel(familyBounds.right, familyBounds.top + familyBounds.height / 2),
      modelIncomingEndpoint: hasPaintedPixel(modelBounds.left, modelBounds.top + modelBounds.height / 2),
      modelOutgoingEndpoint: hasPaintedPixel(modelBounds.right, modelBounds.top + modelBounds.height / 2),
      providerIncomingEndpoint: hasPaintedPixel(providerBounds.left, providerBounds.top + providerBounds.height / 2),
    };
  }, routingConnectorEndpointRadius);
  expect(endpointEvidence).toEqual({
    productOutgoingEndpoint: true,
    proxyIncomingEndpoint: true,
    proxyOutgoingEndpoint: true,
    familyIncomingEndpoint: true,
    familyOutgoingEndpoint: true,
    modelIncomingEndpoint: true,
    modelOutgoingEndpoint: true,
    providerIncomingEndpoint: true,
  });
}

/**
 * @param {import("@playwright/test").Locator} routingTree
 */
async function expectFiveStageRouteOrder(routingTree) {
  const stageOrder = await routingTree.evaluate((tree) => {
    const stages = [
      tree.querySelector("[data-route-product]"),
      tree.querySelector("[data-route-proxy]"),
      tree.querySelector('[data-route-family][aria-pressed="true"]'),
      tree.querySelector('[data-route-model-group]:not([hidden]) [data-route-model][aria-pressed="true"]'),
      tree.querySelector('[data-route-provider-group]:not([hidden]) [data-route-provider][aria-pressed="true"]'),
    ];
    if (!stages.every((stage) => stage instanceof HTMLElement)) {
      throw new Error("routing_tree_five_stage_route_missing");
    }
    return stages.map((stage) => stage.getBoundingClientRect());
  });
  for (let stageIndex = 1; stageIndex < stageOrder.length; stageIndex += 1) {
    expect(stageOrder[stageIndex - 1].right).toBeLessThan(stageOrder[stageIndex].left);
  }
}

/**
 * @param {import("@playwright/test").Locator} routingTree
 */
async function expectRoutingHeaderSingleRow(routingTree) {
  const geometry = await routingTree.evaluate((tree) => {
    const header = tree.querySelector(".routing-tree__header");
    const title = header?.querySelector("h2");
    const filters = header?.querySelector(".routing-tree__filters");
    const counts = header?.querySelector("[data-route-counts]");
    if (!(header instanceof HTMLElement) || !(title instanceof HTMLElement) || !(filters instanceof HTMLElement) || !(counts instanceof HTMLElement)) {
      throw new Error("routing_tree_header_surface_missing");
    }
    const visibleItems = [title, filters, counts].filter((item) => getComputedStyle(item).display !== "none");
    const itemCenters = visibleItems.map((item) => {
      const bounds = item.getBoundingClientRect();
      return bounds.top + bounds.height / 2;
    });
    const filterButtons = [...filters.querySelectorAll("button")];
    return {
      filterButtonTopRange: Math.max(...filterButtons.map((button) => button.getBoundingClientRect().top))
        - Math.min(...filterButtons.map((button) => button.getBoundingClientRect().top)),
      filterClientHeight: filters.clientHeight,
      filterScrollHeight: filters.scrollHeight,
      headerHeight: header.getBoundingClientRect().height,
      itemCenterRange: Math.max(...itemCenters) - Math.min(...itemCenters),
    };
  });
  expect(geometry.headerHeight).toBeLessThanOrEqual(60);
  expect(geometry.itemCenterRange).toBeLessThanOrEqual(1);
  expect(geometry.filterButtonTopRange).toBeLessThanOrEqual(1);
  expect(geometry.filterScrollHeight).toBeLessThanOrEqual(geometry.filterClientHeight + 1);
}

/**
 * @param {string} moduleSource
 * @returns {string[]}
 */
function runtimeJavaScriptSpecifiers(moduleSource) {
  const declarations = [
    ...moduleSource.matchAll(/^\s*import\s+(?!["'])[^;]*?\sfrom\s+["']([^"']+)["'];/gmu),
    ...moduleSource.matchAll(/^\s*import\s*["']([^"']+)["'];/gmu),
  ];
  return declarations.map(match => match[1]).filter(specifier => specifier.startsWith("."));
}
const tenantAccessDesktopMaxHeight = 64;
const usageIntervals = Object.freeze([
  { id: "all", label: "All time", requests: 91, totalTokens: 91_000, providerCount: 1 },
  { id: "30d", label: "30 days", requests: 37, totalTokens: 12_345, providerCount: 2 },
  { id: "7d", label: "7 days", requests: 7, totalTokens: 7_000, providerCount: 1 },
  { id: "1d", label: "1 day", requests: 1, totalTokens: 1_000, providerCount: 1 },
]);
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
const generatedResourcePageCount = 49;
const seoCornerstoneModifiedDate = "2026-08-08";
const developerDiscoveryModifiedDate = "2026-12-04";
const seoContentModifiedDate = "2026-07-11";
const seoCapacityModifiedDate = "2026-09-19";
const seoCurrentContentModifiedDate = "2026-09-10";
const connectionDashboardModifiedDate = "2026-09-10";
const seoUsageContentModifiedDate = "2026-09-10";
const seoProviderCatalogModifiedDate = "2026-08-22";
const seoClientDocumentationPublishedDate = seoCornerstoneModifiedDate;
const seoClientDocumentationModifiedDate = seoProviderCatalogModifiedDate;
const seoSecretRotationModifiedDate = "2026-09-10";
const obsoletePublicTermPattern = new RegExp(["work", "space"].join(""), "i");
const settingsLayerViewports = Object.freeze([
  { name: "desktop", width: 1280, height: 720 },
  { name: "compact", width: 480, height: 780 },
  { name: "mobile", width: 390, height: 780 },
]);
const routingTreeViewports = Object.freeze([
  { name: "desktop", width: 1280, height: 800 },
  { name: "compact", width: 900, height: 900 },
  { name: "mobile", width: 390, height: 900 },
]);

let server;
let baseURL = "";
let siteRoot = siteSourceRoot;
let renderedSiteTempRoot = "";
let publicCapabilities;

function publicCatalogRouteCounts() {
  return `${publicCapabilities.families.length} families · ${publicCapabilities.models.length} exact models · ${publicCapabilities.offerings.length} offerings`;
}

/** @param {number} matchingModels */
function publicCatalogResultCount(matchingModels) {
  return `${matchingModels} of ${publicCapabilities.models.length} ${matchingModels === 1 ? "model" : "models"}`;
}

/** @param {string[]} capabilities */
function publicCatalogModelsWithCapabilities(capabilities) {
  return publicCapabilities.models.filter(model => capabilities.every(capability => model.capabilities.includes(capability)));
}

/**
 * @param {string} temporaryRoot
 * @param {string} sourceRoot
 * @param {string} configRoot
 */
async function renderCatalogSite(temporaryRoot, sourceRoot, configRoot) {
  const capabilityBinaryPath = process.env[capabilityBinaryEnvironment];
  if (!capabilityBinaryPath) {
    throw new Error("browser_capability_binary_missing");
  }
  const renderedSiteRoot = path.join(temporaryRoot, "rendered");
  const capabilityConfigPath = path.join(temporaryRoot, "capabilities.yml");
  const capabilityConfigResult = await executeFile(
    "node",
    ["scripts/create_public_capability_test_config.mjs", path.join(configRoot, "config.yml"), capabilityConfigPath],
    { cwd: repoRoot },
  );
  const capabilityPort = Number(capabilityConfigResult.stdout.trim());
  if (!Number.isInteger(capabilityPort) || capabilityPort <= 0) {
    throw new Error(`public_capability_test_port_invalid: ${capabilityConfigResult.stdout.trim()}`);
  }
  const capabilityServer = spawn(
    capabilityBinaryPath,
    ["--config", capabilityConfigPath, "--public-capabilities-only"],
    { cwd: repoRoot },
  );
  let capabilityServerOutput = "";
  capabilityServer.stdout.on("data", (output) => { capabilityServerOutput += output.toString(); });
  capabilityServer.stderr.on("data", (output) => { capabilityServerOutput += output.toString(); });
  const capabilitiesURL = `http://127.0.0.1:${capabilityPort}${publicCapabilitiesPath}`;
  try {
    await waitForPublicCapabilities(capabilitiesURL, capabilityServer, () => capabilityServerOutput);
    const capabilities = await (await fetch(capabilitiesURL)).json();
    await executeFile(
      "node",
      [
        "scripts/render_public_site.mjs",
        "--source",
        sourceRoot,
        "--output",
        renderedSiteRoot,
        "--config-url",
        configPath,
        "--capabilities-url",
        capabilitiesURL,
      ],
      { cwd: repoRoot },
    );
    return { siteRoot: renderedSiteRoot, publicCapabilities: capabilities };
  } finally {
    await stopChildProcess(capabilityServer);
    await assertPublicCapabilitiesStopped(capabilitiesURL);
  }
}

test.beforeAll(async () => {
  renderedSiteTempRoot = await mkdtemp(path.join(os.tmpdir(), "llm-proxy-site-"));
  const sourceRoot = path.join(renderedSiteTempRoot, "source");
  await cp(siteSourceRoot, sourceRoot, { recursive: true });
  await cp(path.join(protocolRoot, "brandIconMappings.json"), path.join(sourceRoot, brandMappingsPath));
  ({ siteRoot, publicCapabilities } = await renderCatalogSite(renderedSiteTempRoot, sourceRoot, protocolRoot));
  await executeFile(
    "./scripts/stage-openapi-publication.sh",
    ["docs/openapi.yaml", siteRoot],
    { cwd: repoRoot },
  );
  server = http.createServer(staticSiteHandler);
  await new Promise((resolve) => {
    server.listen(0, "127.0.0.1", resolve);
  });
  const address = server.address();
  if (!address || typeof address === "string") {
    throw new Error("static_server_address_missing");
  }
  baseURL = `http://127.0.0.1:${address.port}`;
});

/**
 * @param {string} capabilitiesURL
 * @param {import("node:child_process").ChildProcessWithoutNullStreams} capabilityServer
 * @param {() => string} serverOutput
 */
async function waitForPublicCapabilities(capabilitiesURL, capabilityServer, serverOutput) {
  let lastRequestError = "public_capability_server_not_ready";
  for (let attempt = 0; attempt < 300; attempt += 1) {
    if (capabilityServer.exitCode !== null) {
      throw new Error(`public_capability_server_stopped: ${serverOutput()}`);
    }
    try {
      const response = await fetch(capabilitiesURL);
      if (response.ok) {
        return;
      }
      lastRequestError = `status=${response.status}`;
    } catch (requestError) {
      lastRequestError = requestError instanceof Error ? requestError.message : String(requestError);
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(`public_capability_server_timeout: ${lastRequestError}\n${serverOutput()}`);
}

/**
 * @param {import("node:child_process").ChildProcessWithoutNullStreams} childProcess
 */
async function stopChildProcess(childProcess) {
  if (childProcess.exitCode !== null) {
    return;
  }
  childProcess.kill("SIGTERM");
  await new Promise((resolve) => childProcess.once("exit", resolve));
}

/**
 * @param {string} capabilitiesURL
 */
async function assertPublicCapabilitiesStopped(capabilitiesURL) {
  try {
    await fetch(capabilitiesURL, {
      signal: AbortSignal.timeout(capabilityShutdownProbeTimeoutMilliseconds),
    });
  } catch (requestError) {
    if (requestError instanceof TypeError) {
      return;
    }
    throw requestError;
  }
  throw new Error(`public_capability_server_listener_open: ${capabilitiesURL}`);
}

test.afterAll(async () => {
  await new Promise((resolve, reject) => {
    server.close((closeError) => {
      if (closeError) {
        reject(closeError);
        return;
      }
      resolve();
    });
  });
  await rm(renderedSiteTempRoot, { recursive: true, force: true });
});

for (const surface of ["management", "public"]) {
  test(`brand icons keep Kimi visible on ${surface} theme palettes`, async ({ page }) => {
    await installAssetRoutes(page, { initialAuthStatus: surface === "public" ? "unauthenticated" : "authenticated" });
    if (surface === "management") await installManagementRoutes(page, { savedProviderIDs: ["moonshot"] });
    await page.goto(surface === "management" ? `${baseURL}${applicationPath}` : baseURL);
    const region = surface === "management"
      ? page.locator('connection-dashboard [data-model="kimi-k2.6"]')
      : page.locator('[data-catalog-row]:has(img[data-brand-id="kimi-k2"])').first();
    const icon = region.locator('img[data-brand-id="kimi-k2"]');
    const rootFontSize = await page.locator("html").evaluate(element => Number.parseFloat(getComputedStyle(element).fontSize));
    const expectedWidth = surface === "management" ? `${0.9 * rootFontSize}px` : "16px";
    await expect(icon).toBeVisible();
    await expect.poll(() => icon.evaluate((element) => element instanceof HTMLImageElement && element.complete && element.naturalWidth > 0)).toBe(true);
    for (const themeMode of [
      { theme: "light", palette: "default", canvas: "rgb(248, 250, 252)" },
      { theme: "light", palette: "sunrise", canvas: "rgb(255, 247, 237)" },
      { theme: "dark", palette: "default", canvas: "rgb(15, 17, 20)" },
    ]) {
      await page.evaluate(({ theme, palette }) => {
        for (const element of [document.documentElement, document.body]) {
          element.setAttribute("data-mpr-theme", theme);
          element.setAttribute("data-llm-proxy-palette", palette);
        }
      }, themeMode);
      await expect(page.locator('body')).toHaveCSS('background-color', themeMode.canvas);
      await expect(icon).toHaveCSS('background-color', 'rgb(23, 25, 31)');
      await expect(icon).toHaveAttribute('alt', '');
      await expect(icon).toHaveAttribute('aria-hidden', 'true');
      await expect(icon).toHaveCSS('width', expectedWidth);
    }
  });
}

// A button never stands alone on its row. Every test ends by checking the state it reached.
test.afterEach(async ({ page }) => {
  expect(await loneButtons(page)).toEqual([]);
});

test("shipped catalog renders exactly the enabled models and provider routes with their brand icons", async ({ page }) => {
  const configRoot = path.join(repoRoot, "configs");
  const catalog = loadYAML(await readFile(path.join(configRoot, "providers.yml"), "utf8"));
  const providers = catalog.providers.filter(provider => provider.enabled !== false);
  const enabled = new Map(catalog.models.filter(model => model.enabled).map(model => [model.id, model.family]));
  const offerings = providers.flatMap(provider => provider.offerings
    .filter(offering => offering.enabled !== false && enabled.has(offering.model))
    .map(offering => ({ provider: provider.id, model: offering.model })));
  const models = [...new Set(offerings.map(offering => offering.model))].sort();
  const families = [...new Set(models.map(model => enabled.get(model)))].sort();
  const pairs = offerings.map(({ provider, model }) => `${provider}:${model}`).sort();
  const manifest = await readBrandIconManifest(siteSourceRoot);

  const temporaryRoot = await mkdtemp(path.join(renderedSiteTempRoot, "shipped-"));
  const shipped = await renderCatalogSite(temporaryRoot, siteSourceRoot, configRoot);
  expect(shipped.publicCapabilities.providers.map(provider => provider.identifier).sort()).toEqual(providers.map(provider => provider.id).sort());
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.route(`${baseURL}/`, route => route.fulfill({ path: path.join(shipped.siteRoot, "index.html") }));
  await page.route(`${baseURL}/${brandMappingsPath}`, route => route.fulfill({ path: path.join(shipped.siteRoot, brandMappingsPath) }));
  await page.route(`${baseURL}${publicCapabilitiesPath}`, route => route.fulfill({ json: shipped.publicCapabilities }));
  await page.goto(baseURL);
  await expect(page.locator("routing-tree")).toHaveAttribute("data-enhanced", "true");
  await expect(page.locator("capability-catalog")).toHaveAttribute("data-enhanced", "true");
  for (const [attribute, identifiers] of [
    ["data-route-family", families],
    ["data-route-model", models],
    ["data-route-offering", pairs],
    ["data-model", models],
  ]) {
    const elements = page.locator(attribute === "data-model" ? "[data-catalog-row]" : `[${attribute}]`);
    expect(await elements.evaluateAll((nodes, name) => nodes.map(node => node.getAttribute(name)).sort(), attribute)).toEqual(identifiers);
  }
  const catalogPairs = await page.locator("[data-catalog-row]").evaluateAll(rows => rows.flatMap(row =>
    [...row.querySelectorAll(".catalog-offering__provider code")].map(code => `${code.textContent}:${row.getAttribute("data-model")}`),
  ).sort());
  expect(catalogPairs).toEqual(pairs);
  for (const [selector, identifiers, mappings] of [
    ["[data-route-family]", families, manifest.families],
    ["[data-catalog-model-id]", models.map(model => enabled.get(model)), manifest.families],
    ["[data-route-offering]", offerings.map(offering => offering.provider), manifest.providers],
    [".catalog-offering__provider", offerings.map(offering => offering.provider), manifest.providers],
  ]) {
    const expected = identifiers.filter(id => mappings[id] !== null).map(id => `${id}:${manifest.assets[mappings[id]].file}`).sort();
    const actual = await page.locator(`${selector} img.brand-icon`).evaluateAll(images => images.map(image =>
      `${image.getAttribute("data-brand-id")}:${new URL(image.src).pathname.split("/").pop()}`,
    ).sort());
    expect(actual, selector).toEqual(expected);
  }
  const icons = page.locator("img.brand-icon");
  await expect.poll(() => icons.evaluateAll(images => images.every(image => image instanceof HTMLImageElement && image.complete && image.naturalWidth > 0))).toBe(true);
});

test("brand icons preserve public model and provider identities", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.goto(baseURL);
  const row = page.locator('[data-catalog-row][data-model="deepseek-v4-pro"]');
  await expect(row.locator('.catalog-model img.brand-icon')).toHaveAttribute('src', /\/deepseek-color\.svg\?v=/u);
  const offerings = row.locator('.catalog-offerings');
  await expect(offerings.locator('img[data-brand-id="baidu"]')).toHaveAttribute('src', /\/baiducloud-color\.svg\?v=/u);
  await expect(page.locator('[data-route-family="gemini"] img.brand-icon')).toHaveAttribute('src', /\/gemini-color\.svg\?v=/u);
  await expect(page.locator('[data-route-provider="vertex"] img.brand-icon').first()).toHaveAttribute('src', /\/vertexai-color\.svg\?v=/u);
  await expect(page.locator('[data-catalog-row][data-model="sensevoice-small"] .catalog-model img')).toHaveCount(0);
  const icons = page.locator('img.brand-icon');
  expect(await icons.count()).toBeGreaterThan(50);
  await expect.poll(() => icons.evaluateAll((images) => images.every((image) => image instanceof HTMLImageElement && image.complete && image.naturalWidth > 0))).toBe(true);
  const iconAttributes = await icons.evaluateAll(images => images.map(image => ({
    alt: image.getAttribute('alt'),
    ariaHidden: image.getAttribute('aria-hidden'),
    src: image.getAttribute('src'),
  })));
  const origin = new URL(baseURL).origin;
  for (const { alt, ariaHidden, src } of iconAttributes) {
    expect(alt).toBe('');
    expect(ariaHidden).toBe('true');
    expect(new URL(src, baseURL).origin).toBe(origin);
  }
  await page.evaluate(() => {
    document.documentElement.setAttribute("data-mpr-theme", "light");
    document.documentElement.setAttribute("data-llm-proxy-palette", "default");
    document.body.setAttribute("data-mpr-theme", "light");
    document.body.setAttribute("data-llm-proxy-palette", "default");
  });
  await expect(page.locator('body')).toHaveCSS('background-color', 'rgb(248, 250, 252)');
  await expect(row.locator('.catalog-model img.brand-icon')).toHaveCSS('background-color', 'rgb(242, 244, 247)');
  await row.scrollIntoViewIfNeeded();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await row.scrollIntoViewIfNeeded();
});

test("brand icons identify connection providers and available model families", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai", "siliconflow"] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const openAI = dashboard.locator('[data-connection-node]').filter({ hasText: "Default OpenAI" });
  await expect(openAI.locator('img.brand-icon')).toHaveAttribute('src', /\/openai\.svg\?v=/u);
  await expect(openAI).toContainText("OpenAI API");
  await expect(dashboard.locator('[data-model="gpt-6.2-sol"] img')).toHaveAttribute('src', /\/openai\.svg\?v=/u);
  const siliconFlow = dashboard.locator('[data-connection-node]').filter({ hasText: "Default SiliconFlow" });
  await expect(siliconFlow.locator('img.brand-icon')).toHaveAttribute('src', /\/siliconcloud-color\.svg\?v=/u);
  await siliconFlow.getByRole("button", { name: "Default SiliconFlow", exact: true }).click();
  await expect(dashboard.locator('[data-model] brand-icon[identifier="deepseek-r1"] img')).toHaveAttribute('src', /\/deepseek-color\.svg\?v=/u);
  await selectModelTask(dashboard, 'transcription');
  const senseVoice = dashboard.locator('[data-model="sensevoice-small"]');
  await expect(senseVoice).toBeVisible();
  await expect(senseVoice.locator('brand-icon img')).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test("OpenAI connection storage saves automatically and restores inheritance", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile(false, true);
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai", "siliconflow"]});
  const id = fixtureConnectionID(profile, "openai");
  let version = 1;
  /** @type {boolean|null} */ let override = null;
  /** @type {any} */ let openAI;
  await installConnectionInventoryRoute(page, () => [profile], body => {
    openAI = body.connections.find(connection => connection.id === id);
    Object.assign(openAI, {version, response_storage: {default: true, override}});
    return body;
  });
  const patches = [];
  let conflicts = 0;
  await page.route(`${baseURL}/api/management/connections/${id}`, async route => {
    if (route.request().method() === "GET") {
      await route.fulfill({json: {...openAI, version, response_storage: {default: true, override}}});
      return;
    }
    expect(route.request().method()).toBe("PATCH");
    const patch = route.request().postDataJSON();
    patches.push(patch);
    if (conflicts > 0) {
      conflicts -= 1;
      version += 1;
      await route.fulfill({status: 409, json: {error: {code: "managed_connection_conflict"}}});
      return;
    }
    expect(patch.version).toBe(version);
    override = patch.store_responses;
    version += 1;
    await route.fulfill({json: {...openAI, version, response_storage: {default: true, override}}});
  });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const checkbox = dashboard.getByRole("checkbox", {name: "Store responses with OpenAI"});
  await expect(checkbox).toBeChecked();
  await checkbox.uncheck();
  await expect(dashboard.getByRole("status").filter({hasText: "OpenAI response storage saved."})).toBeVisible();
  await page.reload();
  await expect(checkbox).not.toBeChecked();
  await checkbox.check();
  await expect(dashboard.getByRole("status").filter({hasText: "OpenAI response storage saved."})).toBeVisible();
  expect(patches).toEqual([{version: 1, store_responses: false}, {version: 2, store_responses: null}]);
  conflicts = 1;
  await checkbox.uncheck();
  await expect(dashboard.getByRole("status").filter({hasText: "OpenAI response storage saved."})).toBeVisible();
  expect(patches.slice(2)).toEqual([{version: 3, store_responses: false}, {version: 4, store_responses: false}]);
  await expect(checkbox).not.toBeChecked();
  conflicts = 2;
  await checkbox.check();
  await expect(dashboard.getByText(/The connection changed/u)).toBeVisible();
  await expect(dashboard.getByText("Response storage change pending.")).toBeVisible();
  await expect(checkbox).toBeChecked();
  await dashboard.getByRole("button", {name: "Default SiliconFlow", exact: true}).click();
  await expect(checkbox).toHaveCount(0);
  await dashboard.getByRole("button", {name: "Default OpenAI", exact: true}).click();
  await expect(dashboard.getByText("Response storage change pending.")).toBeVisible();
  await checkbox.focus();
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await expect(dashboard.getByText("Response storage change pending.")).toBeHidden();
  await expect(checkbox).toBeChecked();
  await expect(checkbox).toBeFocused();
  expect(patches.at(-1)).toEqual({version: 7, store_responses: null});
});

test("OpenAI connection storage refreshes on return and preserves edits during reconnection", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile(false, true);
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  const id = fixtureConnectionID(profile, "openai");
  let version = 1;
  /** @type {boolean|null} */ let override = null;
  /** @type {any} */ let openAI;
  const savedConnection = () => ({...openAI, version, response_storage: {default: true, override}});
  await installConnectionInventoryRoute(page, () => [profile], body => {
    openAI = body.connections.find(connection => connection.id === id);
    Object.assign(openAI, savedConnection());
    return body;
  });
  const patches = [];
  const releaseRead = Promise.withResolvers();
  let holdRead = false;
  let failRead = false;
  await page.route(`${baseURL}/api/management/connections/${id}`, async route => {
    if (route.request().method() === "GET") {
      if (holdRead) await releaseRead.promise;
      await route.fulfill(failRead ? {status: httpInternalServerError} : {json: savedConnection()});
      return;
    }
    expect(route.request().method()).toBe("PATCH");
    const patch = route.request().postDataJSON();
    patches.push(patch);
    expect(patch.version).toBe(version);
    override = patch.store_responses;
    version += 1;
    await route.fulfill({json: savedConnection()});
  });

  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const checkbox = dashboard.getByRole("checkbox", {name: "Store responses with OpenAI"});
  await expect(checkbox).toBeChecked();
  const promptName = "Provider system prompt for Default";
  await dashboard.locator("summary").filter({hasText: promptName}).click();
  const prompt = dashboard.getByRole("textbox", {name: promptName});
  await prompt.fill("Keep this unsaved prompt.");
  await prompt.blur();

  version = 2;
  override = false;
  failRead = true;
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  const storageAlert = dashboard.getByRole("alert").filter({hasText: "Unable to refresh OpenAI response storage."});
  await expect(storageAlert).toBeVisible();
  await expect(checkbox).toBeChecked();
  await expect(dashboard.getByRole("region", {name: "Prepaid provider access"}).getByRole("alert")).toHaveCount(0);

  failRead = false;
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(checkbox).not.toBeChecked();
  await expect(storageAlert).toBeHidden();
  await expect(prompt).toHaveValue("Keep this unsaved prompt.");
  expect(patches).toEqual([]);

  version = 3;
  holdRead = true;
  try {
    const read = page.waitForRequest(request => request.method() === "GET" && request.url().endsWith(`/connections/${id}`));
    await page.evaluate(() => window.dispatchEvent(new Event("online")));
    await read;
    await checkbox.check();
    await expect(checkbox).toBeChecked();
  } finally {
    releaseRead.resolve();
  }
  await expect(dashboard.getByRole("status").filter({hasText: "OpenAI response storage saved."})).toBeVisible();
  await expect(checkbox).toBeChecked();
  await expect(checkbox).toBeFocused();
  await expect(prompt).toHaveValue("Keep this unsaved prompt.");
  expect(patches).toEqual([{version: 3, store_responses: null}]);
});

test("public landing explains the product and exposes the generated capability catalog", async ({ request }) => {
  const htmlResponse = await request.get(baseURL);
  expect(htmlResponse.status()).toBe(httpOK);
  let html = await htmlResponse.text();
  expect(html).toContain('<link rel="canonical" href="https://llm-proxy.mprlab.com/">');
  expect(html).toContain("Integrate once. Use the model that fits.");
  expect(html).toContain("<title>LLM Proxy | OpenAI and Anthropic Compatible API Gateway</title>");
  expect(html).toContain("OpenAI Chat Completions and Responses");
  expect(html).toContain("Anthropic Messages");
  expect(html).toContain('"Opt-in retries and request recovery in LLM Proxy SDKs"');
  expect(html).toContain("AI-assisted builders");
  expect(html).toContain("Startups and product teams");
  expect(html).toContain("Platform and engineering teams");
  expect(html).toContain("The catalog is the source of truth.");
  expect(html).toContain("Provider lifecycle, model-onboarding, and hosted uptime commitments are outside the current catalog contract");
  const heroOffset = html.indexOf('id="hero-title"');
  const routingOverviewOffset = html.indexOf('id="routing-overview"');
  const valueStripOffset = html.indexOf('class="value-strip__grid"');
  const integrationOffset = html.indexOf('id="integrate"');
  const audienceOffset = html.indexOf('id="audience-title"');
  const capabilitiesOffset = html.indexOf('id="capabilities"');
  const modelsOffset = html.indexOf('id="models"');
  const routingTreeOffset = html.indexOf('<routing-tree class="routing-tree"');
  const capabilityCatalogOffset = html.indexOf("<capability-catalog");
  expect(heroOffset).toBeGreaterThan(-1);
  expect(heroOffset).toBeLessThan(routingOverviewOffset);
  expect(routingOverviewOffset).toBeLessThan(valueStripOffset);
  expect(valueStripOffset).toBeLessThan(routingTreeOffset);
  expect(routingTreeOffset).toBeLessThan(integrationOffset);
  expect(integrationOffset).toBeLessThan(audienceOffset);
  expect(audienceOffset).toBeLessThan(capabilitiesOffset);
  expect(capabilitiesOffset).toBeLessThan(modelsOffset);
  expect(modelsOffset).toBeLessThan(capabilityCatalogOffset);
  expect(html).toContain(`${LANDING_AUTHENTICATED_REDIRECT_ATTRIBUTE}="${applicationPath}"`);
  expect(html).not.toContain("sign-in-redirect-url=");
  expect(html).toContain(`"href":"${resourcesPath}"`);
  expect(html).toContain(`href="${apiDocumentationPath}"`);
  expect(html).toContain('<routing-tree class="routing-tree" data-enhanced="false" aria-label="Interactive LLM routing map">');
  expect(html).toContain("One integration. Choose the exact route.");
  expect(html).toContain('<canvas class="routing-tree__connectors" data-route-canvas aria-hidden="true"></canvas>');
  expect(html).toContain(`<output class="routing-tree__counts" aria-live="polite" data-route-counts>${publicCatalogRouteCounts()}</output>`);
  expect(html).toContain('data-route-family="deepseek-r1"');
  expect(html).toContain('data-route-family="muse-spark"');
  expect(html).toContain('data-route-model="muse-spark-1.2" data-route-model-family="muse-spark"');
  expect(html).toContain('data-route-family="qwen"');
  expect(html).toContain('data-route-model="kimi-k2.6" data-route-model-family="kimi-k2"');
  expect(html).toContain('data-route-model="kimi-k3" data-route-model-family="kimi-k3"');
  expect(html).toContain('data-route-model="qwen-plus" data-route-model-family="qwen"');
  expect(html).toContain('data-route-model="qwen3.7-max" data-route-model-family="qwen"');
  expect(html).toContain('data-route-model="qwen3.7-plus" data-route-model-family="qwen"');
  expect(html).toContain('data-route-model="qwen3.6-flash" data-route-model-family="qwen"');
  expect(html).toContain('data-route-model="minimax-m2.7-highspeed" data-route-model-family="minimax-m2"');
  expect(html).toContain('data-route-offering="siliconflow:deepseek-reasoner"');
  expect(html).not.toContain("data-route-publisher");
  expect(html).not.toContain("llm-proxy-routing-tree");
  expect(html).toContain('<table class="catalog-table">');
  expect(html).toContain(`<strong>${publicCapabilities.providers.length}</strong><span>Providers</span>`);
  expect(html).toContain(`<strong>${publicCapabilities.publishers.length}</strong><span>Publishers</span>`);
  expect(html).toContain(`<strong>${publicCapabilities.families.length}</strong><span>Families</span>`);
  expect(html).toContain(`<strong>${publicCapabilities.models.length}</strong><span>Exact models</span>`);
  expect(html).toContain(`<strong>${publicCapabilities.offerings.length}</strong><span>Offerings</span>`);
  expect(html).toContain('data-catalog-sort-header="publisher"');
  expect(html).toContain('data-catalog-sort-header="model"');
  expect(html).toContain('data-catalog-sort-header="capabilities"');
  expect(html).not.toContain('<th scope="col">Dictation models</th>');
  expect(html).toMatch(/<code\b[^>]*\bdata-catalog-model-id><img\b[^>]*\bdata-brand-id="gpt-6"[^>]*>gpt-6\.2-sol<\/code>/u);
  expect(html).toMatch(/<code\b[^>]*\bdata-catalog-model-id><img\b[^>]*\bdata-brand-id="gpt-transcribe"[^>]*>gpt-transcribe<\/code>/u);
  expect(html).toContain('data-publisher="openai" data-provider="openai" data-model="gpt-transcribe"');
  expect(html).not.toContain("catalog-model__default");
  expect(html).toContain('aria-label="Search all model characteristics"');
  expect(html).toContain("data-catalog-search-submit");
  expect(html).toContain("data-catalog-filter-panel");
  expect(html).toContain("data-catalog-search-text");
  expect(html).toContain("data-capability-count");
  expect(html).toContain("data-catalog-capability");
  expect(html).toContain("data-catalog-sort");
  expect(html).not.toContain('data-catalog-capability-action="background"');
  expect(html).not.toContain('data-catalog-capability-action="synchronous"');
  expect(html).not.toContain("data-catalog-provider");
  expect(html).not.toContain("data-route-picker");
  expect(html).toContain("gpt-transcribe");
  expect(html).toContain("gemini-3.5-flash");
  expect(html).toContain("claude-sonnet-4-6");
  expect(html).toContain("grok-4.3");
  expect(html).toContain("grok-imagine-video-1.5");
  expect(html).not.toContain("api_key");
  expect(html).not.toContain("base_url");
  expect(html).not.toContain("provider_model");
  expect(html).not.toContain("default_operations");
  expect(html).toContain(`data-config-url="${configPath}"`);
  expect(html).toContain(`<link rel="stylesheet" href="${mprUICSSURL}">`);
  expect(html).not.toContain(`<script src="${forbiddenTAuthBrowserClientURL}"></script>`);
  expect(html).toContain(`<script src="${mprUIConfigURL}"></script>`);
  expect(html).toContain(`data-mpr-ui-bundle-src="${mprUIBundleURL}"`);
  expect(html).toContain(
    `<script type="module" src="/assets/llm-proxy/js/ui/landingAuthRoute.js?v=${landingAuthRouteModuleRevision}"></script>`,
  );
  expect(
    html.indexOf(
      `<script type="module" src="/assets/llm-proxy/js/ui/landingAuthRoute.js?v=${landingAuthRouteModuleRevision}"></script>`,
    ),
  ).toBeLessThan(html.indexOf(`<script src="${mprUIConfigURL}"></script>`));
  expect(html).toContain('<link rel="stylesheet" href="/assets/llm-proxy/public-shell.css">');
  expect(html).toContain('<mpr-header\n      class="public-site-header"');
  expect(html).toContain('<mpr-footer\n      class="public-site-footer"\n      size="small"\n      sticky="true"');
  expect(html).toContain(`privacy-link-href="${privacyPath}"`);
  expect(html).toContain('menu=');
  expect(html).toContain("Built by Marco Polo Research Lab");
  expect(html).toContain('<meta name="theme-color" content="#0f1114">');
  const publicShellCSS = await readFile(
    path.join(siteSourceRoot, "assets/llm-proxy/public-shell.css"),
    "utf8",
  );
  expect(publicShellCSS).toContain(".public-site-footer-layout");
  expect(publicShellCSS).not.toContain(".mpr-footer__");
  expect(publicShellCSS).not.toContain("[data-mpr-footer");

  const page = await request.get(`${baseURL}${applicationPath}`);
  expect(page.status()).toBe(httpOK);
  const managementHTML = await page.text();
  expect(managementHTML).toContain("<title>LLM Proxy</title>");
  expect(managementHTML).not.toContain("<title>Manage LLM Proxy</title>");
  expect(managementHTML).toContain('<meta name="robots" content="noindex, nofollow">');
  expect(managementHTML).toContain('<link rel="canonical" href="https://llm-proxy.mprlab.com/app/">');
  expect(managementHTML).toContain(`data-config-url="${configPath}"`);
  expect(managementHTML).toContain(`<link rel="stylesheet" href="${mprUICSSURL}">`);
  expect(managementHTML).not.toContain(`<script src="${forbiddenTAuthBrowserClientURL}"></script>`);
  expect(managementHTML).toContain(`<script src="${mprUIConfigURL}"></script>`);
  expect(managementHTML).toContain(`data-mpr-ui-bundle-src="${mprUIBundleURL}"`);
  expect(managementHTML).toContain(`<script type="module" src="/assets/llm-proxy/js/startupGuard.js?v=${applicationModuleRevision}"></script>`);
  expect(managementHTML).toContain(
    `<script id="llm-proxy-application-module" type="module" src="/assets/llm-proxy/js/app.js?v=${applicationModuleRevision}"></script>`,
  );
  expect(managementHTML).toContain('<mpr-footer\n      class="public-site-footer"\n      size="small"\n      sticky="true"');
  for (const moduleFile of applicationModuleFiles) {
    const moduleSource = await readFile(path.join(siteSourceRoot, "assets/llm-proxy/js", moduleFile), "utf8");
    for (const specifier of runtimeJavaScriptSpecifiers(moduleSource)) {
      expect(specifier, `${moduleFile} must use the current application module revision`).toContain(`?v=${applicationModuleRevision}`);
    }
    for (const revision of moduleSource.matchAll(/\?v=([a-z0-9]+)/gu)) {
      expect(revision[1], `${moduleFile} must not reference a stale application module revision`).toBe(applicationModuleRevision);
    }
    for (const forbiddenFragment of applicationForbiddenTAuthFragments) {
      expect(moduleSource, `${moduleFile} must delegate browser authentication to MPR UI`).not.toContain(
        forbiddenFragment,
      );
    }
  }
  const landingAuthRouteSource = await readFile(
    path.join(siteSourceRoot, "assets/llm-proxy/js/ui/landingAuthRoute.js"),
    "utf8",
  );
  for (const forbiddenFragment of applicationForbiddenTAuthFragments) {
    expect(
      landingAuthRouteSource,
      "the landing route policy must not implement or inspect TAuth state",
    ).not.toContain(forbiddenFragment);
  }
  expect(managementHTML).not.toContain("MarcoPoloResearchLab/mpr-ui@v");
  expect(managementHTML).not.toContain("Sign in to manage LLM Proxy keys");
  expect(managementHTML).toContain(`privacy-link-href="${privacyPath}"`);
  expect(managementHTML).toMatch(/<notification-region\s+slot="aux"[\s\S]*?<mpr-user\s+slot="aux"/);
  expect(managementHTML).toContain('<body x-data="llmProxyManagementApplication" x-init="init()">');
  expect(managementHTML).toContain("<llm-proxy-management-application");
  expect(managementHTML).not.toContain("llm-proxy-key-management");
  expect(managementHTML).not.toContain("providerUsed");
  expect(managementHTML).not.toContain('x-init="bindNotificationRegion($el)"');
  expect(managementHTML).toContain('<a slot="brand" class="llm-proxy-header-brand" href="/" aria-label="LLM Proxy home">');
  expect(managementHTML).toContain(`<img class="llm-proxy-header-brand__logo" src="${appIconPath}" alt="" aria-hidden="true">`);
  expect(managementHTML).toContain('<span class="llm-proxy-header-brand__title">LLM Proxy</span>');
  expect(managementHTML).not.toContain("brand-label=");
  expect(managementHTML).not.toContain("data:image");
  expect(managementHTML).toContain(
    '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Material+Symbols+Outlined&amp;icon_names=content_copy,delete,help,key,visibility,visibility_off&amp;display=block">',
  );
  expect(managementHTML).toContain('<connection-dashboard');

  const removedApplicationResponse = await request.get(`${baseURL}${removedApplicationPath}`);
  expect(removedApplicationResponse.status()).toBe(httpNotFound);

  html = managementHTML;
  expect(html).toContain('<meta name="theme-color" content="#0076c3">');
  expect(html).toContain(`<link rel="icon" type="image/svg+xml" href="${faviconPath}">`);
  expect(html).toContain(`<link rel="apple-touch-icon" href="${appleTouchIconPath}">`);
  expect(html).toContain(`data-config-url="${configPath}"`);
  expect(html).toContain(`<link rel="stylesheet" href="${mprUICSSURL}">`);
  expect(html).not.toContain(`<script src="${forbiddenTAuthBrowserClientURL}"></script>`);
  expect(html).toContain(`<script src="${mprUIConfigURL}"></script>`);
  expect(html).toContain(`data-mpr-ui-bundle-src="${mprUIBundleURL}"`);
  expect(html).toContain(`<script type="module" src="/assets/llm-proxy/js/startupGuard.js?v=${applicationModuleRevision}"></script>`);
  expect(html).toContain(
    `<script id="llm-proxy-application-module" type="module" src="/assets/llm-proxy/js/app.js?v=${applicationModuleRevision}"></script>`,
  );
  expect(html).not.toContain("MarcoPoloResearchLab/mpr-ui@v");
  expect(html).toMatch(/<notification-region\s+slot="aux"[\s\S]*?<mpr-user\s+slot="aux"/);
  expect(html).toContain('<body x-data="llmProxyManagementApplication" x-init="init()">');
  expect(html).not.toContain('x-init="bindNotificationRegion($el)"');
  expect(html).toContain('<a slot="brand" class="llm-proxy-header-brand" href="/" aria-label="LLM Proxy home">');
  expect(html).toContain(`<img class="llm-proxy-header-brand__logo" src="${appIconPath}" alt="" aria-hidden="true">`);
  expect(html).toContain('<span class="llm-proxy-header-brand__title">LLM Proxy</span>');
  expect(html).not.toContain("brand-label=");
  expect(html).not.toContain("data:image");
  expect(html).toContain(
    '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Material+Symbols+Outlined&amp;icon_names=content_copy,delete,help,key,visibility,visibility_off&amp;display=block">',
  );
  expect(html).toContain('<connection-dashboard');
  expect(html).toContain('x-on:llm-proxy:connection-context="applyConnectionContext($event)"');
  expect(html).not.toContain('<settings-overlay');
  expect(html).not.toContain('x-ref="usageTenantSelector"');
  expect(html).toContain('x-on:click="toggleAllTenants()"');
  expect(html).toContain('x-text="copy.allTenants"');

  const mprShellResponse = await request.get(`${baseURL}/assets/llm-proxy/js/core/mprShell.js`);
  expect(mprShellResponse.status()).toBe(httpOK);
  const mprShellJavaScript = await mprShellResponse.text();
  expect(mprShellJavaScript).toContain("whenAutoOrchestrationReady");
  expect(mprShellJavaScript).not.toContain("data-mpr-user-status");
  expect(mprShellJavaScript).not.toContain("MutationObserver");
  expect(mprShellJavaScript).not.toContain("applyYamlConfig");

  const managementApplicationResponse = await request.get(`${baseURL}/assets/llm-proxy/js/ui/managementApplication.js`);
  expect(managementApplicationResponse.status()).toBe(httpOK);
  const managementApplicationJavaScript = await managementApplicationResponse.text();
  expect(managementApplicationJavaScript).toContain("createManagementApplication");
  expect(managementApplicationJavaScript).not.toContain("readMprUIAuthStatus");
  expect(managementApplicationJavaScript).not.toContain("autosaveSelectedProvider");

  const authenticationLifecycleResponse = await request.get(`${baseURL}/assets/llm-proxy/js/ui/authenticationLifecycle.js`);
  expect(authenticationLifecycleResponse.status()).toBe(httpOK);
  const authenticationLifecycleJavaScript = await authenticationLifecycleResponse.text();
  expect(authenticationLifecycleJavaScript).toContain("readMprUIAuthStatus");
  expect(authenticationLifecycleJavaScript).not.toContain("document.cookie");
  expect(authenticationLifecycleJavaScript).not.toContain("localStorage");
  expect(authenticationLifecycleJavaScript).not.toContain("/auth/session");

  const dashboardResponse = await request.get(`${baseURL}/assets/llm-proxy/js/ui/connectionDashboard.js`);
  expect(dashboardResponse.status()).toBe(httpOK);
  const dashboardJavaScript = await dashboardResponse.text();
  expect(dashboardJavaScript).toContain('Connect to choose models');
  expect(dashboardJavaScript).toContain('target="_blank" rel="noopener noreferrer"');
  expect(dashboardJavaScript).toContain('data-connect=');
  expect(dashboardJavaScript).toContain('>Use as default</button>');
  for (const obsoleteModule of ['providerSettings', 'providerEditor', 'providerCredentials', 'routingDefaults', 'profileMutations', 'clientAccess', 'providerCards']) {
    expect((await request.get(`${baseURL}/assets/llm-proxy/js/ui/${obsoleteModule}.js`)).status()).toBe(httpNotFound);
  }

  const notificationsResponse = await request.get(`${baseURL}/assets/llm-proxy/js/ui/notifications.js`);
  expect(notificationsResponse.status()).toBe(httpOK);
  const notificationsJavaScript = await notificationsResponse.text();
  expect(notificationsJavaScript.match(/window\.setTimeout/g)).toHaveLength(1);
  expect(notificationsJavaScript).toContain("NOTICE_AUTO_DISMISS_MILLISECONDS");

  const constantsResponse = await request.get(`${baseURL}/assets/llm-proxy/js/constants.js`);
  expect(constantsResponse.status()).toBe(httpOK);
  const constantsJavaScript = await constantsResponse.text();
  expect(constantsJavaScript).toContain("export const NOTICE_AUTO_DISMISS_MILLISECONDS = 10_000;");
  expect(constantsJavaScript).toContain("Provider settings saved");
  expect(constantsJavaScript).toContain('systemPromptHidden: "Hidden"');
  expect(constantsJavaScript).toContain('systemPromptExpanded: "Expanded"');
  expect(constantsJavaScript).toContain('providerClose: "Close provider settings"');
  expect(constantsJavaScript).not.toContain("providerReplaceKey");
  expect(constantsJavaScript).not.toContain("providerDone");
  expect(constantsJavaScript).not.toContain('saveProviderKey: "Save key"');
  expect(constantsJavaScript).not.toContain('updateProviderKey: "Update key"');
  expect(constantsJavaScript).not.toContain('saveDefaults: "Save defaults"');
  expect(constantsJavaScript).not.toContain("providerBaseURL");
  expect(constantsJavaScript).not.toContain("providerKeySuffix");

  const stylesheetResponse = await request.get(`${baseURL}/assets/llm-proxy/styles.css`);
  expect(stylesheetResponse.status()).toBe(httpOK);
  const stylesheet = await stylesheetResponse.text();
  expect(stylesheet).toContain("#llm-proxy-header notification-region[slot=\"aux\"]");
  expect(stylesheet).toContain("order: -1;");
  expect(stylesheet).not.toContain("shadowRoot");
  expect(stylesheet).not.toContain('.settings-grid-form button[type="submit"]');
  expect(stylesheet).toContain(".system-prompt-disclosure[open] .system-prompt-summary::after");

  const faviconResponse = await request.get(`${baseURL}${faviconPath}`);
  expect(faviconResponse.status()).toBe(httpOK);
  expect(faviconResponse.headers()["content-type"]).toContain(mimeTypes[".svg"]);
  const faviconSVG = await faviconResponse.text();
  expect(faviconSVG).toContain("llm-proxy Icon");
  expect(faviconSVG).toContain("#ffd369");
  expect(faviconSVG).toContain("#0063b9");

  const appIconResponse = await request.get(`${baseURL}${appIconPath}`);
  expect(appIconResponse.status()).toBe(httpOK);
  expect(appIconResponse.headers()["content-type"]).toContain(mimeTypes[".svg"]);
  const appIconSVG = await appIconResponse.text();
  expect(appIconSVG).toContain("llm-proxy Icon");
  expect(appIconSVG).toContain("#ffd369");
  expect(appIconSVG).toContain("#0063b9");
});

test("rendered application module entries and their complete internal graph share one revision", async ({ request }) => {
  const response = await request.get(`${baseURL}${applicationPath}`);
  expect(response.status()).toBe(httpOK);
  const html = await response.text();
  const firstScript = /<script\b[^>]*>[\s\S]*?<\/script>/u;
  const bootstrap = firstScript.exec(html)?.[0];
  expect(bootstrap).toMatch(/^<script id="llm-proxy-payment-continuation">/u);
  const landing = await (await request.get(baseURL)).text();
  expect(firstScript.exec(landing)?.[0]).toBe(bootstrap);
  const entries = [...html.matchAll(/<script\b[^>]*type="module"[^>]*src="([^"]+)"/gu)]
    .map(match => new URL(match[1], `${baseURL}${applicationPath}`));
  expect(entries.map(url => url.pathname).sort()).toEqual([
    "/assets/llm-proxy/js/app.js", "/assets/llm-proxy/js/brandIconElement.js", "/assets/llm-proxy/js/startupGuard.js",
  ]);
  const pending = [...entries];
  const visited = new Set();
  while (pending.length) {
    const url = pending.shift();
    if (visited.has(url.href)) continue;
    expect(url.origin).toBe(baseURL);
    expect(url.search).toBe(`?v=${applicationModuleRevision}`);
    visited.add(url.href);
    const moduleResponse = await request.get(url.href);
    expect(moduleResponse.status(), url.pathname).toBe(httpOK);
    const source = await moduleResponse.text();
    const specifiers = runtimeJavaScriptSpecifiers(source);
    // The Alpine module is selected by a runtime URL in the canonical constants.
    for (const match of source.matchAll(/["'](\/assets\/llm-proxy\/js\/[^"']+\.js\?v=[^"']+)["']/gu)) specifiers.push(match[1]);
    for (const specifier of specifiers) pending.push(new URL(specifier, url));
  }
  expect([...visited].some(url => url.includes("/core/backendClient.js?"))).toBe(true);
  expect([...visited].some(url => url.includes("/ui/authenticationLifecycle.js?"))).toBe(true);
  expect([...visited].some(url => url.includes("/alpineRuntime.js?"))).toBe(true);
  expect([...visited].some(url => url.includes("/ui/paymentHistory.js?"))).toBe(true);
});

test("the routing tree and capability catalog remain complete without JavaScript", async ({ browser }) => {
  const browserContext = await browser.newContext({ javaScriptEnabled: false });
  const page = await browserContext.newPage();
  await page.goto(baseURL);

  const routingTree = page.locator("routing-tree");
  await expect(page.locator("#routing-overview routing-tree")).toHaveCount(1);
  await expect(page.locator("#models > routing-tree")).toHaveCount(0);
  await expect(routingTree).toHaveAttribute("data-enhanced", "false");
  await expect(routingTree.locator("[data-route-family]")).toHaveCount(publicCapabilities.families.length);
  await expect(routingTree.locator("[data-route-provider]")).toHaveCount(publicCapabilities.offerings.length);
  await expect(routingTree.locator("[data-route-model]")).toHaveCount(publicCapabilities.models.length);
  for (const [attribute, entries] of [
    ["data-route-family", publicCapabilities.families],
    ["data-route-model", publicCapabilities.models],
    ["data-route-offering", publicCapabilities.offerings],
  ]) {
    expect(await routingTree.locator(`[${attribute}]`).evaluateAll(
      (elements, name) => elements.map(element => element.getAttribute(name)).sort(), attribute,
    )).toEqual(entries.map(entry => entry.identifier).sort());
  }
  await expect(routingTree.locator("[data-route-weight-access]")).toHaveCount(2);
  await expect(routingTree.locator("[data-route-capability]")).toHaveCount(8);
  await expect(routingTree.locator('[data-route-capability="images"]')).toHaveCount(1);
  await expect(routingTree.locator('[data-task]')).toHaveCount(0);
  await expect(routingTree.locator('[data-route-weight-access="proprietary"]')).toHaveAttribute("aria-pressed", "true");
  await expect(routingTree.locator('[data-route-weight-access="open_weights"]')).toHaveAttribute("aria-pressed", "true");
  await expect(routingTree.locator('[data-route-capability="all"]')).toHaveAttribute("aria-pressed", "true");
  await expect(routingTree.locator('[data-route-weight-access][aria-pressed="true"]')).toHaveCount(2);
  await expect(routingTree.locator('[data-route-capability][aria-pressed="true"]')).toHaveCount(1);
  await expect(routingTree.locator('[data-route-family]:visible')).toHaveCount(publicCapabilities.families.length);
  await expect(routingTree.locator("[data-route-counts]")).toHaveText(publicCatalogRouteCounts());
  await expect(routingTree.locator('[data-route-family="claude-fable"]')).toHaveAttribute("aria-pressed", "true");
  await expect(routingTree.locator('[data-route-model-group="claude-fable"]')).toBeVisible();
  await expect(routingTree.locator('[data-route-model-group="grok"]')).toBeHidden();
  await expect(routingTree.locator('[data-route-provider-group="claude-fable-5"] [data-route-provider="anthropic"]')).toHaveAttribute("aria-pressed", "true");
  await expect(routingTree.locator('[data-route-selected-provider]')).toHaveText("anthropic");
  await expect(routingTree.locator('[data-route-selected-model]')).toHaveText("claude-fable-5");
  await expect(routingTree.locator("button:enabled")).toHaveCount(0);

  const catalog = page.locator("capability-catalog");
  await expect(catalog).toHaveAttribute("data-enhanced", "false");
  await expect(catalog.locator("[data-catalog-toolbar]")).toBeHidden();
  await expect(catalog.getByRole("columnheader")).toHaveText(["Publisher", "Model", "Provider offerings and capabilities"]);
  await expect(catalog.locator("[data-catalog-row]")).toHaveCount(publicCapabilities.models.length);
  expect(await catalog.locator("[data-catalog-row]").evaluateAll(
    elements => elements.map(element => element.getAttribute("data-model")).sort(),
  )).toEqual(publicCapabilities.models.map(model => model.identifier).sort());
  await expect(catalog.locator('[data-model="gpt-transcribe"]')).toContainText("Dictation");
  await expect(catalog.locator('[data-model="gpt-6-luna"]')).toContainText("Image input");
  await expect(catalog.locator('[data-model="claude-fable-5"]')).toContainText("Image input");
  await expect(catalog.locator('[data-model="grok-4.5"]')).toContainText("Image input");
  await expect(catalog.locator('[data-model="gemini-3.5-flash"]')).toContainText("Image input");
  await expect(catalog.locator('[data-model="gemini-3.5-flash"]')).toContainText("Audio message input");
  await expect(catalog.locator('[data-model="kimi-k2.6"]')).toContainText("Image input");
  await expect(catalog.locator('[data-model="kimi-k3"]')).toContainText("Reasoning");
  await expect(catalog.locator('[data-model="minimax-m2.7-highspeed"]')).toContainText("204800 token output");
  const museSpark12Row = catalog.locator('[data-model="muse-spark-1.2"]');
  await expect(museSpark12Row).toHaveCount(1);
  await expect(museSpark12Row).toContainText("Meta");
  await expect(museSpark12Row).toContainText("Text generation");
  await expect(museSpark12Row).not.toContainText("Image input");
  await expect(museSpark12Row).not.toContainText("Reasoning");
  await expect(catalog.locator('[data-model="muse-spark-1.2-contributor"]')).toHaveCount(0);

  const footer = page.locator(".public-site-footer-fallback");
  await expect(footer).toBeVisible();
  await expect(footer.getByRole("link", { name: "Resources" })).toHaveAttribute("href", resourcesPath);
  await expect(footer.getByRole("link", { name: "Privacy" })).toHaveAttribute("href", privacyPath);
  await expect(footer.getByRole("link", { name: "Terms" })).toHaveAttribute("href", termsPath);
  const projects = footer.locator("details");
  await projects.locator("summary").click();
  await expect(projects).toHaveAttribute("open", "");
  await expect(projects.getByRole("link")).toHaveCount(10);

  await browserContext.close();
});

test("the route explorer applies each canonical theme palette", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(baseURL);

  const routingTree = page.locator("routing-tree");
  const routeOverview = page.locator(".route-overview");
  const routeFilter = routingTree.locator('[data-route-capability="reasoning"]');
  const routeBranch = routingTree.locator('.routing-tree__family[aria-pressed="false"]:visible').first();
  const routeProduct = routingTree.locator("[data-route-product]");
  const routeProxy = routingTree.locator("[data-route-proxy]");
  const routeCanvas = routingTree.locator("[data-route-canvas]");
  await expect(routingTree).toHaveAttribute("data-enhanced", "true");

  const themeModes = [
    {
      theme: "light",
      palette: "default",
      routeColors: {
        section: "rgb(238, 242, 247)",
        surface: "rgb(255, 255, 255)",
        filter: "rgb(248, 250, 252)",
        branch: "rgb(248, 250, 252)",
        product: "rgb(248, 250, 252)",
        proxy: "rgb(236, 253, 245)",
      },
    },
    {
      theme: "light",
      palette: "sunrise",
      routeColors: {
        section: "rgb(255, 237, 213)",
        surface: "rgb(255, 251, 235)",
        filter: "rgb(255, 247, 237)",
        branch: "rgb(255, 247, 237)",
        product: "rgb(255, 247, 237)",
        proxy: "rgb(254, 243, 199)",
      },
    },
    {
      theme: "dark",
      palette: "default",
      routeColors: {
        section: "rgb(18, 21, 26)",
        surface: "rgb(17, 20, 25)",
        filter: "rgb(23, 26, 31)",
        branch: "rgb(24, 27, 32)",
        product: "rgb(24, 27, 32)",
        proxy: "rgb(20, 38, 34)",
      },
    },
    {
      theme: "dark",
      palette: "forest",
      routeColors: {
        section: "rgb(5, 46, 43)",
        surface: "rgb(8, 40, 32)",
        filter: "rgb(11, 48, 39)",
        branch: "rgb(13, 53, 43)",
        product: "rgb(13, 53, 43)",
        proxy: "rgb(15, 61, 46)",
      },
    },
  ];
  const routeCanvasImages = [];
  for (const themeMode of themeModes) {
    await page.evaluate(({ theme, palette }) => {
      document.documentElement.setAttribute("data-mpr-theme", theme);
      document.documentElement.setAttribute("data-llm-proxy-palette", palette);
      document.body.setAttribute("data-mpr-theme", theme);
      document.body.setAttribute("data-llm-proxy-palette", palette);
    }, themeMode);
    await expect.poll(async () => ({
      section: await routeOverview.evaluate((sectionElement) => getComputedStyle(sectionElement).backgroundColor),
      surface: await routingTree.evaluate((treeElement) => getComputedStyle(treeElement).backgroundColor),
      filter: await routeFilter.evaluate((filterElement) => getComputedStyle(filterElement).backgroundColor),
      branch: await routeBranch.evaluate((branchElement) => getComputedStyle(branchElement).backgroundColor),
      product: await routeProduct.evaluate((productElement) => getComputedStyle(productElement).backgroundColor),
      proxy: await routeProxy.evaluate((proxyElement) => getComputedStyle(proxyElement).backgroundColor),
    })).toEqual(themeMode.routeColors);
    await page.evaluate(() => new Promise((resolve) => {
      requestAnimationFrame(() => requestAnimationFrame(() => resolve(undefined)));
    }));
    routeCanvasImages.push(await routeCanvas.evaluate((canvasElement) => {
      if (!(canvasElement instanceof HTMLCanvasElement)) {
        throw new Error("routing_tree_canvas_missing");
      }
      return canvasElement.toDataURL();
    }));
  }
  expect(new Set(routeCanvasImages).size).toBe(4);
});

test("route filters use one labeled capability row and independent modalities", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.goto(baseURL);
  const tree = page.locator('routing-tree');
  await expect(tree).toHaveAttribute('data-enhanced', 'true');
  await expect(tree.locator('.routing-tree__filters [data-task]')).toHaveCount(0);
  await expect(tree.locator('[data-route-capability="images"]')).toHaveText('Images');
  await expect(tree.locator('[data-route-capability="audio"]')).toHaveText('Audio');
  for (const width of [1440, 899, 390, 320]) {
    await page.setViewportSize({width, height:1050});
    const geometry = await tree.locator('.routing-tree__filters').evaluate(filters => {
      const bounds = filters.getBoundingClientRect();
      const input = filters.querySelector('[data-route-input]').getBoundingClientRect();
      const output = filters.querySelector('[data-route-output]').getBoundingClientRect();
      return {height:bounds.height, inputCenter:input.y+input.height/2, outputCenter:output.y+output.height/2};
    });
    if (width >= 899) {
      expect(geometry.height).toBeLessThanOrEqual(120);
    }
    expect(Math.abs(geometry.inputCenter-geometry.outputCenter)).toBeLessThanOrEqual(1);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
    for (const control of await tree.locator('.routing-tree__filters button, [data-route-input], [data-route-output]').all()) {
      const bounds = await control.boundingBox();
      expect(bounds.x).toBeGreaterThanOrEqual(0);
      expect(bounds.x+bounds.width).toBeLessThanOrEqual(width);
    }
    await tree.getByLabel('Input', {exact:true}).selectOption('image');
    await expect(tree.locator('[data-route-counts]')).not.toContainText('0 families');
    await tree.getByLabel('Input', {exact:true}).selectOption('');
    await tree.locator('.routing-tree__header').evaluate(header=>header.scrollIntoView({block:'start'}));
    await tree.locator('.routing-tree__header').screenshot({path:`/tmp/llm-proxy-annotations/route-filters-${width}.png`});
  }
});

test("route explorer family labels fit beside their counts as the page reflows", async ({ page }) => {
  await installAssetRoutes(page, {initialAuthStatus: "unauthenticated"});
  await page.goto(baseURL);
  const tree = page.locator("routing-tree");
  await expect(tree).toHaveAttribute("data-enhanced", "true");
  const selected = tree.locator('[data-route-family="claude-fable"]');

  for (const width of [768, 700, 900, 1280, 640, 390, 320]) {
    await page.setViewportSize({width, height: 900});
    const overlappingLabels = await tree.locator("[data-route-family]:visible").evaluateAll(buttons => buttons.flatMap(button => {
      const label = button.querySelector("strong");
      const count = button.querySelector("[data-route-family-model-count]")?.getBoundingClientRect();
      if (!label?.lastChild || !count) throw new Error("Route explorer family label or count is missing");
      const text = document.createRange();
      text.selectNode(label.lastChild);
      const buttonBounds = button.getBoundingClientRect();
      const overlaps = [...text.getClientRects()].some(line => (
        line.left < buttonBounds.left - 1 || line.right > buttonBounds.right + 1
        || (line.left < count.right && line.right > count.left && line.top < count.bottom && line.bottom > count.top)
      ));
      return overlaps ? [label.textContent.trim()] : [];
    }));
    expect(overlappingLabels, `family labels at ${width}px`).toEqual([]);
    await expect(selected).toHaveAttribute("aria-pressed", "true");
  }
  await selected.press("Enter");
  await expect(selected).toHaveAttribute("aria-pressed", "true");
});

test("the route explorer exposes all capabilities and filters media through labeled controls", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.goto(baseURL);
  const routingTree = page.locator("routing-tree");
  await expect(routingTree).toHaveAttribute("data-enhanced", "true");
  await expect(routingTree.getByRole("button", { name: "All capabilities", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(routingTree.locator('[data-route-weight-access][aria-pressed="true"]')).toHaveCount(2);
  await expect(routingTree.locator('.routing-tree__filters [data-task]')).toHaveCount(0);
  for (const family of ['gpt-image','reve','whisper','higgs','pocket-tts','grok-imagine','eleven-voice-conversion','eleven-speech','claude-fable']) {
    await expect(routingTree.locator(`[data-route-family="${family}"]`)).toBeVisible();
  }
  await selectRouteFilters(routingTree,'audio','audio','audio');
  await routingTree.locator('[data-route-family="eleven-voice-conversion"]').click();
  await expect(routingTree.locator('[data-route-model="eleven_english_sts_v2"]')).toBeVisible();
  await expect(routingTree.locator('[data-route-model="eleven_multilingual_sts_v2"]')).toBeVisible();
  await routingTree.locator('[data-route-model="eleven_multilingual_sts_v2"]').click();
  await expect(routingTree.locator("[data-route-selected-model]")).toHaveText("eleven_multilingual_sts_v2");
  await expect(routingTree.locator("[data-route-selected-provider]")).toHaveText("elevenlabs");
  await selectRouteFilters(routingTree,'images','text','image');
  await routingTree.locator('[data-route-family="reve"]').click();
  await expect(routingTree.locator("[data-route-selected-model]")).toHaveText("reve-2.1");
  await expect(routingTree.locator("[data-route-selected-provider]")).toHaveText("fal");
  await routingTree.locator('[data-route-family="gpt-image"]').click();
  await expect(routingTree.locator("[data-route-selected-model]")).toHaveText("gpt-image-2");
  await expect(routingTree.locator("[data-route-selected-provider]")).toHaveText("openai");
  await expect(routingTree.getByRole('button',{name:'Images',exact:true})).toHaveAttribute('aria-pressed','true');
  await selectRouteFilters(routingTree,'audio','text','audio');
  await expect(routingTree.locator('[data-route-family="gpt-image"]')).toBeHidden();
  await expect(routingTree.locator('[data-route-family="higgs"]')).toBeVisible();
  await expect(routingTree.locator('[data-route-family="pocket-tts"]')).toBeVisible();
  await expect(routingTree.locator('[data-route-family="eleven-speech"]')).toBeVisible();
  await routingTree.locator('[data-route-family="eleven-speech"]').click();
  for (const model of ["eleven_multilingual_v2", "eleven_flash_v2_5", "eleven_turbo_v2_5", "eleven_v3"]) {
    await expect(routingTree.locator(`[data-route-model="${model}"]`)).toBeVisible();
  }
  await routingTree.locator('[data-route-model="eleven_v3"]').click();
  await expect(routingTree.locator("[data-route-selected-model]")).toHaveText("eleven_v3");
  await expect(routingTree.locator("[data-route-selected-provider]")).toHaveText("elevenlabs");
  await selectRouteFilters(routingTree,'all','text','text');
  await expect(routingTree.locator('[data-route-family="claude-fable"]')).toBeVisible();
  await expect(routingTree.locator('[data-route-family="gpt-image"]')).toBeHidden();
});

test("visitors can filter labeled capabilities and input/output pairs on exact provider offerings", async ({ page }) => {
  await installAssetRoutes(page, {initialAuthStatus:'unauthenticated'});
  await page.setViewportSize({width:1280,height:900});
  await page.goto(baseURL);
  const tree=page.locator('routing-tree');
  await expect(tree).toHaveAttribute('data-enhanced','true');
  await expect(tree).toHaveAttribute('data-route-lines-rendered','true');
  await selectRouteFilters(tree,'images','image','text');
  await tree.getByLabel('Input',{exact:true}).selectOption('image');
  await tree.getByLabel('Output',{exact:true}).selectOption('text');
  await expect(tree.locator('[data-route-family="kimi-k3"]')).toBeVisible();
  await expect(tree.locator('[data-route-family="gpt-image"]')).toBeHidden();
  await tree.locator('[data-route-family="kimi-k3"]').click();
  await expect(tree.locator('[data-route-selected-provider]')).toHaveText('moonshot');
  await expect(tree.locator('[data-route-task-details]')).toContainText('Understand images');
  await expect(tree.locator('[data-route-provider]:visible [aria-label="Understand images"]')).toBeVisible();
  await expect(tree.locator('[data-route-provider]:visible [aria-label="Generate text"]')).toBeVisible();
  const modelIcons = tree.locator('[data-route-model="kimi-k3"] .model-task-icon');
  const supportedTasks = await modelIcons.evaluateAll(icons => icons.map(icon => icon.getAttribute('aria-label')));
  expect(supportedTasks).toContain('Generate text');
  await selectRouteFilters(tree,'all','image','text');
  await expect(modelIcons).toHaveCount(supportedTasks.length);
  expect(await modelIcons.evaluateAll(icons => icons.map(icon => icon.getAttribute('aria-label')))).toEqual(supportedTasks);
  await selectRouteFilters(tree,'images','image','text');
  await expect(tree.locator('[data-route-model]:visible .model-flow')).toHaveCount(0);
  await expectFiveStageRouteOrder(tree);
  await expectSelectedRoutingFanEndpoints(tree);
  await tree.getByLabel('Output',{exact:true}).selectOption('image');
  await tree.getByLabel('Input',{exact:true}).selectOption('audio');
  await expect(tree.locator('[data-route-empty]')).toBeVisible();
  await expect(tree.locator('[data-route-stage]:visible')).toHaveCount(0);
  await expect(tree.locator('[data-route-task-details]')).toBeHidden();
  await tree.getByLabel('Input',{exact:true}).selectOption('');
  await selectRouteFilters(tree,'images','text','image');
  await expect(tree.locator('[data-route-family="kimi-k3"]')).toBeHidden();
  await expect(tree.locator('[data-route-family="gpt-image"]')).toBeVisible();
  await tree.locator('[data-route-family="gpt-image"]').click();
  await expect(tree.locator('[data-route-provider]:visible [aria-label="Generate images"]')).toBeVisible();
  await expect(tree.locator('[data-route-provider]:visible [aria-label="Generate text"]')).toHaveCount(0);
  await tree.getByLabel('Input',{exact:true}).selectOption('audio');
  await expect(tree.locator('[data-route-empty]')).toBeVisible();
  await tree.getByLabel('Output',{exact:true}).selectOption('text');
  await selectRouteFilters(tree,'audio','audio','text');
  await expect(tree.locator('[data-route-empty]')).toBeHidden();
  await expect(tree.locator('[data-route-family="whisper"]')).toBeVisible();
  await tree.locator('[data-route-capability="reasoning"]').click();
  await expect(tree.locator('[data-route-family="whisper"]')).toBeHidden();
  await tree.locator('[data-route-capability="all"]').click();
  await expect(tree.locator('[data-route-empty]')).toBeHidden();
  await tree.locator('[data-route-weight-access="proprietary"]').click();
  await expect(tree.locator('[data-route-weight-access][aria-pressed="true"]')).toHaveCount(1);
  await tree.locator('[data-route-weight-access="open_weights"]').click();
  await expect(tree.locator('[data-route-weight-access][aria-pressed="true"]')).toHaveCount(1);
  for (const width of [320,390,1280]) {
    await page.setViewportSize({width,height:900});
    await tree.locator('[data-route-capability="audio"]').focus();
    await page.keyboard.press('Enter');
    await expect(tree.locator('[data-route-capability="audio"]')).toHaveAttribute('aria-pressed','true');
    await expect(tree.locator('[data-route-capability="audio"]')).toBeFocused();
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
  }
});

for (const scenario of [
  {task:'vision', description:'Understand images', modality:'Image', capability:'image_input'},
  {task:'audio_understanding', description:'Understand audio', modality:'Audio', capability:'audio_input'},
]) {
  test(`B247 ${scenario.task} details require text and attachments`, async ({page}) => {
    await installAssetRoutes(page);
    await installManagementRoutes(page);
    // Supply the audio-capable offering at the catalog boundary; keep the real dashboard and renderer.
    if (scenario.task === 'audio_understanding') {
      const catalog = structuredClone(publicCapabilities);
      catalog.offerings.find(offering => offering.provider === 'openai' && offering.model === 'gpt-6.2-sol').capabilities.push(scenario.capability);
      await page.route(`${baseURL}${publicCapabilitiesPath}`, route => route.fulfill({json:catalog}));
    }
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator('connection-dashboard');
    await selectModelTask(dashboard, scenario.task);
    await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
    const task = dashboard.locator('[data-model-tasks] li').filter({has:page.getByText(scenario.description, {exact:true})});
    await expect(task.locator('small')).toHaveText(`Required input: Text, ${scenario.modality}. Output: Text.`);
    await expect(task.getByRole('img', {name:'Text input', exact:true})).toBeVisible();
    await expect(task.getByRole('img', {name:`${scenario.modality} input`, exact:true})).toBeVisible();
  });
}

test("B248 voice extraction supports required text and audio inputs", async ({page}) => {
  await installAssetRoutes(page, {initialAuthStatus:'unauthenticated'});
  await page.goto(baseURL);
  const tree = page.locator('routing-tree');
  await expect(tree).toHaveAttribute('data-enhanced', 'true');
  await selectRouteFilters(tree,'audio','audio','audio');
  await tree.locator('[data-route-family="whisper"]').click();
  await tree.locator('[data-route-model="whisper-base"]').click();
  const task = tree.locator('[data-route-task-details] li').filter({has:page.getByText('Extract a voice', {exact:true})});
  await expect(task.locator('small')).toHaveText('Required input: Text, Audio. Output: Audio.');
  await expect(task.getByRole('img', {name:'Text input', exact:true})).toBeVisible();
  await expect(task.getByRole('img', {name:'Audio input', exact:true})).toBeVisible();
  await tree.getByLabel('Output', {exact:true}).selectOption('audio');
  for (const input of ['text', 'audio']) {
    await tree.getByLabel('Input', {exact:true}).selectOption(input);
    await expect(tree.locator('[data-route-empty]')).toBeHidden();
    await expect(tree.locator('[data-route-model="whisper-base"]')).toBeVisible();
    await expect(tree.locator('[data-route-provider]:visible')).toHaveAttribute('data-route-provider', 'dictator');
  }
  await tree.getByLabel('Input', {exact:true}).selectOption('image');
  await expect(tree.locator('[data-route-empty]')).toBeVisible();
});

test("visitors can disclose filters, search every characteristic, and sort through table headers", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(`${baseURL}/#models`);

  const catalog = page.locator("capability-catalog");
  const rows = catalog.locator("[data-catalog-row]");
  const visibleRows = catalog.locator("[data-catalog-row]:visible");
  const resultCount = catalog.locator("[data-catalog-result-count]");
  const searchInput = catalog.getByLabel("Search all model characteristics");
  const searchSubmit = catalog.getByRole("button", { name: "Toggle capability filters" });
  const filterPanel = catalog.locator("[data-catalog-filter-panel]");
  const publisherHeader = catalog.locator('[data-catalog-sort-header="publisher"]');
  const modelHeader = catalog.locator('[data-catalog-sort-header="model"]');
  const capabilitiesHeader = catalog.locator('[data-catalog-sort-header="capabilities"]');
  await expect(catalog).toHaveAttribute("data-enhanced", "true");
  await expect(rows).toHaveCount(publicCapabilities.models.length);
  await expect(resultCount).toHaveText(publicCatalogResultCount(publicCapabilities.models.length));
  await expect(filterPanel).toBeHidden();
  await expect(searchSubmit).toHaveAttribute("aria-expanded", "false");

  await searchSubmit.click();
  await expect(filterPanel).toBeVisible();
  await expect(searchSubmit).toHaveAttribute("aria-expanded", "true");

  await searchSubmit.click();
  await expect(filterPanel).toBeHidden();
  await expect(searchSubmit).toHaveAttribute("aria-expanded", "false");

  await searchInput.focus();
  await expect(filterPanel).toBeVisible();
  await expect(searchSubmit).toHaveAttribute("aria-expanded", "true");
  await searchInput.press("Escape");
  await expect(filterPanel).toBeHidden();
  await expect(searchSubmit).toHaveAttribute("aria-expanded", "false");
  await expect(catalog.locator('[data-catalog-search-text*="background"]')).toHaveCount(0);
  await expect(catalog.locator('[data-catalog-search-text*="synchronous"]')).toHaveCount(0);
  const matchingFlashModelIDs = publicCapabilities.models.filter(model => (
    model.identifier.includes("gemini-3.5-flash")
    && publicCapabilities.offerings.some(offering => (
      offering.model === model.identifier
      && offering.wire_contract === "gemini_interactions"
      && ["image_input", "audio_input"].every(capability => offering.capabilities.includes(capability))
    ))
  )).map(model => model.identifier).sort();
  await searchInput.fill("gemini-3.5-flash gemini_interactions image_input audio_input");
  await expect(filterPanel).toBeVisible();
  await expect(resultCount).toHaveText(publicCatalogResultCount(matchingFlashModelIDs.length));
  expect(await visibleRows.evaluateAll(elements => elements.map(element => element.getAttribute("data-model")).sort()))
    .toEqual(matchingFlashModelIDs);

  await searchInput.fill("muse-spark-1.3 max");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "muse-spark-1.3");

  await searchInput.fill("gpt-6-astra openai_responses max");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "gpt-6-astra");

  await searchInput.fill("gpt-6.2-astra openai_responses xhigh");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "gpt-6.2-astra");

  await searchInput.fill("claude-opus-4-1");
  await expect(resultCount).toHaveText(publicCatalogResultCount(0));

  for (const model of ["minimax-m3", "grok-4.6", "qwen3.8-max", "qwen3.8-max-0902", "qwen3.8-2.4t-a95b", "qwen3.8-27b", "glm-5.3", "glm-5.3-flash"]) {
    const matchingModelIDs = publicCapabilities.models
      .filter(entry => entry.identifier.includes(model)).map(entry => entry.identifier).sort();
    await searchInput.fill(model);
    await expect(resultCount).toHaveText(publicCatalogResultCount(matchingModelIDs.length));
    expect(await visibleRows.evaluateAll(elements => elements.map(element => element.getAttribute("data-model")).sort()))
      .toEqual(matchingModelIDs);
  }

  for (const model of ["gemini-3.8-flash", "gemini-3.5-flash-lite", "gemini-3.1-pro-preview"]) {
    await searchInput.fill(`${model} vertex_generate_content`);
    await expect(resultCount).toHaveText(publicCatalogResultCount(1));
    await expect(visibleRows).toHaveAttribute("data-model", model);
  }

  await searchInput.fill("claude-fable-5-1 128000 xhigh");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "claude-fable-5-1");

  await searchInput.fill("claude-opus-5 128000 xhigh");
  await expect(resultCount).toHaveText(publicCatalogResultCount(2));
  expect(await visibleRows.evaluateAll(elements => elements.map(element => element.getAttribute("data-model")).sort()))
    .toEqual(["claude-opus-5", "claude-opus-5-5"]);

  await searchInput.fill("qwen3.7-plus dashscope_responses image_input");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "qwen3.7-plus");
  await expect(visibleRows).toContainText("Alibaba Cloud");

  await searchInput.fill("qwen3.8-flash dashscope_responses image_input xhigh");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "qwen3.8-flash");
  await expect(visibleRows).toContainText("Alibaba Cloud");

  await searchInput.fill("grok-4.3 xai_responses");
  await expect(resultCount).toHaveText(publicCatalogResultCount(2));

  await searchInput.fill("glm-5.2 131072 token");
  await expect(resultCount).toHaveText(publicCatalogResultCount(1));
  await expect(visibleRows).toHaveAttribute("data-model", "glm-5.2");

  await catalog.getByRole("button", { name: "Reset" }).click();
  await searchInput.fill("dictation");
  await expect(resultCount).toHaveText(publicCatalogResultCount(publicCatalogModelsWithCapabilities(["dictation"]).length));
  for (const visibleRow of await visibleRows.all()) {
    await expect(visibleRow).toHaveAttribute("data-capabilities", "dictation");
  }

  await catalog.getByRole("button", { name: "Reset" }).click();
  await catalog.getByRole("checkbox", { name: "Image input" }).check();
  await catalog.getByRole("checkbox", { name: "Audio message input" }).check();
  await expect(resultCount).toHaveText(publicCatalogResultCount(publicCatalogModelsWithCapabilities(["image_input", "audio_input"]).length));
  await expect(visibleRows).toHaveCount(publicCatalogModelsWithCapabilities(["image_input", "audio_input"]).length);

  await searchSubmit.click();
  await expect(filterPanel).toBeHidden();
  await expect(resultCount).toHaveText(publicCatalogResultCount(publicCatalogModelsWithCapabilities(["image_input", "audio_input"]).length));
  await searchSubmit.click();
  await expect(filterPanel).toBeVisible();
  await expect(catalog.getByRole("checkbox", { name: "Image input" })).toBeChecked();
  await expect(catalog.getByRole("checkbox", { name: "Audio message input" })).toBeChecked();

  await catalog.getByRole("checkbox", { name: "Dictation" }).check();
  await expect(resultCount).toHaveText(publicCatalogResultCount(0));
  await expect(catalog.locator("[data-catalog-empty]")).toBeVisible();

  await catalog.getByRole("button", { name: "Reset" }).click();
  await expect(resultCount).toHaveText(publicCatalogResultCount(publicCapabilities.models.length));
  await searchInput.press("Escape");
  await catalog.getByRole("button", { name: "Filter by Dictation" }).first().click();
  await expect(filterPanel).toBeVisible();
  await expect(catalog.getByRole("checkbox", { name: "Dictation" })).toBeChecked();
  await expect(resultCount).toHaveText(publicCatalogResultCount(publicCatalogModelsWithCapabilities(["dictation"]).length));

  await catalog.getByRole("button", { name: "Reset" }).click();
  await expect(publisherHeader).toHaveAttribute("aria-sort", "ascending");
  await catalog.getByRole("button", { name: "Sort by Publisher descending" }).click();
  await expect(publisherHeader).toHaveAttribute("aria-sort", "descending");
  await expect
    .poll(async () => rows.evaluateAll((elements) => {
        const publishersAndModels = elements.map((element) => [
          element.getAttribute("data-publisher") || "",
          element.getAttribute("data-model") || "",
        ]);
        return publishersAndModels.every((entry, index) => {
          if (index === 0) {
            return true;
          }
          const previous = publishersAndModels[index - 1];
          return previous[0].localeCompare(entry[0], undefined, { sensitivity: "base" }) > 0 ||
            (previous[0].localeCompare(entry[0], undefined, { sensitivity: "base" }) === 0 &&
              previous[1].localeCompare(entry[1], undefined, { sensitivity: "base" }) >= 0);
        });
      }))
    .toBe(true);

  await catalog.getByRole("button", { name: "Sort by Model ascending" }).click();
  await expect(modelHeader).toHaveAttribute("aria-sort", "ascending");
  await expect(publisherHeader).not.toHaveAttribute("aria-sort");
  await expect
    .poll(async () => rows.evaluateAll((elements) => {
        const models = elements.map((element) => element.getAttribute("data-model") || "");
        return models.every(
          (model, index) => index === 0 || models[index - 1].localeCompare(model, undefined, { sensitivity: "base" }) <= 0,
        );
      }))
    .toBe(true);

  await catalog.getByRole("button", { name: "Sort by Model descending" }).click();
  await expect(modelHeader).toHaveAttribute("aria-sort", "descending");
  await catalog.getByRole("button", { name: "Sort by Capabilities descending" }).click();
  await expect(capabilitiesHeader).toHaveAttribute("aria-sort", "descending");
  await expect
    .poll(async () => rows.evaluateAll((elements) => {
        const capabilityCounts = elements.map((element) => Number(element.getAttribute("data-capability-count")));
        return capabilityCounts.every(
          (capabilityCount, index) => index === 0 || capabilityCounts[index - 1] >= capabilityCount,
        );
      }))
    .toBe(true);

  await catalog.getByRole("button", { name: "Reset" }).click();
  await expect(publisherHeader).toHaveAttribute("aria-sort", "ascending");
  await expect(modelHeader).not.toHaveAttribute("aria-sort");
  await expect(capabilitiesHeader).not.toHaveAttribute("aria-sort");

  await searchInput.focus();
  await searchInput.press("Escape");
  await expect(filterPanel).toBeHidden();
  await searchInput.press("Enter");
  await expect(filterPanel).toBeVisible();

  await page.setViewportSize({ width: 390, height: 780 });
  await expect(searchInput).toBeVisible();
  await expect(filterPanel).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth === document.documentElement.clientWidth),
  ).toBe(true);
});

test("the Developers guide is readable from the homepage without a session", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  try {
    await context.route("https://**", route => route.abort());
    const page = await context.newPage();
    const directResponse = await page.goto(`${baseURL}${developersPath}`);
    expect(directResponse?.status()).toBe(httpOK);
    await page.goto(baseURL);
    const integration = page.locator("#integrate");
    await expect(integration.getByRole("link", { name: "Set up an OpenAI client" })).toHaveAttribute("href", `${developersPath}#openai-client`);
    await expect(integration.getByRole("link", { name: "Set up an Anthropic client" })).toHaveAttribute("href", `${developersPath}#anthropic-client`);
    await expect(integration.getByRole("link", { name: "SDK retries and recovery" })).toHaveAttribute("href", `${developersPath}#recovery`);
    await page.getByRole("link", { name: "For developers", exact: true }).click();
    await expect(page).toHaveURL(`${baseURL}${developersPath}`);
    await expect(page).toHaveTitle("OpenAI, Anthropic, and Native SDK Quickstarts | LLM Proxy");
    await expect(page.getByRole("heading", { name: "OpenAI, Anthropic, and LLM Proxy quickstarts", level: 1 })).toBeVisible();
    await expect(page.getByRole("region", { name: "Get an API key" })).toContainText("GET /v1/models?operation=text");

    const contents = page.getByRole("navigation", { name: "On this page" });
    await expect(contents.getByRole("link", { name: "Get an API key" })).toHaveAttribute("href", "#api-key");
    await page.getByRole("link", { name: "Choose a language", exact: true }).click();
    await expect(page).toHaveURL(`${baseURL}${developersPath}#clients`);
    const clients = page.getByRole("region", { name: "LLM Proxy clients" });
    const examples = [
      { id: "go", name: "Go", call: "client.PostMessages" },
      { id: "python", name: "Python", call: "client.post_messages" },
      { id: "nodejs", name: "Node.js and TypeScript", call: "Operation.PostV2Messages" },
      { id: "ios", name: "iOS with Swift", call: "client.call(.postV2Messages" },
      { id: "android", name: "Android with Kotlin", call: "Operation.POST_V2_MESSAGES" },
    ];
    for (const example of examples) {
      const guide = clients.locator(`details#${example.id}`);
      const summary = guide.locator("summary");
      await expect(summary).toContainText(example.name);
      await expect(guide.locator("pre").first()).toBeHidden();
      await summary.focus();
      await summary.press("Enter");
      await expect(guide.locator("pre").last()).toBeVisible();
      await expect(guide.locator("pre").last()).toContainText(example.call);
    }
    await expect(clients.locator("#ios").getByRole("link", { name: swiftSDKSourceLabel })).toHaveAttribute(
      "href", swiftSDKSourceURL,
    );
    await expect(clients.getByRole("link", { name: "v1.12.28 source tree" })).toHaveAttribute(
      "href", taggedSDKSourceURL,
    );
    await expect(contents.getByRole("link", { name: "OpenAI compatibility" })).toHaveAttribute("href", "#openai-client");
    await page.getByRole("link", { name: "Configure an OpenAI client", exact: true }).click();
    await expect(page).toHaveURL(`${baseURL}${developersPath}#openai-client`);
    const compatibleClient = page.getByRole("region", { name: "Use an existing OpenAI client" });
    await expect(compatibleClient).toContainText("GET /v1/models?operation=text");
    const javascriptExample = compatibleClient.locator("#openai-javascript pre code");
    await expect(javascriptExample).toContainText("https://llm-proxy-api.mprlab.com/v1");
    await expect(javascriptExample).toContainText("apiKey: process.env.LLM_PROXY_API_KEY");
    await expect(compatibleClient.getByRole("link", { name: "Tenant model list" })).toHaveAttribute(
      "href", `${apiDocumentationPath}#operation-listClientModels`,
    );
    await expect(compatibleClient.getByRole("link", { name: "OpenAI Chat Completions reference" })).toHaveAttribute(
      "href", "https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create",
    );
    await expect(compatibleClient.getByRole("link", { name: "OpenAI Responses reference" })).toHaveAttribute(
      "href", "https://developers.openai.com/api/reference/resources/responses/methods/create",
    );
    await expect(contents.getByRole("link", { name: "Anthropic Messages" })).toHaveAttribute("href", "#anthropic-client");
    await page.getByRole("link", { name: "Configure an Anthropic client", exact: true }).click();
    await expect(page).toHaveURL(`${baseURL}${developersPath}#anthropic-client`);
    const anthropicClient = page.getByRole("region", { name: "Use an existing Anthropic client" });
    await expect(anthropicClient).toContainText("GET /v1/models?operation=text");
    const anthropicExample = anthropicClient.locator("pre code");
    await expect(anthropicExample).toContainText('baseURL: "https://llm-proxy-api.mprlab.com"');
    await expect(anthropicExample).toContainText('defaultHeaders: { "anthropic-version": "2023-06-01" }');
    await expect(anthropicExample).toContainText("client.messages.create");
    await expect(anthropicClient.getByRole("link", { name: "Anthropic Messages API reference" })).toHaveAttribute(
      "href", "https://platform.claude.com/docs/en/api/messages/create",
    );
    await expect(page.getByRole("region", { name: "Connect a mobile app" })).toContainText("access token");
    const recovery = page.getByRole("region", { name: "Recover an accepted request" });
    await expect(recovery).toContainText("Retry-After");
    await expect(recovery).toContainText("X-LLM-Proxy-Retry-Allowed: same-intent");
    for (const width of [320, 390, 1280]) {
      await page.setViewportSize({ width, height: 844 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    }
    await page.setViewportSize({ width: 320, height: 844 });
    const goCode = clients.locator('#go pre[aria-label="First Go request"]');
    await goCode.focus();
    await goCode.press("ArrowRight");
    await expect.poll(() => goCode.evaluate(element => element.scrollLeft)).toBeGreaterThan(0);
  } finally {
    await context.close();
  }
});

test("SDK guides connect public documentation to the matching quickstarts without JavaScript", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 320, height: 844 } });
  try {
    await context.route("https://**", route => route.abort());
    const page = await context.newPage();
    for (const entryPoint of [resourcesPath, apiDocumentationPath]) {
      await page.goto(`${baseURL}${entryPoint}`);
      await page.locator(`main a[href="${developersPath}"]`).click();
      await expect(page).toHaveURL(`${baseURL}${developersPath}`);
    }
    for (const [path] of clientGuidePaths) {
      await expect(page.locator(`main a[href="${path}"]`)).toHaveCount(1);
    }
    for (const [path, section] of clientGuidePaths) {
      const response = await page.goto(`${baseURL}${path}`);
      expect(response?.status(), path).toBe(httpOK);
      const canonical = `https://llm-proxy.mprlab.com${path}`;
      await expect(page.locator('link[rel="canonical"]')).toHaveAttribute("href", canonical);
      await expect(page.locator('meta[property="og:url"]')).toHaveAttribute("content", canonical);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), path).toBe(true);
      if (path === swiftSDKResourcePath) {
        await expect(page.getByRole("link", { name: swiftSDKSourceLabel })).toHaveAttribute("href", swiftSDKSourceURL);
      } else if (path === kotlinSDKResourcePath) {
        await expect(page.getByRole("link", { name: "Get the v1.12.28 source from GitHub" })).toHaveAttribute(
          "href", taggedSDKSourceURL,
        );
      }
      const quickstart = `${developersPath}#${section}`;
      const getStarted = page.locator(".resource-hero .resource-button");
      await expect(getStarted).toHaveAttribute("href", quickstart);
      await expect(page.locator(".resource-final-cta .resource-button")).toHaveAttribute("href", quickstart);
      await getStarted.click();
      await expect(page).toHaveURL(`${baseURL}${quickstart}`);
      await expect(page.locator(`#${section}`)).toBeVisible();
    }
    for (const [path, section] of [
      [openAIProtocolResourcePath, "openai-client"],
      [anthropicProtocolResourcePath, "anthropic-client"],
    ]) {
      await page.goto(`${baseURL}${resourcesPath}`);
      const card = page.locator(`.resource-guide-grid--integrations a[href="${path}"]`);
      await expect(card).toBeVisible();
      await card.click();
      await expect(page).toHaveURL(`${baseURL}${path}`);
      await expect(page.locator('link[rel="canonical"]')).toHaveAttribute("href", `https://llm-proxy.mprlab.com${path}`);
      await expect(page.locator("article pre code").first()).toBeVisible();
      await expect(page.locator("main")).toContainText("Set LLM_PROXY_MODEL to any returned id");
      const quickstart = `${developersPath}#${section}`;
      await expect(page.locator(".resource-byline")).toContainText("Maintained by");
      await expect(page.locator(".resource-hero .resource-button")).toHaveAttribute("href", quickstart);
      const cta = page.locator(".resource-final-cta .resource-button");
      await expect(cta).toHaveAttribute("href", quickstart);
      await cta.click();
      await expect(page.locator(`#${section}`)).toBeVisible();
    }
  } finally {
    await context.close();
  }
});

test("every public HTML page publishes its canonical MPR header and the identical footer", async ({ request }) => {
  const sitemapResponse = await request.get(`${baseURL}${sitemapPath}`);
  expect(sitemapResponse.status()).toBe(httpOK);
  const sitemapXML = await sitemapResponse.text();
  const publicPaths = [...sitemapXML.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => new URL(match[1]).pathname);
  expect(publicPaths).toHaveLength(generatedResourcePageCount + 6);

  let canonicalFooter = "";
  for (const publicPath of publicPaths) {
    const response = await request.get(`${baseURL}${publicPath}`);
    expect(response.status(), publicPath).toBe(httpOK);
    const html = await response.text();
    const shell = publicShellMarkup(html);
    canonicalFooter ||= shell.footer;
    expect(shell.header, publicPath).toBe(publicPath === "/" ? renderLandingHeader() : renderPublicHeader());
    expect(shell.footer, publicPath).toBe(canonicalFooter);
    expect(html, publicPath).toContain(`<link rel="stylesheet" href="${mprUICSSURL}">`);
    expect(html, publicPath).toContain(`<script defer src="${LOOPAWARE_PIXEL_URL}"></script>`);
    expect(html, publicPath).toContain('<link rel="stylesheet" href="/assets/llm-proxy/public-shell.css">');
    expect(html, publicPath).toContain(`<script src="${mprUIConfigURL}"></script>`);
    expect(html, publicPath).toContain(`data-mpr-ui-bundle-src="${mprUIBundleURL}"`);
    expect(html, publicPath).toContain(`data-config-url="${configPath}"`);
    if (publicPath === "/") {
      expect(shell.header, publicPath).toContain(
        `${LANDING_AUTHENTICATED_REDIRECT_ATTRIBUTE}="${applicationPath}"`,
      );
      expect(shell.header, publicPath).not.toContain("sign-in-redirect-url=");
      expect(html, publicPath).toContain(
        `<script type="module" src="/assets/llm-proxy/js/ui/landingAuthRoute.js?v=${landingAuthRouteModuleRevision}"></script>`,
      );
    } else {
      expect(shell.header, publicPath).toContain(`sign-in-redirect-url="${applicationPath}"`);
      expect(shell.header, publicPath).not.toContain(LANDING_AUTHENTICATED_REDIRECT_ATTRIBUTE);
      expect(html, publicPath).not.toContain("/assets/llm-proxy/js/ui/landingAuthRoute.js");
    }
    expect(html, publicPath).not.toContain('class="resource-shell resource-topbar"');
    expect(html, publicPath).not.toContain('class="resource-shell resource-footer"');
    expect(html, publicPath).not.toContain('class="landing-header"');
    expect(html, publicPath).not.toMatch(/<a\b[^>]*\bhref=["']\/app\/["'][^>]*>/i);
    expect(shell.footer, publicPath).toContain('<a href="/resources/">Resources</a>');
    expect(shell.footer, publicPath).toContain('<a href="/privacy/">Privacy</a>');
    expect(shell.footer, publicPath).toContain('<a href="/terms/">Terms</a>');
    expect(shell.footer, publicPath).toContain('sticky="true"');
    expect(shell.footer, publicPath).toContain(`theme-control='{"kind":"quadrant","choices":{"topLeft":"default-light","topRight":"sunrise-light","bottomLeft":"default-dark","bottomRight":"forest-dark"}}'`);
    expect(shell.footer, publicPath).toContain('"initialMode":"default-dark"');
    expect(shell.footer, publicPath).toContain('"value":"default-light"');
    expect(shell.footer, publicPath).toContain('"value":"sunrise-light"');
    expect(shell.footer, publicPath).toContain('"value":"default-dark"');
    expect(shell.footer, publicPath).toContain('"value":"forest-dark"');
    expect(shell.headerOffset, publicPath).toBeLessThan(shell.mainOffset);
    expect(shell.mainOffset, publicPath).toBeLessThan(shell.footerOffset);
  }
});

test("the public resource generator rejects incomplete or unsafe shell documents", async () => {
  const sourcePath = path.join(siteSourceRoot, "resources", "index.html");
  const source = await readFile(sourcePath, "utf8");
  expect(() => assertPublicDocumentShell(source, sourcePath)).not.toThrow();

  const invalidDocuments = [
    source.replace("<mpr-header", "<invalid-header"),
    source.replace("<main", "<invalid-main"),
    source.replace("<mpr-footer", "<invalid-footer"),
    source.replace("</mpr-header>", "</mpr-header><p>Escaped resource content</p>"),
    source.replace("</main>", '<a href="/app/">Bypass authentication</a></main>'),
    source.replace('<a href="/resources/">Resources</a>', '<a href="/resource/">Resources</a>'),
    source.replace(
      `<script src="${mprUIConfigURL}"></script>`,
      `<script src="${forbiddenTAuthBrowserClientURL}"></script><script src="${mprUIConfigURL}"></script>`,
    ),
  ];
  for (const invalidDocument of invalidDocuments) {
    expect(() => assertPublicDocumentShell(invalidDocument, sourcePath)).toThrow();
  }
});

test("paid pilot pages explain funding and link payment support at narrow width", async ({ page }) => {
  await installAssetRoutes(page,{initialAuthStatus:"unauthenticated"});
  await page.setViewportSize({width:390,height:844});
  await page.goto(baseURL);
  await expect(page.getByRole("link",{name:"Paid pilot pricing",exact:true})).toHaveAttribute("href","/pricing/");
  await page.getByRole("link",{name:"Paid pilot pricing",exact:true}).click();
  await expect(page.getByRole("button",{name:"Log In",exact:true})).toBeVisible();
  await expect(page.getByRole("heading",{name:"LLM Proxy paid pilot",exact:true})).toBeVisible();
  await expect(page.locator("main")).toContainText("USD 5");
  await expect(page.locator("main")).toContainText("one-time");
  await expect(page.locator("main")).toContainText("tax");
  await expect(page.locator("main")).toContainText("Prepaid usage covers text requests.");
  await expect(page.locator("main")).toContainText("Any signed-in account can add balance and use it for the hosted model routes that the app lists.");
  await expect(page.locator("main")).not.toContainText("enabled separately");
  await expect(page.locator("main")).toContainText("Each request reserves its maximum possible charge before it runs");
  await expect(page.locator("main")).toContainText("The reserved amount depends on the request length. For some models, an output limit on the request also lowers it.");
  await expect(page.getByRole("link",{name:"Refunds and payment support",exact:true})).toHaveAttribute("href","/refunds/");
  await page.getByRole("link",{name:"Refunds and payment support",exact:true}).click();
  await expect(page.getByRole("button",{name:"Log In",exact:true})).toBeVisible();
  await expect(page.getByRole("heading",{name:"Refunds and payment support",exact:true})).toBeVisible();
  await expect(page.locator("main").getByRole("link",{name:"Paddle Refund Policy",exact:true})).toHaveAttribute("href","https://www.paddle.com/legal/refund-policy");
  await expect(page.locator("main").getByRole("link",{name:"Request payment help",exact:true})).toHaveAttribute("href","https://paddle.net/");
  await expect(page.locator("main").getByRole("link",{name:"support@mprlab.com",exact:true})).toHaveAttribute("href","mailto:support@mprlab.com");
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBe(true);
});

test("static purchase and legal pages fit narrow screens without shared scripts",async({page})=>{
  await page.route("https://**",route=>route.abort());
  await page.setViewportSize({width:390,height:844});
  for(const publicPath of ["/pricing/","/refunds/",privacyPath,termsPath]){
    await page.goto(`${baseURL}${publicPath}`);
    await expect(page.locator("main h1")).toBeVisible();
    await expect(page.locator(".public-site-footer-fallback")).toBeVisible();
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),publicPath).toBe(true);
  }
});

test("legal pages publish one repo-grounded source with static and MPR-rendered semantics", async ({ request }) => {
  const legalPages = [
    {
      path: privacyPath,
      type: "privacy",
      title: "Privacy Policy - LLM Proxy",
      requiredCopy: "usage records do not store prompts",
    },
    {
      path: termsPath,
      type: "terms",
      title: "Terms of Service - LLM Proxy",
      requiredCopy: "Model outputs may be incomplete",
    },
  ];

  for (const legalPage of legalPages) {
    const response = await request.get(`${baseURL}${legalPage.path}`);
    expect(response.status(), legalPage.path).toBe(httpOK);
    const html = await response.text();
    expect(html, legalPage.path).toContain(`<link rel="canonical" href="https://llm-proxy.mprlab.com${legalPage.path}">`);
    expect(html, legalPage.path).toContain(`<mpr-legal-document\n        type="${legalPage.type}"`);
    expect(html, legalPage.path).toContain(`<h1 class="mpr-legal-document__title">${legalPage.title}</h1>`);
    expect(html, legalPage.path).toContain(legalPage.requiredCopy);
    expect(html, legalPage.path).toContain('effective-date="2026-12-08"');
    expect(html, legalPage.path).toContain('last-updated-date="2026-12-08"');
  }
});

test("the published site uses only app, login, account, and tenant terminology", async ({ request }) => {
  const sitemapResponse = await request.get(`${baseURL}${sitemapPath}`);
  expect(sitemapResponse.status()).toBe(httpOK);
  const sitemapXML = await sitemapResponse.text();
  expect(sitemapXML).not.toMatch(obsoletePublicTermPattern);
  expect(sitemapXML).toContain(
    "<loc>https://llm-proxy.mprlab.com/resources/multi-tenant-ownership-migration/</loc>",
  );

  const publicPaths = [...sitemapXML.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => new URL(match[1]).pathname);
  for (const publicPath of [...publicPaths, applicationPath]) {
    const response = await request.get(`${baseURL}${publicPath}`);
    expect(response.status(), publicPath).toBe(httpOK);
    expect(await response.text(), publicPath).not.toMatch(obsoletePublicTermPattern);
  }
});

test("public route families hydrate the shared MPR shell at desktop and mobile widths", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  const representativePublicPaths = ["/", developersPath, apiDocumentationPath, resourcesPath, representativeResourcePath, privacyPath, termsPath,"/pricing/","/refunds/"];

  for (const viewport of [
    { width: 1280, height: 800 },
    { width: 390, height: 780 },
  ]) {
    await page.setViewportSize(viewport);
    for (const publicPath of representativePublicPaths) {
      await page.goto(`${baseURL}${publicPath}`);
      const header = page.locator("mpr-header");
      const main = page.locator("body > main");
      const footer = page.locator("mpr-footer");
      await expect(header, publicPath).toHaveCount(1);
      await expect(main, publicPath).toHaveCount(1);
      await expect(footer, publicPath).toHaveCount(1);
      await expect(footer, publicPath).toHaveAttribute("sticky", "true");
      await expect(header.getByRole("link", { name: "LLM Proxy home" }), publicPath).toBeVisible();
      await expect(header.getByRole("link", { name: "API", exact: true }), publicPath).toHaveAttribute(
        "href",
        apiDocumentationPath,
      );
      await expect(header.getByRole("button", { name: "Log In" }), publicPath).toBeVisible();
      await expect(footer.getByRole("contentinfo"), publicPath).toBeVisible();
      await expect(footer.getByRole("link", { name: "Resources" }), publicPath).toHaveAttribute("href", resourcesPath);
      await expect(footer.getByRole("link", { name: "Privacy" }), publicPath).toHaveAttribute("href", privacyPath);
      await expect(footer.getByRole("link", { name: "Terms" }), publicPath).toHaveAttribute("href", termsPath);
      const documentOrderIsCanonical = await page.evaluate(() => {
        const headerElement = document.querySelector("body > mpr-header");
        const mainElement = document.querySelector("body > main");
        const footerElement = document.querySelector("body > mpr-footer");
        if (!headerElement || !mainElement || !footerElement) {
          return false;
        }
        return Boolean(
          headerElement.compareDocumentPosition(mainElement) & Node.DOCUMENT_POSITION_FOLLOWING &&
            mainElement.compareDocumentPosition(footerElement) & Node.DOCUMENT_POSITION_FOLLOWING,
        );
      });
      expect(documentOrderIsCanonical, publicPath).toBe(true);
      await expectStickyFooterGeometry(page, footer);
    }
  }
});

test("public landing is keyboard navigable and responsive in Chromium", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(baseURL);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Integrate once. Use the model that fits.",
  );
  const routingOverview = page.locator("#routing-overview");
  await expect(routingOverview).toBeVisible();
  await expect(routingOverview.getByText("One endpoint", { exact: true })).toBeVisible();
  await expect(routingOverview.getByText("One credential", { exact: true })).toBeVisible();
  await expect(routingOverview.getByText("One contract", { exact: true })).toBeVisible();
  await expect(routingOverview.locator("routing-tree")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Use the API directly or start with a client." })).toBeVisible();
  await expect(page.getByRole("link", { name: "Use the Go client" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Use the Python client" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Install the CLI" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "One boundary. Three ways to benefit." })).toBeVisible();
  await expect(page.getByRole("button", { name: "Log In" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Exact model provider offering matrix" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Exact model provider offering matrix" }).getByRole("table")).toBeVisible();
  const reasonerRow = page.locator('[data-publisher="deepseek"][data-model="deepseek-reasoner"]');
  await expect(reasonerRow.locator(".catalog-offerings > li")).toHaveCount(1);
  await expect(reasonerRow).toContainText("DeepSeek");
  await expect(reasonerRow).toContainText("SiliconFlow");
  await expect(reasonerRow).not.toContainText("deepseek-ai/DeepSeek-R1");
  await expectAlignedCatalogRows(page);
  await expectCenteredValueStrip(page);
  const footer = page.locator("mpr-footer");
  await expect(footer).toHaveAttribute("size", "small");
  await expect(footer).toHaveAttribute("sticky", "true");
  await expect(footer.getByRole("contentinfo")).toBeVisible();
  await expect(footer.getByRole("link", { name: "Privacy" })).toHaveAttribute("href", privacyPath);
  await expect(footer.getByRole("link", { name: "Terms" })).toHaveAttribute("href", termsPath);
  await expect(footer.getByRole("link", { name: "Resources" })).toHaveAttribute("href", resourcesPath);
  await expect(footer.getByRole("link", { name: "GitHub" })).toHaveAttribute(
    "href",
    "https://github.com/tyemirov/llm-proxy",
  );
  await expectStickyFooterGeometry(page, footer);

  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeFocused();

  await page.setViewportSize({ width: 390, height: 780 });
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "Log In" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Exact model provider offering matrix" })).toBeVisible();
  await expect(reasonerRow.locator(".catalog-offerings > li")).toHaveCount(1);
  await expectAlignedCatalogRows(page);
  await expectCenteredValueStrip(page);
  await expectStickyFooterGeometry(page, footer);
});

test("site publishes the exact canonical OpenAPI artifact and its derived reference", async ({ request }) => {
  const healthResponse = await request.get(`${baseURL}/healthz`);
  expect(healthResponse.status()).toBe(httpOK);
  expect(await healthResponse.json()).toEqual({ status: "ok" });
  const canonicalSource = await readFile(canonicalOpenAPIFile, "utf8");
  const schemaResponse = await request.get(`${baseURL}${openAPIPath}`);
  expect(schemaResponse.status()).toBe(httpOK);
  expect(schemaResponse.headers()["content-type"]).toContain(mimeTypes[".yaml"]);
  expect(await schemaResponse.text()).toBe(canonicalSource);

  const documentationResponse = await request.get(`${baseURL}${apiDocumentationPath}`);
  expect(documentationResponse.status()).toBe(httpOK);
  expect(documentationResponse.headers()["content-type"]).toContain(mimeTypes[".html"]);
  const documentationHTML = await documentationResponse.text();
  const sourceDigest = createHash("sha256").update(canonicalSource).digest("hex");
  expect(canonicalSource).not.toContain("deleteManagementTenantSecret");
  expect(documentationHTML).toContain(`<link rel="canonical" href="https://llm-proxy.mprlab.com${apiDocumentationPath}">`);
  expect(documentationHTML).toContain(`data-openapi-source-sha256="${sourceDigest}"`);
  expect(documentationHTML).toContain("https://llm-proxy-api.mprlab.com");
  expect(documentationHTML).toContain('<section id="openapi-schema" class="resource-hero">');
  expect(documentationHTML).toContain('<a class="resource-button" href="#openapi-yaml">View YAML</a>');
  expect(documentationHTML).toContain(
    `<a class="resource-button" href="${openAPIPath}" download="${openAPIDownloadFilename}">Download YAML</a>`,
  );
  expect(documentationHTML).toContain('id="operation-postV2Messages"');
  expect(documentationHTML).toContain('id="operation-createAnthropicMessage"');
  expect(documentationHTML).toContain(`href="${developersPath}#openai-client"`);
  expect(documentationHTML).toContain(`href="${developersPath}#anthropic-client"`);
  expect(documentationHTML).toContain('id="operation-getV2StructuredRequest"');
  expect(documentationHTML).toContain('id="operation-getTenantMediaCapabilities"');
  expect(documentationHTML).toContain('id="operation-createTenantMediaOperation"');
  expect(documentationHTML).toContain('id="operation-getTenantMediaOperation"');
  expect(documentationHTML).toContain('id="operation-cancelTenantMediaOperation"');
  expect(documentationHTML).toContain('id="operation-uploadTenantAsset"');
  expect(documentationHTML).toContain('id="operation-getTenantAsset"');
  expect(documentationHTML).toContain('id="operation-deleteTenantAsset"');
  expect(documentationHTML).toContain('id="operation-downloadTenantAsset"');
  expect(documentationHTML).not.toContain('id="operation-deleteManagementTenantSecret"');
  expect(documentationHTML).toContain("<code>reasoning_effort</code>");
  expect(documentationHTML).toContain(`href="${openAPIPath}"`);
  expect(documentationHTML).toContain('id="operation-getHealth"');
  expect(documentationHTML).toContain('id="operation-postMCPRequest"');
  expect(documentationHTML).toContain('id="operation-getMCPResourceMetadata"');
  expect(documentationHTML).toContain('id="operation-getProviderDiagnostics"');
  expect(documentationHTML).toContain('id="operation-getProviderDiagnosticsHeaders"');
  expect(documentationHTML).toContain('id="operation-getTenantProviderResource"');
  expect(documentationHTML).toContain('id="operation-getTenantMediaVoicePreview"');
  const contract=loadYAML(canonicalSource);
  const methods=new Set(['get','put','post','delete','options','head','patch','trace']);
  const expectedOperations=Object.values(contract.paths).flatMap(item=>Object.entries(item).filter(([method])=>methods.has(method)).map(([,operation])=>operation.operationId));
  const renderedOperations=[...documentationHTML.matchAll(/<section class="api-operation" id="operation-([^"]+)"/g)].map(match=>match[1]);
  expect(renderedOperations.toSorted()).toEqual(expectedOperations.toSorted());
});

test("OpenCode integration opens the bearer-authenticated client API reference", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.goto(baseURL);
  await page.getByRole("link", { name: /Read the client API reference/u }).click();
  await expect(page).toHaveURL(`${baseURL}${apiDocumentationPath}#operation-createChatCompletion`);
  const operation = page.locator("#operation-createChatCompletion");
  await expect(operation).toContainText("Authorization: Bearer <API key>");
  await expect(operation).toContainText("/v1/chat/completions");});

test("OpenAPI reference views and downloads the exact canonical YAML", async ({ page }) => {
  const canonicalSource = await readFile(canonicalOpenAPIFile, "utf8");
  await installAssetRoutes(page);
  await page.goto(`${baseURL}${openAPISchemaViewerPath}`);

  const rawViewLink = page.getByRole("link", { name: "View YAML", exact: true });
  const downloadLink = page.getByRole("link", { name: "Download YAML" });
  await expect(rawViewLink).toHaveAttribute("href", "#openapi-yaml");
  await expect(downloadLink).toHaveAttribute("href", openAPIPath);
  await expect(downloadLink).toHaveAttribute("download", openAPIDownloadFilename);
  const sourceViewer = page.locator(".api-schema-source");
  await expect(sourceViewer).toBeHidden();

  await rawViewLink.click();
  await expect(page).toHaveURL(`${baseURL}${apiDocumentationPath}#openapi-yaml`);
  await expect(sourceViewer).toBeVisible();
  expect(await sourceViewer.textContent()).toBe(canonicalSource);

  for (const width of [390, 320, 640, 1280]) {
    await page.setViewportSize({width, height: 900});
    const viewport = await page.evaluate(() => ({
      width: document.documentElement.clientWidth,
      documentWidth: document.documentElement.scrollWidth,
    }));
    expect(viewport.documentWidth, `document width at ${width}px`).toBeLessThanOrEqual(viewport.width + 1);
    const viewer = await sourceViewer.evaluate(element => ({width: element.clientWidth, contentWidth: element.scrollWidth}));
    expect(viewer.width).toBeLessThan(viewport.width);
    expect(viewer.contentWidth).toBeGreaterThan(viewer.width);
  }
  await sourceViewer.focus();
  await expect(sourceViewer).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect.poll(() => sourceViewer.evaluate(element => element.scrollLeft)).toBeGreaterThan(0);

  const downloadStarted = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download YAML" }).click();
  const download = await downloadStarted;
  expect(download.suggestedFilename()).toBe(openAPIDownloadFilename);
  const downloadedPath = await download.path();
  expect(downloadedPath).not.toBeNull();
  expect(await readFile(downloadedPath, "utf8")).toBe(canonicalSource);
});

test("OpenAPI reference groups Anthropic and LLM Proxy operations without JavaScript", async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 320, height: 840 } });
  try {
    await context.route("https://**", route => route.abort());
    const page = await context.newPage();
    await page.goto(`${baseURL}${apiDocumentationPath}`);
    const protocols = page.getByRole("navigation", { name: "Client protocols" });
    await expect(protocols.getByRole("link", { name: "OpenAI", exact: true })).toHaveAttribute("href", "#api-openai");
    await protocols.getByRole("link", { name: "Anthropic", exact: true }).click();
    await expect(page).toHaveURL(`${baseURL}${apiDocumentationPath}#api-anthropic`);
    const anthropic = page.locator('#api-anthropic [data-api-operation="createAnthropicMessage"]');
    await expect(anthropic.locator("summary").first()).toContainText("/v1/messages");
    const version = anthropic.getByRole("cell", { name: "anthropic-version", exact: true });
    await expect(version).toBeHidden();
    await anthropic.locator("summary").first().focus();
    await page.keyboard.press("Enter");
    await expect(version).toBeVisible();
    const parameters = anthropic.getByRole("region", { name: "Parameters table" });
    expect(await parameters.evaluate(table => table.scrollWidth > table.clientWidth)).toBe(true);
    await parameters.focus();
    await page.keyboard.press("ArrowRight");
    await expect.poll(() => parameters.evaluate(table => table.scrollLeft)).toBeGreaterThan(0);
    await expect(anthropic.getByRole("heading", { name: "Example request" })).toBeVisible();
    await anthropic.getByText("Example response", { exact: true }).click();
    await expect(anthropic.locator("pre").last()).toContainText('"stop_reason": "end_turn"');
    await page.goto(`${baseURL}${apiDocumentationPath}#operation-createAnthropicMessage`);
    await page.reload();
    await expect(version).toBeVisible();
    await protocols.getByRole("link", { name: "LLM Proxy", exact: true }).click();
    await expect(page).toHaveURL(`${baseURL}${apiDocumentationPath}#api-llm-proxy`);
    await expect(page.locator('#api-llm-proxy [data-api-operation="getPublicCapabilities"]')).toBeVisible();
    await expect(page.locator('#api-llm-proxy [data-api-operation="postV2Messages"]')).toBeAttached();
    await page.goto(`${baseURL}${apiDocumentationPath}#operation-getTenantMediaVoicePreview`);
    await page.reload();
    await expect(page.locator("#operation-getTenantMediaVoicePreview")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.getByRole("link", { name: "View YAML", exact: true }).click();
    await expect(page.locator(".api-schema-source")).toBeVisible();
  } finally {
    await context.close();
  }
});

test("OpenAPI reference search includes protocol names and preserves operation links", async ({ page }) => {
  await installAssetRoutes(page);
  await page.goto(`${baseURL}${apiDocumentationPath}`);
  const search = page.getByRole("searchbox", { name: "Search operations" });
  const openAIOperations = page.locator("#api-openai [data-api-operation]");
  const openAICount = await openAIOperations.count();
  expect(openAICount).toBeGreaterThan(0);
  await search.fill("openai");
  await expect(openAIOperations.filter({ visible: true })).toHaveCount(openAICount);
  await search.fill("llm proxy health");
  await expect(page.locator('#api-llm-proxy [data-api-operation="getHealth"]')).toBeVisible();

  const anthropicLink = page.getByRole("navigation", { name: "Client protocols" }).getByRole("link", { name: "Anthropic" });
  await anthropicLink.click();
  await search.fill("health");
  await expect(page.locator("#api-anthropic")).toBeHidden();
  await anthropicLink.evaluate(link => {
    document.addEventListener("click", event => event.preventDefault(), { once: true });
    link.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, metaKey: true }));
  });
  await expect(search).toHaveValue("health");
  await anthropicLink.focus();
  await page.keyboard.press("Enter");
  await expect(search).toHaveValue("");
  await expect(page.locator("#api-anthropic")).toBeVisible();

  await search.fill("anthropic message");
  await expect(page.locator('[data-api-operation="createAnthropicMessage"]')).toBeVisible();
  await expect(page.locator('[data-api-operation="createResponse"]')).toBeHidden();
  await search.fill("nothing matches this");
  await expect(page.getByText("No matching operations")).toBeVisible();
  await search.clear();
  await expect(page.locator('[data-api-operation="createResponse"]')).toBeVisible();

  await search.fill("anthropic message");
  await page.goto(`${baseURL}${apiDocumentationPath}#operation-getPublicCapabilities`);
  await expect(search).toHaveValue("");
  await expect(page.locator("#operation-getPublicCapabilities")).toBeVisible();
});

test("OpenAPI reference validates the anonymous public catalog response", async ({ page }) => {
  await installAssetRoutes(page);
  const catalogURL = `https://llm-proxy-api.mprlab.com${publicCapabilitiesPath}`;
  const redirectURL = `${catalogURL}/redirected`;
  const catalogResult = { ...publicCapabilities, revision: "catalog-fixture" };
  const replies = [
    { status: 503, json: { error: "Unavailable" } },
    { status: 200, json: { error: "Invalid catalog" } },
    { status: 200, json: { models: [], offerings: [] } },
    { status: 200, json: { ...catalogResult, counts: { ...catalogResult.counts, provider_offerings: 0 } } },
    { status: 200, json: { ...catalogResult, offerings: [{ ...catalogResult.offerings[0], domains: ["unknown"] }] } },
    { status: 302, headers: { Location: redirectURL } },
    { status: 200, json: catalogResult },
  ];
  let catalogCalls = 0;
  let redirectCalls = 0;
  await page.route(redirectURL, async route => {
    redirectCalls += 1;
    await route.fulfill({ json: catalogResult, headers: { "Access-Control-Allow-Origin": "*" } });
  });
  await page.route(catalogURL, async route => {
    const reply = replies[catalogCalls++];
    expect(route.request().method()).toBe("GET");
    const headers = await route.request().allHeaders();
    expect(headers.authorization).toBeUndefined();
    expect(headers.cookie).toBeUndefined();
    await route.fulfill({ ...reply, headers: { ...reply.headers, "Access-Control-Allow-Origin": "*" } });
  });
  await page.goto(`${baseURL}${apiDocumentationPath}#operation-getPublicCapabilities`);
  expect(catalogCalls).toBe(0);
  const catalog = page.locator("#operation-getPublicCapabilities");
  const tryIt = catalog.getByRole("button", { name: "Try public capabilities" });
  const status = catalog.getByRole("status");
  const liveResponse = catalog.getByRole("region", { name: "Live response" });
  await tryIt.click();
  await expect(status).toContainText("503");
  await expect(liveResponse).toBeHidden();
  for (let callCount = 2; callCount < replies.length; callCount += 1) {
    await tryIt.click();
    await expect.poll(() => catalogCalls).toBe(callCount);
    await expect(tryIt).toBeEnabled();
    await expect(status).toHaveText("Could not read the public capability catalog.");
    await expect(liveResponse).toBeHidden();
  }
  await tryIt.click();
  await expect(status).toHaveText("HTTP 200 · Public capability catalog");
  await expect(liveResponse).toBeVisible();
  expect(JSON.parse(await liveResponse.locator("code").textContent())).toEqual(catalogResult);
  expect(catalogCalls).toBe(replies.length);
  expect(redirectCalls).toBe(0);
});

test("OpenAPI reference exposes status regions before the first update", async ({ page }) => {
  await installAssetRoutes(page);
  await page.goto(`${baseURL}${apiDocumentationPath}#operation-createAnthropicMessage`);
  const visibleStatus = page.getByRole("status");
  await expect(visibleStatus.and(page.locator("[data-api-search-status]"))).toHaveText("");
  await expect(visibleStatus.and(page.locator("#operation-createAnthropicMessage [data-api-copy-status]"))).toHaveText("");
  await page.goto(`${baseURL}${apiDocumentationPath}#operation-getPublicCapabilities`);
  await expect(page.getByRole("button", { name: "Try public capabilities" })).toBeVisible();
  await expect(visibleStatus.and(page.locator("#operation-getPublicCapabilities [role=status]"))).toHaveText("");
});

test("OpenAPI reference copies the selected Anthropic request example", async ({ page }) => {
  await installAssetRoutes(page);
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto(`${baseURL}${apiDocumentationPath}#operation-createAnthropicMessage`);
  const operation = page.locator("#operation-createAnthropicMessage");
  const example = await operation.locator("[data-api-request]").textContent();
  await operation.getByRole("button", { name: "Copy request" }).click();
  await expect(operation.getByText("Request copied.")).toBeVisible();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(example);
  expect(example).toContain("https://llm-proxy-api.mprlab.com/v1/messages");
  expect(example).toContain("anthropic-version: 2023-06-01");
});

test("SEO resource pages are crawlable from the public site", async ({ request }) => {
  const hubResponse = await request.get(`${baseURL}${resourcesPath}`);
  expect(hubResponse.status()).toBe(httpOK);
  expect(hubResponse.headers()["content-type"]).toContain(mimeTypes[".html"]);
  const hubHTML = await hubResponse.text();
  expect(hubHTML).toContain("Keep your model options open.");
  expect(hubHTML).toContain("Official Go client");
  expect(hubHTML).toContain("Official Python client");
  expect(hubHTML).toContain("Node.js source preview");
  expect(hubHTML).toContain("Swift source preview");
  expect(hubHTML).toContain("Kotlin source preview");
  expect(hubHTML).toContain("Official CLI");
  expect(hubHTML).toContain("AI-assisted builders");
  expect(hubHTML).toContain("Startups and product teams");
  expect(hubHTML).toContain("Platform and engineering teams");
  expect(hubHTML).toContain('<script defer src="/assets/llm-proxy/js/googleAnalytics.js"></script>');
  expect(hubHTML).toContain('<link rel="canonical" href="https://llm-proxy.mprlab.com/resources/">');
  expect(hubHTML).toContain('"@type":"CollectionPage"');
  expect(hubHTML).toContain(`href="${apiDocumentationPath}"`);
  expect(hubHTML).toContain(`href="${representativeResourcePath}"`);
  expect(hubHTML).toContain(`href="${clientAuthenticationResourcePath}"`);
  expect(hubHTML).toContain(`href="${nodeSDKResourcePath}"`);
  const resourceLinks = hubHTML.match(/href="\/resources\/[^"]+\/"/g) || [];
  expect(new Set(resourceLinks).size).toBe(generatedResourcePageCount);

  const pageResponse = await request.get(`${baseURL}${representativeResourcePath}`);
  expect(pageResponse.status()).toBe(httpOK);
  expect(pageResponse.headers()["content-type"]).toContain(mimeTypes[".html"]);
  const pageHTML = await pageResponse.text();
  expect(pageHTML).toContain("<h1>Integrate once through one multi-provider LLM proxy</h1>");
  expect(pageHTML).toContain('<script defer src="/assets/llm-proxy/js/googleAnalytics.js"></script>');
  expect(pageHTML).toContain('<link rel="canonical" href="https://llm-proxy.mprlab.com/resources/multi-provider-llm-proxy/">');
  expect(pageHTML).toContain('"@type":"FAQPage"');
  expect(pageHTML).toContain('"author":{"@type":"Person","name":"Tyemirov","url":"https://github.com/tyemirov"}');
  expect(pageHTML).toContain(`<a class="resource-button" href="${apiDocumentationPath}">Open API reference</a>`);
  expect(pageHTML).toContain('href="/resources/openai-claude-gemini-one-endpoint/"');
  expect(pageHTML).toContain(`"dateModified":"${seoCornerstoneModifiedDate}"`);
  expect(pageHTML).toContain("https://llm-proxy-api.mprlab.com/v2?provider=gemini");
  expect(pageHTML).toContain(`Reviewed ${seoCornerstoneModifiedDate}`);
  expect(pageHTML).toContain('href="https://github.com/tyemirov" rel="author"');

  const audienceResourceExpectations = [
    {
      path: "/resources/openai-claude-gemini-one-endpoint/",
      title: "Switch OpenAI, Claude, and Gemini behind one endpoint",
      audience: "Startups and product teams",
      evidence: "for provider in openai anthropic gemini; do",
      modifiedDate: seoProviderCatalogModifiedDate,
    },
    {
      path: "/resources/internal-ai-gateway-for-product-tools/",
      title: "Internal AI gateway for durable product integrations",
      audience: "Institutional engineering and platform teams",
      evidence: "$LLM_PROXY_API_KEY",
      modifiedDate: seoCornerstoneModifiedDate,
    },
  ];
  for (const resourceExpectation of audienceResourceExpectations) {
    const audienceResourceResponse = await request.get(`${baseURL}${resourceExpectation.path}`);
    expect(audienceResourceResponse.status()).toBe(httpOK);
    const audienceResourceHTML = await audienceResourceResponse.text();
    expect(audienceResourceHTML).toContain(`<h1>${resourceExpectation.title}</h1>`);
    expect(audienceResourceHTML).toContain(resourceExpectation.audience);
    expect(audienceResourceHTML).toContain(resourceExpectation.evidence);
    expect(audienceResourceHTML).toContain("<strong>Quick verdict</strong>");
    expect(audienceResourceHTML).toContain("<h2>Repository evidence</h2>");
    expect(audienceResourceHTML).toContain(
      `"dateModified":"${resourceExpectation.modifiedDate}"`,
    );
    expect(audienceResourceHTML).toContain('href="https://github.com/tyemirov" rel="author"');
  }
});

test("SEO client-authentication guide documents the credential and configuration boundaries", async ({ request }) => {
  const response = await request.get(`${baseURL}${clientAuthenticationResourcePath}`);
  expect(response.status()).toBe(httpOK);
  const pageHTML = await response.text();
  expect(pageHTML).toContain("<h1>Authenticate an LLM Proxy client with a tenant API key</h1>");
  expect(pageHTML).toContain(
    '<link rel="canonical" href="https://llm-proxy.mprlab.com/resources/llm-proxy-client-authentication/">',
  );
  expect(pageHTML).toContain(`"dateModified":"${connectionDashboardModifiedDate}"`);
  expect(pageHTML).toContain(`"datePublished":"${seoClientDocumentationPublishedDate}"`);
  expect(pageHTML).toContain("curl -X POST");
  expect(pageHTML).toContain("/v2?provider=deepseek");
  expect(pageHTML).toContain("no user-level or system-level YAML lookup");
  expect(pageHTML).toContain("LLM_PROXY_BASE_URL and LLM_PROXY_API_KEY");
  expect(pageHTML).toContain("config.yml and providers.yml belong to the service runtime");
  expect(pageHTML).toContain("configured MPR UI and TAuth session");
  expect(pageHTML).toContain(`"label":"GitHub","href":"${repositoryURL}"`);
  expect(pageHTML).toContain('href="/resources/tenant-secret-ai-gateway/"');
  expect(pageHTML).toContain('href="/resources/server-side-provider-api-keys/"');
  expect(pageHTML).toContain('href="/resources/canonical-v2-chat-messages-api/"');
  expect(pageHTML).toContain("<h2>Repository evidence</h2>");
  expect(pageHTML).toContain(`Verified ${connectionDashboardModifiedDate}`);
});

test("SEO client and security resources link to the canonical authentication guide", async ({ request }) => {
  const linkedResourcePaths = [
    ...clientGuidePaths.map(([path]) => path),
    "/resources/installable-llm-proxy-cli/",
    "/resources/server-side-provider-api-keys/",
    "/resources/tenant-secret-ai-gateway/",
    "/resources/copyable-llm-curl-examples/",
  ];
  for (const resourcePath of linkedResourcePaths) {
    const response = await request.get(`${baseURL}${resourcePath}`);
    expect(response.status()).toBe(httpOK);
    const pageHTML = await response.text();
    expect(pageHTML).toContain(`href="${clientAuthenticationResourcePath}"`);
    expect(pageHTML).toContain(`"label":"GitHub","href":"${repositoryURL}"`);
  }
});

test("SEO reliability pages describe configured upstream rate limits", async ({ request }) => {
  for (const slug of ["upstream-worker-queue-limits", "provider-overload-timeout-handling"]) {
    const response = await request.get(`${baseURL}/resources/${slug}/`);
    expect(response.status()).toBe(httpOK);
    const pageHTML = await response.text();
    expect(pageHTML).toContain("server.upstream_rate_limits");
    expect(pageHTML).not.toContain("I013 tracks future");
  }
});

test("SEO usage resource documents account-wide and tenant-filtered intervals", async ({ request }) => {
  const response = await request.get(`${baseURL}/resources/managed-tenant-usage-dashboard/`);
  expect(response.status()).toBe(httpOK);
  const pageHTML = await response.text();
  expect(pageHTML).toContain(`"dateModified":"${seoUsageContentModifiedDate}"`);
  expect(pageHTML).toContain("Usage keeps impossible requests visible as rejections");
  expect(pageHTML).toContain("rejected_requests");
  expect(pageHTML).toContain("provider_not_configured");
  expect(pageHTML).toContain("Independent chart toggles");
  expect(pageHTML).toContain("icon button to switch that card");
  expect(pageHTML).toContain("UTC and zero-based per-hour or per-day axes");
  expect(pageHTML).toContain("without counting them as executions or proxy failures");
  expect(pageHTML).toContain("GET /api/management/usage?interval=30d");
  expect(pageHTML).toContain("GET /api/management/usage/failures?interval=30d");
  expect(pageHTML).toContain("GET /api/management/usage/rejections?interval=30d");
  expect(pageHTML).toContain(
    "GET /api/management/tenants/:tenant_id/usage?interval=30d",
  );
  const seoReport = await readFile(
    path.join(repoRoot, "docs/marketing/seo-resource-cluster-report.md"),
    "utf8",
  );
  expect(seoReport).toContain(
    "| Account-wide managed tenant usage dashboard for LLMs | Account-wide and tenant-scoped execution aggregates, separate safe failure and rejection reports, independent local provider and model chart toggles",
  );
});

test("SEO management resources document explicit setup and secret-safe examples", async ({ request }) => {
  const resourceExpectations = [
    {
      slug: "self-service-llm-key-management",
      title: "Self-service LLM key management for internal teams",
      copy: "The authenticated dashboard presents tenants, connections, and models.",
      faqQuestion: "Can tenant setup continue later?",
      modifiedDate: connectionDashboardModifiedDate,
    },
    {
      slug: "generated-secret-rotation",
      title: "Rotate LLM Proxy API keys safely with one-time display",
      copy: "Request examples read the key from $LLM_PROXY_API_KEY after creation.",
      faqQuestion: "Can the raw API key be retrieved later?",
      modifiedDate: seoSecretRotationModifiedDate,
    },
    {
      slug: "copyable-llm-curl-examples",
      title: "Copyable LLM curl examples from current profile data",
      copy: "Examples use $LLM_PROXY_API_KEY, including after explicit API key creation.",
      faqQuestion: "Can copying an example expose the raw API key?",
      modifiedDate: seoCurrentContentModifiedDate,
    },
  ];
  for (const resourceExpectation of resourceExpectations) {
    const response = await request.get(`${baseURL}/resources/${resourceExpectation.slug}/`);
    expect(response.status()).toBe(httpOK);
    const pageHTML = await response.text();
    expect(pageHTML).toContain(
      `<link rel="canonical" href="https://llm-proxy.mprlab.com/resources/${resourceExpectation.slug}/">`,
    );
    expect(pageHTML).toContain(`"dateModified":"${resourceExpectation.modifiedDate}"`);
    expect(pageHTML).toContain(`<title>${resourceExpectation.title}</title>`);
    expect(resourceExpectation.title.length).toBeGreaterThanOrEqual(50);
    expect(resourceExpectation.title.length).toBeLessThanOrEqual(60);
    expect(pageHTML).toContain(resourceExpectation.copy);
    expect(pageHTML).toContain("<strong>Quick verdict</strong>");
    expect(pageHTML).toContain("<h2>Repository evidence</h2>");
    expect(pageHTML).toContain(`Verified ${resourceExpectation.modifiedDate}`);
    expect(pageHTML).toContain('href="https://github.com/tyemirov" rel="author"');
    expect(pageHTML).toContain(`<summary>${resourceExpectation.faqQuestion}</summary>`);
    expect(pageHTML).not.toContain("Does this page claim provider performance or pricing advantages?");
    expect(pageHTML).not.toContain("Where should setup details come from?");
    const jsonLDBlocks = [...pageHTML.matchAll(/<script type="application\/ld\+json">([^<]+)<\/script>/g)];
    expect(jsonLDBlocks.length).toBeGreaterThan(0);
    for (const jsonLDBlock of jsonLDBlocks) {
      expect(() => JSON.parse(jsonLDBlock[1])).not.toThrow();
    }
  }
});

test("SEO sitemap and robots expose canonical resource URLs", async ({ request }) => {
  const sitemapResponse = await request.get(`${baseURL}${sitemapPath}`);
  expect(sitemapResponse.status()).toBe(httpOK);
  expect(sitemapResponse.headers()["content-type"]).toContain(mimeTypes[".xml"]);
  const sitemapXML = await sitemapResponse.text();
  const sitemapLocations = sitemapXML.match(/<loc>/g) || [];
  expect(sitemapLocations).toHaveLength(generatedResourcePageCount + 6);
  expect(sitemapXML).toContain("<loc>https://llm-proxy.mprlab.com/</loc>");
  const updatedPaths = [
    "/", resourcesPath, apiDocumentationPath, developersPath,
    openAIProtocolResourcePath, anthropicProtocolResourcePath, ...clientGuidePaths.map(([path]) => path),
  ];
  for (const path of updatedPaths) {
    expect(sitemapXML).toContain(
      `<loc>https://llm-proxy.mprlab.com${path}</loc>\n    <lastmod>${developerDiscoveryModifiedDate}</lastmod>`,
    );
  }
  expect(sitemapXML).toContain(`<loc>https://llm-proxy.mprlab.com${privacyPath}</loc>`);
  expect(sitemapXML).toContain(`<loc>https://llm-proxy.mprlab.com${termsPath}</loc>`);
  expect(sitemapXML).toContain(
    "<loc>https://llm-proxy.mprlab.com/resources/multi-provider-llm-proxy/</loc>",
  );
  const sitemapModificationDates = sitemapXML.match(/<lastmod>[^<]+<\/lastmod>/g) || [];
  expect(sitemapModificationDates).toHaveLength(generatedResourcePageCount + 6);
  expect(new Set(sitemapModificationDates)).toEqual(
    new Set([
      "<lastmod>2026-09-03</lastmod>",
      `<lastmod>${developerDiscoveryModifiedDate}</lastmod>`,
      `<lastmod>${seoContentModifiedDate}</lastmod>`,
      `<lastmod>${seoCapacityModifiedDate}</lastmod>`,
      `<lastmod>${seoCurrentContentModifiedDate}</lastmod>`,
      `<lastmod>${seoUsageContentModifiedDate}</lastmod>`,
      `<lastmod>${seoSecretRotationModifiedDate}</lastmod>`,
      `<lastmod>${seoProviderCatalogModifiedDate}</lastmod>`,
      `<lastmod>${seoClientDocumentationModifiedDate}</lastmod>`,
      `<lastmod>${seoCornerstoneModifiedDate}</lastmod>`,
    ]),
  );
  expect(sitemapXML).toContain(
    `<loc>https://llm-proxy.mprlab.com/resources/self-service-llm-key-management/</loc>\n    <lastmod>${connectionDashboardModifiedDate}</lastmod>`,
  );
  expect(sitemapXML).toContain(
    `<loc>https://llm-proxy.mprlab.com/resources/multi-tenant-ownership-migration/</loc>\n    <lastmod>${connectionDashboardModifiedDate}</lastmod>`,
  );
  expect(sitemapXML).toContain(
    `<loc>https://llm-proxy.mprlab.com/resources/managed-tenant-usage-dashboard/</loc>\n    <lastmod>${seoUsageContentModifiedDate}</lastmod>`,
  );
  expect(sitemapXML).toContain(
    `<loc>https://llm-proxy.mprlab.com/resources/llm-proxy-client-authentication/</loc>\n    <lastmod>${connectionDashboardModifiedDate}</lastmod>`,
  );
  expect(sitemapXML).toContain(
    `<loc>https://llm-proxy.mprlab.com/resources/generated-secret-rotation/</loc>\n    <lastmod>${seoSecretRotationModifiedDate}</lastmod>`,
  );
  expect(sitemapXML).not.toContain("generated-secret-rotation-and-revocation");
  expect(sitemapXML).not.toContain("config-ui.yaml");
  expect(sitemapXML).not.toContain("llm-proxy-config.json");
  expect(sitemapXML).not.toContain(applicationPath);
  expect(sitemapXML).not.toContain(removedApplicationPath);

  const robotsResponse = await request.get(`${baseURL}${robotsPath}`);
  expect(robotsResponse.status()).toBe(httpOK);
  expect(robotsResponse.headers()["content-type"]).toContain(mimeTypes[".txt"]);
  const robotsText = await robotsResponse.text();
  expect(robotsText).toContain("User-agent: *");
  expect(robotsText).toContain("Sitemap: https://llm-proxy.mprlab.com/sitemap.xml");
});

test("MCP account URL can be copied before provider setup", async ({ page }) => {
  await installClipboardMock(page);
  await installAssetRoutes(page);
  await installManagementRoutes(page, { hasSecret: false, savedProviderIDs: [] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const copyMCP = dashboard.getByRole("button", { name: "Copy MCP URL", exact: true });
  await expect(copyMCP).toHaveCount(1);
  await copyMCP.click();
  await expect.poll(() => copiedText(page)).toBe(`${baseURL}/mcp`);
  await expect(dashboard).toContainText("Connect to choose models");
  await expect(page.getByRole("dialog")).toBeHidden();
});

test("MCP account URL remains the same after keyboard tenant creation", async ({ page }) => {
  await installClipboardMock(page);
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page, { profiles: [managementTenantProfile("tenant_1", "Default")] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const copyMCP = dashboard.getByRole("button", { name: "Copy MCP URL", exact: true });
  await copyMCP.click();
  await expect.poll(() => copiedText(page)).toBe(`${baseURL}/mcp`);
  const createTenant = dashboard.getByRole("button", { name: "Create tenant", exact: true });
  await createTenant.focus();
  await createTenant.press("Enter");
  const createDialog = page.getByRole("dialog", { name: "Create tenant", exact: true });
  await expect(createDialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(createDialog).toBeHidden();
  await expect(createTenant).toBeFocused();
  await createTenant.press("Enter");
  await createDialog.getByRole("textbox", { name: "Tenant name" }).fill("Second");
  await createDialog.getByRole("button", { name: "Create tenant", exact: true }).click();
  await expect(createDialog).toBeHidden();
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Second");
  await copyMCP.click();
  await expect.poll(() => copiedText(page)).toBe(`${baseURL}/mcp`);
});

test("usage controls sit above the metrics and follow the graph tenant", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const scope = page.getByRole("button", {name: "All tenants", exact: true});
  const interval = page.getByRole("group", {name: "Usage interval"});
  const metrics = page.locator("usage-metrics");
  const requests = page.locator("usage-metrics usage-card").first().locator("strong");
  await expect(scope).toBeVisible();
  await expect(page.getByRole("combobox", {name: "Usage tenant"})).toHaveCount(0);
  await expect(page.getByRole("heading", {name: "Usage · Default", exact: true})).toBeVisible();
  await expect(scope).toHaveAttribute("aria-pressed", "false");
  await expect(interval.getByRole("button", {name: "30 days", exact: true})).toHaveAttribute("aria-pressed", "true");
  for (const width of [1280, 468, 320]) {
    await page.setViewportSize({width, height: 900});
    const [graphBox, scopeBox, intervalBox, metricsBox] = await Promise.all([
      dashboard.boundingBox(), scope.boundingBox(), interval.boundingBox(), metrics.boundingBox(),
    ]);
    if (!graphBox || !scopeBox || !intervalBox || !metricsBox) {
      throw new Error(`usage_report_geometry_missing:${width}`);
    }
    for (const controlBox of [scopeBox, intervalBox]) {
      expect(controlBox.y).toBeGreaterThanOrEqual(graphBox.y + graphBox.height);
      expect(controlBox.y + controlBox.height).toBeLessThanOrEqual(metricsBox.y);
      expect(controlBox.x + controlBox.width).toBeLessThanOrEqual(width);
    }
  }
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
  await expect(requests).toHaveText("37");
  await scope.press("Enter");
  await expect(scope).toHaveAttribute("aria-pressed", "true");
  await expect(requests).toHaveText("44");
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
  await scope.press("Space");
  await expect(scope).toHaveAttribute("aria-pressed", "false");
  await expect(requests).toHaveText("37");
  await scope.click();
  await expect(requests).toHaveText("44");
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await expect(page.getByRole("heading", {name: "Usage · Research", exact: true})).toBeVisible();
  await expect(scope).toHaveAttribute("aria-pressed", "false");
  await expect(requests).toHaveText("7");
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Research");
});

test("dashboard always keeps a tenant selected", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const scope = page.getByRole("button", { name: "All tenants", exact: true });
  await expect(dashboard.getByRole("button", { name: "Account usage", exact: true })).toHaveCount(0);
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
  await scope.click();
  await expect(scope).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("44");
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
});

test("dashboard prefers the Default tenant over the first tenant", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page, { profiles: [managementTenantProfile("tenant_2", "Research"), managementTenantProfile("tenant_1", "Default")] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  await expect(dashboard.getByRole("button", { name: "Account usage", exact: true })).toHaveCount(0);
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
});

test("dashboard selects the first tenant when none is named Default", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page, { profiles: [managementTenantProfile("tenant_1", "Renamed"), managementTenantProfile("tenant_2", "Research")] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  await expect(dashboard.getByRole("button", { name: "Account usage", exact: true })).toHaveCount(0);
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Renamed");
});

test("all-tenant usage keeps the graph tenant and active interval", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const scope = page.getByRole("button", { name: "All tenants", exact: true });
  const week = page.getByRole("group", { name: "Usage interval" }).getByRole("button", { name: "7 days" });
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Research");
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("7");
  await week.click();
  const accountUsage = page.waitForResponse(response => response.url().endsWith("/api/management/usage?interval=7d"));
  await scope.click();
  expect((await accountUsage).ok()).toBe(true);
  await expect(scope).toHaveAttribute("aria-pressed", "true");
  await expect(week).toHaveAttribute("aria-pressed", "true");
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Research");
  const day = page.getByRole("group", {name: "Usage interval"}).getByRole("button", {name: "1 day"});
  const accountDay = page.waitForResponse(response => response.url().endsWith("/api/management/usage?interval=1d"));
  await day.click();
  expect((await accountDay).ok()).toBe(true);
  await expect(scope).toHaveAttribute("aria-pressed", "true");
  const tenantUsage = page.waitForResponse(response => response.url().endsWith("/api/management/tenants/tenant_2/usage?interval=1d"));
  await scope.click();
  expect((await tenantUsage).ok()).toBe(true);
  await expect(day).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("heading", {name: "Usage · Research", exact: true})).toBeVisible();
});

test("a failed tenant switch keeps the graph and usage on the selected tenant", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const selectedTenant = dashboard.locator('[data-tenant][aria-pressed="true"]');
  const research = dashboard.locator('[data-tenant="tenant_2"]');
  const scope = page.getByRole("button", {name: "All tenants", exact: true});
  const requests = page.locator("usage-metrics usage-card").first().locator("strong");
  await expect(requests).toHaveText("37");
  await scope.click();
  await expect(requests).toHaveText("44");

  const assignmentsURL = `${baseURL}/api/management/tenants/tenant_2/connections`;
  await page.route(assignmentsURL, route => route.fulfill({status: httpInternalServerError}));
  await research.click();
  await expect(dashboard.getByRole("alert")).toContainText("The change failed (500)");
  await expect(selectedTenant).toContainText("Default");
  await expect(scope).toHaveAttribute("aria-pressed", "true");

  await scope.click();
  await expect(page.getByRole("heading", {name: "Usage · Default", exact: true})).toBeVisible();
  await expect(requests).toHaveText("37");

  await page.unroute(assignmentsURL);
  await research.click();
  await expect(selectedTenant).toContainText("Research");
  await expect(page.getByRole("heading", {name: "Usage · Research", exact: true})).toBeVisible();
  await expect(requests).toHaveText("7");
});

test("graph selection reveals a tenant and its assignment rail after the list scrolls", async ({ page }) => {
  await installAssetRoutes(page);
  const profiles = Array.from({length: 14}, (_, index) =>
    managementTenantProfile("tenant_" + (index + 1), index === 0 ? "Default" : "Tenant " + (index + 1)));
  await installMultiTenantRoutes(page, {profiles});
  await page.setViewportSize({width: 320, height: 900});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const tenantList = dashboard.locator(".cw-list").first();
  const first = tenantList.locator('[data-tenant="tenant_1"]');
  const last = tenantList.locator('[data-tenant="tenant_14"]');
  const selectedRail = dashboard.locator('[data-rail="connections"] path.active');
  await expect(dashboard).toHaveAttribute("aria-busy", "false");
  await expect(first).toBeInViewport();

  await last.click();
  await expect(dashboard).toHaveAttribute("aria-busy", "false");
  await expect(page.getByRole("heading", {name: "Usage · Tenant 14", exact: true})).toBeVisible();
  expect(await tenantList.evaluate(list => list.scrollTop)).toBeGreaterThan(0);
  await expect(first).not.toBeInViewport();

  await first.press("Enter");
  await expect(first).toHaveAttribute("aria-pressed", "true");
  await expect(first).toBeInViewport();
  await expect(selectedRail).toHaveCount(1);

  await tenantList.evaluate(list => { list.scrollTop = list.scrollHeight; });
  await expect(first).not.toBeInViewport();
  await dashboard.getByRole("button", {name: "Default DeepSeek", exact: true}).click();
  await expect(dashboard.locator("[data-route]")).toContainText("Default DeepSeek");
  await expect(first).not.toBeInViewport();
  await expect.poll(() => tenantList.evaluate(list => list.scrollTop)).toBeGreaterThan(0);

  await tenantList.evaluate(list => { list.scrollTop = 0; });
  await expect(last).not.toBeInViewport();
  await last.press("Enter");
  await expect(last).toHaveAttribute("aria-pressed", "true");
  await expect(last).toBeInViewport();
});

test("obsolete tenant query parameters do not choose dashboard state", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(`${baseURL}${applicationPath}?tenant=tenant_2`);
  await expect(page.getByRole("heading", {name: "Usage · Default", exact: true})).toBeVisible();
  await expect(page.locator('connection-dashboard [data-tenant][aria-pressed="true"]')).toContainText("Default");
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("37");
});

test("tenant lifecycle is keyboard accessible, responsive, and guards the final tenant", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await installAssetRoutes(page);
  const state = await installMultiTenantRoutes(page, { profiles: [managementTenantProfile("tenant_1", "Default")] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", { name: "Tenant details and API access" }).click();
  const rename = dashboard.getByRole("button", { name: "Rename tenant", exact: true });
  const remove = dashboard.getByRole("button", { name: "Delete tenant", exact: true });
  await expect(remove).toBeDisabled();
  await rename.click();
  const renameDialog = page.getByRole("dialog", { name: "Rename tenant", exact: true });
  await expect(renameDialog.getByLabel("Tenant name")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(rename).toBeFocused();

  const create = dashboard.getByRole("button", { name: "Create tenant", exact: true });
  await create.focus();
  await create.press("Enter");
  const createDialog = page.getByRole("dialog", { name: "Create tenant", exact: true });
  const name = createDialog.getByLabel("Tenant name");
  await expect(name).toBeFocused();
  await createDialog.getByRole("button", { name: "Create tenant", exact: true }).click();
  expect(await name.evaluate(input => input instanceof HTMLInputElement && !input.validity.valid)).toBe(true);
  expect(state.requests.filter(request => request.method === "POST" && request.path === "/api/management/tenants")).toHaveLength(0);
  await name.fill("default");
  await createDialog.getByRole("button", { name: "Create tenant", exact: true }).click();
  await expect(createDialog.getByRole("alert")).toContainText("409");
  await expect(name).toHaveValue("default");
  await name.fill("Research");
  await createDialog.getByLabel("Next step").selectOption("later");
  await createDialog.getByRole("button", { name: "Create tenant", exact: true }).click();
  await expect(createDialog).toBeHidden();
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Research");
  await expect(dashboard).toContainText("You can connect providers later");
  await rename.click();
  await renameDialog.getByLabel("Tenant name").fill("Default");
  await renameDialog.getByRole("button", { name: "Save name" }).click();
  await expect(renameDialog.getByRole("alert")).toContainText("409");
  await renameDialog.getByLabel("Tenant name").fill("Research Lab");
  await renameDialog.getByRole("button", { name: "Save name" }).click();
  await expect(renameDialog).toBeHidden();
  await expect(rename).toBeFocused();
  await expect(page.getByRole("heading", {name: "Usage · Research Lab", exact: true})).toBeVisible();
  await remove.click();
  const confirmation = page.getByRole("dialog", { name: "Delete tenant", exact: true });
  await expect(confirmation).toContainText("Research Lab and its usage history");
  await page.keyboard.press("Escape");
  await expect(remove).toBeFocused();
  expect(state.order).toHaveLength(2);
  await remove.click();
  await confirmation.getByRole("button", { name: "Confirm", exact: true }).click();
  await expect(confirmation).toBeHidden();
  await expect(page.getByRole("heading", {name: "Usage · Default", exact: true})).toBeVisible();
  expect(state.order).toEqual(["tenant_1"]);
  await dashboard.getByRole("button", { name: "Tenant details and API access" }).click();
  await expect(remove).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test("closing tenant API access clears one-time keys before tenant switching", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", { name: "Tenant details and API access" }).click();
  const access = dashboard.getByRole("button", { name: "API access", exact: true });
  await access.click();
  await page.getByRole("dialog").getByRole("button", { name: "Replace API key", exact: true }).click();
  await page.getByRole("dialog", { name: "Replace API key", exact: true }).getByRole("button", { name: "Confirm", exact: true }).click();
  const keyDialog = page.getByRole("dialog", { name: "Save your tenant API key" });
  await expect(keyDialog.getByLabel("Tenant API key")).toHaveValue("llmp_tenant_1_generated");
  await expect(keyDialog.locator("pre")).not.toContainText("llmp_tenant_1_generated");
  await page.keyboard.press("Escape");
  await expect(keyDialog).toBeHidden();
  await expect(access).toBeFocused();
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await expect(page.getByRole("heading", {name: "Usage · Research", exact: true})).toBeVisible();
  expect(await dashboard.evaluate(element => element.secret)).toBe("");
  expect(await browserStorageContains(page, "llmp_tenant_1_generated")).toBe(false);
});

test("concurrent tabs keep independent dashboard tenant contexts", async ({ context, page }) => {
  const secondPage = await context.newPage();
  await installAssetRoutes(page);
  await installAssetRoutes(secondPage);
  await installMultiTenantRoutes(page);
  await installMultiTenantRoutes(secondPage);
  await Promise.all([page.goto(`${baseURL}${applicationPath}`), secondPage.goto(`${baseURL}${applicationPath}`)]);
  await expect(page.locator("connection-dashboard")).toHaveAttribute("aria-busy", "false");
  await expect(secondPage.locator("connection-dashboard")).toHaveAttribute("aria-busy", "false");
  await page.locator('connection-dashboard [data-tenant="tenant_2"]').click();
  await expect(page.getByRole("heading", {name: "Usage · Research", exact: true})).toBeVisible();
  await expect(secondPage.getByRole("heading", {name: "Usage · Default", exact: true})).toBeVisible();
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("7");
  await expect(secondPage.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("37");
  const secondPageScope = secondPage.getByRole("button", {name: "All tenants", exact: true});
  await secondPageScope.click();
  await expect(secondPageScope).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator('connection-dashboard [data-tenant][aria-pressed="true"]')).toContainText("Research");
  await secondPage.close();
});

test("late tenant usage cannot overwrite a newer graph tenant selection", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  let releaseFirstUsage;
  const firstUsageReleased = new Promise((resolve) => {
    releaseFirstUsage = resolve;
  });
  let firstUsageStarted;
  const firstUsageRequested = new Promise((resolve) => {
    firstUsageStarted = resolve;
  });
  await page.route(`${baseURL}/api/management/tenants/tenant_1/usage?interval=*`, async (route) => {
    firstUsageStarted();
    await firstUsageReleased;
    await route.fallback();
  });

  await page.goto(`${baseURL}${applicationPath}`);
  await firstUsageRequested;
  await page.locator('connection-dashboard [data-tenant="tenant_2"]').click();
  await expect(page.getByRole("heading", {name: "Usage · Research", exact: true})).toBeVisible();
  releaseFirstUsage();

  await expect(page).toHaveURL(`${baseURL}${applicationPath}`);
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("7");
  await page.waitForTimeout(50);
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("7");
});

test("pending tenant creation keeps its dialog and cancels on session loss", async ({ page }) => {
  let releaseCreate, createStarted;
  const released=new Promise(resolve=>{releaseCreate=resolve;});
  const started=new Promise(resolve=>{createStarted=resolve;});
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.route(`${baseURL}/api/management/tenants`,async route=>{
    createStarted();await released;await route.fulfill({status:201,json:managementTenantProfile("tenant_3","Late Create")});
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"Create tenant",exact:true}).click();
  const dialog=page.getByRole("dialog",{name:"Create tenant"});
  await dialog.getByRole("textbox",{name:"Tenant name"}).fill("Late Create");
  await dialog.getByRole("button",{name:"Create tenant",exact:true}).click();
  await started;
  await page.keyboard.press("Escape");
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("button",{name:"Create tenant",exact:true})).toBeDisabled();
  const cancelled=page.waitForEvent("requestfailed",request=>request.url().endsWith("/tenants"));
  await page.evaluate(()=>{
    sessionStorage.setItem("llm-proxy-test-auth-status","unauthenticated");
    document.dispatchEvent(new CustomEvent("mpr-ui:auth:unauthenticated"));
  });
  await cancelled;
  releaseCreate();
  await expect(page).toHaveURL(baseURL+"/");
  await expect(dashboard).toHaveCount(0);
  await expect(page.locator("body")).not.toContainText("Late Create");
});


test("dashboard combines tenant configuration with usage and a direct menu action", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await expect(page.getByRole("heading", { name: "Tenants → connections → models" })).toBeVisible();
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("37");
  await expect(page.locator("usage-card").filter({ hasText: "Tokens" }).locator("strong")).toHaveText("12,345");
  await expect(dashboard.getByRole("heading", {name: "Tenants → connections → models"})).toBeVisible();
  await page.getByTestId("avatar-menu").click();
  await page.getByTestId("avatar-menu-item").getByText("Manage tenants").click();
  await expect(dashboard.getByRole("button", {name:"Copy MCP URL"})).toBeFocused();
  await expect(page.getByRole("dialog")).toHaveCount(0);
});


test("tenant selection clears unsaved model and prompt previews", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
  await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
  await dashboard.getByRole("textbox", {name:"Tenant system prompt",exact:true}).fill("Unsaved draft for Default");
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await expect(dashboard.locator("[data-default-form]")).toHaveCount(0);
  await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
  await expect(dashboard.getByLabel("Tenant system prompt", {exact:true})).toBeHidden();
  await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
  await expect(dashboard.getByRole("textbox", {name:"Tenant system prompt",exact:true})).toHaveValue("");
});

/**
 * @param {import("@playwright/test").Locator} dashboard
 * @param {string} [nodeSelector]
 * @param {"cw-branch" | "active"} [pathClass]
 * @returns {Promise<number>}
 */
async function pathEndpointError(dashboard, nodeSelector = '[data-connection-node]', pathClass = 'cw-branch') {
  return dashboard.evaluate((element, {selector, className}) => {
    const rail = selector.startsWith('[data-model]') ? 'models' : 'connections';
    const wires = element.querySelector(".cw-wires");
    const origin = wires.getBoundingClientRect();
    const [tenants, connections] = element.querySelectorAll(".cw-column");
    const stacked = tenants.getBoundingClientRect().top < connections.getBoundingClientRect().top;
    const side = rail === "models" && stacked ? "right" : "left";
    const paths = [...wires.querySelectorAll('g[data-rail="' + rail + '"] path.' + className)];
    const endpoints = paths.map((path) => path.getPointAtLength(path.getTotalLength()));
    const visibleRows = [...element.querySelectorAll(selector)].flatMap((node) => {
      const bounds = node.getBoundingClientRect();
      const list = node.parentElement;
      const listTop = list.getBoundingClientRect().top + list.clientTop;
      const top = Math.max(bounds.top, listTop);
      const bottom = Math.min(bounds.bottom, listTop + list.clientHeight);
      return bottom > top ? [{x: bounds[side] - origin.left, y: (top + bottom) / 2 - origin.top}] : [];
    });
    if (!visibleRows.length || endpoints.length !== visibleRows.length) return Infinity;
    return Math.max(...visibleRows.map(target =>
      Math.min(...endpoints.map(endpoint => Math.hypot(endpoint.x - target.x, endpoint.y - target.y)))));
  }, {selector: nodeSelector, className: pathClass});
}

test("connection status wraps below a readable name at narrow widths", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  const spareID = fixtureConnectionID(profile, "openai-spare");
  await installConnectionInventoryRoute(page, () => [profile], body => ({
    ...body,
    connections: [...body.connections, {
      ...body.connections[0], id: spareID, name: "Social Threader", tenant_ids: [],
    }],
  }));
  await page.setViewportSize({width: 468, height: 700});
  await page.goto(baseURL + applicationPath);
  const card = page.locator(`[data-connection-node="${spareID}"]`);
  const name = card.getByRole("button", {name: "Social Threader", exact: true});
  const status = card.getByText("Provider already connected", {exact: true});
  await expect(status).toBeVisible();

  for (const width of [468, 320]) {
    await page.setViewportSize({width, height: 700});
    const lines = await name.locator("strong").evaluate(element => {
      const range = document.createRange();
      range.selectNodeContents(element);
      return range.getClientRects().length;
    });
    expect(lines, `name lines at ${width}px`).toBe(1);
    const nameBounds = await name.boundingBox();
    const statusBounds = await status.boundingBox();
    expect(statusBounds.y).toBeGreaterThanOrEqual(nameBounds.y + nameBounds.height);
    expect(await card.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  }
});

test("assigned connections lead the map before the connection list scrolls", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  profile.tenant.name = "Social Threader";
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai", "deepseek", "gemini", "anthropic"]});
  const availableProvider = profile.providers.find(provider => provider.id === "xai");
  const availableID = fixtureConnectionID(profile, availableProvider.id);
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections/xai`, async route => {
    expect(route.request().method()).toBe("PUT");
    expect(route.request().postDataJSON()).toEqual({kind: "account_connection", resource_id: availableID});
    applyFixtureProviderConnection(availableProvider, {api_key: "sk-fixture-xai"}, "sk-...saved");
    await route.fulfill({json: profile});
  });
  await installConnectionInventoryRoute(page, () => [profile], body => ({
    ...body,
    connections: [
      ...body.connections.filter(connection => connection.id !== availableID).flatMap(connection => [
        ...Array.from({length: 3}, (_, index) => ({
          ...connection,
          id: fixtureConnectionID(profile, `${connection.provider}-spare-${index}`),
          name: `Unassigned ${index + 1}`,
          tenant_ids: [],
        })),
        connection,
      ]),
      {
        ...body.connections[0],
        id: availableID,
        provider: availableProvider.id,
        name: "Available xAI",
        fields: availableProvider.fields,
        tenant_ids: availableProvider.configured ? [profile.tenant.id] : [],
      },
    ],
  }));
  await page.setViewportSize({width: 468, height: 700});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const list = dashboard.locator('.cw-list[data-scroll-context^="connections:"]');
  const assignedRows = '[data-connection-node][data-assigned]';
  const branches = dashboard.locator('[data-rail="connections"] path.cw-branch');
  await expect(dashboard.getByRole("button", {name: "Social Threader 4 connections"})).toHaveAttribute("aria-pressed", "true");
  await expect(list.locator("[data-connection-node]")).toHaveCount(17);
  await expect(branches).toHaveCount(4);
  await expect.poll(() => pathEndpointError(dashboard, assignedRows)).toBeLessThanOrEqual(1);

  await list.evaluate(element => { element.scrollTop = element.scrollHeight; });
  await expect(branches).toHaveCount(0);
  await expect(list.locator(assignedRows)).toHaveCount(4);
  await list.evaluate(element => { element.scrollTop = 0; });
  await expect(branches).toHaveCount(4);
  await expect.poll(() => pathEndpointError(dashboard, assignedRows)).toBeLessThanOrEqual(1);

  const available = list.locator(`[data-connection-node="${availableID}"]`);
  await available.getByRole("button", {name: "Connect", exact: true}).click();
  await expect(available).toBeInViewport({ratio: 1});
  await expect(dashboard.getByRole("button", {name: "Social Threader 5 connections"})).toHaveAttribute("aria-pressed", "true");
  await expect(branches).toHaveCount(5);
});

test("scrolling dashboard lists keep every card's content inside its own card", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai", "deepseek", "gemini", "anthropic"]});
  await installConnectionInventoryRoute(page, () => [profile], body => ({
    ...body,
    connections: body.connections.flatMap(connection => [
      connection,
      ...Array.from({length: 3}, (_, index) => ({
        ...connection,
        id: fixtureConnectionID(profile, `${connection.provider}-spare-${index}`),
        name: `Spare ${connection.provider} ${index + 1}`,
        tenant_ids: [],
      })),
    ]),
  }));
  await page.setViewportSize({width: 1440, height: 900});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const list = dashboard.locator('.cw-list[data-scroll-context^="connections:"]');
  await expect(list.locator("[data-connection-node]")).toHaveCount(16);
  for (const width of [1440, 633, 468, 320]) {
    await page.setViewportSize({width, height: 900});
    const cards = await dashboard.evaluate(element => [...element.querySelectorAll(".cw-list")].flatMap(cardList => {
      const nodes = [...cardList.querySelectorAll(":scope > .cw-node")];
      return nodes.map((node, index) => {
        const bounds = node.getBoundingClientRect();
        const content = [...node.children].map(child => child.getBoundingClientRect()).filter(box => box.height > 0);
        const next = nodes[index + 1]?.getBoundingClientRect();
        return {
          name: `${cardList.dataset.scrollContext.split(":")[0]} ${node.textContent.trim().slice(0, 32)}`,
          contentBottom: Math.max(...content.map(box => box.bottom)) - bounds.bottom,
          nextGap: next ? next.top - bounds.bottom : 0,
        };
      });
    }));
    expect(cards.length, `cards at ${width}px`).toBeGreaterThan(16);
    for (const card of cards) {
      expect(card.contentBottom, `${card.name} content at ${width}px`).toBeLessThanOrEqual(0);
      expect(card.nextGap, `${card.name} gap at ${width}px`).toBeGreaterThanOrEqual(0);
    }
  }
});

test("F122 connecting a provider reports the tenant defaults the assignment set", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  profile.tenant.name = "Social Threader";
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  profile.tenant.defaults.transcription_provider = "";
  profile.tenant.defaults.transcription_model = "";
  const availableProvider = profile.providers.find(provider => provider.id === "xai");
  const availableID = fixtureConnectionID(profile, availableProvider.id);
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections/xai`, async route => {
    applyFixtureProviderConnection(availableProvider, {api_key: "sk-fixture-xai"}, "sk-...saved");
    profile.tenant.defaults.transcription_provider = "xai";
    profile.tenant.defaults.transcription_model = "xai-stt";
    await route.fulfill({json: profile});
  });
  await installConnectionInventoryRoute(page, () => [profile], body => ({
    ...body,
    connections: [...body.connections.filter(connection => connection.id !== availableID), {
      ...body.connections[0], id: availableID, provider: availableProvider.id, name: "Available xAI",
      fields: availableProvider.fields, tenant_ids: availableProvider.configured ? [profile.tenant.id] : [],
    }],
  }));
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.locator(`[data-connection-node="${availableID}"]`).getByRole("button", {name: "Connect", exact: true}).click();
  await expect(dashboard.getByRole("status")).toContainText("Connected Social Threader to Available xAI. Defaults set: transcription xai-stt.");
  await expect(dashboard.locator('[data-model="xai-stt"]')).toContainText("★ Transcription default");
});

test("busy dashboard shares right-angle rails for assignments and models", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: [
    "openai", "deepseek", "dashscope", "moonshot", "minimax", "siliconflow", "zai", "gemini", "anthropic", "meta", "xai",
  ]});
  await installConnectionInventoryRoute(page, () => [profile], body => ({
    ...body,
    connections: [
      body.connections[0],
      {...body.connections[0], id: fixtureConnectionID(profile, "openai-spare"), name: "Unassigned OpenAI", tenant_ids: []},
      ...body.connections.slice(1),
    ],
  }));
  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const wires = dashboard.locator(".cw-wires");
  const connections = wires.locator('g[data-rail="connections"]');
  const models = wires.locator('g[data-rail="models"]');
  const modelList = dashboard.locator(".cw-list").nth(2);
  const connectionList = dashboard.locator(".cw-list").nth(1);
  const assignedRows = '[data-connection-node]:has(.cw-connected)';
  const defaultModels = "[data-model].selected";
  const savedModel = dashboard.locator('[data-model="gpt-6.2-sol"]');
  const preview = dashboard.locator('[data-model="gpt-image-2.6-sunburst"]');

  await expect(dashboard.locator('[data-connection-node]')).toHaveCount(12);
  await expect(dashboard.locator(assignedRows)).toHaveCount(11);
  await expect(connections.locator("path.active")).toHaveCount(1);
  await expect(models.locator("path.cw-branch").first()).toHaveCSS("stroke", "rgb(104, 118, 128)");
  await expect(models.locator("path.preview")).toHaveCount(0);
  await expect(models.locator("path.active").first()).toHaveCSS("stroke", "rgb(54, 206, 180)");
  await expect.poll(() => pathEndpointError(dashboard, defaultModels, "active")).toBeLessThanOrEqual(1);
  for (const rail of [connections, models]) {
    await expect(rail.locator("path.cw-spine")).toHaveCount(1);
    const geometry = await rail.locator("path").evaluateAll(paths =>
      paths.map(path => path.getAttribute("d")));
    expect(geometry.length).toBeGreaterThan(3);
    expect(geometry.every(path => /^[MHV0-9.e+ ,\-]+$/u.test(path))).toBe(true);
  }
  await expect.poll(() => pathEndpointError(dashboard, assignedRows)).toBeLessThanOrEqual(1);
  await expect.poll(() => pathEndpointError(dashboard, '[data-model]')).toBeLessThanOrEqual(1);

  await expect(savedModel).toHaveAttribute("aria-pressed", "false");
  await expect(savedModel).toHaveCSS("box-shadow", "none");
  await savedModel.click();
  await expect(savedModel).toHaveAttribute("aria-pressed", "true");
  await expect(savedModel).not.toHaveCSS("box-shadow", "none");
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toHaveCSS("box-shadow", "none");
  await expect(savedModel).toBeFocused();
  await expect(savedModel.locator(".model-task-caption").first()).toBeHidden();
  await expect(dashboard.locator("[data-route]")).toContainText("Text default: gpt-6.2-sol");
  await expect(models.locator("path.active").first()).toHaveCSS("stroke-dasharray", "none");
  await expect(models.locator("path.preview")).toHaveCount(0);
  await preview.scrollIntoViewIfNeeded();
  expect(await modelList.evaluate(list => list.scrollTop)).toBeGreaterThan(0);
  await preview.click();
  await expect(preview).toHaveAttribute("aria-pressed", "true");
  await expect(savedModel).toHaveAttribute("aria-pressed", "false");
  await expect(models.locator("path.preview")).toHaveCSS("stroke", "rgb(232, 183, 94)");
  await expect(models.locator("path.preview")).not.toHaveCSS("stroke-dasharray", "none");
  // Default wires share the spine with the preview, so the preview is painted last.
  await expect(models.locator("path").last()).toHaveClass("preview");
  await expect(savedModel).toContainText("★ Text default");
  expect(await modelList.evaluate(list => list.scrollTop)).toBeGreaterThan(0);
  await expect.poll(() => pathEndpointError(dashboard, '[data-model]')).toBeLessThanOrEqual(1);

  await connectionList.evaluate(list => { list.scrollTop = list.scrollHeight; });
  await expect(models.locator("path")).toHaveCount(0);
  await expect(connections.locator("path.active")).toHaveCount(0);
  await expect.poll(() => pathEndpointError(dashboard, assignedRows)).toBeLessThanOrEqual(1);
  await connectionList.evaluate(list => { list.scrollTop = 0; });
  await expect(models.locator("path.preview")).toHaveCount(1);

  await page.setViewportSize({width: 320, height: 900});
  await selectModelTask(dashboard, "image_generation");
  await expect(models.locator("path.active, path.preview")).toHaveCount(0);
  await expect.poll(() => pathEndpointError(dashboard, '[data-model]')).toBeLessThanOrEqual(1);
  await dashboard.getByRole("searchbox", {name: "Search dashboard"}).fill("gpt-image");
  await expect(dashboard.locator('[data-model]').first()).toBeVisible();
  await expect(wires.locator("path")).toHaveCount(0);
});

test("each saved tenant default has its own label and wire without a model click", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["gemini"]});
  const text = "gemini-3.8-flash";
  const transcription = "gemini-3.5-transcribe";
  Object.assign(profile.tenant.defaults, {
    provider: "gemini", model: text, transcription_provider: "gemini", transcription_model: transcription,
  });
  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const wires = dashboard.locator('.cw-wires g[data-rail="models"]');
  const tenantLabels = dashboard.locator("[data-model]").getByText(/^★/u);
  const otherModel = dashboard.locator('[data-model="gemini-3.6-flash"]');

  await expect(dashboard.locator(`[data-model="${text}"]`).getByText("★ Text default", {exact: true})).toBeVisible();
  await expect(dashboard.locator(`[data-model="${transcription}"]`).getByText("★ Transcription default", {exact: true})).toBeVisible();
  await expect(tenantLabels).toHaveCount(2);
  await expect(dashboard.locator('[data-model][aria-pressed="true"]')).toHaveCount(0);
  for (const width of [1440, 468, 320]) {
    await page.setViewportSize({width, height: 1000});
    await expect(wires.locator("path.active")).toHaveCount(2);
    await expect.poll(() => pathEndpointError(dashboard, "[data-model].selected", "active")).toBeLessThanOrEqual(1);
    expect(await dashboard.locator("[data-model].selected").evaluateAll(cards =>
      cards.every(card => card.scrollWidth === card.clientWidth))).toBe(true);
  }

  await otherModel.click();
  await expect(wires.locator("path.preview")).toHaveCount(1);
  await expect(wires.locator("path.active")).toHaveCount(2);
  await dashboard.getByRole("button", {name: "Use as default", exact: true}).click();
  await expect(otherModel.getByText("★ Text default", {exact: true})).toBeVisible();
  await expect(dashboard.locator(`[data-model="${transcription}"]`).getByText("★ Transcription default", {exact: true})).toBeVisible();
  await expect(tenantLabels).toHaveCount(2);
  await expect(dashboard.locator(`[data-model="${text}"]`)).not.toHaveClass(/selected/u);
  await expect(wires.locator("path.active")).toHaveCount(2);
  await expect(wires.locator("path.preview")).toHaveCount(0);
});

test("a long model list starts with the tenant defaults and shows a newly saved default", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, {savedProviderIDs: ["openai"]});
  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const cards = dashboard.locator("[data-model]");
  const list = dashboard.locator(".cw-list").nth(2);
  const firstCards = () => cards.evaluateAll(rows => rows.slice(0, 2).map(row => row.getAttribute("data-model")).sort());
  await expect.poll(firstCards).toEqual(["gpt-6.2-sol", "gpt-transcribe"]);
  await expect(dashboard.locator('.cw-wires g[data-rail="models"] path.active')).toHaveCount(2);

  const next = dashboard.locator('[data-model="gpt-6.1-sol"]');
  await list.evaluate(element => { element.scrollTop = element.scrollHeight; });
  await next.scrollIntoViewIfNeeded();
  const scrolled = await list.evaluate(element => element.scrollTop);
  expect(scrolled).toBeGreaterThan(0);
  await next.click();
  expect(await list.evaluate(element => element.scrollTop)).toBe(scrolled);
  await dashboard.getByRole("button", {name: "Use as default", exact: true}).click();
  await expect.poll(firstCards).toEqual(["gpt-6.1-sol", "gpt-transcribe"]);
  expect(await list.evaluate(element => element.scrollTop)).toBe(0);
  await expect.poll(() => pathEndpointError(dashboard, "[data-model].selected", "active")).toBeLessThanOrEqual(1);
});

test("a default changed elsewhere moves to the top on refresh and later model clicks keep the list position", async ({ page }) => {
  await page.clock.install();
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const cards = dashboard.locator("[data-model]");
  const list = dashboard.locator(".cw-list").nth(2);
  const order = () => cards.evaluateAll(rows => rows.map(row => row.getAttribute("data-model")));
  await expect.poll(async () => (await order()).slice(0, 2).toSorted()).toEqual(["gpt-6.2-sol", "gpt-transcribe"]);
  const initial = await order();
  await list.evaluate(element => { element.scrollTop = element.scrollHeight; });
  const scrolled = await list.evaluate(element => element.scrollTop);
  expect(scrolled).toBeGreaterThan(0);

  profile.tenant.defaults.model = "gpt-6-sol";
  await page.clock.fastForward(30_001);
  await expect(dashboard.locator('[data-model="gpt-6-sol"]')).toContainText("★ Text default");
  const refreshed = await order();
  expect(refreshed.slice(0, 2).toSorted()).toEqual(["gpt-6-sol", "gpt-transcribe"]);
  expect(refreshed.toSorted()).toEqual(initial.toSorted());
  expect(await list.evaluate(element => element.scrollTop)).toBe(scrolled);

  const last = cards.last();
  await last.click();
  await expect(last).toHaveAttribute("aria-pressed", "true");
  expect(await list.evaluate(element => element.scrollTop)).toBe(scrolled);
  await expect(last).toBeInViewport({ratio: 1});
  await page.reload();
  await expect.poll(order).toEqual(refreshed);
});

test("opening a model with the keyboard keeps focus and a refresh keeps the page position", async ({ page }) => {
  await page.clock.install();
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.setViewportSize({width: 468, height: 700});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const model = dashboard.locator('[data-model="gpt-6-sol"]');
  await model.focus();
  await page.keyboard.press("Enter");
  await expect(model).toHaveAttribute("aria-pressed", "true");
  await expect(model).toBeFocused();

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  const scrolled = await page.evaluate(() => window.scrollY);
  expect(scrolled).toBeGreaterThan(700);
  profile.tenant.defaults.model = "gpt-6-sol";
  await page.clock.fastForward(30_001);
  await expect(model).toContainText("★ Text default");
  await expect(model).toBeFocused();
  // The label change can shorten the page. The browser then moves the position to the new end of the page.
  const refreshed = await page.evaluate(() => ({position: window.scrollY, end: document.documentElement.scrollHeight - window.innerHeight}));
  expect(Math.abs(refreshed.position - Math.min(scrolled, refreshed.end))).toBeLessThanOrEqual(1);
});

test("B422 saving a default keeps prompt and effort changes that a refresh received", async ({ page }) => {
  await page.clock.install();
  const mutations = [];
  page.on("request", request => { if (request.url().endsWith("/defaults")) mutations.push(request.postDataJSON()); });
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const model = dashboard.locator('[data-model="gpt-6-sol"]');
  const save = dashboard.getByRole("button", {name: "Use as default", exact: true});
  const effort = dashboard.getByRole("combobox", {name: "Reasoning effort"});
  const prompt = dashboard.locator('textarea[name="system_prompt"]');
  const providerPrompt = dashboard.locator('textarea[name="provider_prompt"]');

  await model.click();
  Object.assign(profile.tenant.defaults, {system_prompt: "Newer tenant prompt.\r\nSecond line.", reasoning_effort: "high"});
  profile.providers.find(provider => provider.id === "openai").system_prompt = "Newer provider prompt.";
  await page.clock.fastForward(30_001);
  await expect(effort).toHaveValue("high");
  await expect(prompt).toHaveValue("Newer tenant prompt.\nSecond line.");
  await expect(providerPrompt).toHaveValue("Newer provider prompt.");
  profile.tenant.defaults.system_prompt = "Newest tenant prompt.";
  await page.clock.fastForward(30_001);
  await expect(prompt).toHaveValue("Newest tenant prompt.");
  await save.click();
  await expect(model).toContainText("★ Text default");
  expect(mutations.at(-1)).toMatchObject({model: "gpt-6-sol", system_prompt: "Newest tenant prompt.", reasoning_effort: "high"});

  await model.click();
  await dashboard.locator("summary").filter({hasText: "Tenant system prompt"}).click();
  await prompt.fill("My draft.");
  await effort.selectOption("low");
  await prompt.blur();
  Object.assign(profile.tenant.defaults, {system_prompt: "Saved elsewhere.", reasoning_effort: "medium"});
  profile.providers.find(provider => provider.id === "openai").text_model = "gpt-6-sol";
  await page.clock.fastForward(30_001);
  await expect(model).toContainText("Provider text default");
  await expect(prompt).toHaveValue("My draft.");
  await expect(effort).toHaveValue("low");
});

/**
 * Hold the tenant profile that an automatic refresh reads, so a test can act while the refresh is in flight.
 *
 * @param {import("@playwright/test").Page} page
 */
async function holdAutomaticRefresh(page) {
  const released = Promise.withResolvers();
  await page.route(`${baseURL}${managementDefaultTenantPath}`, async route => {
    await released.promise;
    await route.fallback();
  });
  const read = page.waitForRequest(`${baseURL}${managementDefaultTenantPath}`);
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await read;
  return () => released.resolve();
}

test("a refresh keeps the focused model card in view when the card moves", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.setViewportSize({width: 1440, height: 1000});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const list = dashboard.locator(".cw-list").nth(2);
  const card = dashboard.locator('[data-model="gpt-6.1-sol"]');
  await card.focus();
  await expect(card).toBeInViewport({ratio: 1});
  expect(await list.evaluate(element => element.scrollTop)).toBeGreaterThan(0);

  profile.tenant.defaults.model = "gpt-6.1-sol";
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(card).toContainText("★ Text default");
  await expect(card).toBeFocused();
  await expect(card).toBeInViewport({ratio: 1});
});

test("a refresh redraws the map when another session detaches or attaches the connection", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  const id = fixtureConnectionID(profile, "openai");
  let tenantIDs = [profile.tenant.id];
  /** @type {any} */ let openAI;
  const connection = () => ({...openAI, tenant_ids: tenantIDs, response_storage: {default: true, override: null}});
  await installConnectionInventoryRoute(page, () => [profile], body => {
    openAI = body.connections.find(candidate => candidate.id === id);
    Object.assign(openAI, connection());
    return body;
  });
  await page.route(`${baseURL}/api/management/connections/${id}`, route => route.fulfill({json: connection()}));
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const card = dashboard.locator(`[data-connection-node="${id}"]`);
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await dashboard.locator('[data-model="gpt-6-sol"]').click();
  await expect(card).toContainText("✓ Connected");

  tenantIDs = [];
  await refresh();
  await expect(dashboard.locator("[data-route]")).toHaveText("Default · Viewing Default OpenAI · Not connected");
  await expect(card).not.toContainText("✓ Connected");
  await expect(dashboard.locator("[data-model]")).toHaveCount(0);
  await expect(dashboard.locator("[data-default-form]")).toHaveCount(0);

  // A refresh that lands while the user types waits for the next refresh to redraw the map.
  tenantIDs = [profile.tenant.id];
  const search = dashboard.getByRole("searchbox", {name: "Search dashboard"});
  const release = await holdAutomaticRefresh(page);
  await search.focus();
  release();
  await expect(dashboard).toHaveJSProperty("busy", false);
  await expect(card).not.toContainText("✓ Connected");
  await search.blur();
  await refresh();
  await expect(card).toContainText("✓ Connected");
  await expect(dashboard.locator('[data-model="gpt-6.2-sol"]')).toContainText("★ Text default");
});

test("B422 a save after a long prompt edit keeps the values that another session saved", async ({ page }) => {
  const bodies = [];
  page.on("request", request => { if (request.method() === "PUT") bodies.push(request.postDataJSON()); });
  await installAssetRoutes(page);
  const profile = managementProfile();
  const transcription = "whisper-1";
  const openai = profile.providers.find(provider => provider.id === "openai");
  openai.transcription_models.push(transcription);
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.route(`${baseURL}${managementDefaultTenantPath}/provider-profiles/openai`, route => route.fulfill({json: profile}));
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  expect(profile.tenant.defaults.transcription_model).not.toBe(transcription);

  await dashboard.locator('[data-model="gpt-6-sol"]').click();
  await dashboard.locator("summary").filter({hasText: "Provider system prompt for Default"}).click();
  await dashboard.getByRole("textbox", {name: "Provider system prompt for Default", exact: true}).fill("My provider draft.");
  openai.text_model = "gpt-6-sol";
  await dashboard.getByRole("button", {name: "Save provider prompt", exact: true}).click();
  await expect(dashboard.getByRole("status")).toHaveText("Provider prompt saved for this tenant.");
  expect(bodies.at(-1)).toEqual({text_model: "gpt-6-sol", system_prompt: "My provider draft."});

  await dashboard.locator("summary").filter({hasText: "Tenant system prompt"}).click();
  await dashboard.getByRole("textbox", {name: "Tenant system prompt", exact: true}).fill("My draft.");
  Object.assign(profile.tenant.defaults, {transcription_model: transcription, reasoning_effort: "high", system_prompt: "Saved elsewhere."});
  await dashboard.getByRole("button", {name: "Use as default", exact: true}).click();
  await expect(dashboard.getByRole("status")).toHaveText("Default saved.");
  expect(bodies.at(-1)).toMatchObject({
    model: "gpt-6-sol", system_prompt: "My draft.", reasoning_effort: "high", transcription_model: transcription,
  });
});

test("B423 a click during an automatic refresh takes effect when the refresh finishes", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, {savedProviderIDs: ["openai"]});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const model = dashboard.locator('[data-model="gpt-6-sol"]');
  await expect(model).toBeEnabled();
  const release = await holdAutomaticRefresh(page);
  try {
    await model.click();
    await expect(model).toHaveAttribute("aria-pressed", "false");
  } finally {
    release();
  }
  await expect(model).toHaveAttribute("aria-pressed", "true");

  // Only the last click applies, so a save uses the model that the page still shows.
  await page.unroute(`${baseURL}${managementDefaultTenantPath}`);
  await installManagementRoutes(page, {savedProviderIDs: ["openai"]});
  const releaseAgain = await holdAutomaticRefresh(page);
  try {
    await dashboard.locator('[data-model="gpt-6.1-sol"]').click();
    await dashboard.getByRole("button", {name: "Use as default", exact: true}).click();
    await dashboard.locator("[data-route]").click();
  } finally {
    releaseAgain();
  }
  await expect(model).toContainText("★ Text default");
  await expect(dashboard.locator('[data-model="gpt-6.1-sol"]')).not.toContainText("★");
});

test("B424 unrelated actions keep unsaved prompt and effort edits", async ({ page }) => {
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.route(`${baseURL}${managementDefaultTenantPath}/provider-profiles/openai`, async route => {
    profile.providers.find(provider => provider.id === "openai").system_prompt = route.request().postDataJSON().system_prompt;
    await route.fulfill({json: profile});
  });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const tenantPrompt = dashboard.getByRole("textbox", {name: "Tenant system prompt", exact: true});
  const providerPrompt = dashboard.getByRole("textbox", {name: "Provider system prompt for Default", exact: true});
  const effort = dashboard.getByRole("combobox", {name: "Reasoning effort"});
  const expectDrafts = async () => {
    await expect(tenantPrompt).toHaveValue("Unsaved tenant draft");
    await expect(providerPrompt).toHaveValue("Unsaved provider draft");
    await expect(effort).toHaveValue("low");
  };
  await dashboard.locator('[data-model="gpt-6-sol"]').click();
  for (const summary of ["Tenant system prompt", "Provider system prompt for Default"]) {
    await dashboard.locator("summary").filter({hasText: summary}).click();
  }
  await tenantPrompt.fill("Unsaved tenant draft");
  await providerPrompt.fill("Unsaved provider draft");
  await effort.selectOption("low");

  await dashboard.getByRole("button", {name: "Copy MCP URL", exact: true}).click();
  await expect(dashboard.getByRole("status")).toHaveText("MCP URL copied.");
  await expectDrafts();
  await dashboard.getByRole("button", {name: "Edit connection", exact: true}).click();
  await page.getByRole("dialog").getByRole("button", {name: "Close dialog", exact: true}).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expectDrafts();
  await dashboard.getByRole("button", {name: "Save provider prompt", exact: true}).click();
  await expect(dashboard.getByRole("status")).toHaveText("Provider prompt saved for this tenant.");
  await expectDrafts();

  // The saved provider prompt is no longer an edit, so a later refresh can replace it.
  profile.providers.find(provider => provider.id === "openai").system_prompt = "Newer provider prompt.";
  await dashboard.getByRole("button", {name: "Copy MCP URL", exact: true}).focus();
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(providerPrompt).toHaveValue("Newer provider prompt.");
  await expect(tenantPrompt).toHaveValue("Unsaved tenant draft");
});

test("B426 an automatic refresh leaves focus where the user moved it", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const cards = dashboard.locator("[data-model]");
  const next = await cards.nth(1).getAttribute("data-model");
  await cards.nth(0).focus();
  const release = await holdAutomaticRefresh(page);
  try {
    await page.keyboard.press("Tab");
    await expect(dashboard.locator(`[data-model="${next}"]`)).toBeFocused();
    profile.providers.find(provider => provider.id === "openai").text_model = "gpt-6-sol";
  } finally {
    release();
  }
  await expect(dashboard.locator('[data-model="gpt-6-sol"]')).toContainText("Provider text default");
  await expect(dashboard.locator(`[data-model="${next}"]`)).toBeFocused();
});

test("B426 choosing a tenant or a connection with the keyboard keeps focus and announces the selection", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const connection = dashboard.getByRole("button", {name: "Default DeepSeek", exact: true});
  await expect(dashboard.getByRole("button", {name: "Default OpenAI", exact: true})).toHaveAttribute("aria-pressed", "true");
  await expect(connection).toHaveAttribute("aria-pressed", "false");
  await connection.focus();
  await page.keyboard.press("Enter");
  await expect(connection).toHaveAttribute("aria-pressed", "true");
  await expect(connection).toBeFocused();

  const tenant = dashboard.locator('[data-tenant="tenant_2"]');
  await tenant.focus();
  await page.keyboard.press("Enter");
  await expect(tenant).toHaveAttribute("aria-pressed", "true");
  await expect(tenant).toBeFocused();
});

test("one model that serves two tenant defaults shows both labels on one wire", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  profile.providers.find(provider => provider.id === "gemini").transcription_models.push("gemini-3.8-flash");
  await installManagementRoutes(page, {profile, savedProviderIDs: ["gemini"]});
  Object.assign(profile.tenant.defaults, {
    provider: "gemini", model: "gemini-3.8-flash", transcription_provider: "gemini", transcription_model: "gemini-3.8-flash",
  });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await expect(dashboard.locator('[data-model="gemini-3.8-flash"]').getByText(/^★/u))
    .toHaveText(["★ Text default", "★ Transcription default"]);
  await expect(dashboard.locator('.cw-wires g[data-rail="models"] path.active')).toHaveCount(1);
});

test("B421 tenant default labels and wires follow automatic profile refresh", async ({ page }) => {
  await page.clock.install();
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai"]});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const previous = dashboard.locator('[data-model="gpt-6.2-sol"]');
  const current = dashboard.locator('[data-model="gpt-6-sol"]');
  await expect(previous).toContainText("★ Text default");
  await current.click();
  await expect(current).toHaveClass(/preview/u);
  await expect(dashboard.locator("[data-default-form]")).toContainText("Preview. Use as default to route");
  await expect(dashboard.locator("[data-route]")).toContainText("Preview: gpt-6-sol");
  await dashboard.getByRole("combobox", {name: "Reasoning effort"}).selectOption("high");
  await current.focus();

  profile.tenant.defaults.model = "gpt-6-sol";
  await page.clock.fastForward(30_001);

  await expect(current).toContainText("★ Text default");
  await expect(current).toHaveClass(/selected/u);
  await expect(current).not.toHaveClass(/preview/u);
  await expect(current).toBeFocused();
  await expect(dashboard.locator("[data-default-form]")).toContainText("Current text default for Default.");
  await expect(dashboard.locator("[data-route]")).toContainText("Text default: gpt-6-sol");
  await expect(dashboard.getByRole("combobox", {name: "Reasoning effort"})).toHaveValue("high");
  await expect(previous).not.toContainText("★ Text default");
  await expect(previous).not.toHaveClass(/selected/u);
  await expect(current).toBeInViewport({ratio: 1});
  await expect.poll(async () => {
    await page.clock.runFor(100);
    return pathEndpointError(dashboard, "[data-model].selected", "active");
  }).toBeLessThanOrEqual(1);
  await expect(dashboard.locator(".cw-wires path.preview")).toHaveCount(0);
});

test("compact dashboard redraws connectors when keyboard task captions expand", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, {savedProviderIDs:['openai']});
  await page.setViewportSize({width:320,height:900});
  await page.goto(baseURL + applicationPath);
  const dashboard=page.locator('connection-dashboard');
  await expect(dashboard.locator('[data-model="gpt-6.2-sol"]')).toBeVisible();
  await expect.poll(() => pathEndpointError(dashboard,'[data-model]')).toBeLessThanOrEqual(2);
  await page.keyboard.press('Tab');
  await dashboard.locator('[data-model="gpt-6.2-sol"]').focus();
  await expect(dashboard.locator('[data-model="gpt-6.2-sol"] .model-task-caption').first()).toBeVisible();
  await expect.poll(() => pathEndpointError(dashboard,'[data-model]')).toBeLessThanOrEqual(2);
});

test("compact dashboard reflows while preserving connected routes and editing", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai", "siliconflow"] });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const selectedModel = dashboard.locator('[data-model="gpt-6-luna"]');
  await expect(selectedModel).toBeVisible();
  await expect(page.locator('usage-chart-panel .eyebrow')).toHaveCount(0);
  await expect(page.locator('usage-chart-panel').nth(1).locator(':scope > p').filter({hasText:'12,345'})).toHaveCount(0);
  let wideDashboardWidth = 0;
  for (const width of [1440, 803, 640, 390, 320]) {
    await page.setViewportSize({width, height:900});
    const stacked = width <= 768;
    const dashboardBounds = await dashboard.boundingBox();
    if (width === 1440) {
      wideDashboardWidth = dashboardBounds.width;
      expect(wideDashboardWidth).toBeGreaterThan(1000);
    } else {
      expect(dashboardBounds.width).toBeLessThan(wideDashboardWidth);
      expect(dashboardBounds.width).toBeGreaterThan(width - 64);
    }
    const columns = await dashboard.locator('.cw-column').evaluateAll(elements => elements.map(element => {
      const bounds = element.getBoundingClientRect();
      return {left:bounds.left, right:bounds.right, top:bounds.top, bottom:bounds.bottom};
    }));
    for (const [index, column] of columns.slice(1).entries()) {
      expect(stacked ? columns[index].bottom : columns[index].right)
        .toBeLessThan(stacked ? column.top : column.left);
    }
    const usageTracks = await page.locator('usage-dashboard .dashboard-grid').evaluateAll(grids => (
      grids.map(grid => getComputedStyle(grid).gridTemplateColumns.split(' ').length)
    ));
    expect(usageTracks).toEqual(stacked ? [1, 1] : [2, 2]);
    await expect(dashboard.locator('.cw-wires')).toBeVisible();
    await expect.poll(() => pathEndpointError(dashboard)).toBeLessThanOrEqual(2);
    const modelBounds = await selectedModel.boundingBox();
    expect(modelBounds.height).toBeLessThanOrEqual(40);
    expect(Number.parseFloat(await selectedModel.locator('code').evaluate(element => getComputedStyle(element).fontSize))).toBeGreaterThanOrEqual(12);
    await selectedModel.click();
    await expect(dashboard.locator('.cw-wires path.preview')).toHaveCount(1);
    const endpointError = await dashboard.evaluate((element, usesRightGutter) => {
      const path = element.querySelector('.cw-wires path.preview');
      const model = element.querySelector('[data-model="gpt-6-luna"]');
      const map = element.querySelector('[data-map]');
      if (!(path instanceof SVGPathElement) || !model || !map) throw new Error('compact_dashboard_preview_missing');
      const point=path.getPointAtLength(path.getTotalLength());
      const target=model.getBoundingClientRect(), bounds=map.getBoundingClientRect();
      const edge = usesRightGutter ? target.right : target.left;
      return Math.hypot(point.x-(edge-bounds.left), point.y-(target.top+target.height/2-bounds.top));
    }, stacked);
    expect(endpointError).toBeLessThanOrEqual(2);
    await expect(dashboard.getByRole('button',{name:'Create tenant',exact:true})).toBeVisible();
    await expect(dashboard.getByRole('button',{name:'Create connection',exact:true})).toBeVisible();
    await expect(dashboard.getByRole('button',{name:'Copy MCP URL',exact:true})).toBeVisible();
    await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
    await dashboard.getByLabel('Tenant system prompt',{exact:true}).fill('Compact dashboard prompt.');
    await expect(dashboard.getByLabel('Tenant system prompt',{exact:true})).toHaveValue('Compact dashboard prompt.');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
    await expect(dashboard.getByLabel('Tenant system prompt',{exact:true})).toBeHidden();
  }
  await selectedModel.click();
  await dashboard.getByRole('button',{name:'Use as default',exact:true}).click();
  await expect(selectedModel).toContainText('★ Text default');
  await expect(dashboard.locator('.cw-wires path.preview')).toHaveCount(0);
  await page.setViewportSize({width:320,height:900});
  await page.locator('usage-breakdown').first().getByRole('button',{name:'Show donut chart',exact:true}).click();
  await expect(page.locator('usage-breakdown').first().locator('usage-donut')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await dashboard.getByRole('button',{name:'Edit connection',exact:true}).click();
  const editDialog=page.getByRole('dialog');
  await editDialog.getByLabel('Connection name').fill('Production connection with a long descriptive name for narrow screens');
  const dialogBounds=await editDialog.boundingBox();
  expect(dialogBounds.x).toBeGreaterThanOrEqual(0);
  expect(dialogBounds.x+dialogBounds.width).toBeLessThanOrEqual(320);
  expect(await editDialog.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  await page.keyboard.press('Escape');
  await expect(editDialog).toBeHidden();
});

test("dashboard connectors follow connection cards after inner list scroll", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.setViewportSize({width:1280,height:800});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await expect(dashboard.getByRole("heading", {name:"Tenants → connections → models"})).toBeVisible();
  await expect(dashboard.locator("[data-connection-node]").first()).toBeVisible();
  const connectionCount = await dashboard.locator("[data-connection-node]").count();
  expect(connectionCount).toBeGreaterThanOrEqual(2);
  const connectionsList = dashboard.locator(".cw-column").nth(1).locator(".cw-list");
  await connectionsList.evaluate((list) => {
    if (!(list instanceof HTMLElement)) throw new Error("dashboard_connections_list_missing");
    list.style.maxHeight = "50px";
  });
  const overflow = await connectionsList.evaluate((list) => ({
    clientHeight: list.clientHeight,
    scrollHeight: list.scrollHeight,
  }));
  expect(overflow.scrollHeight).toBeGreaterThan(overflow.clientHeight + 10);
  // Draw once in the constrained layout so the pre-scroll baseline is exact.
  await dashboard.evaluate((element) => (/** @type {{drawRoutes: () => void}} */ (/** @type {unknown} */ (element))).drawRoutes());
  await expect.poll(async () => pathEndpointError(dashboard)).toBeLessThanOrEqual(2);
  await connectionsList.evaluate((list) => { list.scrollTop = list.scrollHeight; });
  expect(await connectionsList.evaluate((list) => list.scrollTop)).toBeGreaterThan(0);
  await expect.poll(async () => pathEndpointError(dashboard)).toBeLessThanOrEqual(2);
  await connectionsList.evaluate((list) => { list.scrollTop = 0; });
  await expect.poll(async () => pathEndpointError(dashboard)).toBeLessThanOrEqual(2);
});

test("clicking within a connection card selects the connection", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai", "siliconflow"] });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator("connection-dashboard");
  const openAINode = dashboard.locator('[data-connection-node]').filter({ hasText: "Default OpenAI" });
  const siliconFlowNode = dashboard.locator('[data-connection-node]').filter({ hasText: "Default SiliconFlow" });
  await expect(openAINode).toHaveClass(/selected/);
  await expect(siliconFlowNode).not.toHaveClass(/selected/);

  // Click on the <small> element inside the card, outside of button.cw-name
  await siliconFlowNode.locator("small").first().click();
  await expect(siliconFlowNode).toHaveClass(/selected/);
  await expect(openAINode).not.toHaveClass(/selected/);
  await expect(dashboard.locator("[data-details]")).toContainText("Default SiliconFlow");

  // Click on the status badge inside the openAI card
  await openAINode.locator(".cw-connected").click();
  await expect(openAINode).toHaveClass(/selected/);
  await expect(siliconFlowNode).not.toHaveClass(/selected/);
  await expect(dashboard.locator("[data-details]")).toContainText("Default OpenAI");
});

test("the connection dashboard shows only its current sections and each model's default state", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai"] });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await expect(dashboard).toHaveAttribute("aria-busy", "false");
  for (const [name, removed] of [
    ["usage overview heading", page.getByRole("heading", { name: "Usage overview", exact: true })],
    ["dashboard eyebrow", dashboard.locator(".cw-header .eyebrow")],
    ["public resource link", page.locator(".public-resource-link")],
    ["selection footer", dashboard.locator(".cw-detail-footer")],
  ]) await expect(removed, name).toHaveCount(0);
  await expect(page.locator("settings-overlay")).toBeHidden();
  await expect(page.locator("mpr-footer").getByRole("link", { name: "Resources", exact: true })).toHaveAttribute("href", resourcesPath);
  await expect(dashboard.locator(".cw-header .cw-search svg")).toBeVisible();
  await expect(dashboard.locator("[data-details] > header").getByRole("button")).toHaveText(["Edit connection", "Detach from Default", "Tenant details and API access"]);
  for (const [model, state] of [
    ["gpt-6.2-sol", "Current text default for Default."],
    ["gpt-6-sol", "Preview. Use as default to route Default’s text requests here."],
  ]) {
    await dashboard.locator(`[data-model="${model}"]`).click();
    await expect(dashboard.locator("[data-default-form]"), model).toContainText(state);
  }
});

test("connection dashboard controls stay in order inside each width", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
  const spareID = fixtureConnectionID(profile, "deepseek");
  await installConnectionInventoryRoute(page, () => [profile], (body) => ({
    ...body,
    connections: [...body.connections, { ...body.connections[0], id: spareID, name: "Spare DeepSeek", provider: "deepseek", tenant_ids: [] }],
  }));
  await page.setViewportSize({ width: 1440, height: 1050 });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
  await expect(dashboard.locator("[data-default-form]")).toBeVisible();
  const controls = {
    toolbar: [".cw-header .cw-search input", '.cw-header [data-action="copy-mcp"]'],
    "selection actions": ['[data-details] > header [data-action="edit-connection"]', '[data-details] > header [data-action="detach"]', '[data-details] > header [data-action="tenant-details"]'],
    "creation actions": ['[data-action="create-tenant"]', '[data-action="create-connection"]'],
    "task filter": ["[data-task-filter]"],
    "spare connection": [`[data-connection-node="${spareID}"]`],
    "spare connect": [`[data-connection-node="${spareID}"] [data-connect]`],
  };
  for (const width of [1440, 899, 803, 390, 320]) {
    await page.setViewportSize({ width, height: 1050 });
    const snapshot = await controlLayoutSnapshot(page, controls);
    expect(snapshot.scrollWidth, `page width at ${width}px`).toBeLessThanOrEqual(width);
    for (const [name, row] of Object.entries(snapshot.rows)) {
      expectControlRow("wrap", `${name} at ${width}px`, row);
      for (const box of row.boxes) {
        expect(box.x, `${name} start at ${width}px`).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width, `${name} end at ${width}px`).toBeLessThanOrEqual(width);
      }
    }
    expectControlRow("row", `toolbar at ${width}px`, snapshot.rows.toolbar);
    const [edit, detach] = snapshot.rows["selection actions"].boxes;
    if (Math.abs(edit.y - detach.y) <= 1) expect(detach.x - edit.x - edit.width, `selection action gap at ${width}px`).toBeLessThanOrEqual(10);
    const [card] = snapshot.rows["spare connection"].boxes;
    const [connect] = snapshot.rows["spare connect"].boxes;
    expect(connect.x, `connect start at ${width}px`).toBeGreaterThanOrEqual(card.x);
    expect(connect.x + connect.width, `connect end at ${width}px`).toBeLessThanOrEqual(card.x + card.width);
  }
});

for (const failure of [
  { name: "is lost", alert: "Unable to complete this change. Try again.", fail: (route) => route.abort("failed") },
  { name: "is unavailable", alert: "The change failed (503).", fail: (route) => route.fulfill({ status: 503, json: { error: { code: "provider_unavailable" } } }) },
]) {
  test(`a connection creation response that ${failure.name} keeps the dialog and retries with the same idempotency key`, async ({ page }) => {
    const profile = managementProfile();
    const openai = profile.providers.find((provider) => provider.id === "openai");
    await installAssetRoutes(page);
    await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
    const keys = [];
    await page.route(`${baseURL}/api/management/connections`, async (route) => {
      if (route.request().method() !== "POST") {
        await route.fallback();
        return;
      }
      keys.push(route.request().headers()["idempotency-key"]);
      if (keys.length === 1) {
        await failure.fail(route);
        return;
      }
      await route.fulfill({ status: 201, json: {
        id: fixtureConnectionID(profile, "openai-spare"), name: "Production", provider: "openai", version: 1, tenant_ids: [],
        fields: openai.fields, created_at: profile.tenant.created_at, updated_at: profile.tenant.updated_at,
      } });
    });
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator("connection-dashboard");
    await dashboard.getByRole("button", { name: "Create connection", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "Create connection" });
    await dialog.getByRole("textbox", { name: "Connection name" }).fill("Production");
    await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("openai");
    await dialog.getByLabel("OpenAI API key", { exact: true }).fill("sk-production");
    await dialog.getByRole("checkbox", { name: "Connect to Default" }).uncheck();
    await dialog.getByRole("button", { name: "Create connection", exact: true }).click();
    await expect(dialog.getByRole("alert")).toContainText(failure.alert);
    await expect(dialog.getByRole("textbox", { name: "Connection name" })).toHaveValue("Production");
    await expect(dialog.getByRole("combobox", { name: "Provider", exact: true })).toHaveValue("openai");
    await expect(dialog.getByLabel("OpenAI API key", { exact: true })).toHaveValue("sk-production");
    await dialog.getByRole("button", { name: "Create connection", exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(dashboard.getByRole("status")).toHaveText("Connection created. Use Connect to attach it to this tenant.");
    expect(keys).toHaveLength(2);
    expect(keys[0]).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
    expect(keys[1]).toBe(keys[0]);
  });
}

test("dashboard search filters tenants, connections, and models without regard to case", async ({ page }) => {
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const search = dashboard.getByRole("searchbox", { name: "Search dashboard" });
  const openAIModels = publicCapabilities.offerings.filter((offering) => offering.provider === "openai").length;
  for (const [query, visible] of [
    ["", { tenants: 2, connections: 6, models: openAIModels }],
    ["research", { tenants: 1, connections: 3, models: 0 }],
    ["DEEPSEEK", { tenants: 0, connections: 2, models: 0 }],
    ["gpt-6.2-sol", { tenants: 0, connections: 0, models: 1 }],
    ["no matching connection", { tenants: 0, connections: 0, models: 0 }],
    ["", { tenants: 2, connections: 6, models: openAIModels }],
  ]) {
    await search.fill(query);
    await expect(dashboard.locator("[data-tenant]"), `tenants for "${query}"`).toHaveCount(visible.tenants);
    await expect(dashboard.locator("[data-connection-node]"), `connections for "${query}"`).toHaveCount(visible.connections);
    await expect(dashboard.locator("[data-model]"), `models for "${query}"`).toHaveCount(visible.models);
  }
});

for (const save of [
  { action: "Save provider prompt", path: `${managementDefaultTenantPath}/provider-profiles/openai`, saved: "Provider prompt saved for this tenant.", body: { system_prompt: "Keep the provider draft." } },
  { action: "Use as default", path: `${managementDefaultTenantPath}/defaults`, saved: "Default saved.", body: { provider: "openai", model: "gpt-6.2-sol", system_prompt: "Keep answers concise." } },
]) {
  test(`model prompts open from the keyboard and keep both drafts when "${save.action}" fails`, async ({ page }) => {
    const profile = managementProfile();
    await installAssetRoutes(page);
    await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
    await page.route(`${baseURL}${managementDefaultTenantPath}/provider-profiles/openai`, async (route) => {
      profile.providers.find((provider) => provider.id === "openai").system_prompt = route.request().postDataJSON().system_prompt;
      await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
    });
    const bodies = [];
    await page.route(`${baseURL}${save.path}`, async (route) => {
      bodies.push(route.request().postDataJSON());
      if (bodies.length === 1) {
        await route.fulfill({ status: httpInternalServerError, json: { error: { code: "managed_tenant_store_persist_failed" } } });
        return;
      }
      await route.fallback();
    });
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator("connection-dashboard");
    await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
    const prompts = [
      { summary: "Tenant system prompt", key: "Enter", draft: "Keep answers concise." },
      { summary: "Provider system prompt for Default", key: "Space", draft: "Keep the provider draft." },
    ];
    for (const prompt of prompts) {
      const field = dashboard.getByRole("textbox", { name: prompt.summary, exact: true });
      await expect(field, `${prompt.summary} starts collapsed`).toBeHidden();
      await dashboard.locator("summary").filter({ hasText: prompt.summary }).focus();
      await page.keyboard.press(prompt.key);
      await expect(field).toBeVisible();
      await field.fill(prompt.draft);
    }
    await dashboard.getByRole("button", { name: save.action, exact: true }).click();
    await expect(dashboard.getByRole("alert")).toContainText("The change failed (500).");
    for (const prompt of prompts) await expect(dashboard.getByRole("textbox", { name: prompt.summary, exact: true })).toHaveValue(prompt.draft);
    await dashboard.getByRole("button", { name: save.action, exact: true }).click();
    await expect(dashboard.getByRole("status")).toHaveText(save.saved);
    expect(bodies).toHaveLength(2);
    for (const body of bodies) expect(body).toMatchObject(save.body);
  });
}

for (const change of [
  { name: "selecting another model", outcome: "saved", select: async (dashboard) => dashboard.locator('[data-model="gpt-6-sol"]').click() },
  { name: "selecting the connection", outcome: "saved", select: async (dashboard) => dashboard.getByRole("button", { name: "Default OpenAI", exact: true }).click() },
  { name: "selecting another tenant", outcome: "saved", select: async (dashboard) => {
    await dashboard.locator('[data-tenant="tenant_2"]').click();
    await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Research");
    await dashboard.locator('[data-tenant="tenant_1"]').click();
  } },
  { name: "toggling all-tenant usage", outcome: "drafts", select: async (dashboard, page) => {
    const scope = page.getByRole("button", { name: "All tenants", exact: true });
    for (const pressed of ["true", "false"]) {
      await scope.click();
      await expect(scope).toHaveAttribute("aria-pressed", pressed);
    }
  } },
]) {
  test(`${change.name} keeps the tenant and connection and ${change.outcome === "saved" ? "collapses model prompts to their saved values" : "keeps the model prompt drafts"}`, async ({ page }) => {
    await installAssetRoutes(page);
    await installMultiTenantRoutes(page);
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator("connection-dashboard");
    const model = dashboard.locator('[data-model="gpt-6.2-sol"]');
    const prompts = [
      { summary: "Tenant system prompt", saved: "", draft: "Unsaved tenant draft" },
      { summary: "Provider system prompt for Default", saved: "Use concise answers.", draft: "Unsaved provider draft" },
    ];
    await model.click();
    for (const prompt of prompts) {
      await dashboard.locator("summary").filter({ hasText: prompt.summary }).click();
      await dashboard.getByRole("textbox", { name: prompt.summary, exact: true }).fill(prompt.draft);
    }
    await change.select(dashboard, page);
    await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
    await expect(dashboard.locator("[data-connection-node].selected")).toContainText("Default OpenAI");
    if (change.outcome === "saved") {
      await model.click();
      for (const prompt of prompts) {
        await expect(dashboard.getByRole("textbox", { name: prompt.summary, exact: true }), `${prompt.summary} collapses`).toBeHidden();
        await dashboard.locator("summary").filter({ hasText: prompt.summary }).click();
      }
    }
    for (const prompt of prompts) await expect(dashboard.getByRole("textbox", { name: prompt.summary, exact: true })).toHaveValue(prompt[change.outcome === "saved" ? "saved" : "draft"]);
  });
}

for (const detach of [
  { connection: "Default OpenAI", provider: "openai", clearsDefaults: true },
  { connection: "Default DeepSeek", provider: "deepseek", clearsDefaults: false },
]) {
  test(`detaching ${detach.connection} confirms whether the tenant default routes are cleared`, async ({ page }) => {
    const profile = managementProfile();
    await installAssetRoutes(page);
    await installManagementRoutes(page, { profile, savedProviderIDs: ["openai", "deepseek"] });
    const requests = [];
    await page.route((url) => url.pathname === `${managementDefaultTenantPath}/connections/${detach.provider}`, async (route) => {
      requests.push({ method: route.request().method(), clearDefaults: new URL(route.request().url()).searchParams.get("clear_defaults") });
      clearFixtureProviderConnection(profile.providers.find((provider) => provider.id === detach.provider));
      reconcileManagementProfileRoutingDefaults(profile);
      await route.fulfill({ status: 204, body: "" });
    });
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator("connection-dashboard");
    await dashboard.getByRole("button", { name: detach.connection, exact: true }).click();
    await dashboard.getByRole("button", { name: "Detach from Default", exact: true }).click();
    const confirmation = page.getByRole("dialog", { name: "Detach connection", exact: true });
    await expect(confirmation).toContainText(`Detach ${detach.connection} from Default?`);
    await expect(confirmation).toContainText("Other tenants keep their assignments.");
    if (detach.clearsDefaults) await expect(confirmation).toContainText("Its saved default routes will be cleared.");
    else await expect(confirmation).not.toContainText("default routes");
    await confirmation.getByRole("button", { name: "Confirm", exact: true }).click();
    await expect(confirmation).toBeHidden();
    await expect(dashboard.getByRole("status")).toHaveText("Connection detached.");
    expect(requests).toEqual([{ method: "DELETE", clearDefaults: String(detach.clearsDefaults) }]);
  });
}

test("a connection whose attachment fails after creation stays unassigned until Connect attaches it without another creation", async ({ page }) => {
  const profile = managementProfile();
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
  const deepseek = profile.providers.find((provider) => provider.id === "deepseek");
  const created = {
    id: fixtureConnectionID(profile, "deepseek"), name: "New connection", provider: "deepseek", version: 1, tenant_ids: [],
    fields: deepseek.fields.map((field) => ({ ...field, configured: true, masked_value: "sk-...new" })),
    created_at: profile.tenant.created_at, updated_at: profile.tenant.updated_at,
  };
  let stored = false;
  await installConnectionInventoryRoute(page, () => [profile], (body) => ({
    ...body,
    connections: [...body.connections.filter((connection) => connection.id !== created.id), ...(stored ? [created] : [])],
  }));
  const writes = { creations: 0, attachments: 0 };
  await page.route(`${baseURL}/api/management/connections`, async (route) => {
    if (route.request().method() !== "POST") {
      await route.fallback();
      return;
    }
    writes.creations += 1;
    stored = true;
    await route.fulfill({ status: 201, json: created });
  });
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections/deepseek`, async (route) => {
    writes.attachments += 1;
    if (writes.attachments === 1) {
      await route.fulfill({ status: 503, json: { error: { code: "assignment_unavailable" } } });
      return;
    }
    applyFixtureProviderConnection(deepseek, { api_key: "sk-new" }, "sk-...new");
    created.tenant_ids = [profile.tenant.id];
    await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
  });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", { name: "Create connection", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Create connection" });
  await dialog.getByRole("textbox", { name: "Connection name" }).fill("New connection");
  await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("deepseek");
  await dialog.getByLabel("DeepSeek API key", { exact: true }).fill("sk-new");
  await dialog.getByRole("button", { name: "Create connection", exact: true }).click();
  await expect(dialog).toBeHidden();
  const alert = dashboard.getByRole("alert");
  await expect(alert).toContainText("Connection created. Use Connect to attach it to this tenant.");
  await expect(alert).toContainText("The change failed (503).");
  const card = dashboard.locator(`[data-connection-node="${created.id}"]`);
  await expect(card).toContainText("Unassigned");
  await card.getByRole("button", { name: "Connect", exact: true }).click();
  await expect(card).toContainText("Connected");
  await expect(card).toContainText("Used by 1 tenant");
  expect(writes).toEqual({ creations: 1, attachments: 2 });
});

test("Higgs evaluation follows tenant grants on a shared Dictator connection", async ({ page }) => {
  const owner = managementTenantProfile("tenant_1", "Default");
  const reader = managementTenantProfile("tenant_2", "Reader");
  const full = await catalogMediaProviderProfile("dictator");
  const restricted = {
    ...full, capabilities: full.capabilities.filter(id => id !== "voice_extraction"),
    speech_models: ["pocket-tts"], speech_default_model: "pocket-tts",
  };
  owner.providers.push(full);
  reader.providers.push(restricted);
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page, {profiles: [owner, reader]});
  await installConnectionInventoryRoute(page, () => [owner, reader], body => ({
    ...body, connections: body.connections
      .filter(connection => connection.provider !== "dictator" || connection.tenant_ids.includes(owner.tenant.id))
      .map(connection => connection.provider === "dictator"
        ? {...connection, tenant_ids: [owner.tenant.id, reader.tenant.id]} : connection),
  }));
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const connection = dashboard.getByRole("button", {name: "Default Dictator", exact: true});
  const higgs = dashboard.locator('[data-model="higgs-tts-3"]');
  const pocket = dashboard.locator('[data-model="pocket-tts"]');
  const extraction = dashboard.locator('[data-task="voice_extraction"]');
  const save = dashboard.getByRole("button", {name: "Use as default", exact: true});
  await connection.click();
  await higgs.click();
  await expect(save).toBeVisible();
  await expect(extraction).toBeVisible();
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await connection.click();
  await expect(pocket).toBeVisible();
  await expect(higgs).toHaveCount(0);
  await expect(extraction).toHaveCount(0);
  await dashboard.locator('[data-model="whisper-base"]').click();
  await expect(dashboard.locator("[data-media-details]")).toContainText("Transcription");
  await expect(dashboard.locator("[data-media-details]")).not.toContainText("Voice extraction");
  await dashboard.locator('[data-tenant="tenant_1"]').click();
  await connection.click();
  await higgs.click();
  await expect(save).toBeVisible();
  owner.providers.splice(owner.providers.indexOf(full), 1, {...restricted, speech_default_model: undefined});
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(higgs).toHaveCount(0);
  await expect(extraction).toHaveCount(0);
  await expect(save).toHaveCount(0);
  await expect(dashboard.locator("[data-media-details]")).toHaveCount(0);
  await expect(dashboard.locator("[data-route]")).not.toContainText("higgs-tts-3");
  await pocket.click();
  await expect(save).toBeVisible();
  owner.providers.splice(owner.providers.length-1, 1, full);
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(higgs).toBeVisible();
  await expect(extraction).toBeVisible();
});

for (const scenario of [
  {
    provider: "dictator", connection: "Default Dictator", credentialControls: 3,
    resources: ["Voices"], services: [],
    selections: [
      { task: "transcription", capability: "audio_transcription", model: "whisper-base", state: /preview/, details: ["Transcription", "Voice extraction"], absent: ["Speech synthesis"], saves: true },
      { task: "voice_extraction", capability: "voice_extraction", model: "whisper-base", state: /selected/, details: ["Voice extraction"], absent: ["Speech synthesis"], saves: false },
      { task: "speech_generation", capability: "speech_generation", model: "higgs-tts-3", state: /preview/, details: ["Speech synthesis"], absent: ["Voice extraction"], saves: true },
    ],
    defaults: { provider: "openai", model: "gpt-6.2-sol", transcription_provider: "dictator", transcription_model: "whisper-base", speech_provider: "dictator", speech_model: "higgs-tts-3" },
  },
  {
    provider: "elevenlabs", connection: "Default ElevenLabs", credentialControls: 1,
    resources: ["Voices", "Provider information", "Quotas"], services: ["Transcript alignment", "Pronunciation dictionary"],
    selections: [
      { task: "speech_conversion", capability: "speech_conversion", model: "eleven_multilingual_sts_v2", state: /preview/, details: ["Voice conversion"], absent: ["Speech synthesis"], saves: false },
      { task: "speech_generation", capability: "speech_generation", model: "eleven_flash_v2_5", state: /preview/, details: ["Speech synthesis"], absent: ["Voice conversion"], saves: true },
    ],
    defaults: { provider: "openai", model: "gpt-6.2-sol", transcription_provider: "openai", transcription_model: "gpt-transcribe", speech_provider: "elevenlabs", speech_model: "eleven_flash_v2_5" },
  },
  {
    provider: "fal", connection: "Default FAL", credentialControls: 1, resources: [], services: [],
    selections: [
      { task: "image_generation", capability: "image_generation", model: "reve-2.1", state: /preview/, details: ["Image generation"], absent: ["Speech synthesis"], saves: false },
    ],
    defaults: { provider: "openai", model: "gpt-6.2-sol", speech_provider: "", speech_model: "" },
  },
  {
    provider: "heygen", connection: "Default HeyGen", credentialControls: 1,
    resources: ["Account"], services: ["Avatar creation", "Avatar video generation", "Video lip sync", "Video translation"],
    selections: [], emptyModels: "This connection provides account resources.",
    defaults: { provider: "openai", model: "gpt-6.2-sol", speech_provider: "", speech_model: "" },
  },
]) {
  test(`${scenario.connection} shows its credentials, resources, tasks, model details, and default actions`, async ({ page }) => {
    const profile = managementProfile();
    profile.providers.push(await catalogMediaProviderProfile(scenario.provider));
    await installAssetRoutes(page);
    await installManagementRoutes(page, { profile });
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator("connection-dashboard");
    await dashboard.getByRole("button", { name: "Create connection", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "Create connection" });
    await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption(scenario.provider);
    await expect(dialog.locator("[data-credential-fields]").locator("input, select")).toHaveCount(scenario.credentialControls);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();

    await dashboard.getByRole("button", { name: scenario.connection, exact: true }).click();
    await expect(dashboard.locator("[data-route]")).toContainText(scenario.connection);
    await expect(dashboard.locator('[data-task][aria-pressed="true"]')).toHaveCount(0);
    await expect(dashboard.locator("[data-provider-profile]")).toHaveCount(0);
    for (const [selector, labels] of [["[data-provider-resources]", scenario.resources], ["[data-provider-services]", scenario.services]]) {
      if (labels.length) await expect(dashboard.locator(selector).locator("li"), selector).toHaveText(labels);
      else await expect(dashboard.locator(selector), selector).toHaveCount(0);
    }
    if (scenario.emptyModels) {
      await expect(dashboard.locator("[data-model]")).toHaveCount(0);
      await expect(dashboard.locator("[data-map]")).toContainText(scenario.emptyModels);
    }
    for (const selection of scenario.selections) {
      await selectModelTask(dashboard, selection.task);
      const catalogModels = publicCapabilities.offerings
        .filter((offering) => offering.provider === scenario.provider && offering.capabilities.includes(selection.capability))
        .map((offering) => offering.model).sort();
      expect(await dashboard.locator("[data-model]").evaluateAll((cards) => cards.map((card) => card.getAttribute("data-model")).sort()), selection.task).toEqual(catalogModels);
      const model = dashboard.locator(`[data-model="${selection.model}"]`);
      await model.click();
      await expect(model).toHaveClass(selection.state);
      const details = dashboard.locator("[data-media-details]");
      for (const label of selection.details) await expect(details, selection.model).toContainText(label);
      for (const label of selection.absent) await expect(details, selection.model).not.toContainText(label);
      if (selection.saves) {
        await dashboard.getByRole("button", { name: "Use as default", exact: true }).click();
        await expect(model).toHaveClass(/selected/);
        await expect(model).toContainText(selection.task === "transcription" ? "★ Transcription default" : "★ Speech default");
      } else {
        await expect(dashboard.locator("[data-default-form]"), selection.model).toHaveCount(0);
      }
    }
    expect(profile.tenant.defaults).toMatchObject(scenario.defaults);
  });
}

for (const pending of [
  { name: "the tenant profile loads", method: "GET", path: managementDefaultTenantPath, start: async () => {} },
  { name: "a default saves", method: "PUT", path: `${managementDefaultTenantPath}/defaults`, start: async (dashboard) => {
    await expect(dashboard).toHaveAttribute("aria-busy", "false");
    await dashboard.locator('[data-model="gpt-6-sol"]').click();
    await dashboard.getByRole("button", { name: "Use as default", exact: true }).click();
  } },
]) {
  test(`connection selection stays disabled while ${pending.name}`, async ({ page }) => {
    await installAssetRoutes(page);
    await installManagementRoutes(page, { savedProviderIDs: ["openai", "deepseek"] });
    const held = Promise.withResolvers();
    const release = Promise.withResolvers();
    await page.route(`${baseURL}${pending.path}`, async (route) => {
      if (route.request().method() !== pending.method) {
        await route.fallback();
        return;
      }
      held.resolve(undefined);
      await release.promise;
      await route.fallback();
    });
    await page.goto(baseURL + applicationPath);
    const dashboard = page.locator("connection-dashboard");
    const connections = dashboard.locator("button[data-connection]");
    await pending.start(dashboard);
    await held.promise;
    try {
      await expect(dashboard).toHaveAttribute("aria-busy", "true");
      await expect(connections).toHaveCount(2);
      await expect(dashboard.locator("button[data-connection]:enabled")).toHaveCount(0);
    } finally {
      release.resolve(undefined);
    }
    await expect(dashboard).toHaveAttribute("aria-busy", "false");
    await expect(dashboard.locator("button[data-connection]:disabled")).toHaveCount(0);
    await expect(connections).toHaveCount(2);
  });
}

test("usage intervals stay selected and auto-refresh on desktop and mobile", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-07-21T12:00:00Z") });
  const requestedIntervals = [];
  page.on("request", (request) => {
    const requestURL = new URL(request.url());
    if (/\/usage$/.test(requestURL.pathname)) {
      requestedIntervals.push(requestURL.searchParams.get("interval"));
    }
  });
  await installAssetRoutes(page);
  await installManagementRoutes(page);

  await page.goto(`${baseURL}${applicationPath}`);

  const intervalGroup = page.getByRole("group", { name: "Usage interval" });
  const intervalButtons = intervalGroup.getByRole("button");
  await expect(intervalButtons).toHaveCount(usageIntervals.length);
  const reportTitle = page.getByRole("heading", { name: "Usage · Default", exact: true });
  await expect(reportTitle).toBeVisible();
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toHaveCount(0);
  await expect(intervalButtons).toHaveText(usageIntervals.map((interval) => interval.label));
  const activeIntervalButton = intervalGroup.getByRole("button", { name: "30 days" });
  await expect(activeIntervalButton).toHaveAttribute("aria-pressed", "true");
  const activeIntervalStyle = async () =>
    activeIntervalButton.evaluate((button) => {
      const style = getComputedStyle(button);
      return {
        backgroundColor: style.backgroundColor,
        borderColor: style.borderColor,
        color: style.color,
      };
    });
  const expectedActiveIntervalStyle = {
    backgroundColor: "rgba(93, 147, 255, 0.14)",
    borderColor: "rgb(93, 147, 255)",
    color: "rgb(93, 147, 255)",
  };
  expect(await activeIntervalStyle()).toEqual(expectedActiveIntervalStyle);
  await activeIntervalButton.hover();
  expect(await activeIntervalStyle()).toEqual(expectedActiveIntervalStyle);
  expect(new Set(requestedIntervals)).toEqual(new Set(["30d"]));

  for (const interval of usageIntervals) {
    await intervalGroup.getByRole("button", { name: interval.label, exact: true }).click();
    await expect(intervalGroup.getByRole("button", { name: interval.label, exact: true })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText(
      interval.requests.toLocaleString("en-US"),
    );
    await expect(page.locator("usage-card").filter({ hasText: "Tokens" }).locator("strong")).toHaveText(
      interval.totalTokens.toLocaleString("en-US"),
    );
    await expect(page.locator("usage-card").filter({ hasText: "Providers" }).locator("strong")).toHaveText(
      String(interval.providerCount),
    );
    await expect(page.locator("usage-chart-panel").first().locator("polyline")).toHaveAttribute("points", /,/);
    await expect(page.locator("usage-breakdown").first()).toContainText(
      interval.id === "30d" ? "openai" : `provider-${interval.id}`,
    );
    await expect(page.locator("usage-breakdown").nth(1)).toContainText(
      interval.id === "30d" ? "gpt-4.1" : `model-${interval.id}`,
    );
    await expect(page.getByRole("button", { name: /failed request/ })).toHaveCount(interval.id === "30d" ? 1 : 0);
  }

  const selectedInterval = usageIntervals.at(-1);
  if (!selectedInterval) {
    throw new Error("usage_interval_fixture_missing");
  }
  const requestCountBeforeAutoRefresh = requestedIntervals.length;
  await page.clock.fastForward(30_001);
  await expect.poll(() => requestedIntervals.length).toBe(requestCountBeforeAutoRefresh + 1);
  expect(requestedIntervals.at(-1)).toBe(selectedInterval.id);
  await expect(intervalGroup.getByRole("button", { name: selectedInterval.label, exact: true })).toHaveAttribute(
    "aria-pressed",
    "true",
  );

  await page.setViewportSize({ width: 390, height: 780 });
  await expect(intervalGroup).toBeVisible();
  await expect(reportTitle).toBeVisible();
  const intervalGroupBox = await intervalGroup.boundingBox();
  if (!intervalGroupBox) {
    throw new Error("usage_interval_group_missing");
  }
  expect(intervalGroupBox.x).toBeGreaterThanOrEqual(0);
  expect(intervalGroupBox.x + intervalGroupBox.width).toBeLessThanOrEqual(390);
  for (const intervalButton of await intervalButtons.all()) {
    await intervalButton.focus();
    await expect(intervalButton).toBeFocused();
  }
});

test("provider and model cards switch presentation independently without fetching", async ({ page }) => {
  let usageRequestCount = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.match(/^\/api\/management\/(?:usage|tenants\/[^/]+\/usage)$/u)) {
      usageRequestCount += 1;
    }
  });
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);

  const providerBreakdown = page.locator("usage-breakdown").first();
  const modelBreakdown = page.locator("usage-breakdown").nth(1);
  await expect(providerBreakdown.getByRole("heading", { name: "Provider usage", exact: true })).toHaveCount(1);
  await expect(modelBreakdown.getByRole("heading", { name: "Model usage", exact: true })).toHaveCount(1);
  await expect(providerBreakdown.locator("header .eyebrow")).toHaveCount(0);
  await expect(modelBreakdown.locator("header .eyebrow")).toHaveCount(0);
  const providerToggle = providerBreakdown.getByRole("button");
  const modelToggle = modelBreakdown.getByRole("button");
  await expect(providerToggle).toHaveAccessibleName("Show donut chart");
  await expect(modelToggle).toHaveAccessibleName("Show donut chart");
  await expect(providerToggle).toHaveAttribute("title", "Show donut chart");
  await expect(modelToggle).toHaveAttribute("title", "Show donut chart");
  await expect(providerToggle).toHaveText("");
  await expect(modelToggle).toHaveText("");
  await expect(providerToggle.locator('[data-chart-icon="donut"]')).toBeVisible();
  await expect(modelToggle.locator('[data-chart-icon="donut"]')).toBeVisible();
  await expect(page.locator("usage-breakdown usage-row-list:visible")).toHaveCount(2);
  await expect(page.locator("usage-breakdown usage-donut:visible")).toHaveCount(0);
  const requestsBeforeModeChange = usageRequestCount;

  await providerToggle.focus();
  await providerToggle.press("Enter");
  await expect(providerToggle).toBeFocused();
  await expect(providerToggle).toHaveAccessibleName("Show bar graph");
  await expect(providerToggle.locator('[data-chart-icon="bar"]')).toBeVisible();
  await expect(modelToggle).toHaveAccessibleName("Show donut chart");
  await expect(providerBreakdown.locator("usage-row-list")).toBeHidden();
  await expect(providerBreakdown.locator("usage-donut")).toBeVisible();
  await expect(modelBreakdown.locator("usage-row-list")).toBeVisible();
  await expect(modelBreakdown.locator("usage-donut")).toBeHidden();
  expect(usageRequestCount).toBe(requestsBeforeModeChange);

  await modelToggle.click();
  await expect(modelToggle).toHaveAccessibleName("Show bar graph");
  await expect(page.locator("usage-breakdown usage-row-list:visible")).toHaveCount(0);
  await expect(page.locator("usage-breakdown usage-donut:visible")).toHaveCount(2);
  expect(usageRequestCount).toBe(requestsBeforeModeChange);

  const providerLegend = page.getByRole("list", { name: "Provider request shares" });
  expect((await providerLegend.getByRole("listitem").allTextContents()).map((value) => value.replace(/\s/gu, ""))).toEqual([
    "openai24requests·65%",
    "deepseek13requests·35%",
  ]);
  const modelLegend = page.getByRole("list", { name: "Model request shares" });
  expect((await modelLegend.getByRole("listitem").allTextContents()).map((value) => value.replace(/\s/gu, ""))).toEqual([
    "openai / gpt-4.121requests·57%",
    "deepseek / deepseek-chat13requests·35%",
    "openai / gpt-4o-mini-transcribe3requests·8%",
  ].map((value) => value.replace(/\s/gu, "")));
  const modelShares = await modelLegend.getByRole("listitem").locator("span:last-child").allTextContents();
  expect(modelShares.reduce((sum, share) => sum + Number.parseInt(share, 10), 0)).toBe(100);
  const modelRequests = await modelLegend.getByRole("listitem").locator("strong").allTextContents();
  expect(modelRequests.reduce((sum, requests) => sum + Number.parseInt(requests, 10), 0)).toBe(37);
  await expect(page.getByText("Other", { exact: true })).toHaveCount(0);

  await page.getByRole("group", { name: "Usage interval" }).getByRole("button", { name: "7 days" }).click();
  await expect(providerToggle).toHaveAccessibleName("Show bar graph");
  await expect(modelToggle).toHaveAccessibleName("Show bar graph");
  expect((await providerLegend.getByRole("listitem").innerText()).replace(/\s/gu, "")).toBe("provider-7d7requests·100%");
  await expect(providerToggle).toHaveAccessibleName("Show bar graph");
  await expect(modelToggle).toHaveAccessibleName("Show bar graph");
  await page.locator('connection-dashboard [data-tenant="tenant_2"]').click();
  await expect(page.getByRole("heading", { name: "Usage · Research", exact: true })).toBeVisible();
  await expect(providerToggle).toHaveAccessibleName("Show bar graph");
  await expect(modelToggle).toHaveAccessibleName("Show bar graph");

  await page.setViewportSize({ width: 390, height: 800 });
  const application = page.locator("llm-proxy-management-application");
  const viewportGeometry = await application.evaluate((element) => ({
    scrollWidth: element.scrollWidth,
    clientWidth: element.clientWidth,
  }));
  expect(viewportGeometry.scrollWidth).toBeLessThanOrEqual(viewportGeometry.clientWidth);
  await expect(providerToggle).toBeVisible();
  await expect(modelToggle).toBeVisible();

  await page.reload();
  await expect(providerToggle).toHaveAccessibleName("Show donut chart");
  await expect(modelToggle).toHaveAccessibleName("Show donut chart");
  await modelToggle.click();
  await expect(providerToggle).toHaveAccessibleName("Show donut chart");
  await expect(modelToggle).toHaveAccessibleName("Show bar graph");

  const resetViews = await application.evaluate((applicationElement) => {
    const alpineRuntime = /** @type {typeof globalThis & { Alpine?: { $data: (element: Element) => any } }} */ (globalThis);
    const applicationState = alpineRuntime.Alpine?.$data(applicationElement);
    if (!applicationState) {
      throw new Error("usage_breakdown_state_missing");
    }
    applicationState.clearAuthenticatedState();
    return [applicationState.providerUsageBreakdownView, applicationState.modelUsageBreakdownView];
  });
  expect(resetViews).toEqual(["bar", "bar"]);
});

test("Usage time series expose UTC and metric-specific integer axes", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);

  const requestChart = page.locator("usage-chart-panel").first();
  const tokenChart = page.locator("usage-chart-panel").nth(1);
  await expect(requestChart.locator("svg")).toHaveAttribute("viewBox", "0 0 640 240");
  await expect(tokenChart.locator("svg")).toHaveAttribute("viewBox", "0 0 640 240");
  await expect(requestChart.locator(".usage-axis-title-y")).toHaveText("Requests per day");
  await expect(tokenChart.locator(".usage-axis-title-y")).toHaveText("Tokens per day");
  await expect(requestChart.locator(".usage-axis-title-x")).toHaveText("Time (UTC)");
  await expect(tokenChart.locator(".usage-axis-title-x")).toHaveText("Time (UTC)");
  const tokenChartBounds = await tokenChart.locator("svg").boundingBox();
  const tokenXAxisBounds = await tokenChart.locator(".usage-axis-title-x").boundingBox();
  if (!tokenChartBounds || !tokenXAxisBounds) throw new Error("usage_token_x_axis_bounds_missing");
  expect(tokenXAxisBounds.y + tokenXAxisBounds.height).toBeLessThanOrEqual(tokenChartBounds.y + tokenChartBounds.height);
  await expect(requestChart.locator(".usage-x-tick text")).toHaveText([
    "2026-06-01", "2026-06-08", "2026-06-16", "2026-06-23", "2026-06-30",
  ]);
  await expect(requestChart.locator(".usage-y-tick text").first()).toHaveText("0");
  await expect(tokenChart.locator(".usage-y-tick text").first()).toHaveText("0");
  await expect(requestChart.locator(".usage-chart-point")).toHaveCount(30);
  await expect(tokenChart.locator(".usage-chart-point")).toHaveCount(30);
  const requestPoints = await requestChart.locator("polyline").getAttribute("points");
  const tokenPoints = await tokenChart.locator("polyline").getAttribute("points");
  expect(requestPoints).not.toBe(tokenPoints);
  await expect(requestChart.getByRole("list", { name: /Requests by day/u }).getByRole("listitem")).toHaveCount(30);
  await expect(tokenChart.getByRole("list", { name: /Tokens by day/u }).getByRole("listitem").last()).toContainText(
    "2026-06-30T00:00:00.000Z: 6,345 tokens",
  );

  await page.getByRole("group", { name: "Usage interval" }).getByRole("button", { name: "All time" }).click();
  await expect(requestChart.locator(".usage-axis-title-y")).toHaveText("Requests per day");
  await expect(requestChart.locator(".usage-x-tick text")).toHaveText("2026-06-01");

  await page.getByRole("group", { name: "Usage interval" }).getByRole("button", { name: "1 day" }).click();
  await expect(requestChart.locator(".usage-axis-title-y")).toHaveText("Requests per hour");
  await expect(tokenChart.locator(".usage-axis-title-y")).toHaveText("Tokens per hour");
  await expect(requestChart.locator(".usage-x-tick text")).toHaveText(["00:00", "06:00", "12:00", "17:00", "23:00"]);
  await expect(requestChart.getByRole("list", { name: /Requests by hour/u }).getByRole("listitem")).toHaveCount(24);

  await page.unroute(usageRequestPattern());
  await page.route(usageRequestPattern(), async (route) => {
    const largeUsage = managementUsage("7d", { total_tokens: 1_250_000 });
    for (const bucket of largeUsage.buckets) {
      bucket.data.total_tokens = 0;
    }
    largeUsage.buckets.at(-1).data.total_tokens = 1_250_000;
    await route.fulfill({ status: httpOK, json: largeUsage });
  });
  await page.getByRole("group", { name: "Usage interval" }).getByRole("button", { name: "7 days" }).click();
  const compactTick = tokenChart.locator(".usage-y-tick text").filter({ hasText: "1.5M" });
  await expect(compactTick).toHaveAttribute("aria-label", "1,500,000");
  await expect(tokenChart.getByRole("list", { name: /Tokens by day/u }).getByRole("listitem").last()).toContainText(
    "1,250,000 tokens",
  );
});

test("usage interval loading blocks controls, ignores stale responses, and clears failed selections", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-07-21T12:00:00Z") });
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  await page.unroute(usageRequestPattern());
  /** @type {() => void} */
  let releaseSevenDayResponse = () => {};
  const sevenDayResponseGate = new Promise((resolve) => {
    releaseSevenDayResponse = () => resolve(undefined);
  });
  await page.route(usageRequestPattern(), async (route) => {
    const interval = new URL(route.request().url()).searchParams.get("interval") || "";
    if (interval === "7d") {
      await sevenDayResponseGate;
    }
    await route.fulfill({ status: httpOK, json: managementUsage(interval) });
  });

  const intervalGroup = page.getByRole("group", { name: "Usage interval" });
  const sevenDayButton = intervalGroup.getByRole("button", { name: "7 days" });
  const modelBreakdownToggle = page.locator("usage-breakdown").nth(1).getByRole("button");
  await modelBreakdownToggle.click();
  try {
    await sevenDayButton.click();
    for (const intervalButton of await intervalGroup.getByRole("button").all()) {
      await expect(intervalButton).toBeDisabled();
    }
    await expect(sevenDayButton).toHaveAttribute("aria-pressed", "true");
    await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("0");
    await expect(page.locator("usage-chart-panel").first()).toContainText("No usage recorded");
    await expect(modelBreakdownToggle).toHaveAccessibleName("Show bar graph");
    await page.locator("llm-proxy-management-application").evaluate((applicationElement) => {
      const alpineRuntime = /** @type {typeof globalThis & { Alpine?: { $data: (element: Element) => any } }} */ (globalThis);
      const applicationState = alpineRuntime.Alpine?.$data(applicationElement);
      if (!applicationState) {
        throw new Error("usage_interval_state_missing");
      }
      void applicationState.selectUsageInterval("1d");
    });
    await expect(intervalGroup.getByRole("button", { name: "1 day" })).toHaveAttribute("aria-pressed", "true");
    await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("1");
    await expect(modelBreakdownToggle).toHaveAccessibleName("Show bar graph");
  } finally {
    releaseSevenDayResponse();
  }
  await page.waitForLoadState("networkidle");
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("1");

  await page.unroute(usageRequestPattern());
  await page.route(usageRequestPattern(), async (route) => {
    await route.fulfill({ status: httpInternalServerError, json: { error: "usage_failed" } });
  });
  await page.clock.fastForward(30_001);
  await expect(page.locator("#llm-proxy-header .notice")).toHaveText("Request failed");
  await expect(intervalGroup.getByRole("button", { name: "1 day" })).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("0");
  await expect(page.locator("usage-chart-panel").first()).toContainText("No usage recorded");
  await expect(page.locator("usage-breakdown").first()).toContainText("No usage recorded");
  await expect(page.locator("usage-breakdown").nth(1)).toContainText("No usage recorded");
  await expect(modelBreakdownToggle).toHaveAccessibleName("Show bar graph");
});

test("failed-request details expose 10 of 22 requests as safe, focus-managed metadata on desktop and mobile", async ({ page }) => {
  const usage = managementUsage("30d", {
    requests: 22,
    successful_requests: 12,
    failed_requests: 10,
    text_requests: 20,
    dictation_requests: 2,
  });
  usage.status_codes = [
    { status_code: 200, requests: 12 },
    { status_code: 429, requests: 2 },
    { status_code: 499, requests: 1 },
    { status_code: 502, requests: 7 },
  ];
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await installUsageResponse(page, httpOK, usage);
  await installUsageFailuresResponse(page, managementUsageFailures("30d", 10));

  await page.goto(`${baseURL}${applicationPath}`);
  const scope = page.getByRole("button", { name: "All tenants", exact: true });
  await scope.click();
  await expect(scope).toHaveAttribute("aria-pressed", "true");

  const successRateCard = page.locator("usage-card").filter({ hasText: "Success rate" });
  await expect(successRateCard.locator("strong")).toHaveText("55%");
  const failureAction = successRateCard.getByRole("button", { name: "10 failed requests" });
  await expect(failureAction).toBeVisible();
  await failureAction.click();

  const dialog = page.getByRole("dialog", { name: "Failed request details" });
  const closeButton = dialog.getByRole("button", { name: "Close failed request details" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toHaveAttribute("aria-modal", "true");
  await expect(dialog).toHaveAttribute("aria-busy", "false");
  await expect(closeButton).toBeFocused();
  await expect(dialog.getByRole("heading", { name: "Status breakdown" })).toBeVisible();
  await expect(dialog.locator("usage-failure-status")).toHaveCount(3);
  await expect(dialog.locator("usage-failure-status").nth(0)).toContainText("429");
  await expect(dialog.locator("usage-failure-status").nth(0)).toContainText("Rate limited");
  await expect(dialog.locator("usage-failure-status").nth(0)).toContainText("2");
  await expect(dialog.locator("usage-failure-row")).toHaveCount(10);
  await expect(dialog.locator("usage-failure-row").first()).toContainText("Default · tenant_1");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("V2");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("502 Upstream error");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("Upstream error");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("245 ms");
  await expect(dialog.locator("usage-failure-status").filter({ hasText: "499" })).toContainText("Client closed request");
  await expect(dialog.locator("usage-failure-row").filter({ hasText: "499 Client closed request" })).toContainText("Request timeout");
  await expect(dialog).not.toContainText("raw-provider-body");
  await expect(dialog).not.toContainText("sk-never-render");
  await expect(dialog).not.toContainText("private prompt");
  const browserStorageText = await page.evaluate(() => {
    const storageValues = [];
    for (const storage of [localStorage, sessionStorage]) {
      for (let index = 0; index < storage.length; index += 1) {
        const key = storage.key(index);
        storageValues.push(key || "", key ? storage.getItem(key) || "" : "");
      }
    }
    return storageValues.join("\n");
  });
  expect(browserStorageText).not.toContain("raw-provider-body");
  expect(browserStorageText).not.toContain("sk-never-render");
  expect(browserStorageText).not.toContain("private prompt");

  await closeButton.press("Tab");
  await expect(closeButton).toBeFocused();

  await page.setViewportSize({ width: 390, height: 780 });
  const dialogBox = await dialog.boundingBox();
  if (!dialogBox) {
    throw new Error("usage_failures_dialog_missing");
  }
  expect(dialogBox.x).toBeGreaterThanOrEqual(0);
  expect(dialogBox.y).toBeGreaterThanOrEqual(0);
  expect(dialogBox.x + dialogBox.width).toBeLessThanOrEqual(390);
  expect(dialogBox.y + dialogBox.height).toBeLessThanOrEqual(780);

  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(failureAction).toBeFocused();
});

for (const width of [1280, 390]) {
  for (const surface of ["failures", "rejections", "tenant", "connection"]) {
    test(`close icons stay centered in ${surface} at ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 800 });
      await page.emulateMedia({ reducedMotion: "reduce" });
      const usage = managementUsage("30d", {
        requests: 2, successful_requests: 1, failed_requests: 1, text_requests: 2,
      });
      usage.rejected_requests = 3;
      await installAssetRoutes(page);
      await installManagementRoutes(page);
      await installUsageResponse(page, httpOK, usage);
      await installUsageFailuresResponse(page, managementUsageFailures("30d", 1));
      await installUsageRejectionsResponse(page, managementUsageRejections("30d"));
      await page.goto(`${baseURL}${applicationPath}`);

      let closeButton;
      let panel;
      if (surface === "tenant" || surface === "connection") {
        await page.locator("connection-dashboard").getByRole("button",{name:surface==="tenant"?"Create tenant":"Create connection",exact:true}).click();
        panel = page.getByRole("dialog");
        closeButton = panel.getByRole("button",{name:"Close dialog",exact:true});
      } else {
        const areFailures = surface === "failures";
        const scope = page.getByRole("button", { name: "All tenants", exact: true });
        await scope.click();
        await expect(scope).toHaveAttribute("aria-pressed", "true");
        await page.getByRole("button", {
          name: areFailures ? "1 failed request" : "3 rejected requests", exact: true,
        }).click();
        panel = page.getByRole("dialog", {
          name: areFailures ? "Failed request details" : "Rejected request details",
        });
        await expect(panel.locator("usage-failure-row")).toHaveCount(areFailures ? 1 : 3);
        closeButton = panel.getByRole("button", {
          name: areFailures ? "Close failed request details" : "Close rejected request details",
        });
      }
      await expect(panel).toBeVisible();
      const icon = closeButton.locator("svg");
      await expect(icon).toBeVisible();
      const buttonBox = await closeButton.boundingBox();
      const iconBox = await icon.boundingBox();
      if (!buttonBox || !iconBox) throw new Error("close_control_geometry_missing");
      expect(buttonBox.width).toBe(30);
      expect(buttonBox.height).toBe(30);
      const iconSize = await page.locator("html").evaluate((element) => Number.parseFloat(getComputedStyle(element).fontSize));
      expect(iconBox.width).toBe(iconSize);
      expect(iconBox.height).toBe(iconSize);
      expect(Math.abs(iconBox.x + iconBox.width / 2 - buttonBox.x - buttonBox.width / 2)).toBeLessThanOrEqual(0.5);
      expect(Math.abs(iconBox.y + iconBox.height / 2 - buttonBox.y - buttonBox.height / 2)).toBeLessThanOrEqual(0.5);
      await closeButton.press("Tab");
      await page.keyboard.press("Shift+Tab");
      await closeButton.focus();
      await expect(closeButton).toBeFocused();
      await expect(closeButton).toHaveCSS("outline-style", "solid");
      await closeButton.press("Enter");
      await expect(closeButton).toBeHidden();
      await expect(page.getByRole("dialog")).toBeHidden();
    });
  }
}

test("rejected requests stay visible without entering execution or failure metrics", async ({ page }) => {
  const usage = managementUsage("30d", {
    requests: 2,
    successful_requests: 1,
    failed_requests: 1,
    text_requests: 2,
  });
  usage.rejected_requests = 3;
  usage.status_codes = [
    { status_code: 200, requests: 1 },
    { status_code: 502, requests: 1 },
  ];
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await installUsageResponse(page, httpOK, usage);
  await installUsageRejectionsResponse(page, managementUsageRejections("30d"));

  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Usage · Default", exact: true })).toBeVisible();
  await expect(page.locator("connection-dashboard")).toHaveAttribute("aria-busy", "false");
  const scope = page.getByRole("button", { name: "All tenants", exact: true });
  await scope.click();
  await expect(scope).toHaveAttribute("aria-pressed", "true");

  const requestsCard = page.locator("usage-card").filter({ has: page.getByText("Requests", { exact: true }) });
  await expect(requestsCard.locator("strong")).toHaveText("2");
  const rejectionAction = requestsCard.getByRole("button", { name: "3 rejected requests" });
  await rejectionAction.click();

  const dialog = page.getByRole("dialog", { name: "Rejected request details" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("heading", { name: "Status breakdown" })).toBeHidden();
  await expect(dialog.locator("usage-failure-row")).toHaveCount(3);
  await expect(dialog.locator("usage-failure-row").first()).toContainText("deepseek");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("deepseek-v4-flash");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("409 Conflict");
  await expect(dialog.locator("usage-failure-row").first()).toContainText("Provider not configured");
  await expect(dialog.locator("usage-failure-row").nth(1)).toContainText("Not resolved");

  await dialog.getByRole("button", { name: "Close rejected request details" }).click();
  await expect(dialog).toBeHidden();
  await expect(rejectionAction).toBeFocused();
});

test("failed-request pagination preserves metrics across loading and retryable errors", async ({ page }) => {
  const usage = managementUsage("30d", {
    requests: 40,
    successful_requests: 14,
    failed_requests: 26,
    text_requests: 38,
    dictation_requests: 2,
  });
  usage.status_codes = [
    { status_code: 200, requests: 14 },
    { status_code: 502, requests: 26 },
  ];
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await installUsageResponse(page, httpOK, usage);

  /** @type {() => void} */
  let releaseFirstPage = () => {};
  const firstPageGate = new Promise((resolve) => {
    releaseFirstPage = () => resolve(undefined);
  });
  let failFirstPage = false;
  await page.route(usageFailuresRequestPattern(), async (route) => {
    const requestURL = new URL(route.request().url());
    if (failFirstPage) {
      await route.fulfill({ status: httpInternalServerError, body: "raw-provider-body sk-never-render" });
      return;
    }
    if (!requestURL.searchParams.has("cursor")) {
      await firstPageGate;
      await route.fulfill({ json: managementUsageFailures("30d", 25, "page-2") });
      return;
    }
    expect(requestURL.searchParams.get("cursor")).toBe("page-2");
    await route.fulfill({ json: managementUsageFailures("30d", 1, "", 25) });
  });

  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Usage · Default", exact: true })).toBeVisible();
  await expect(page.locator("connection-dashboard")).toHaveAttribute("aria-busy", "false");
  const scope = page.getByRole("button", { name: "All tenants", exact: true });
  await scope.click();
  await expect(scope).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "26 failed requests" }).click();
  const dialog = page.getByRole("dialog", { name: "Failed request details" });
  await expect(dialog).toHaveAttribute("aria-busy", "true");
  await expect(dialog.getByText("Loading failed requests")).toBeVisible();
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("40");

  releaseFirstPage();
  await expect(dialog.locator("usage-failure-row")).toHaveCount(25);
  const loadMore = dialog.getByRole("button", { name: "Load more" });
  await expect(loadMore).toBeVisible();
  await loadMore.click();
  await expect(dialog.locator("usage-failure-row")).toHaveCount(26);
  await expect(loadMore).toBeHidden();

  await dialog.getByRole("button", { name: "Close failed request details" }).click();
  failFirstPage = true;
  await page.getByRole("button", { name: "26 failed requests" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Unable to load failed requests");
  await page.setViewportSize({ width: 390, height: 800 });
  const retry = dialog.getByRole("button", { name: "Retry" });
  await expect(retry).toBeVisible();
  const errorBox = await dialog.getByRole("alert").locator("p").boundingBox();
  const retryBox = await retry.boundingBox();
  if (!errorBox || !retryBox) throw new Error("usage_retry_geometry_missing");
  expect(retryBox.x).toBeGreaterThanOrEqual(errorBox.x + errorBox.width);
  expect(retryBox.y).toBeLessThan(errorBox.y + errorBox.height);
  expect(retryBox.y + retryBox.height).toBeGreaterThan(errorBox.y);
  await expect(dialog).not.toContainText("raw-provider-body");
  await expect(dialog).not.toContainText("sk-never-render");
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("40");

  failFirstPage = false;
  await retry.click();
  await expect(dialog.locator("usage-failure-row")).toHaveCount(25);
});

test("failed-request responses cannot cross interval or graph tenant boundaries", async ({ page }) => {
  await installAssetRoutes(page);
  const routeState = await installMultiTenantRoutes(page, {
    usageRequests: { tenant_1: 22, tenant_2: 7 },
  });
  /** @type {() => void} */
  let releaseFailureResponse = () => {};
  const failureResponseGate = new Promise((resolve) => {
    releaseFailureResponse = () => resolve(undefined);
  });
  await page.route(usageFailuresRequestPattern(), async (route) => {
    await failureResponseGate;
    await route.fulfill({ json: managementUsageFailures("30d", 10) });
  });

  await page.goto(`${baseURL}${applicationPath}`);
  await page.getByRole("button", { name: "2 failed requests" }).click();
  await expect(page.getByRole("dialog", { name: "Failed request details" })).toHaveAttribute("aria-busy", "true");

  await page.locator("llm-proxy-management-application").evaluate((applicationElement) => {
    const alpineRuntime = /** @type {typeof globalThis & { Alpine?: { $data: (element: Element) => any } }} */ (globalThis);
    const applicationState = alpineRuntime.Alpine?.$data(applicationElement);
    if (!applicationState) {
      throw new Error("usage_failures_state_missing");
    }
    void applicationState.selectUsageInterval("7d");
  });
  await expect(page.getByRole("dialog", { name: "Failed request details" })).toBeHidden();
  await expect(page.getByRole("button", { name: /failed request/ })).toHaveCount(0);

  await page.locator('connection-dashboard [data-tenant="tenant_2"]').click();
  await expect(page.getByRole("heading", { name: "Usage · Research", exact: true })).toBeVisible();
  releaseFailureResponse();
  await expect(page.getByRole("dialog", { name: "Failed request details" })).toBeHidden();
  await expect.poll(() => routeState.requests.some((request) => request.path === "/api/management/tenants/tenant_2/usage")).toBe(true);
});



test("migrated connections without credentials keep their assignment and request configuration", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page,{savedProviderIDs:[]});
  await installConnectionInventoryRoute(page,()=>[managementProfile()],body=>{
    body.connections=body.connections.filter(connection=>connection.provider==="openai");
    for(const field of body.connections[0].fields) {
      if(field.secret){field.configured=false;delete field.masked_value;}
    }
    return body;
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await expect(dashboard.locator('[data-tenant="tenant_1"]')).toContainText("1 connection");
  await expect(dashboard.locator("[data-connection-node]")).toContainText("Connected");
  await expect(dashboard.locator("[data-connection-node]")).toContainText("Credentials needed");
  await expect(dashboard).toContainText("Add credentials to choose models.");
  await expect(dashboard.locator("[data-model]")).toHaveCount(0);
  await dashboard.getByRole("button",{name:"Edit connection",exact:true}).click();
  const field=page.getByRole("dialog").locator('[name="field-api_key"]');
  expect(await field.evaluate(element=>element.required)).toBe(true);
  await expect(field).toHaveValue("");
});

test("connection details expose masked fields and the catalog credential link", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"Default OpenAI",exact:true}).click();
  await expect(dashboard.locator("[data-details]")).toContainText("Used by Default");
  await dashboard.getByRole("button",{name:"Edit connection",exact:true}).click();
  const dialog=page.getByRole("dialog",{name:"Edit connection"});
  await expect(dialog.getByRole("textbox",{name:"Connection name"})).toBeFocused();
  await expect(dialog.getByRole("combobox",{name:"Provider",exact:true})).toBeDisabled();
  const field=dialog.locator('[name="field-api_key"]');
  await expect(field).toHaveAttribute("type","password");
  await expect(field).toHaveValue("");
  await expect(field).toHaveAttribute("placeholder",/sk-/);
  const link=dialog.getByRole("link",{name:/Get OpenAI credentials/});
  await expect(link).toHaveAttribute("href","https://platform.openai.com/api-keys");
  await expect(link).toHaveAttribute("target","_blank");
  await expect(link).toHaveAttribute("rel","noopener noreferrer");
  await expect(dialog).toContainText("Changes affect: Default");
  await page.keyboard.press("Escape");
  await expect(dashboard.getByRole("button",{name:"Edit connection",exact:true})).toBeFocused();
});


test("connection verification requires submission and retains fields after rejection", async ({ page }) => {
  let attempts=0;
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.route(`${baseURL}/api/management/connections`,async route=>{
    if(route.request().method()!=="POST"){await route.fallback();return;}
    attempts++;await route.fulfill({status:422,body:"provider_key_rejected"});
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"Create connection",exact:true}).click();
  const dialog=page.getByRole("dialog",{name:"Create connection"});
  await dialog.getByRole("textbox",{name:"Connection name"}).fill("Rejected connection");
  await dialog.locator('[name="field-api_key"]').fill("sk-rejected");
  await page.keyboard.press("Tab");
  expect(attempts).toBe(0);
  await dialog.getByRole("button",{name:"Create connection",exact:true}).click();
  await expect(dialog.getByRole("alert")).toContainText("The provider rejected these credentials");
  await expect(dialog.locator('[name="field-api_key"]')).toHaveValue("sk-rejected");
  await expect(dialog.getByRole("textbox",{name:"Connection name"})).toHaveValue("Rejected connection");
  await expect(dialog.getByRole("button",{name:"Create connection",exact:true})).toBeEnabled();
  await page.keyboard.press("Escape");
  await expect(dashboard.locator("[data-connection]")).toHaveCount(3);
});


test("application startup waits for shared UI orchestration before DOMContentLoaded", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  const barrier = Promise.withResolvers();
  await page.route("**/document-ready-barrier.js", async (route) => {
    await barrier.promise;
    await route.fulfill({ contentType: "application/javascript", body: "export {};" });
  });
  await page.route(baseURL + applicationPath, async (route) => {
    const response = await route.fetch();
    const body = (await response.text()).replace("</head>", '<script type="module" src="/document-ready-barrier.js"></script></head>');
    await route.fulfill({ response, body });
  });
  try {
    await page.goto(baseURL + applicationPath, { waitUntil: "commit" });
    await expect(page.locator("html")).toHaveAttribute("data-llm-proxy-application", "ready");
    await page.evaluate(async () => {
      const client = await import("/assets/llm-proxy/js/core/backendClient.js?v=20270102f140");
      await client.loadFrontendRuntimeConfig();
      await new Promise(requestAnimationFrame);
    });
  } finally {
    barrier.resolve();
  }
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
});

test("image generation discovery reuses the OpenAI connection and catalog fields", async ({ page }) => {
  const profile = managementProfile();
  const provider = profile.providers.find((entry) => entry.id === "openai");
  provider.capabilities.push("image_generation", "image_editing");
  provider.model_families.push({ id: "gpt-image", label: "GPT Image" });
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", { name: "Default OpenAI", exact: true }).click();
  await selectModelTask(dashboard, 'image_generation');
  await dashboard.locator('[data-model="gpt-image-2"]').click();
  await expect(dashboard.locator("[data-media-details]")).toContainText("Image generation");
  await expect(dashboard.locator("[data-media-details]")).toContainText("Image editing");
  await expect(dashboard.locator("[data-media-details]")).toContainText("Available through this tenant’s API key.");
  await dashboard.getByRole("button", { name: "Create connection", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Create connection" });
  await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("openai");
  await expect(dialog.locator("[data-credential-fields] input")).toHaveCount(1);
  await expect(dialog.getByLabel("OpenAI API key", { exact: true })).toHaveAttribute("type", "password");
});

test("I344 offers prepaid setup only to an account without a billing account", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai"] });
  await page.goto(baseURL + applicationPath);
  const hosted = page.locator("connection-dashboard").getByRole("region", { name: "Prepaid provider access" });
  await expect(hosted.getByRole("button", { name: "Set up prepaid balance", exact: true })).toBeVisible();
  await expect(hosted).not.toContainText("No prepaid provider access");
  await openBillingHistory(page);
  await expect(page.locator("billing-history")).toHaveText("No prepaid balance yet. Set one up on the dashboard.");
  await expect(page.locator("payment-history")).toHaveCount(0);
  await expect(page.locator("usage-journal")).toHaveCount(0);
});

test("Billing history reads the account again after a failed read", async ({ page }) => {
  await installPrepaidAccountRoutes(page);
  let unavailable = false;
  await page.route(`${baseURL}/api/management/billing-accounts`, route => unavailable ?
    route.fulfill({ status: 503, json: { error: { code: "billing_unavailable", detail: "private database diagnostic" } } }) : route.fallback());
  await page.goto(baseURL + applicationPath);
  await expect(page.getByRole("region", { name: "Prepaid balance", exact: true })).toBeVisible();
  unavailable = true;
  await openBillingHistory(page);
  const history = page.locator("billing-history");
  await expect(history.getByRole("alert")).toBeVisible();
  await expect(history).not.toContainText("diagnostic");
  unavailable = false;
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(history.getByRole("alert")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Funding history", exact: true })).toBeVisible();
});

test("the prepaid setup offer stays a compact header action without a refresh control at each width", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai"] });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const hosted = dashboard.getByRole("region", { name: "Prepaid provider access", exact: true });
  await expect(hosted.locator("header").getByRole("button", { name: "Set up prepaid balance", exact: true })).toBeVisible();
  await expect(dashboard.getByRole("button", { name: /Refresh/i })).toHaveCount(0);
  for (const width of [320, 390, 803, 1280]) {
    await page.setViewportSize({ width, height: 956 });
    const setup = await hosted.evaluate(section => ({
      height: section.getBoundingClientRect().height,
      headerAction: Boolean(section.querySelector('header [data-action="create-billing"]')),
    }));
    expect(setup.headerAction, `setup action in the header at ${width}px`).toBe(true);
    expect(setup.height, `setup offer height at ${width}px`).toBeLessThanOrEqual(140);
  }
});

test("I344 keeps billing records in Billing history with empty states and keeps one prepaid status line", async ({ page }) => {
  const accountID = `billing-${"a".repeat(32)}`;
  await installAssetRoutes(page);
  await installManagementRoutes(page, { savedProviderIDs: ["openai"] });
  await page.route(`${baseURL}/api/management/billing-accounts`, route => route.fulfill({ json: { billing_accounts: [{ id: accountID, currency: "USD", created_at: "2026-12-01T10:00:00Z" }] } }));
  let orders = [];
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/funding-orders?*`, route => route.fulfill({ json: { orders, next_cursor: "" } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/requests?*`, route => route.fulfill({ json: { requests: [], next_cursor: "" } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/reservations?*`, route => route.fulfill({ json: { reservations: [], next_cursor: "" } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/ledger-entries?*`, route => route.fulfill({ json: { entries: [], next_cursor: "" } }));
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const hosted = dashboard.getByRole("region", { name: "Prepaid provider access" });
  await expect(hosted).toHaveText("No providers accept prepaid balance yet.");
  await expect(dashboard.getByRole("region", { name: "Add funds", exact: true })).toBeVisible();
  for (const element of ["payment-history", "funds-history", "usage-journal"]) await expect(page.locator(element), element).toHaveCount(0);
  await openBillingHistory(page);
  const history = page.getByRole("region", { name: "Funding history", exact: true });
  const journal = page.getByRole("region", { name: "Usage journal", exact: true });
  const activity = page.getByRole("region", { name: "Balance activity", exact: true });
  await expect(history).toContainText("No payments yet.");
  await expect(journal).toContainText("No prepaid requests yet.");
  for (const text of ["No reservations yet.", "No ledger entries yet."]) await expect(activity).toContainText(text);
  await expect(page.locator("connection-dashboard")).toHaveCount(0);
  orders = [{ id: `funding-${"b".repeat(32)}`, currency: "USD", environment: "sandbox", state: "paid", funding_cents: "1000", offer_code: "starter", created_at: "2026-12-02T10:00:00Z" }];
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(history).toContainText("Paid · $10.00 account credit");
  await expect(history).not.toContainText("No payments yet.");
  await expect(journal).toContainText("No prepaid requests yet.");
  await page.getByRole("button", { name: "Connections and usage", exact: true }).click();
  await expect(hosted).toHaveText("No providers accept prepaid balance yet.");
});

test("F132 lets an account select prepaid access and a prepaid default for each provider", async ({ page }) => {
  const accountID = `billing-${"a".repeat(32)}`;
  const grantID = `grant-${"c".repeat(32)}`;
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, { profile, savedProviderIDs: ["deepseek"] });
  const openai = profile.providers.find(provider => provider.id === "openai");
  const prepaidModel = openai.text_models[0].id;
  expect(openai.text_models.length).toBeGreaterThan(1);
  openai.prepaid_offerings = [{ model: prepaidModel, operations: ["text"] }];
  expect(openai.text_models[0].reasoning_effort.efforts).toContain("high");
  profile.tenant.defaults.reasoning_effort = "high";
  let prepaidAssigned = false;
  await page.route(`${baseURL}/api/management/billing-accounts`, route => route.fulfill({ json: { billing_accounts: [{ id: accountID, currency: "USD", created_at: "2026-12-01T10:00:00Z" }] } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/funding-orders?*`, route => route.fulfill({ json: { orders: [], next_cursor: "" } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/requests?*`, route => route.fulfill({ json: { requests: [], next_cursor: "" } }));
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections`, route => route.fulfill({ json: { assignments: [
    { provider: "deepseek", kind: "account_connection", resource_id: fixtureConnectionID(profile, "deepseek") },
    ...(prepaidAssigned ? [{ provider: "openai", kind: "prepaid_access", resource_id: grantID }] : []),
  ] } }));
  const selections = [];
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections/openai*`, async route => {
    const request = route.request();
    selections.push({ method: request.method(), body: request.method() === "PUT" ? request.postDataJSON() : null, url: request.url() });
    if (request.method() === "PUT") {
      prepaidAssigned = true;
      openai.configured = true;
      await route.fulfill({ json: profile });
      return;
    }
    prepaidAssigned = false;
    openai.configured = false;
    if (profile.tenant.defaults.provider === "openai") Object.assign(profile.tenant.defaults, { provider: "", model: "", reasoning_effort: "" });
    await route.fulfill({ status: 204, body: "" });
  });
  await page.goto(baseURL + applicationPath);
  const hosted = page.locator("connection-dashboard").getByRole("region", { name: "Prepaid provider access" });
  const card = hosted.locator('[data-prepaid-provider="openai"]');
  await expect(hosted.locator("[data-prepaid-provider]")).toHaveCount(1);
  await expect(card).toContainText(prepaidModel);
  await expect(card).not.toContainText("Uses prepaid balance");
  await expect(card.getByLabel("Prepaid text model", { exact: true })).toHaveCount(0);
  await card.getByRole("button", { name: "Use prepaid balance", exact: true }).click();
  await expect(card).toContainText("Uses prepaid balance");
  expect(selections[0]).toMatchObject({ method: "PUT", body: { kind: "prepaid_access" } });
  const selector = card.getByLabel("Prepaid text model", { exact: true });
  await expect(selector).toHaveValue("");
  await expect(selector.locator("option")).toHaveText(["Choose a model", prepaidModel]);
  await page.setViewportSize({ width: 320, height: 554 });
  const defaultRow = await controlLayoutSnapshot(page, { "prepaid default": ['[data-prepaid-provider="openai"] select', '[data-prepaid-provider="openai"] [data-save-prepaid-default]'] });
  expectControlRow("row", "prepaid default", defaultRow.rows["prepaid default"]);
  await selector.selectOption(prepaidModel);
  await card.getByRole("button", { name: "Use as prepaid text default", exact: true }).click();
  await expect(card).toContainText(`Current text default: ${prepaidModel}`);
  expect(profile.tenant.defaults).toMatchObject({ provider: "openai", model: prepaidModel, reasoning_effort: "high" });
  await card.getByRole("button", { name: "Stop using prepaid balance", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Confirm", exact: true }).click();
  await expect(card.getByRole("button", { name: "Use prepaid balance", exact: true })).toBeVisible();
  expect(selections[1]).toMatchObject({ method: "DELETE" });
  expect(new URL(selections[1].url).searchParams.get("clear_defaults")).toBe("true");
});

test("F132 keeps an assigned prepaid provider after its offerings are disabled", async ({ page }) => {
  const accountID = `billing-${"a".repeat(32)}`;
  const grantID = `grant-${"c".repeat(32)}`;
  await installAssetRoutes(page);
  const profile = managementProfile();
  await installManagementRoutes(page, { profile, savedProviderIDs: ["deepseek"] });
  const openai = profile.providers.find(provider => provider.id === "openai");
  openai.prepaid_offerings = [];
  openai.configured = true;
  let prepaidAssigned = true;
  await page.route(`${baseURL}/api/management/billing-accounts`, route => route.fulfill({ json: { billing_accounts: [{ id: accountID, currency: "USD", created_at: "2026-12-01T10:00:00Z" }] } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/funding-orders?*`, route => route.fulfill({ json: { orders: [], next_cursor: "" } }));
  await page.route(`${baseURL}/api/management/billing-accounts/${accountID}/requests?*`, route => route.fulfill({ json: { requests: [], next_cursor: "" } }));
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections`, route => route.fulfill({ json: { assignments: [
    { provider: "deepseek", kind: "account_connection", resource_id: fixtureConnectionID(profile, "deepseek") },
    ...(prepaidAssigned ? [{ provider: "openai", kind: "prepaid_access", resource_id: grantID }] : []),
  ] } }));
  const methods = [];
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections/openai*`, async route => {
    methods.push(route.request().method());
    prepaidAssigned = false;
    openai.configured = false;
    await route.fulfill({ status: 204, body: "" });
  });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  const hosted = dashboard.getByRole("region", { name: "Prepaid provider access" });
  const card = hosted.locator('[data-prepaid-provider="openai"]');
  await expect(card).toContainText("Uses prepaid balance");
  await expect(card.getByRole("button", { name: "Use prepaid balance", exact: true })).toHaveCount(0);
  await card.getByRole("button", { name: "Stop using prepaid balance", exact: true }).click();
  await page.route(`${baseURL}${managementDefaultTenantPath}`, route => route.fulfill({ status: 500, json: { error: { code: "internal_error", message: "Reload failed." } } }));
  await page.getByRole("dialog").getByRole("button", { name: "Confirm", exact: true }).click();
  const alert = dashboard.locator("p.cw-notice[data-notice]");
  await expect(alert).toContainText(`${openai.label} no longer uses your prepaid balance.`);
  await expect(alert).toContainText("The change failed (500).");
  expect(methods).toEqual(["DELETE"]);
});

test("prepaid billing widgets keep their controls aligned at each width", async ({ page }) => {
  await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  const funds = page.getByRole("region", { name: "Prepaid balance", exact: true });
  const funding = funds.getByRole("region", { name: "Add funds", exact: true });
  await expect(page.locator('[data-funds-value="available_cents"]')).toHaveText("$4.99");
  await expect(page.locator("usage-metrics > usage-card")).not.toHaveCount(0);
  // Add funds starts as one action beside the balance title; its terms appear with the amounts.
  await expect(funding.getByRole("button")).toHaveText(["Add funds"]);
  await expect(funding.getByRole("button", { name: "Add funds", exact: true })).toHaveAttribute("aria-expanded", "false");
  await expect(funding).not.toContainText("Paddle");
  for (const element of ["payment-history", "funds-history", "usage-journal"]) await expect(page.locator(element), element).toHaveCount(0);
  const dashboardRows = {
    "balance header": ["prepaid-balance .billing-card-title", "prepaid-balance .funding-primary"],
    "spending limit": ["prepaid-balance .billing-currency-input", 'prepaid-balance [data-funds-action="save-limit"]'],
    "funds totals": ["prepaid-balance .funds-totals dd"],
  };
  const historyRows = {
    "usage journal": ["usage-journal > section > header h3", 'usage-journal [data-journal-action="charges"]'],
    "journal request": ["usage-journal .journal-list > li > .billing-record-main", "usage-journal [data-journal-request]"],
    "funding order": ["payment-history [data-payment-order] > .billing-record-main", 'payment-history [data-payment-action="receipt"]'],
  };
  const fundingOfferRows = { "funding offers": ["funding-checkout .funding-offers .billing-label", 'funding-checkout [data-funding-action="create"]'] };
  const widths = [[320, 2], [467, 3], [1280, 4]];
  const placement = () => page.evaluate(() => {
    const box = selector => document.querySelector(selector).getBoundingClientRect();
    const [card, action, amount, limit] = [box("prepaid-balance .billing-card"), box("prepaid-balance .funding-primary"), box(".funds-summary"), box(".funds-limit")];
    const offers = document.querySelector(".funding-offers")?.getBoundingClientRect();
    return { inside: action.left >= card.left && action.right <= card.right && action.top >= card.top, aboveAmount: action.bottom <= amount.top,
      offers: offers ? offers.top >= amount.bottom && offers.bottom <= limit.top : "closed" };
  });
  for (const [width, metricColumns] of widths) {
    await page.setViewportSize({ width, height: 554 });
    expect(await placement(), `add funds beside the balance title at ${width}px`).toEqual({ inside: true, aboveAmount: true, offers: "closed" });
    const snapshot = await controlLayoutSnapshot(page, dashboardRows);
    for (const [name, row] of Object.entries(snapshot.rows)) expectControlRow(name === "funds totals" && width === 320 ? "wrap" : "row", `${name} at ${width}px`, row);
    const columns = Math.min(metricColumns, snapshot.metrics.count);
    expect(snapshot.metrics).toEqual({ count: snapshot.metrics.count, columns, rows: Math.ceil(snapshot.metrics.count / columns) });
    expect(snapshot.scrollWidth).toBeLessThanOrEqual(width);
  }
  await funding.getByRole("button", { name: "Add funds", exact: true }).click();
  await expect(funding.getByRole("button", { name: "Add $5.00", exact: true })).toBeVisible();
  await expect(funding.getByRole("button", { name: "Add funds", exact: true })).toHaveAttribute("aria-expanded", "true");
  await expect(funding.getByRole("link", { name: "Paddle Buyer Terms", exact: true })).toBeVisible();
  for (const [width] of widths) {
    await page.setViewportSize({ width, height: 554 });
    expect(await placement(), `add funds amounts between the amount and the limit at ${width}px`).toEqual({ inside: true, aboveAmount: true, offers: true });
    const snapshot = await controlLayoutSnapshot(page, fundingOfferRows);
    for (const [name, row] of Object.entries(snapshot.rows)) expectControlRow("row", `${name} at ${width}px`, row);
    expect(await loneButtons(page), `lone buttons at ${width}px`).toEqual([]);
  }
  // The same action hides the amounts and terms again.
  await funding.getByRole("button", { name: "Add funds", exact: true }).click();
  await expect(funding.getByRole("button")).toHaveText(["Add funds"]);
  await expect(funding).not.toContainText("Paddle");
  await openBillingHistory(page);
  await expect(page.getByRole("region", { name: "Usage journal", exact: true }).getByRole("button", { name: "View request", exact: true })).toBeEnabled();
  await expect(page.getByRole("region", { name: "Funding history", exact: true }).getByRole("button", { name: "View receipt", exact: true })).toBeEnabled();
  for (const [width] of widths) {
    await page.setViewportSize({ width, height: 554 });
    const snapshot = await controlLayoutSnapshot(page, historyRows);
    for (const [name, row] of Object.entries(snapshot.rows)) expectControlRow("row", `${name} at ${width}px`, row);
    expect(snapshot.scrollWidth).toBeLessThanOrEqual(width);
    expect(await loneButtons(page), `lone buttons at ${width}px`).toEqual([]);
  }
});

test("a pending payment and paged history keep every button beside its content at each width", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const pending = checkout.add("pending");
  checkout.add("paid");
  checkout.historyPageSize = 1;
  await page.addInitScript(([key, value]) => sessionStorage.setItem(key, value), [`llm-proxy:funding-intent:${prepaid.accountID}`,
    JSON.stringify({ key: "0".repeat(8) + "-0000-4000-8000-" + "0".repeat(12), offer_code: "five", order_id: pending.order.id })]);
  await page.goto(baseURL + applicationPath);
  const funding = page.getByRole("region", { name: "Add funds", exact: true });
  await expect(funding.getByRole("button", { name: "Resume checkout", exact: true })).toBeVisible();
  await expect(funding.getByRole("status")).toHaveText("This payment is not finished.");
  for (const width of [320, 390, 1280]) {
    await page.setViewportSize({ width, height: 700 });
    expect(await loneButtons(page), `dashboard at ${width}px`).toEqual([]);
  }
  await openBillingHistory(page);
  await expect(page.getByRole("button", { name: "Load more payments", exact: true })).toBeVisible();
  await expect(page.getByRole("region", { name: "Funding history", exact: true })).toContainText("Showing 1");
  for (const width of [320, 390, 1280]) {
    await page.setViewportSize({ width, height: 700 });
    expect(await loneButtons(page), `billing history at ${width}px`).toEqual([]);
  }
});

test("request evidence and itemized charges show exact amounts without overflow at each width", async ({ page }) => {
  await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const journal = page.getByRole("region", { name: "Usage journal", exact: true });
  await journal.getByRole("button", { name: "View request", exact: true }).click();
  const summary = journal.getByRole("region", { name: "Request charges", exact: true });
  await expect(summary).toContainText("Charge complete");
  for (const amount of ["Provider cost: $0.01", "Customer charge: $0.013", "Credits: $0.003", "Net charge: $0.01"]) await expect(summary).toContainText(amount);
  await journal.getByRole("button", { name: "Load charges", exact: true }).click();
  const charges = journal.getByRole("region", { name: "Itemized charges", exact: true });
  await expect(charges.locator("[data-charge-id]")).toHaveCount(1);
  for (const amount of ["Customer charge: $0.013", "Net charge: $0.01", "Credit: $0.003 · approved_correction"]) await expect(charges).toContainText(amount);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    await expect(summary).toBeVisible();
    await expect(charges).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
  }
});

test("a tenant spending limit saves, removes, and keeps its keyboard order", async ({ page }) => {
  const fixture = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  await page.setViewportSize({ width: 320, height: 554 });
  const funds = page.getByRole("region", { name: "Prepaid balance", exact: true });
  const limitInput = funds.getByLabel("Limit in USD", { exact: true });
  const saveLimit = funds.getByRole("button", { name: "Save limit", exact: true });
  const removeLimit = funds.getByRole("button", { name: "Remove limit", exact: true });
  await expect(funds.getByText("No tenant limit", { exact: true })).toBeVisible();
  await expect(removeLimit).toHaveCount(0);
  await limitInput.fill("10.00");
  await saveLimit.click();
  await expect(removeLimit).toBeEnabled();
  await expect(funds).toContainText("Remaining allowance: $10.00");
  const snapshot = await controlLayoutSnapshot(page, { "spending limit": [
    "prepaid-balance input", 'prepaid-balance [data-funds-action="save-limit"]', 'prepaid-balance [data-funds-action="remove-limit"]',
  ] });
  expectControlRow("wrap", "spending limit", snapshot.rows["spending limit"]);
  await limitInput.focus();
  for (const action of [saveLimit, removeLimit]) {
    await page.keyboard.press("Tab");
    await expect(action).toBeFocused();
  }
  await removeLimit.click();
  await expect(funds.getByText("No tenant limit", { exact: true })).toBeVisible();
  await expect(removeLimit).toHaveCount(0);
  expect(fixture.limitSaves).toEqual([{ limit_cents: "1000", revision: 1 }, { limit_cents: null, revision: 2 }]);
});

test("funding history blocks receipts while an automatic refresh is in flight", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-03T10:00:00Z") });
  const fixture = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const history = page.getByRole("region", { name: "Funding history", exact: true });
  const receiptButton = history.getByRole("button", { name: "View receipt", exact: true });
  await expect(receiptButton).toBeEnabled();
  const release = fixture.holdFundingOrders();
  try {
    await page.clock.fastForward(30_001);
    await expect(history).toHaveAttribute("aria-busy", "true");
    await expect(receiptButton).toBeDisabled();
  } finally {
    release();
  }
  await expect(history).toHaveAttribute("aria-busy", "false");
  await expect(receiptButton).toBeEnabled();
  await receiptButton.click();
  await expect(history.getByRole("region", { name: "Payment receipt", exact: true })).toContainText("Account credit: $5.00");
});

test("prepaid provider cards show model and provider-service offerings without overflow at each width", async ({ page }) => {
  const profile = managementProfile();
  const openai = profile.providers.find(provider => provider.id === "openai");
  const prepaidModel = openai.text_models[0].id;
  openai.prepaid_offerings = [{ model: prepaidModel, operations: ["text"] }];
  profile.providers.push({
    id: "elevenlabs", label: "ElevenLabs", api_service_label: "ElevenLabs API", key_acquisition_url: "https://elevenlabs.io/app/settings/api-keys",
    aliases: [], configured: false, capabilities: [], resources: ["pronunciation_dictionaries"], services: [], model_families: [],
    fields: [providerAPIKeyField("ElevenLabs API key")], text_model: "", system_prompt: "", text_default_model: "", text_models: [],
    supports_dictation: false, transcription_models: [], supports_speech: false, speech_models: [],
    prepaid_offerings: [{ operations: ["audio_alignment", "pronunciation_dictionary_creation"] }],
  });
  await installPrepaidAccountRoutes(page, { profile, savedProviderIDs: [] });
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections`, route => route.fulfill({ json: { assignments: [
    { provider: "openai", kind: "prepaid_access", resource_id: `grant-${"c".repeat(32)}` },
    { provider: "elevenlabs", kind: "prepaid_access", resource_id: `grant-${"d".repeat(32)}` },
  ] } }));
  await page.goto(baseURL + applicationPath);
  const hosted = page.getByRole("region", { name: "Prepaid provider access", exact: true });
  const offerings = [
    { provider: "openai", offering: `${prepaidModel} · text` },
    { provider: "elevenlabs", offering: "Provider services · audio_alignment, pronunciation_dictionary_creation" },
  ];
  for (const { provider, offering } of offerings) {
    const card = hosted.locator(`[data-prepaid-provider="${provider}"]`);
    await expect(card, provider).toContainText("Uses prepaid balance");
    await expect(card, provider).toContainText(offering);
  }
  await expect(page.getByLabel("API key", { exact: false })).toHaveCount(0);
  const cardRows = Object.fromEntries(offerings.map(({ provider }) => [
    `${provider} card`, [`[data-prepaid-provider="${provider}"] > header .cw-facts`, `[data-prepaid-provider="${provider}"] [data-detach-prepaid]`],
  ]));
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    const snapshot = await controlLayoutSnapshot(page, cardRows);
    for (const [name, row] of Object.entries(snapshot.rows)) expectControlRow("wrap", `${name} at ${width}px`, row);
    expect(snapshot.scrollWidth, `page width at ${width}px`).toBeLessThanOrEqual(width);
  }
});

test("prepaid balance shows exact totals and the state of each account", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const funds = page.getByRole("region", { name: "Prepaid balance", exact: true });
  const unfunded = "No funds available for prepaid usage.";
  const suspended = "Prepaid usage is suspended for this account.";
  const accounts = [
    {
      name: "an unfunded account",
      balance: { state: "active", posted_cents: "0", available_cents: "0", reserved_cents: "0", spent_cents: "0", pending_cents: "0", unsettled_fraction: { numerator: "0", denominator: "1" } },
      values: { available_cents: "$0.00", posted_cents: "$0.00" }, shows: [unfunded], hides: [suspended, "Unsettled usage", "pending reconciliation"],
    },
    {
      name: "an account above the safe integer range",
      balance: { state: "active", posted_cents: "9007199254740993", available_cents: "9007199254740493", reserved_cents: "500", spent_cents: "123", pending_cents: "200", unsettled_fraction: { numerator: "91", denominator: "25000" } },
      values: { available_cents: "$90071992547404.93", reserved_cents: "$5.00", spent_cents: "$1.23", pending_cents: "$2.00", posted_cents: "$90071992547409.93" },
      shows: ["Unsettled usage: 91/25000 USD", "Reserved includes $2.00 pending reconciliation."], hides: [unfunded, suspended],
    },
    {
      name: "a suspended account",
      balance: { state: "suspended", posted_cents: "499", available_cents: "499", reserved_cents: "0", spent_cents: "1", pending_cents: "0", unsettled_fraction: { numerator: "0", denominator: "1" } },
      values: { available_cents: "$4.99" }, shows: ["Suspended"], hides: [unfunded], alert: suspended,
    },
  ];
  for (const account of accounts) {
    prepaid.overrides.balance = { json: { currency: "USD", ...account.balance } };
    await page.goto(baseURL + applicationPath);
    for (const [field, amount] of Object.entries(account.values)) await expect(funds.locator(`[data-funds-value="${field}"]`), `${account.name} ${field}`).toHaveText(amount);
    await expect(funds.getByRole("region", { name: "Add funds", exact: true }).getByRole("button", { name: "Add funds", exact: true }), account.name).toBeEnabled();
    for (const text of account.shows) await expect(funds, account.name).toContainText(text);
    for (const text of account.hides) await expect(funds, account.name).not.toContainText(text);
    if (account.alert) await expect(funds.getByRole("alert"), account.name).toHaveText(account.alert);
    else await expect(funds.getByRole("alert"), account.name).toHaveCount(0);
    await expect(page.locator("connection-dashboard").getByRole("button", { name: /Refresh/i }), account.name).toHaveCount(0);
  }
});

test("balance activity pages reservations and ledger entries, keeps its pages through refresh, and fits each width", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  const activity = await openBalanceActivity(page);
  for (const record of ["Held · $3.00", "Reconciliation required · $2.00", "Grant · $5.00", "Spend · -$0.01"]) await expect(activity).toContainText(record);
  await expect(activity.locator('[data-funds-reservation] time[datetime="2026-12-02T10:02:01Z"]').first()).toHaveText("Dec 2, 2026, 10:02:01 AM UTC");
  prepaid.fundsHistory.spendCents = "-2";
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(activity).toContainText("Spend · -$0.02");
  await expect(activity.locator("[data-funds-reservation]")).toHaveCount(2);
  await expect(activity.locator("[data-funds-entry]")).toHaveCount(2);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `page width at ${width}px`).toBeLessThanOrEqual(width);
  }
});

test("prepaid balance refresh waits for a limit edit, resumes after blur or window focus, and stops when removed", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-03T10:00:00Z") });
  const prepaid = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  const funds = page.getByRole("region", { name: "Prepaid balance", exact: true });
  const limitDraft = funds.getByLabel("Limit in USD", { exact: true });
  const available = funds.locator('[data-funds-value="available_cents"]');
  const balanceAt = cents => ({ json: { currency: "USD", state: "active", posted_cents: cents, available_cents: cents, reserved_cents: "0", spent_cents: String(500 - Number(cents)), pending_cents: "0", unsettled_fraction: { numerator: "0", denominator: "1" } } });
  await expect(available).toHaveText("$4.99");
  await limitDraft.fill("19.25");
  const editingReads = prepaid.balanceReads;
  prepaid.overrides.balance = balanceAt("498");
  await page.clock.fastForward(30_001);
  // A started refresh stays busy until its balance read is served, so an idle widget with an unchanged read count skipped the refresh.
  await expect(funds).toHaveAttribute("aria-busy", "false");
  expect(prepaid.balanceReads).toBe(editingReads);
  await expect(available).toHaveText("$4.99");
  await expect(limitDraft).toHaveValue("19.25");
  const resumptions = [
    { name: "blur", cents: "498", amount: "$4.98", resume: async () => {
      await funds.getByRole("heading", { name: "Prepaid balance", exact: true }).click();
      await page.clock.fastForward(30_001);
    } },
    { name: "window focus", cents: "497", amount: "$4.97", resume: () => page.evaluate(() => window.dispatchEvent(new Event("focus"))) },
  ];
  for (const resumption of resumptions) {
    prepaid.overrides.balance = balanceAt(resumption.cents);
    await resumption.resume();
    await expect(available, resumption.name).toHaveText(resumption.amount);
    await expect(limitDraft, resumption.name).toHaveValue("19.25");
  }
  const balance = await page.locator("prepaid-balance").elementHandle();
  await page.locator("connection-dashboard").evaluate(element => element.remove());
  const stoppedReads = prepaid.balanceReads;
  await page.clock.fastForward(60_001);
  expect(await balance.evaluate(element => element.busy)).toBe(false);
  expect(prepaid.balanceReads).toBe(stoppedReads);
});

test("a tenant spending limit rejects invalid amounts before saving and accepts the largest amount", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  const limit = page.getByRole("region", { name: "Tenant spending limit", exact: true });
  const limitInput = limit.getByLabel("Limit in USD", { exact: true });
  const formatRule = "Use a nonnegative USD amount with at most two decimal places.";
  const invalidAmounts = [
    ["0.001", formatRule], ["-1", formatRule], ["1.", formatRule], ["01", formatRule], ["1e3", formatRule], ["", formatRule],
    ["92233720368547758.08", "This limit is too large."],
  ];
  for (const [amount, message] of invalidAmounts) {
    await limitInput.fill(amount);
    await limit.getByRole("button", { name: "Save limit", exact: true }).click();
    await expect(limit.getByRole("alert"), `amount "${amount}"`).toHaveText(message);
    await expect(limitInput, `amount "${amount}"`).toHaveValue(amount);
    await expect(limit, `amount "${amount}"`).toContainText("No tenant limit");
  }
  expect(prepaid.limitSaves).toEqual([]);
  await limitInput.fill("92233720368547758.07");
  await limit.getByRole("button", { name: "Save limit", exact: true }).click();
  await expect(limit).toContainText("Remaining allowance: $92233720368547758.07");
  await expect(limit.getByRole("alert")).toHaveCount(0);
  expect(prepaid.limitSaves).toEqual([{ limit_cents: "9223372036854775807", revision: 1 }]);
});

test("usage journal pages requests and evidence and keeps the loaded pages through automatic refresh", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-03T10:00:00Z") });
  const { accountPath } = await installPrepaidAccountRoutes(page);
  const records = await installJournalEvidenceRoutes(page, accountPath);
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const journal = page.getByRole("region", { name: "Usage journal", exact: true });
  const requests = journal.locator("[data-journal-request]");
  const loadMoreRequests = journal.getByRole("button", { name: "Load more requests", exact: true });
  await expect(loadMoreRequests).toBeEnabled();
  await journal.getByRole("button", { name: "View request", exact: true }).last().focus();
  await page.keyboard.press("Tab");
  await expect(loadMoreRequests).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(requests).toHaveCount(2);
  await expect(loadMoreRequests).toHaveCount(0);
  await expect(journal).toContainText("elevenlabs · Provider service");
  await expect(journal).toContainText("audio alignment · Uncertain");
  records.requests.service.state = "quote_reserved";
  await page.clock.fastForward(30_001);
  await expect(journal).toContainText("audio alignment · Quote reserved");
  await expect(requests).toHaveCount(2);
  await journal.locator(`[data-journal-request="${records.requests.text.id}"]`).click();
  const evidence = journal.getByRole("region", { name: "Request evidence", exact: true });
  for (const fact of ["9007199254740993 token", "0 token", "Unknown (not reported)", "Included in input tokens", "Charge unresolved"]) await expect(evidence).toContainText(fact);
  for (const kind of ["attempts", "observations", "cases"]) {
    const nextPage = evidence.locator(".journal-list + .action-row > button").and(evidence.getByRole("button", { name: `Load more ${kind}`, exact: true }));
    await nextPage.click();
    await expect(nextPage, kind).toHaveCount(0);
  }
  const pagedEvidence = ["Attempt 1", "Attempt 2", "1.25 token", ...journalCaseFixtures.map(record => record.label)];
  for (const fact of pagedEvidence) await expect(evidence).toContainText(fact);
  records.summary = { ...records.summary, state: "pending", provider_cost: null };
  await page.clock.fastForward(30_001);
  await expect(evidence).toContainText("Charge pending");
  await expect(requests).toHaveCount(2);
  for (const fact of pagedEvidence) await expect(evidence, "after refresh").toContainText(fact);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `page width at ${width}px`).toBeLessThanOrEqual(width);
  }
});

test("request charge summaries show each charge state with exact amounts", async ({ page }) => {
  const { accountPath } = await installPrepaidAccountRoutes(page);
  const records = await installJournalEvidenceRoutes(page, accountPath);
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const journal = page.getByRole("region", { name: "Usage journal", exact: true });
  const summary = journal.getByRole("region", { name: "Request charges", exact: true });
  const usd = (numerator, denominator) => ({ numerator, denominator });
  const unavailable = "The final customer charge is not available yet.";
  // The first fact of each case is unique to it, so it proves the new summary replaced the previous one.
  const summaries = [
    { name: "unresolved", charge: { state: "unresolved", provider_cost: usd("1", "100"), customer_charge: null, customer_credits: null, net_customer_charge: null },
      shows: ["Charge unresolved", "Provider cost: $0.01", unavailable] },
    { name: "pending", charge: { state: "pending", provider_cost: null, customer_charge: null, customer_credits: null, net_customer_charge: null },
      shows: ["Charge pending", unavailable], withoutAmounts: true },
    { name: "rated with a credit", charge: { state: "rated", provider_cost: usd("1", "100"), customer_charge: usd("13", "1000"), customer_credits: usd("1", "1000"), net_customer_charge: usd("3", "250") },
      shows: ["Charge complete", "Provider cost: $0.01", "Customer charge: $0.013", "Credits: $0.001", "Net charge: $0.012"], exact: "3/250" },
    { name: "rated at a repeating amount", charge: { state: "rated", provider_cost: usd("1", "4"), customer_charge: usd("1", "3"), customer_credits: usd("0", "1"), net_customer_charge: usd("1", "3") },
      shows: ["Customer charge: ≈$0.333333", "Credits: $0.00", "Net charge: ≈$0.333333"], exact: "1/3" },
  ];
  for (const testCase of summaries) {
    records.summary = testCase.charge;
    await journal.locator(`[data-journal-request="${records.requests.text.id}"]`).click();
    for (const fact of testCase.shows) await expect(summary, testCase.name).toContainText(fact);
    if (testCase.withoutAmounts) await expect(summary, testCase.name).not.toContainText("$");
    if (testCase.exact) await expect(summary.locator(`span[title="Exact: ${testCase.exact} USD"]`).first(), testCase.name).toBeVisible();
  }
});

test("itemized charges page and leave an unresolved charge without an amount", async ({ page }) => {
  const { accountPath } = await installPrepaidAccountRoutes(page);
  await installJournalEvidenceRoutes(page, accountPath);
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const journal = page.getByRole("region", { name: "Usage journal", exact: true });
  await journal.getByRole("button", { name: "Load charges", exact: true }).click();
  const charges = journal.getByRole("region", { name: "Itemized charges", exact: true });
  const rated = charges.locator(`[data-charge-id="charge-${"1".repeat(32)}"]`);
  for (const fact of ["Charge complete", "input tokens: 10 token", "Provider cost: $0.01", "Customer charge: $0.013", "Credit: $0.001 · Approved correction", "Net charge: $0.012"]) await expect(rated).toContainText(fact);
  const loadMoreCharges = charges.locator(".journal-list + .action-row > button").and(charges.getByRole("button", { name: "Load more charges", exact: true }));
  await loadMoreCharges.click();
  await expect(loadMoreCharges).toHaveCount(0);
  await expect(charges.locator("[data-charge-id]")).toHaveCount(2);
  const unresolved = charges.locator(`[data-charge-id="charge-${"2".repeat(32)}"]`);
  for (const fact of ["Charge unresolved", "The final customer charge is not available yet.", "Unresolved usage: input tokens"]) await expect(unresolved).toContainText(fact);
  await expect(unresolved).not.toContainText("$");
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `page width at ${width}px`).toBeLessThanOrEqual(width);
  }
});

test("billing widgets replace a failed or invalid read with an alert that hides diagnostics and recover", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-03T10:00:00Z") });
  const prepaid = await installPrepaidAccountRoutes(page);
  const records = await installJournalEvidenceRoutes(page, prepaid.accountPath);
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const funds = page.getByRole("region", { name: "Prepaid balance", exact: true });
  const history = page.getByRole("region", { name: "Funding history", exact: true });
  const journal = page.getByRole("region", { name: "Usage journal", exact: true });
  const evidence = journal.getByRole("region", { name: "Request evidence", exact: true });
  const charges = journal.getByRole("region", { name: "Itemized charges", exact: true });
  await journal.getByRole("button", { name: "Load charges", exact: true }).click();
  await expect(charges.locator("[data-charge-id]")).toHaveCount(1);
  const viewRequest = () => journal.locator(`[data-journal-request="${records.requests.text.id}"]`).click();
  const refresh = () => page.clock.fastForward(30_001);
  const failedRead = (code, detail) => ({ status: 500, json: { error: { code, detail } } });
  const recordedAt = "2026-12-02T10:02:00Z";
  const failures = [
    { name: "a failed evidence read", overrides: records.overrides, resource: "observations", trigger: viewRequest, region: journal, records: evidence, restored: evidence,
      response: failedRead("usage_journal_unavailable", "private storage diagnostic") },
    { name: "evidence with a numeric quantity", overrides: records.overrides, resource: "observations", trigger: viewRequest, region: journal, records: evidence, restored: evidence,
      response: { json: { observations: [{ id: `observation-${"1".repeat(32)}`, attempt_id: `attempt-${"1".repeat(32)}`, completeness: "complete", outcome: "complete",
        observed_at: recordedAt, created_at: recordedAt, quantities: [{ dimension: "input_tokens", unit: "token", value: 9007199254740992 }] }], next_cursor: "" } } },
    { name: "a failed charge read", overrides: records.overrides, resource: "charges", trigger: refresh, region: journal, records: charges.locator("[data-charge-id]"), restored: charges.getByText("Net charge: $0.012"),
      response: failedRead("usage_journal_unavailable", "private charge diagnostic") },
    { name: "a charge with a numeric amount", overrides: records.overrides, resource: "charges", trigger: refresh, region: journal, records: charges.locator("[data-charge-id]"), restored: charges.getByText("Net charge: $0.012"),
      response: { json: { charges: [{ id: `charge-${"1".repeat(32)}`, request_id: records.requests.text.id, attempt_id: `attempt-${"1".repeat(32)}`, observation_id: `observation-${"1".repeat(32)}`,
        price_snapshot_id: `price-${"1".repeat(32)}`, state: "usage_unresolved", created_at: recordedAt, customer_charge: 13, net_customer_charge: null, customer_adjustments: [],
        rating: { state: "unresolved", lines: [], provider_cost: null, customer_charge: null, minimum_adjustment: null, unresolved_dimensions: [] } }], next_cursor: "" } } },
    { name: "a failed balance read", overrides: prepaid.overrides, resource: "balance", trigger: refresh, region: funds, records: funds.locator("[data-funds-value]"), restored: funds.locator('[data-funds-value="available_cents"]'),
      response: failedRead("billing_account_store_failed", "private financial diagnostic") },
    { name: "a balance with a numeric amount", overrides: prepaid.overrides, resource: "balance", trigger: refresh, region: funds, records: funds.locator("[data-funds-value]"), restored: funds.locator('[data-funds-value="available_cents"]'),
      response: { json: { currency: "USD", state: "active", posted_cents: "499", available_cents: 499, reserved_cents: "0", spent_cents: "1", pending_cents: "0", unsettled_fraction: { numerator: "0", denominator: "1" } } } },
    { name: "a failed funding history read", overrides: prepaid.overrides, resource: "fundingOrders", trigger: refresh, region: history, records: history.locator("[data-payment-order]"), restored: history.locator("[data-payment-order]"),
      response: { status: 503, json: { error: { code: "funding_unavailable", detail: "private database diagnostic" } } } },
    { name: "a funding order with a numeric amount", overrides: prepaid.overrides, resource: "fundingOrders", trigger: refresh, region: history, records: history.locator("[data-payment-order]"), restored: history.locator("[data-payment-order]"),
      response: { json: { orders: [{ id: prepaid.fundingOrderID, offer_code: "five", funding_cents: 500, currency: "USD", environment: "sandbox", state: "paid", created_at: recordedAt }], next_cursor: "" } } },
  ];
  // Record failures run in Billing history; balance failures run after the return to the dashboard.
  failures.sort((first, second) => Number(first.region === funds) - Number(second.region === funds));
  for (const failure of failures) {
    if (failure.region === funds && await funds.count() === 0) {
      await page.getByRole("button", { name: "Connections and usage", exact: true }).click();
      await expect(funds.locator('[data-funds-value="available_cents"]')).toBeVisible();
    }
    failure.overrides[failure.resource] = failure.response;
    await failure.trigger();
    await expect(failure.region.getByRole("alert"), failure.name).toBeVisible();
    await expect(failure.records, failure.name).toHaveCount(0);
    await expect(failure.region, failure.name).not.toContainText("diagnostic");
    delete failure.overrides[failure.resource];
    await failure.trigger();
    await expect(failure.region.getByRole("alert"), `${failure.name} recovery`).toHaveCount(0);
    await expect(failure.restored, `${failure.name} recovery`).toBeVisible();
  }
});

test("prepaid balance disables its actions during an automatic refresh and keeps a limit typed meanwhile", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-03T10:00:00Z") });
  const prepaid = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  const funds = page.getByRole("region", { name: "Prepaid balance", exact: true });
  const saveLimit = funds.getByRole("button", { name: "Save limit", exact: true });
  const addFunds = funds.getByRole("region", { name: "Add funds", exact: true }).getByRole("button", { name: "Add funds", exact: true });
  const limitInput = funds.getByLabel("Limit in USD", { exact: true });
  await expect(saveLimit).toBeEnabled();
  const release = prepaid.holdBalance();
  try {
    await page.clock.fastForward(30_001);
    await expect(funds).toHaveAttribute("aria-busy", "true");
    await expect(saveLimit).toBeDisabled();
    await expect(addFunds).toBeEnabled();
    await limitInput.fill("19.25");
  } finally {
    release();
  }
  await expect(funds).toHaveAttribute("aria-busy", "false");
  await expect(saveLimit).toBeEnabled();
  await expect(limitInput).toHaveValue("19.25");
  await expect(limitInput).toBeFocused();
});

test("a tenant spending limit shows the newer value after a save conflicts with another session", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  await page.goto(baseURL + applicationPath);
  const limit = page.getByRole("region", { name: "Tenant spending limit", exact: true });
  const limitInput = limit.getByLabel("Limit in USD", { exact: true });
  const saveLimit = limit.getByRole("button", { name: "Save limit", exact: true });
  await expect(limit).toContainText("No tenant limit");
  await limitInput.fill("7.89");
  // Another session saves a limit after this page read revision 1.
  prepaid.tenantLimit = { ...prepaid.tenantLimit, limit_cents: "456", remaining_cents: "456", revision: 2 };
  await saveLimit.click();
  await expect(limit.getByRole("alert")).toHaveText("The limit changed in another session. Review the current value before saving again.");
  await expect(limitInput).toHaveValue("4.56");
  await expect(limit).toContainText("Remaining allowance: $4.56");
  await limitInput.fill("7.89");
  await saveLimit.click();
  await expect(limit).toContainText("Remaining allowance: $7.89");
  await expect(limit.getByRole("alert")).toHaveCount(0);
  expect(prepaid.limitSaves).toEqual([{ limit_cents: "789", revision: 1 }, { limit_cents: "789", revision: 2 }]);
});

test("funding history shows each order state with its actions and pages with the keyboard", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const { history } = fundingCheckoutView(page, prepaid.accountID);
  const states = [
    { state: "created", label: "Created", actions: ["Continue payment"] },
    { state: "pending", label: "Pending", actions: ["Continue payment"] },
    { state: "failed", label: "Failed", actions: [] },
    { state: "paid", label: "Paid", actions: ["View receipt"] },
    { state: "partially_refunded", label: "Partially refunded", actions: ["View receipt"] },
    { state: "refunded", label: "Refunded", actions: ["View receipt"] },
    { state: "disputed", label: "Disputed", actions: ["View receipt"] },
  ];
  const records = states.map(({ state }) => checkout.add(state));
  checkout.historyPageSize = 4;
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const rows = history.locator("[data-payment-order]");
  const loadMore = history.getByRole("button", { name: "Load more payments", exact: true });
  await expect(rows).toHaveCount(4);
  await rows.last().getByRole("button").focus();
  await page.keyboard.press("Tab");
  await expect(loadMore).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(rows).toHaveCount(states.length);
  await expect(loadMore).toHaveCount(0);
  expect(await rows.evaluateAll(elements => elements.map(element => element.getAttribute("data-payment-order")))).toEqual(records.map(record => record.order.id));
  for (const [index, { state, label, actions }] of states.entries()) {
    const row = history.locator(`[data-payment-order="${records[index].order.id}"]`);
    await expect(row, state).toContainText(`${label} · $5.00 account credit`);
    await expect(row.getByRole("button"), state).toHaveText(actions);
  }
  await expect(history.getByRole("button", { name: "Paddle invoices", exact: true })).toBeVisible();
});

test("payment receipts show exact payment, tax, and credit reversal amounts and replace an invalid receipt with an alert", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const refunded = {
    funding_order_id: prepaid.fundingOrderID, currency: "USD", environment: "sandbox", state: "partially_refunded", invoice_number: "INV-ROUTINE-1", paid_at: "2026-12-02T10:01:00Z",
    credit_cents: "500", gross_cents: "550", tax_cents: "50", adjusted_gross_cents: "330", adjusted_tax_cents: "30", reversed_cents: "200", pending_refund_cents: "0",
  };
  let receipt = refunded;
  await page.route(`${prepaid.accountPath}/funding-orders/${prepaid.fundingOrderID}/receipt`, route => route.fulfill({ json: receipt }));
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const { history } = fundingCheckoutView(page, prepaid.accountID);
  const shown = history.getByRole("region", { name: "Payment receipt", exact: true });
  // Rejected receipts come first so that each accepted receipt also proves recovery; the first fact of each accepted receipt is unique to it.
  const receipts = [
    { name: "a numeric payment amount", receipt: { ...refunded, gross_cents: 550 } },
    { name: "the receipt of another order", receipt: { ...refunded, funding_order_id: `funding-${"0".repeat(32)}` } },
    { name: "a receipt in another currency", receipt: { ...refunded, currency: "EUR" } },
    { name: "a pending credit reversal", receipt: { ...refunded, state: "paid", adjusted_gross_cents: "550", adjusted_tax_cents: "50", reversed_cents: "0", pending_refund_cents: "200" },
      shows: ["INV-ROUTINE-1 · Paid · Sandbox", "Original payment: $5.50", "Original tax: $0.50", "Account credit: $5.00", "Current payment: $5.50", "Pending credit reversal: $2.00"] },
    { name: "a partial refund", receipt: refunded,
      shows: ["INV-ROUTINE-1 · Partially refunded · Sandbox", "Current payment: $3.30", "Current tax: $0.30", "Credit reversed: $2.00", "Pending credit reversal: $0.00"] },
    { name: "an unassigned invoice number", receipt: { ...refunded, invoice_number: null }, shows: ["Invoice number not assigned · Partially refunded · Sandbox"] },
  ];
  for (const testCase of receipts) {
    receipt = testCase.receipt;
    await history.getByRole("button", { name: "View receipt", exact: true }).click();
    if (!testCase.shows) {
      await expect(history.getByRole("alert"), testCase.name).toBeVisible();
      await expect(shown, testCase.name).toHaveCount(0);
      continue;
    }
    for (const fact of testCase.shows) await expect(shown, testCase.name).toContainText(fact);
    await expect(history.getByRole("alert"), testCase.name).toHaveCount(0);
    await expect(shown, testCase.name).not.toContainText("earnings");
  }
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    await expect(shown).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `page width at ${width}px`).toBeLessThanOrEqual(width);
  }
});

test("Paddle invoices open the portal session in a new tab and close the tab when the session fails", async ({ page, context }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const portalSession = url => ({ json: { provider: "paddle", environment: "sandbox", url } });
  let session = portalSession("https://customer-portal.paddle.com/routine-fixture?session=1");
  await context.route("https://customer-portal.paddle.com/**", route => route.fulfill({ body: "<h1>Controlled Paddle invoice portal</h1>", contentType: "text/html" }));
  await page.route(`${prepaid.accountPath}/payment-portal-sessions`, route => route.fulfill(session));
  await page.goto(baseURL + applicationPath);
  await openBillingHistory(page);
  const { history } = fundingCheckoutView(page, prepaid.accountID);
  const outcomes = [
    { name: "an open session", session, opens: true },
    { name: "unavailable payments", session: { status: 503, json: { error: { code: "funding_unavailable", detail: "private processor diagnostic" } } }, alert: "Payments are unavailable. Try again later." },
    { name: "a session outside HTTPS", session: portalSession("http://customer-portal.paddle.com/routine-fixture?session=2") },
  ];
  for (const outcome of outcomes) {
    session = outcome.session;
    const opening = page.waitForEvent("popup");
    await history.getByRole("button", { name: "Paddle invoices", exact: true }).click();
    const popup = await opening;
    if (outcome.opens) {
      await expect(popup.getByRole("heading"), outcome.name).toHaveText("Controlled Paddle invoice portal");
      await expect(history.getByRole("alert"), outcome.name).toHaveCount(0);
      await popup.close();
      continue;
    }
    if (!popup.isClosed()) await popup.waitForEvent("close");
    await expect(history.getByRole("alert"), outcome.name).toBeVisible();
    if (outcome.alert) await expect(history.getByRole("alert"), outcome.name).toHaveText(outcome.alert);
    await expect(history, outcome.name).not.toContainText("diagnostic");
  }
});

test("payment links leave the address before any external script runs and reach analytics without identifiers", async ({ context }) => {
  const continuation = { order_id: `funding-${"1".repeat(32)}`, transaction_id: `txn_${"2".repeat(26)}` };
  const entries = [{ entryPath: "/", authentication: "unauthenticated" }, { entryPath: applicationPath, authentication: "authenticated" }];
  for (const { entryPath, authentication } of entries) {
    const linked = source => `${baseURL}${entryPath}?source=${source}&funding_order_id=${continuation.order_id}&_ptxn=${continuation.transaction_id}#funding`;
    const offline = await context.newPage();
    // Only the document loads, so its inline capture alone must clean the address.
    await offline.route("**/*", route => route.request().resourceType() === "document" ? route.fallback() : route.abort());
    await offline.goto(linked("inline"));
    await expect(offline, entryPath).toHaveURL(`${baseURL}${entryPath}?source=inline#funding`);
    expect(await offline.evaluate(key => JSON.parse(sessionStorage.getItem(key)), paymentContinuationKey), entryPath).toEqual(continuation);
    await offline.close();
    const page = await context.newPage();
    await installAssetRoutes(page, { initialAuthStatus: authentication });
    await installManagementRoutes(page);
    for (const [name, pattern] of [["google", "https://www.googletagmanager.com/gtag/js?*"], ["loopaware", "https://loopaware.mprlab.com/pixel.js?*"]]) {
      await page.route(pattern, route => route.fulfill({ contentType: "application/javascript", body: `(window.analyticsURLs ||= {})[${JSON.stringify(name)}] = location.href;` }));
    }
    await page.goto(linked("return"));
    const cleanURL = `${baseURL}${entryPath}?source=return#funding`;
    await expect.poll(() => page.evaluate(() => window.analyticsURLs), entryPath).toEqual({ google: cleanURL, loopaware: cleanURL });
    await expect(page, entryPath).toHaveURL(cleanURL);
    await page.close();
  }
});

test("a payment link opens its transaction once with the account's Paddle settings and ignores events of other transactions", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const retained = checkout.add("pending");
  await page.goto(`${retained.link}&source=pilot`);
  await expect(view.paddle).toBeVisible();
  const cleanURL = `${baseURL}${applicationPath}?source=pilot`;
  await expect(page).toHaveURL(cleanURL);
  expect(await page.evaluate(() => {
    const { opened, initializations, initializedURL, token, environment } = window.paddleFixture;
    return { opened, initializations, initializedURL, token, environment };
  })).toEqual({
    opened: [{ transactionId: retained.transactionID, settings: { displayMode: "overlay", allowLogout: false, showAddDiscounts: false } }],
    initializations: 1, initializedURL: cleanURL, token: "test_billingwidgets", environment: "sandbox",
  });
  expect(await view.continuation()).toBeNull();
  expect(JSON.parse(await view.intent())).toMatchObject({ offer_code: "five", order_id: retained.order.id });
  await expect(view.funding.getByRole("link", { name: "Paddle Refund Policy", exact: true })).toHaveAttribute("href", "https://www.paddle.com/legal/refund-policy");
  // Paddle reports events of every transaction; only the open transaction can start a payment status check.
  await page.evaluate(transactionID => window.paddleFixture.emit({ name: "checkout.completed", data: { transaction_id: transactionID } }), `txn_${"z".repeat(26)}`);
  await expect(view.funding).toContainText("Checkout is open. Funds require server verification.");
  await page.getByRole("button", { name: "Complete controlled checkout", exact: true }).click();
  await expect(view.funding).toContainText("Waiting for verified payment. Checkout alone does not add funds.");
  await expect(page.locator('[data-funds-value="available_cents"]')).toHaveText("$4.99");
  expect(checkout.creationKeys).toEqual([]);
});

test("an invalid or foreign payment link shows an alert without loading checkout or creating an order", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const retained = checkout.add("pending");
  const links = [
    { name: "a different transaction", query: `funding_order_id=${retained.order.id}&_ptxn=txn_${"z".repeat(26)}` },
    { name: "a malformed transaction", query: `funding_order_id=${retained.order.id}&_ptxn=invalid` },
    { name: "a transaction without its order", query: `_ptxn=${retained.transactionID}` },
    { name: "an order without its transaction", query: `funding_order_id=${retained.order.id}` },
    { name: "a repeated transaction", query: `funding_order_id=${retained.order.id}&_ptxn=${retained.transactionID}&_ptxn=${retained.transactionID}` },
    { name: "an order that the account does not own", query: `funding_order_id=funding-${"0".repeat(32)}&_ptxn=${retained.transactionID}` },
  ];
  for (const { name, query } of links) {
    await page.goto(`${baseURL}${applicationPath}?${query}`);
    await expect(view.funding.getByRole("alert"), name).toBeVisible();
    await expect(view.funding, name).toHaveAttribute("aria-busy", "false");
    await expect(page, name).toHaveURL(`${baseURL}${applicationPath}`);
    expect(await view.continuation(), name).toBeNull();
    await expect(view.paddle, name).toHaveCount(0);
  }
  expect(checkout.sdkRequests).toBe(0);
  expect(checkout.creationKeys).toEqual([]);
});

test("a payment link for a verified order shows its status after the tenant loads and never opens checkout", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const paid = checkout.add("paid");
  const tenantRequested = Promise.withResolvers();
  const tenantLoaded = Promise.withResolvers();
  await page.route(`${baseURL}/api/management/tenants/*/connections`, async route => {
    tenantRequested.resolve();
    await tenantLoaded.promise;
    await route.fallback();
  });
  try {
    await page.goto(paid.link);
    await tenantRequested.promise;
    // The initial tenant load must not mount a checkout that its final render would replace.
    await expect(page.locator("connection-dashboard")).toHaveAttribute("aria-busy", "true");
    await expect(view.funding).toHaveCount(0);
  } finally {
    tenantLoaded.resolve();
  }
  await expect(view.funding).toContainText("Payment verified: paid. View its receipt in billing history.");
  expect(await view.continuation()).toBeNull();
  await page.goto(`${baseURL}${applicationPath}?funding_order_id=${paid.order.id}&_ptxn=txn_${"z".repeat(26)}`);
  await expect(view.funding.getByRole("alert")).toBeVisible();
  await expect(view.funding).not.toContainText("Payment verified");
  expect(await view.continuation()).toBeNull();
  expect(checkout.offersReads).toBe(0);
  expect(checkout.sdkRequests).toBe(0);
  await expect(view.paddle).toHaveCount(0);
});

test("a payment link keeps its retry through a temporary failure or a preparing order and opens once it resolves", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const retained = checkout.add("pending");
  const unavailable = key => ({
    interrupt: () => { checkout.overrides[key] = { status: 503, json: { error: { code: "funding_unavailable", detail: "controlled failure" } } }; },
    restore: () => { delete checkout.overrides[key]; },
    message: "Payments are unavailable. Try again later.",
  });
  const interruptions = [
    { name: "an unavailable order read", ...unavailable(`order:${retained.order.id}`) },
    { name: "an unavailable checkout read", ...unavailable(`checkout:${retained.order.id}`) },
    { name: "unavailable funding offers", ...unavailable("offers") },
    // The order read predates the checkout delivery that the checkout read already returns.
    { name: "an order read before checkout delivery", interrupt: () => { retained.order.state = "created"; }, restore: () => { retained.order.state = "pending"; },
      message: "Checkout is being prepared. Retry this payment link shortly." },
  ];
  for (const interruption of interruptions) {
    interruption.interrupt();
    await page.goto(retained.link);
    await expect(view.funding, interruption.name).toContainText(interruption.message);
    await expect(view.funding, interruption.name).toHaveAttribute("aria-busy", "false");
    expect(await view.continuation(), interruption.name).toEqual({ order_id: retained.order.id, transaction_id: retained.transactionID });
    await expect(view.paddle, interruption.name).toHaveCount(0);
    interruption.restore();
    await view.funding.getByRole("button", { name: "Retry payment link", exact: true }).click();
    await expect(view.paddle, interruption.name).toBeVisible();
    expect(await view.continuation(), interruption.name).toBeNull();
    expect(await view.opened(), interruption.name).toEqual([retained.transactionID]);
    await view.closePaddle();
    await view.setIntent(null);
  }
  expect(checkout.creationKeys).toEqual([]);
});

test("funding history continues each pending order only with open funding offers", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const first = checkout.add("pending");
  const second = checkout.add("pending");
  await page.goto(baseURL + applicationPath);
  await view.continueOrder(first);
  await expect(view.paddle).toBeVisible();
  await view.closePaddle();
  const firstIntent = await view.intent();
  expect(JSON.parse(firstIntent)).toMatchObject({ order_id: first.order.id });
  checkout.overrides.offers = { status: 503, json: { error: { code: "funding_unavailable", detail: "controlled closed funding" } } };
  await view.continueOrder(second);
  await expect(view.funding.getByRole("alert")).toHaveText("Payments are unavailable. Try again later.");
  await expect(view.paddle).toHaveCount(0);
  expect(await view.intent()).toBe(firstIntent);
  delete checkout.overrides.offers;
  await view.continueOrder(second);
  await expect(view.paddle).toBeVisible();
  expect(await view.opened()).toEqual([first.transactionID, second.transactionID]);
  expect(JSON.parse(await view.intent())).toMatchObject({ order_id: second.order.id });
  await view.closePaddle();
  await page.goto(first.link);
  await expect(view.paddle).toBeVisible();
  expect(await view.opened()).toEqual([first.transactionID]);
  await expect(view.funding.getByRole("button", { name: "Retry payment link", exact: true })).toHaveCount(0);
  expect(checkout.creationKeys).toEqual([]);
});

test("a payment continued from Billing history on a phone keeps its checkout controls in view", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 640 });
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const pending = checkout.add("pending");
  await page.goto(baseURL + applicationPath);
  await view.continueOrder(pending);
  await expect(view.paddle).toBeVisible();
  await view.closePaddle();
  await expect(view.funding.getByRole("button", { name: "Resume checkout", exact: true })).toBeInViewport();
});

test("a preparing order chosen from funding history replaces the saved order and stays resumable after reload", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const first = checkout.add("pending");
  const selected = checkout.add("created");
  await page.goto(first.link);
  await expect(view.paddle).toBeVisible();
  await view.closePaddle();
  const firstIntent = JSON.parse(await view.intent());
  await view.continueOrder(selected);
  await expect(view.funding).toContainText("Preparing checkout. Your funding order is retained.");
  const selectedIntent = await view.intent();
  expect(JSON.parse(selectedIntent)).toEqual({ key: expect.any(String), offer_code: "five", order_id: selected.order.id });
  expect(JSON.parse(selectedIntent).key).not.toBe(firstIntent.key);
  // Reload while the order is still preparing; the selection must stay resumable.
  await page.reload();
  const resume = view.funding.getByRole("button", { name: "Resume checkout", exact: true });
  await expect(resume).toBeEnabled();
  expect(await view.intent()).toBe(selectedIntent);
  selected.order.state = "pending";
  await resume.click();
  await expect(view.paddle).toBeVisible();
  expect(await view.opened()).toEqual([selected.transactionID]);
  expect(checkout.creationKeys).toEqual([]);
});

test("an unresolved funding request keeps its key while other payment links resolve and completes once retried", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const finishRequest = "Finish the retained funding request before continuing another payment.";
  checkout.loseCreationResponses = 1;
  await page.goto(baseURL + applicationPath);
  await view.funding.getByRole("button", { name: "Add funds", exact: true }).click();
  await view.funding.getByRole("button", { name: "Add $5.00", exact: true }).click();
  await expect(view.funding.getByRole("alert")).toBeVisible();
  const original = await view.intent();
  const { key } = JSON.parse(original);
  expect(JSON.parse(original)).toEqual({ key, offer_code: "five", order_id: null });
  const lost = checkout.created.get(key);
  const preparing = checkout.add("created");
  const paid = checkout.add("paid");
  const pending = checkout.add("pending");
  await page.reload();
  // Neither a preparing history order nor another link may displace the unresolved creation key.
  await view.continueOrder(preparing);
  await expect(view.funding).toContainText(finishRequest);
  expect(await view.intent()).toBe(original);
  // The verified order is beyond the first history page, and its link still resolves.
  checkout.historyPageSize = 1;
  await page.goto(paid.link);
  await expect(view.funding).toContainText("Payment verified: paid");
  await view.showHistory();
  await expect(view.history.getByRole("button", { name: "Load more payments", exact: true })).toBeVisible();
  await expect(view.history.locator(`[data-payment-order="${paid.order.id}"]`)).toHaveCount(0);
  expect(await view.intent()).toBe(original);
  await page.goto(pending.link);
  await expect(view.funding).toContainText(finishRequest);
  await expect(view.funding.getByRole("button", { name: "Retry payment link", exact: true })).toBeVisible();
  await expect(view.paddle).toHaveCount(0);
  expect(await view.intent()).toBe(original);
  await view.funding.getByRole("button", { name: "Retry funding request", exact: true }).click();
  await expect(view.paddle).toBeVisible();
  expect(checkout.creationKeys).toEqual([key, key]);
  expect(await view.opened()).toEqual([lost.transactionID]);
  await view.closePaddle();
  lost.order.state = "paid";
  await view.funding.getByRole("button", { name: "Check payment status", exact: true }).click();
  await expect(view.funding).toContainText("Payment verified: paid");
  expect(await view.intent()).toBeNull();
  await view.funding.getByRole("button", { name: "Retry payment link", exact: true }).click();
  await expect(view.paddle).toBeVisible();
  expect(await view.opened()).toEqual([lost.transactionID, pending.transactionID]);
  const linked = await view.intent();
  expect(JSON.parse(linked)).toMatchObject({ offer_code: "five", order_id: pending.order.id });
  await view.closePaddle();
  await page.goto(pending.link);
  await expect(view.paddle).toBeVisible();
  expect(await view.intent()).toBe(linked);
  expect(checkout.creationKeys).toEqual([key, key]);
});

test("a payment link for another order leaves the open checkout and its saved order intact", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  await page.goto(baseURL + applicationPath);
  await view.funding.getByRole("button", { name: "Add funds", exact: true }).click();
  await view.funding.getByRole("button", { name: "Add $5.00", exact: true }).click();
  await expect(view.paddle).toBeVisible();
  const [own] = checkout.created.values();
  const original = await view.intent();
  await view.closePaddle();
  const other = checkout.add("pending");
  checkout.overrides[`checkout:${other.order.id}`] = { status: 503, json: { error: { code: "funding_unavailable", detail: "controlled failure" } } };
  await page.goto(other.link);
  const retryLink = view.funding.getByRole("button", { name: "Retry payment link", exact: true });
  await expect(retryLink).toBeVisible();
  await expect(view.funding).toHaveAttribute("aria-busy", "false");
  delete checkout.overrides[`checkout:${other.order.id}`];
  await view.funding.getByRole("button", { name: "Resume checkout", exact: true }).click();
  await expect(view.paddle).toBeVisible();
  expect(await view.opened()).toEqual([own.transactionID]);
  other.order.state = "paid";
  // The modal Paddle overlay covers the page, so the retry reaches its control through a dispatched click.
  await retryLink.dispatchEvent("click");
  await expect(view.funding).toContainText("Payment verified: paid");
  await expect(view.funding).toHaveAttribute("aria-busy", "false");
  await expect(view.paddle).toBeVisible();
  expect(await view.opened()).toEqual([own.transactionID]);
  expect(await view.intent()).toBe(original);
});

test("a malformed saved funding intent blocks link and history continuation without loading checkout", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const retained = checkout.add("pending");
  const malformed = ' { "key" : "unusable", "offer_code" : "five", "order_id" : null } ';
  const candidate = { order_id: retained.order.id, transaction_id: retained.transactionID };
  const entries = [
    { name: "a payment link", open: () => page.goto(retained.link) },
    { name: "funding history", open: async () => {
      await page.goto(baseURL + applicationPath);
      await expect(view.funding.getByRole("alert")).toBeVisible();
      await page.evaluate(([key, value]) => sessionStorage.setItem(key, value), [paymentContinuationKey, JSON.stringify(candidate)]);
      await view.continueOrder(retained);
    } },
  ];
  await page.goto(baseURL + applicationPath);
  for (const entry of entries) {
    await view.setIntent(malformed);
    await entry.open();
    await expect(view.funding.getByRole("alert"), entry.name).toBeVisible();
    await expect(view.funding, entry.name).toHaveAttribute("aria-busy", "false");
    expect(await view.intent(), entry.name).toBe(malformed);
    expect(await view.continuation(), entry.name).toEqual(candidate);
    await expect(view.paddle, entry.name).toHaveCount(0);
  }
  expect(checkout.offersReads).toBe(0);
  expect(checkout.sdkRequests).toBe(0);
  expect(checkout.creationKeys).toEqual([]);
});

test("checkout re-checks the address for payment identifiers at the Paddle script boundary", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  const unverifiedLink = "The payment link could not be verified. Reopen this page before checkout.";
  const retained = checkout.add("pending");
  await page.goto(baseURL + applicationPath);
  const placeIdentifiers = () => page.evaluate(search => history.replaceState(history.state, "", search), `?funding_order_id=${retained.order.id}&_ptxn=txn_${"z".repeat(26)}`);
  // Identifiers that reach the address after the early capture stop checkout before the script downloads.
  await placeIdentifiers();
  await view.continueOrder(retained);
  await expect(view.funding.getByRole("alert")).toHaveText(unverifiedLink);
  expect(checkout.sdkRequests).toBe(0);
  await page.evaluate(() => history.replaceState(history.state, "", location.pathname));
  // Identifiers that reach the address during the download stop checkout before Paddle initializes.
  const download = checkout.holdSDK();
  await view.funding.getByRole("button", { name: "Resume checkout", exact: true }).click();
  try {
    await download.started;
    await placeIdentifiers();
  } finally {
    download.release();
  }
  await expect(view.funding).toHaveAttribute("aria-busy", "false");
  await expect(view.funding.getByRole("alert")).toHaveText(unverifiedLink);
  expect(checkout.sdkRequests).toBe(1);
  expect(await page.evaluate(() => ({ initializations: window.paddleFixture.initializations, opened: window.paddleFixture.opened }))).toEqual({ initializations: 0, opened: [] });
  await expect(view.paddle).toHaveCount(0);
});

test("a retained checkout resumes its own transaction only with open funding offers and a loaded Paddle script", async ({ page }) => {
  const prepaid = await installPrepaidAccountRoutes(page);
  const checkout = await installFundingCheckoutRoutes(page, prepaid.accountPath);
  const view = fundingCheckoutView(page, prepaid.accountID);
  await page.goto(baseURL + applicationPath);
  await view.funding.getByRole("button", { name: "Add funds", exact: true }).click();
  await view.funding.getByRole("button", { name: "Add $5.00", exact: true }).click();
  await expect(view.paddle).toBeVisible();
  const [own] = checkout.created.values();
  await view.closePaddle();
  await expect(view.funding).toContainText("Checkout closed. You can resume this payment or check its status.");
  const intent = await view.intent();
  const resume = view.funding.getByRole("button", { name: "Resume checkout", exact: true });
  const interruptions = [
    { name: "closed funding offers", alert: "Payments are unavailable. Try again later.",
      interrupt: async () => { checkout.overrides.offers = { status: 503, json: { error: { code: "funding_unavailable", detail: "controlled closed funding" } } }; },
      restore: () => { delete checkout.overrides.offers; } },
    { name: "a failed Paddle script download", alert: "Unable to complete checkout. Retry this funding request or check its payment status.",
      interrupt: async () => { checkout.blockSDK = true; await page.reload(); },
      restore: () => { checkout.blockSDK = false; } },
  ];
  for (const interruption of interruptions) {
    await interruption.interrupt();
    const opened = await view.opened();
    await resume.click();
    await expect(view.funding.getByRole("alert"), interruption.name).toHaveText(interruption.alert);
    await expect(view.paddle, interruption.name).toHaveCount(0);
    expect(await view.opened(), interruption.name).toEqual(opened);
    expect(await view.intent(), interruption.name).toBe(intent);
    interruption.restore();
    await resume.click();
    await expect(view.paddle, interruption.name).toBeVisible();
    await expect(view.funding.getByRole("alert"), interruption.name).toHaveCount(0);
    expect(await view.opened(), interruption.name).toEqual([...opened, own.transactionID]);
    expect(await page.evaluate(() => window.paddleFixture.initializations), interruption.name).toBe(1);
    await view.closePaddle();
  }
  const retainedRow = { "retained checkout": ['funding-checkout [data-funding-action="resume"]', 'funding-checkout [data-funding-action="status"]'] };
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    const snapshot = await controlLayoutSnapshot(page, retainedRow);
    expectControlRow("wrap", `retained checkout at ${width}px`, snapshot.rows["retained checkout"]);
    expect(snapshot.scrollWidth, `page width at ${width}px`).toBeLessThanOrEqual(width);
  }
  own.order.state = "failed";
  await view.funding.getByRole("button", { name: "Check payment status", exact: true }).click();
  await expect(view.funding).toContainText("Payment failed. You can add funds again.");
  expect(await view.intent()).toBeNull();
  await view.showHistory();
  await expect(view.history.locator(`[data-payment-order="${own.order.id}"]`)).toContainText("Failed");
  await expect(view.history.getByRole("button", { name: "Continue payment", exact: true })).toHaveCount(0);
  expect(await view.intent()).toBeNull();
  expect(checkout.creationKeys).toHaveLength(1);
});

test("B395 keeps the creation notice for a connection that is not attached", async ({ page }) => {
  const profile = managementProfile();
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
  const openai = profile.providers.find((provider) => provider.id === "openai");
  await page.route(`${baseURL}/api/management/connections`, async (route) => {
    if (route.request().method() !== "POST") {
      await route.fallback();
      return;
    }
    await route.fulfill({ status: 201, json: {
      id: fixtureConnectionID(profile, "openai-spare"), name: "Spare OpenAI", provider: "openai", version: 1, tenant_ids: [],
      fields: openai.fields, created_at: profile.tenant.created_at, updated_at: profile.tenant.updated_at,
    } });
  });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", { name: "Create connection", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Create connection" });
  await dialog.getByRole("textbox", { name: "Connection name" }).fill("Spare OpenAI");
  await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("openai");
  await dialog.getByLabel("OpenAI API key", { exact: true }).fill("sk-spare-openai");
  await dialog.getByRole("checkbox", { name: "Connect to Default" }).uncheck();
  await dialog.getByRole("button", { name: "Create connection", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(dashboard.getByRole("status")).toHaveText("Connection created. Use Connect to attach it to this tenant.");
});

test("B395 reports the attachment when the reload after creation fails", async ({ page }) => {
  const profile = managementProfile();
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profile, savedProviderIDs: ["openai"] });
  const openai = profile.providers.find((provider) => provider.id === "openai");
  let created = false;
  await page.route(`${baseURL}/api/management/connections`, async (route) => {
    if (route.request().method() === "POST") {
      created = true;
      await route.fulfill({ status: 201, json: {
        id: fixtureConnectionID(profile, "openai-spare"), name: "Spare OpenAI", provider: "openai", version: 1, tenant_ids: [],
        fields: openai.fields, created_at: profile.tenant.created_at, updated_at: profile.tenant.updated_at,
      } });
      return;
    }
    if (created) {
      await route.fulfill({ status: 500, json: { error: { code: "internal_error", message: "Reload failed." } } });
      return;
    }
    await route.fallback();
  });
  await page.route(`${baseURL}${managementDefaultTenantPath}/connections/openai`, async (route) => {
    await route.fulfill({ json: profile });
  });
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", { name: "Create connection", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Create connection" });
  await dialog.getByRole("textbox", { name: "Connection name" }).fill("Spare OpenAI");
  await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("openai");
  await dialog.getByLabel("OpenAI API key", { exact: true }).fill("sk-spare-openai");
  await dialog.getByRole("button", { name: "Create connection", exact: true }).click();
  await expect(dialog).toBeHidden();
  const alert = dashboard.getByRole("alert");
  await expect(alert).toContainText("Connection created and connected to Default.");
  await expect(alert).toContainText("The change failed (500).");
  await expect(alert).not.toContainText("Use Connect");
});

test("Vertex connection setup exposes the project-scoped BYOK fields", async ({ page }) => {
  const catalog = loadYAML(await readFile(path.join(protocolRoot, "providers.yml"), "utf8"));
  const profile = managementProfile();
  const gemini = profile.providers.find((provider) => provider.id === "gemini");
  for (const id of ["vertex", "vertex-project"]) {
    const vertex = catalog.providers.find((provider) => provider.id === id);
    profile.providers.push({
      ...gemini,
      id: vertex.id,
      label: vertex.label,
      api_service_label: vertex.api_service_label,
      key_acquisition_url: vertex.key_acquisition_url,
      fields: vertex.fields.map((field) => ({
        ...field,
        configured: false,
        ...(field.secret ? {} : { value: field.default }),
      })),
    });
  }
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profile });
  const submitted = [];
  await page.route(`${baseURL}/api/management/connections`, async (route) => {
    if (route.request().method() !== "POST") {
      await route.fallback();
      return;
    }
    submitted.push(route.request().postDataJSON());
    await route.fulfill({ status: 422, body: "provider_key_rejected" });
  });
  await page.goto(baseURL + applicationPath);
  await page.locator("connection-dashboard").getByRole("button", { name: "Create connection", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Create connection" });
  await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("vertex");
  const link = dialog.getByRole("link", { name: "Get Vertex AI credentials ↗", exact: true });
  await expect(link).toHaveAttribute("href", "https://console.cloud.google.com/agent-platform/studio/settings/api-keys");
  await expect(link).toHaveAttribute("target", "_blank");
  await expect(link).toHaveAttribute("rel", "noopener noreferrer");
  await expect(dialog.getByLabel("Project URL", { exact: true })).toHaveCount(0);
  await dialog.getByRole("combobox", { name: "Provider", exact: true }).selectOption("vertex-project");
  const key = dialog.getByLabel("API key", { exact: true });
  const projectURL = dialog.getByLabel("Project URL", { exact: true });
  await expect(key).toHaveAttribute("type", "password");
  await expect(projectURL).toHaveAttribute("type", "url");
  await expect(projectURL).toHaveAttribute("required", "");
  await expect(projectURL).toHaveValue("");
  const url = fixtureProviderSettingValue("vertex-project", { id: "project_base_url" });
  await dialog.getByRole("textbox", { name: "Connection name" }).fill("Customer project");
  await key.fill("fixture-project-api-key");
  await projectURL.fill(url);
  await dialog.getByRole("button", { name: "Create connection", exact: true }).click();
  await expect.poll(() => submitted).toMatchObject([{
    provider: "vertex-project",
    fields: { api_key: "fixture-project-api-key", project_base_url: url },
  }]);

});

test("connection setup uses each provider's required catalog fields", async ({ page }) => {
  const profile=managementProfile();
  await installAssetRoutes(page);
  await installManagementRoutes(page,{profile});
  await page.goto(baseURL+applicationPath);
  await page.locator("connection-dashboard").getByRole("button",{name:"Create connection",exact:true}).click();
  const dialog=page.getByRole("dialog",{name:"Create connection"});
  await dialog.getByRole("textbox",{name:"Connection name"}).fill("My provider connection");
  for(const provider of profile.providers) {
    await dialog.getByRole("combobox",{name:"Provider",exact:true}).selectOption(provider.id);
    if (provider.id === "dashscope") {
      await expect(dialog.getByRole("combobox", { name: "Provider", exact: true }).locator("option:checked")).toHaveText("Alibaba Cloud");
      await expect(dialog.getByLabel("Alibaba Cloud API key", { exact: true })).toBeVisible();
      await expect(dialog.getByLabel("Alibaba Cloud API URL", { exact: true })).toBeVisible();
      await expect(dialog.getByRole("link", { name: "Get Alibaba Cloud credentials ↗", exact: true })).toHaveAttribute("href", "https://www.alibabacloud.com/help/en/model-studio/get-api-key");
    }
    await expect(dialog.locator("[data-credential-fields] input")).toHaveCount(provider.fields.length);
    for(const field of provider.fields) {
      const input=dialog.locator(`[name="field-${field.id}"]`);
      expect(await input.evaluate(element=>element.required)).toBe(field.required);
      await expect(input).toHaveAttribute("type",field.secret?"password":field.type==="url"?"url":"text");
    }
    await expect(dialog.getByRole("link",{name:/credentials/})).toHaveAttribute("href",provider.key_acquisition_url);
    await expect(dialog.getByRole("textbox",{name:"Connection name"})).toHaveValue("My provider connection");
  }
});


test("connection models show the effective provider defaults and the tenant defaults", async ({ page }) => {
  const profile = managementProfile();
  const xai = profile.providers.find(provider => provider.id === "xai");
  xai.text_models.push({ id: "grok-4.5" });
  xai.text_model = "grok-4.5";
  await installAssetRoutes(page);
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai", "xai"]});
  await installConnectionInventoryRoute(page, () => [profile], body => ({
    ...body,
    providers: body.providers.map(provider => ({...provider, text_model: provider.text_default_model})),
  }));
  await page.setViewportSize({width: 468, height: 700});
  await page.goto(baseURL + applicationPath);

  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", {name: "Default xAI", exact: true}).click();
  const override = dashboard.locator('[data-model="grok-4.5"]');
  const catalogDefault = dashboard.locator('[data-model="grok-4.3"]');
  const transcriptionDefault = dashboard.locator('[data-model="xai-stt"]');
  await expect(override.getByText("Provider text default", {exact: true})).toBeVisible();
  await expect(override).not.toHaveClass(/selected/);
  await expect(catalogDefault).toBeVisible();
  await expect(catalogDefault).not.toContainText("Provider text default");
  await expect(transcriptionDefault).toContainText("Provider transcription default");
  await expect(dashboard.locator("[data-model]").getByText(/^★/u)).toHaveCount(0);

  await page.setViewportSize({width: 320, height: 700});
  await dashboard.getByRole("button", {name: "Default OpenAI", exact: true}).click();
  const sharedDefault = dashboard.locator('[data-model="gpt-6.2-sol"]');
  await expect(sharedDefault.getByText("Provider text default", {exact: true})).toBeVisible();
  await expect(sharedDefault.getByText("★ Text default", {exact: true})).toBeVisible();
  await expect(sharedDefault).toHaveClass(/selected/);
  const {scrollWidth, clientWidth} = await sharedDefault.evaluate(row => ({
    scrollWidth: row.scrollWidth, clientWidth: row.clientWidth,
  }));
  expect(scrollWidth).toBe(clientWidth);
});

test("connection model provider defaults follow automatic profile refresh", async ({ page }) => {
  await page.clock.install();
  await installAssetRoutes(page);
  const profile = managementProfile();
  const xai = profile.providers.find(provider => provider.id === "xai");
  xai.text_models.push({id: "grok-4.5"});
  await installManagementRoutes(page, {profile, savedProviderIDs: ["openai", "xai"]});
  await page.setViewportSize({width: 468, height: 700});
  await page.goto(baseURL + applicationPath);

  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", {name: "Default xAI", exact: true}).click();
  const initialDefault = dashboard.locator('[data-model="grok-4.3"]');
  const newDefault = dashboard.locator('[data-model="grok-4.5"]');
  await expect(initialDefault.getByText("Provider text default", {exact: true})).toBeVisible();
  await initialDefault.focus();

  xai.text_model = "grok-4.5";
  await page.clock.fastForward(30_001);

  await expect(newDefault.getByText("Provider text default", {exact: true})).toBeVisible();
  await expect(initialDefault.getByText("Provider text default", {exact: true})).toHaveCount(0);
  await expect(initialDefault).toBeFocused();
  await expect(dashboard.locator('[data-model="xai-stt"]')).toContainText("Provider transcription default");
});

test("model previews require an explicit save and preserve the other capability default", async ({ page }) => {
  const mutations = [];
  const profile = managementProfile();
  profile.providers.push({
    id: "dictator", label: "Dictator", api_service_label: "Dictator API", key_acquisition_url: "https://dictator.example/setup",
    aliases: [], configured: true, capabilities: ["speech_generation"], resources: ["voices"], services: [], model_families: [{id:"pocket-tts",label:"Pocket TTS"}],
    fields: [{id:"grpc_address",label:"gRPC address",kind:"setting",type:"grpc_target",required:true,default:"",secret:false,validation:{},configured:true,value:"localhost:50051"}],
    text_model: "", system_prompt: "", text_default_model: "", text_models: [], supports_dictation: false, transcription_models: [],
    supports_speech: true, speech_default_model: "pocket-tts", speech_models: ["pocket-tts"], prepaid_offerings: [],
  });
  profile.tenant.defaults.speech_provider = "dictator";
  profile.tenant.defaults.speech_model = "pocket-tts";
  page.on("request", request => { if(request.url().endsWith("/defaults"))mutations.push(request.postDataJSON()); });
  await installAssetRoutes(page);
  await installManagementRoutes(page,{profile,savedProviderIDs:["openai","deepseek","xai","dictator"]});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"Default DeepSeek",exact:true}).click();
  await dashboard.locator('[data-model="deepseek-flash"]').click();
  await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
  await dashboard.getByRole("textbox",{name:"Tenant system prompt",exact:true}).fill("Use tenant guidance.");
  await page.keyboard.press("Tab");
  expect(mutations).toHaveLength(0);
  await expect(dashboard.locator('[data-model="deepseek-flash"]')).not.toContainText("★ Text default");
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await expect(dashboard.locator('[data-model="deepseek-flash"]')).toContainText("★ Text default");
  expect(mutations[0]).toMatchObject({provider:"deepseek",model:"deepseek-flash",transcription_provider:"openai",transcription_model:"gpt-transcribe",system_prompt:"Use tenant guidance."});
  await dashboard.getByRole("button",{name:"Default xAI",exact:true}).click();
  await dashboard.locator('[data-model="xai-stt"]').click();
  expect(mutations).toHaveLength(1);
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await expect(dashboard.locator('[data-model="xai-stt"]')).toContainText("★ Transcription default");
  expect(mutations[1]).toMatchObject({provider:"deepseek",model:"deepseek-flash",transcription_provider:"xai",transcription_model:"xai-stt",system_prompt:"Use tenant guidance."});
  for (const mutation of mutations) {
    expect(mutation).toMatchObject({speech_provider:"dictator",speech_model:"pocket-tts"});
    expect(mutation).not.toHaveProperty("dictation_provider");
    expect(mutation).not.toHaveProperty("dictation_model");
  }
  await dashboard.getByRole('button', {name:'Default Dictator', exact:true}).click();
  await expect(dashboard.locator('[data-model="pocket-tts"]')).toContainText('Provider speech default');
  await dashboard.locator('[data-model="pocket-tts"]').click();
  await expect(dashboard.getByRole('button', {name:'Use as default', exact:true})).toBeVisible();
  await expect(dashboard.locator('[data-default-form]')).toContainText('speech default');
  await page.reload();
  await dashboard.getByRole("button",{name:"Default DeepSeek",exact:true}).click();
  await expect(dashboard.locator('[data-model="deepseek-flash"]')).toContainText("★ Text default");
});


test("Qwen 3.8 Flash selection persists after reload and preserves defaults until selected", async ({ page }) => {
  const profile = managementProfile();
  const alibaba = profile.providers.find(provider => provider.id === "dashscope");
  if (!alibaba) throw new Error("management_fixture_provider_missing:dashscope");
  alibaba.text_models.push({id:"qwen3.8-flash", reasoning_effort:{adapter:"dashscope_responses", efforts:["none", "low", "medium", "xhigh"]}});
  const originalDefaults = structuredClone(profile.tenant.defaults);
  await installAssetRoutes(page);
  await installManagementRoutes(page, {profile, savedProviderIDs:["openai", "dashscope"]});
  await page.goto(baseURL + applicationPath);
  const dashboard = page.locator("connection-dashboard");
  await dashboard.getByRole("button", {name:"Default Alibaba Cloud", exact:true}).click();
  await dashboard.locator('[data-model="qwen3.8-flash"]').click();
  expect(profile.tenant.defaults).toEqual(originalDefaults);
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await expect(dashboard.locator('[data-model="qwen3.8-flash"]')).toContainText("★ Text default");
  expect(profile.tenant.defaults).toMatchObject({
    ...originalDefaults, provider:"dashscope", model:"qwen3.8-flash",
  });
  await page.reload();
  await dashboard.getByRole("button", {name:"Default Alibaba Cloud", exact:true}).click();
  await expect(dashboard.locator('[data-model="qwen3.8-flash"]')).toContainText("★ Text default");
  const active27B = dashboard.locator('[data-model="qwen3.8-27b"]');
  await expect(active27B).toHaveCount(1);
  await expect(active27B).not.toContainText("★ Text default");
  for (const model of ["qwen3.8-max", "qwen3.8-max-0902", "qwen3.8-2.4t-a95b"]) {
    await expect(dashboard.locator(`[data-model="${model}"]`)).toHaveCount(0);
  }
});

test("Gemini dictation default preserves the text default after reload", async ({ page }) => {
  const profile=managementProfile();
  await installAssetRoutes(page);
  await installManagementRoutes(page,{profile,savedProviderIDs:["openai","gemini"]});
  await page.goto(baseURL + applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"Default Gemini",exact:true}).click();
  await selectModelTask(dashboard, 'transcription');
  const model=profile.providers.find(provider=>provider.id==="gemini").transcription_models[0];
  await dashboard.locator(`[data-model="${model}"]`).click();
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await expect(dashboard.locator(`[data-model="${model}"]`)).toContainText("★ Transcription default");
  expect(profile.tenant.defaults).toMatchObject({provider:"openai",model:"gpt-6.2-sol",transcription_provider:"gemini",transcription_model:model});
  await page.reload();
  await dashboard.getByRole("button",{name:"Default Gemini",exact:true}).click();
  await selectModelTask(dashboard, 'transcription');
  await expect(dashboard.locator(`[data-model="${model}"]`)).toContainText("★ Transcription default");
});


test("models require a connection and unavailable dictation has no save action", async ({ page }) => {
  await installAssetRoutes(page);
  const primary=managementTenantProfile("tenant_1","Default");
  for (const provider of primary.providers) {
    if (provider.id!=="deepseek") clearFixtureProviderConnection(provider);
  }
  reconcileManagementProfileRoutingDefaults(primary);
  const secondary=managementTenantProfile("tenant_2","Research");
  for (const provider of secondary.providers) clearFixtureProviderConnection(provider);
  reconcileManagementProfileRoutingDefaults(secondary);
  await installMultiTenantRoutes(page,{profiles:[primary,secondary]});
  await page.goto(baseURL + applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await expect(dashboard.locator("[data-connection]")).toHaveCount(1);
  await expect(dashboard.locator('[data-task="transcription"]')).toHaveCount(0);
  await expect(dashboard.getByRole("button",{name:"Use as default",exact:true})).toHaveCount(0);
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await dashboard.locator("[data-connection]").click();
  await expect(dashboard).toContainText("Connect to choose models.");
  await expect(dashboard.locator("[data-model]")).toHaveCount(0);
});


test("pending default saves retain tenant context and reject duplicate submissions", async ({ page }) => {
  let releaseSave, saveStarted;
  const released=new Promise(resolve=>{releaseSave=resolve;});
  const started=new Promise(resolve=>{saveStarted=resolve;});
  let attempts=0;
  await installAssetRoutes(page);
  await installMultiTenantRoutes(page);
  await page.route(`${baseURL}${managementDefaultTenantPath}/defaults`,async route=>{
    attempts++;saveStarted();await released;await route.fallback();
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.locator('[data-model="gpt-6-sol"]').click();
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await started;
  await expect(dashboard).toHaveAttribute("aria-busy","true");
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await dashboard.locator('[data-tenant="tenant_2"]').click();
  await expect(dashboard.locator('[data-tenant="tenant_1"]')).toHaveAttribute("aria-pressed","true");
  expect(attempts).toBe(1);
  releaseSave();
  await expect(dashboard.locator('[data-model="gpt-6-sol"]')).toContainText("★ Text default");
  await expect(dashboard).toHaveAttribute("aria-busy","false");
});


test("failed model default saves preserve the draft and saved route for retry", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  let attempts=0;
  await page.route(`${baseURL}${managementDefaultTenantPath}/defaults`,async route=>{
    attempts++;
    if(attempts===1)await route.fulfill({status:409,json:{error:{code:"managed_connection_conflict"}}});
    else await route.fallback();
  });
  await page.goto(baseURL + applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.locator('[data-model="gpt-6-sol"]').click();
  await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
  await dashboard.getByRole("textbox",{name:"Tenant system prompt",exact:true}).fill("Keep my draft after a failed save.");
  await dashboard.getByRole("combobox",{name:"Reasoning effort"}).selectOption("high");
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await expect(dashboard.getByRole("alert")).toBeVisible();
  await expect(dashboard.getByRole("textbox",{name:"Tenant system prompt",exact:true})).toHaveValue("Keep my draft after a failed save.");
  await expect(dashboard.getByRole("combobox",{name:"Reasoning effort"})).toHaveValue("high");
  await expect(dashboard.locator('[data-model="gpt-6.2-sol"]')).toContainText("★ Text default");
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await expect(dashboard.locator('[data-model="gpt-6-sol"]')).toContainText("★ Text default");
  expect(attempts).toBe(2);
});


test("session cleanup cancels a pending explicit default save", async ({ page }) => {
  let releaseSave, saveStarted;
  const released=new Promise(resolve=>{releaseSave=resolve;});
  const started=new Promise(resolve=>{saveStarted=resolve;});
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.route(`${baseURL}${managementDefaultTenantPath}/defaults`,async route=>{
    saveStarted();await released;await route.fulfill({json:managementProfile()});
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.locator('[data-model="gpt-6-sol"]').click();
  await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
  await started;
  const cancelled=page.waitForEvent("requestfailed",request=>request.url().endsWith("/defaults"));
  await page.evaluate(()=>{
    sessionStorage.setItem("llm-proxy-test-auth-status","unauthenticated");
    document.dispatchEvent(new CustomEvent("mpr-ui:auth:unauthenticated"));
  });
  await cancelled;
  releaseSave();
  await expect(page).toHaveURL(baseURL+"/");
  await expect(dashboard).toHaveCount(0);
});


test("reasoning effort follows exact models and persists only after an explicit save", async ({ page }) => {
  const mutations=[];
  page.on("request",request=>{if(request.url().endsWith("/defaults"))mutations.push(request.postDataJSON());});
  await installAssetRoutes(page);
  await installManagementRoutes(page,{savedProviderIDs:["openai","deepseek","meta","moonshot","anthropic","gemini"]});
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  const effort=dashboard.getByRole("combobox",{name:"Reasoning effort"});
  for(const [connection,model,efforts] of [
    ["Gemini","gemini-3.6-flash",["minimal","low","medium","high"]],
    ["Gemini","gemini-3.8-flash",["low","medium","high"]],
    ["Moonshot","kimi-k2.6",[]],
    ["Moonshot","kimi-k3",["low","high","max"]],
    ...publicCapabilities.offerings
      .filter(offering => offering.provider === "openai" && offering.capabilities.includes("text"))
      .map(offering => ["OpenAI",offering.model,offering.reasoning_efforts]),
    ["Meta","muse-spark-1.3",["minimal","low","medium","high","xhigh","max"]],
    ["DeepSeek","deepseek-flash",["none","low","high","max"]],
    ["Anthropic","claude-sonnet-4-6",[]],
    ["Anthropic","claude-fable-5-1",["low","medium","high","xhigh","max"]],
    ["Anthropic","claude-opus-5",["low","medium","high","xhigh","max"]],
  ]) {
    await dashboard.getByRole("button",{name:`Default ${connection}`,exact:true}).click();
    await dashboard.locator(`[data-model="${model}"]`).click();
    const before=mutations.length;
    if(efforts.length) {
      await expect(effort.locator("option")).toHaveText(["Provider default",...efforts]);
      await effort.selectOption(efforts.at(-1));
    } else await expect(effort).toHaveCount(0);
    expect(mutations).toHaveLength(before);
    await dashboard.getByRole("button",{name:"Use as default",exact:true}).click();
    await expect(dashboard.locator(`[data-model="${model}"]`)).toContainText("★ Text default");
    expect(mutations.at(-1)).toMatchObject({model,reasoning_effort:efforts.at(-1)||""});
  }
  await page.setViewportSize({width:390,height:780});
  await dashboard.locator('[data-model="claude-opus-5"]').click();
  const box=await effort.boundingBox();
  expect(box).not.toBeNull();
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.x+box.width).toBeLessThanOrEqual(390);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  await page.reload();
  await dashboard.getByRole("button",{name:"Default Anthropic",exact:true}).click();
  await dashboard.locator('[data-model="claude-opus-5"]').click();
  await expect(effort).toHaveValue("max");
});


for (const [name, corrupt] of [
  ["unsafe credential URL", (body) => { body.providers[0].key_acquisition_url = "javascript:alert(1)"; }],
  ["invalid model catalog", (body) => { body.providers[0].text_models = null; }],
  ["malformed connection field", (body) => { body.connections[0].fields[0].label = null; }],
  ["exposed secret", (body) => { body.connections[0].fields[0].value = "secret-must-never-render"; }],
  ["unknown provider", (body) => { body.connections[0].provider = "unknown-provider"; }],
  ["duplicate connection", (body) => { body.connections.push(body.connections[0]); }],
  ["invalid version", (body) => { body.connections[0].version = 0; }],
  ["duplicate tenant assignment", (body) => { body.connections[0].tenant_ids.push(body.connections[0].tenant_ids[0]); }],
]) {
  test(`connection boundary rejects ${name}`, async ({ page }) => {
    await installAssetRoutes(page);
    await installManagementRoutes(page);
    await installConnectionInventoryRoute(page, () => [managementProfile()], (body) => { corrupt(body); return body; });
    await page.goto(`${baseURL}${applicationPath}`);
    await expect(page.locator("connection-dashboard").getByRole("alert")).toHaveText("App data integrity error");
    await expect(page.locator("connection-dashboard [data-connection]")).toHaveCount(0);
    await expect(page.locator("connection-dashboard")).not.toContainText("secret-must-never-render");
  });
}

for (const domains of [null, [], ["media"], ["text", "text"]]) {
  test(`dashboard rejects invalid offering domains ${JSON.stringify(domains)}`, async ({page}) => {
    await installAssetRoutes(page);
    await installManagementRoutes(page);
    const catalog=structuredClone(publicCapabilities);
    catalog.offerings[0].domains=domains;
    await page.route(`${baseURL}${publicCapabilitiesPath}`, route=>route.fulfill({json:catalog}));
    await page.goto(baseURL+applicationPath);
    await expect(page.locator('connection-dashboard').getByRole('alert')).toBeVisible();
    await expect(page.locator('connection-dashboard [data-model]')).toHaveCount(0);
  });
}

test("malformed routing-default profiles become app data integrity errors", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { malformedRoutingDefaults: true });

  await page.goto(`${baseURL}${applicationPath}`);

  await expect(page.locator("connection-dashboard").getByRole("alert")).toHaveText("App data integrity error");
  await expect(page.locator("connection-dashboard [data-model]")).toHaveCount(0);
});

test("malformed provider fields become app data integrity errors", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { malformedProviderField: true });

  await page.goto(`${baseURL}${applicationPath}`);

  await expect(page.locator("connection-dashboard").getByRole("alert")).toHaveText("App data integrity error");
  await expect(page.locator("connection-dashboard [data-model]")).toHaveCount(0);
});

test("invalid persisted routing-default profiles become app data integrity errors", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profileStatus: 500, profileError: "managed_routing_defaults_invalid" });

  await page.goto(`${baseURL}${applicationPath}`);

  await expect(page.locator("connection-dashboard").getByRole("alert")).toHaveText("App data integrity error");
  await expect(page.locator("connection-dashboard [data-model]")).toHaveCount(0);
});

test("public Log In authenticates through MPR UI before opening the app", async ({ page }) => {
  const accountRequests = [];
  const profileRequests = [];
  page.on("request", (request) => {
    if (request.url() === `${baseURL}/api/management/account`) {
      accountRequests.push(request);
    }
    if (request.url() === `${baseURL}${managementDefaultTenantPath}`) {
      profileRequests.push(request);
    }
  });
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await installManagementRoutes(page);

  await page.goto(baseURL);

  const logIn = page.getByRole("button", { name: "Log In" });
  await expect(logIn).toBeVisible();
  expect(accountRequests).toHaveLength(0);
  expect(profileRequests).toHaveLength(0);
  const landingHistoryLength = await page.evaluate(() => history.length);
  await logIn.click();
  await page.evaluate(() => window.__llmProxyMprAuthenticate());

  await expect(page).toHaveURL(`${baseURL}${applicationPath}`);
  expect(await page.evaluate(() => history.length)).toBe(landingHistoryLength);
  await expect(page.getByRole("heading", { name: "Tenants → connections → models" })).toBeVisible();
  await expect(page.locator("usage-metrics usage-card").first().locator("strong")).toHaveText("37");
  await expect.poll(() => profileRequests.length).toBeGreaterThanOrEqual(1);
});

test("a restored authenticated session replaces the anonymous landing with the app", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);

  await page.goto(baseURL);

  await expect(page).toHaveURL(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Tenants → connections → models" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Integrate once. Use the model that fits." })).toHaveCount(0);
});

test("startup reconciles MPR UI authentication after the lifecycle event has passed", async ({ page }) => {
  const profileRequests = [];
  page.on("request", (request) => {
    if (request.url() === `${baseURL}${managementDefaultTenantPath}`) {
      profileRequests.push(request);
    }
  });
  await installAssetRoutes(page, { emitInitialAuthEvent: false });
  await installManagementRoutes(page);

  await page.goto(`${baseURL}${applicationPath}`);

  await expect(page.locator("mpr-header")).toHaveAttribute("data-mpr-auth-status", "authenticated");
  await expect(page.getByRole("heading", { name: "Tenants → connections → models" })).toBeVisible();
  await expect.poll(() => profileRequests.length).toBeGreaterThanOrEqual(1);
});

test("blocked Alpine startup becomes an actionable application error", async ({ page }) => {
  const accountRequests = [];
  const blockedAlpineRequests = [];
  page.on("request", (request) => {
    if (request.url() === `${baseURL}/api/management/account`) {
      accountRequests.push(request);
    }
  });
  page.on("requestfailed", (request) => {
    if (request.url().includes("/alpinejs@3.17.1/dist/module.esm.js")) {
      blockedAlpineRequests.push(request);
    }
  });
  await page.addInitScript(() => {
    window.__llmProxyManagementReadyCount = 0;
    document.addEventListener("llm-proxy:management-ready", () => {
      window.__llmProxyManagementReadyCount += 1;
    });
  });
  await installAssetRoutes(page, { alpineModuleFailure: true });
  await installManagementRoutes(page);

  await page.goto(`${baseURL}${applicationPath}`);

  const failureSurface = page.getByRole("alert");
  await expect(failureSurface).toBeVisible();
  await expect(failureSurface).toBeFocused();
  await expect(failureSurface.getByText("Application startup")).toBeVisible();
  await expect(failureSurface.getByRole("heading", { name: "Unable to open LLM Proxy" })).toBeVisible();
  await expect(failureSurface).toContainText(
    "Your browser could not load the current application files. Allow this site and cdn.jsdelivr.net in browser controls, then reload.",
  );
  await expect(failureSurface.getByRole("button", { name: "Reload LLM Proxy" })).toBeVisible();
  await expect(page.locator("mpr-header")).toHaveAttribute("data-mpr-auth-status", "authenticated");
  await expect.poll(() => page.evaluate(() => window.__llmProxyManagementReadyCount)).toBe(1);
  expect(blockedAlpineRequests).toHaveLength(1);
  expect(accountRequests).toHaveLength(0);
});

test("incompatible cached application module becomes an actionable application error", async ({ page }) => {
  const accountRequests = [];
  page.on("request", (request) => {
    if (request.url() === `${baseURL}/api/management/account`) {
      accountRequests.push(request);
    }
  });
  await page.addInitScript(() => {
    window.__llmProxyManagementReadyCount = 0;
    document.addEventListener("llm-proxy:management-ready", () => {
      window.__llmProxyManagementReadyCount += 1;
    });
  });
  await installAssetRoutes(page, { backendModuleMismatch: true });
  await installManagementRoutes(page);

  await page.goto(`${baseURL}${applicationPath}`);

  const failureSurface = page.getByRole("alert");
  await expect(failureSurface).toBeVisible();
  await expect(failureSurface).toBeFocused();
  await expect(failureSurface.getByText("Application startup")).toBeVisible();
  await expect(failureSurface.getByRole("heading", { name: "Unable to open LLM Proxy" })).toBeVisible();
  await expect(failureSurface).toContainText(
    "Your browser could not load the current application files. Allow this site and cdn.jsdelivr.net in browser controls, then reload.",
  );
  await expect(failureSurface.getByRole("button", { name: "Reload LLM Proxy" })).toBeVisible();
  await expect(page.locator("mpr-header")).toHaveAttribute("data-mpr-auth-status", "authenticated");
  await expect.poll(() => page.evaluate(() => window.__llmProxyManagementReadyCount)).toBe(1);
  expect(accountRequests).toHaveLength(0);
});

test("dashboard recovers its rate-limited bootstrap after shared authentication without reloading", async ({ page }) => {
  const accountRequests = [];
  page.on("request", request => {
    if (request.url() === `${baseURL}/api/management/account`) accountRequests.push(request);
  });
  await installAssetRoutes(page, { emitInitialAuthEvent: false });
  await installManagementRoutes(page);
  const clockStart = new Date("2026-11-17T06:00:00Z");
  await page.clock.install({ time: clockStart });
  await installBootstrapResponses(page, [429]);
  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
  await expect(page.locator("mpr-header")).toHaveAttribute("data-mpr-auth-status", "authenticated");
  expect(accountRequests).toHaveLength(0);
  await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
  const remaining = await page.evaluate(() => window.__llmProxyBootstrapFetches[0] + 6000 - Date.now());
  await page.evaluate(() => {
    window.__llmProxyMprAuthenticate();
    window.__llmProxyMprAuthenticate();
    window.dispatchEvent(new Event("focus"));
    window.dispatchEvent(new Event("online"));
  });
  expect(await page.evaluate(async () => {
    const backend = await import("/assets/llm-proxy/js/core/backendClient.js?v=20270102f140");
    try { await backend.loadFrontendRuntimeConfig(); return 200; }
    catch (error) { return error.status; }
  })).toBe(429);
  await page.clock.runFor(remaining - 1);
  expect(await page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(1);
  expect(accountRequests).toHaveLength(0);
  await page.clock.runFor(50);
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
  await expect(page.getByRole("heading", { name: "Tenants → connections → models" })).toBeVisible();
  await expect.poll(() => accountRequests.length).toBe(2); // Bootstrap and the connection dashboard each load account once.
  expect(await page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(2);
  await page.evaluate(() => {
    window.__llmProxyMprAuthenticate();
    window.__llmProxyMprAuthenticate();
  });
  await page.clock.runFor(1000);
  expect(accountRequests).toHaveLength(2);
});

/**
 * @param {import("@playwright/test").Page} page
 * @param {number[]} statuses
 * @param {boolean} [holdRecovery]
 */
async function installBootstrapResponses(page, statuses, holdRecovery = false) {
  await page.addInitScript(({ statuses, holdRecovery }) => {
    const originalFetch = window.fetch.bind(window);
    window.__llmProxyBootstrapFetches = [];
    window.fetch = async (input, init) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
      if (url.endsWith("/config-ui.yaml") && init?.credentials === "include") {
        const index = window.__llmProxyBootstrapFetches.length;
        window.__llmProxyBootstrapFetches.push(Date.now());
        if (statuses[index] === 429) return new Response("", { status: 429, headers: { "Retry-After": "6", Server: "Caddy" } });
        if (statuses[index] === 200) return new Response("llmProxy: {}", { status: 200 });
        if (holdRecovery) await new Promise(resolve => { window.__llmProxyReleaseBootstrap = resolve; });
      }
      return originalFetch(input, init);
    };
  }, { statuses, holdRecovery });
}

test("dashboard bootstrap backs off after another rate limit", async ({ page }) => {
  await installAssetRoutes(page, { emitInitialAuthEvent: false });
  await installManagementRoutes(page);
  await page.clock.install();
  await installBootstrapResponses(page, [429, 429]);
  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Retrying automatically." })).toBeVisible();
  await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
  await page.clock.runFor(6100);
  await expect.poll(() => page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(2);
  const remaining = await page.evaluate(() => window.__llmProxyBootstrapFetches[1] + 10000 - Date.now());
  expect(remaining).toBeGreaterThan(6000);
  await page.clock.runFor(remaining - 1);
  expect(await page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(2);
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "error");
  await page.clock.runFor(50);
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
  expect(await page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(3);
});

/**
 * @param {import("@playwright/test").Page} page
 * @param {number[]} statuses
 * @returns {Promise<{count: number}>}
 */
async function failAccountLoads(page, statuses) {
  const accountLoads = { count: 0 };
  await page.route(`${baseURL}/api/management/account`, async route => {
    const status = statuses[accountLoads.count];
    accountLoads.count += 1;
    if (status === undefined) await route.fallback();
    else await route.fulfill({ status, body: "account_unavailable" });
  });
  return accountLoads;
}

test("B397 retries a failed account load with bounded backoff", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.clock.install();
  const accountLoads = await failAccountLoads(page, [503, 502]);
  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "Retrying automatically." })).toBeVisible();
  await expect(page.getByRole("button", { name: /reload|try again/i })).toHaveCount(0);
  await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
  await page.clock.runFor(5100);
  await expect.poll(() => accountLoads.count).toBe(2);
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "error");
  await page.clock.runFor(9800);
  expect(accountLoads.count).toBe(2);
  await page.clock.runFor(300);
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeHidden();
});

for (const recoveryEvent of ["focus", "online", "visibilitychange"]) {
  test(`B397 retries a failed account load on ${recoveryEvent}`, async ({ page }) => {
    await installAssetRoutes(page);
    await installManagementRoutes(page);
    await page.clock.install();
    const accountLoads = await failAccountLoads(page, [503]);
    await page.goto(`${baseURL}${applicationPath}`);
    await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
    await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
    await page.evaluate(eventName => {
      if (eventName === "visibilitychange") document.dispatchEvent(new Event(eventName));
      else window.dispatchEvent(new Event(eventName));
    }, recoveryEvent);
    await page.clock.runFor(1);
    await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
    expect(accountLoads.count).toBeGreaterThanOrEqual(2);
  });
}

test("B397 keeps a non-retryable account failure terminal", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.clock.install();
  const accountLoads = await failAccountLoads(page, [409]);
  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
  await expect(page.getByText("Retrying automatically.")).toBeHidden();
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await page.clock.runFor(60000);
  expect(accountLoads.count).toBe(1);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
});

test("dashboard bootstrap keeps malformed configuration terminal on recovery events", async ({ page }) => {
  await installAssetRoutes(page, { emitInitialAuthEvent: false });
  await installManagementRoutes(page);
  await page.clock.install();
  await installBootstrapResponses(page, [200]);
  await page.goto(`${baseURL}${applicationPath}`);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
  await page.evaluate(() => {
    window.__llmProxyMprAuthenticate();
    window.dispatchEvent(new Event("focus"));
    window.dispatchEvent(new Event("online"));
  });
  await page.clock.runFor(60000);
  expect(await page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(1);
  await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
});

for (const phase of ["timer", "request"]) {
  test(`dashboard bootstrap disposal invalidates pending recovery ${phase}`, async ({ page }) => {
    await installAssetRoutes(page, { emitInitialAuthEvent: false });
    await installManagementRoutes(page);
    await page.clock.install();
    await installBootstrapResponses(page, [429], phase === "request");
    await page.goto(`${baseURL}${applicationPath}`);
    await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
    await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
    if (phase === "request") {
      await page.clock.runFor(6100);
      await expect.poll(() => page.evaluate(() => typeof window.__llmProxyReleaseBootstrap)).toBe("function");
    }
    await page.evaluate(() => {
      const application = document.body;
      window.__llmProxyDisposedApplication = window.Alpine.$data(application);
      application.remove();
    });
    await expect(page.locator("llm-proxy-management-application")).toHaveCount(0);
    await page.evaluate(() => {
      if (window.__llmProxyReleaseBootstrap) window.__llmProxyReleaseBootstrap();
      window.dispatchEvent(new Event("focus"));
      window.dispatchEvent(new Event("online"));
    });
    await page.clock.runFor(6100);
    expect(await page.evaluate(() => window.__llmProxyBootstrapFetches.length)).toBe(phase === "timer" ? 1 : 2);
    expect(await page.evaluate(() => window.__llmProxyDisposedApplication.account)).toBeNull();
  });
}

for (const phase of ["timer", "request"]) {
  test(`dashboard bootstrap signout cancels pending recovery ${phase}`, async ({ page }) => {
    const accountRequests = [];
    page.on("request", request => { if (request.url() === `${baseURL}/api/management/account`) accountRequests.push(request); });
    await installAssetRoutes(page, { emitInitialAuthEvent: false });
    await installManagementRoutes(page);
    await page.clock.install();
    await installBootstrapResponses(page, [429], phase === "request");
    await page.goto(`${baseURL}${applicationPath}`);
    await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
    await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
    if (phase === "request") {
      await page.clock.runFor(6100);
      await expect.poll(() => page.evaluate(() => typeof window.__llmProxyReleaseBootstrap)).toBe("function");
    }
    await page.evaluate(() => {
      sessionStorage.setItem("llm-proxy-test-auth-status", "unauthenticated");
      document.dispatchEvent(new CustomEvent("mpr-ui:auth:unauthenticated"));
      if (window.__llmProxyReleaseBootstrap) window.__llmProxyReleaseBootstrap();
    });
    await expect(page).toHaveURL(`${baseURL}/`);
    await page.clock.runFor(6100);
    expect(accountRequests).toHaveLength(0);
  });
}

for (const action of ["disposal", "signout"]) {
  test(`dashboard bootstrap ${action} invalidates an in-flight account response`, async ({ page }) => {
    await installAssetRoutes(page, { emitInitialAuthEvent: false });
    await installManagementRoutes(page);
    await page.clock.install();
    await installBootstrapResponses(page, [429]);
    let releaseAccount;
    const accountBlocked = new Promise(resolve => { releaseAccount = resolve; });
    let accountStarted = false;
    await page.route(`${baseURL}/api/management/account`, async route => {
      accountStarted = true;
      await accountBlocked;
      await route.fallback();
    });
    await page.goto(`${baseURL}${applicationPath}`);
    await expect(page.getByRole("heading", { name: "Unable to load LLM Proxy" })).toBeVisible();
    await page.clock.pauseAt(new Date(await page.evaluate(() => Date.now()) + 100));
    await page.clock.runFor(6100);
    await expect.poll(() => accountStarted).toBe(true);
    await page.evaluate(action => {
      window.__llmProxyDisposedApplication = window.Alpine.$data(document.body);
      if (action === "disposal") document.body.remove();
      else {
        sessionStorage.setItem("llm-proxy-test-auth-status", "unauthenticated");
        document.dispatchEvent(new CustomEvent("mpr-ui:auth:unauthenticated"));
      }
    }, action);
    releaseAccount();
    if (action === "signout") await expect(page).toHaveURL(`${baseURL}/`);
    else {
      await expect(page.locator("llm-proxy-management-application")).toHaveCount(0);
      expect(await page.evaluate(() => window.__llmProxyDisposedApplication.account)).toBeNull();
    }
  });
}

test("tenant profile failures remain visible in the authenticated dashboard", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profileStatus: 409 });

  await page.goto(`${baseURL}${applicationPath}`);

  const dashboard = page.locator("connection-dashboard");
  await expect(dashboard.getByRole("alert")).toContainText("The change failed (409)");
  await expect(dashboard.locator('[data-tenant][aria-pressed="true"]')).toContainText("Default");
  await expect(page.getByRole("heading", {name: "Usage · Default", exact: true})).toBeVisible();
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
  await expect(page.getByRole("heading", { name: "Loading LLM Proxy" })).toBeHidden();
  await expect(page.getByRole("heading", { name: "Sign in to manage LLM Proxy keys" })).toBeHidden();

  await page.reload();
  await expect(page.locator("connection-dashboard").getByRole("alert")).toContainText("The change failed (409)");
  await expect(page.locator("llm-proxy-management-application")).toHaveAttribute("data-auth-state", "authenticated");
  await expect(page.getByRole("heading", { name: "Loading LLM Proxy" })).toBeHidden();
});

test("a direct anonymous app visit returns to the public page", async ({ page }) => {
  const accountRequests = [];
  page.on("request", (request) => {
    if (request.url() === `${baseURL}/api/management/account`) {
      accountRequests.push(request);
    }
  });
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await installManagementRoutes(page);

  await page.goto(`${baseURL}${applicationPath}`);

  await expect(page).toHaveURL(`${baseURL}/`);
  await expect(page.getByRole("heading", { name: "Integrate once. Use the model that fits." })).toBeVisible();
  await expect(page.locator("llm-proxy-management-application")).toHaveCount(0);
  expect(accountRequests).toHaveLength(0);
});

for(const [name,corrupt] of [
  ["empty key",response=>{response.secret="";}],
  ["invalid key type",response=>{response.secret=null;}],
  ["another tenant",response=>{response.profile.tenant.id="tenant_other";}],
  ["missing key state",response=>{response.profile.tenant.has_secret=false;}],
]) {
  test(`API access rejects a malformed key response: ${name}`,async ({page})=>{
    await installAssetRoutes(page);
    await installManagementRoutes(page,{hasSecret:false,savedProviderIDs:[]});
    await page.route(`${baseURL}${managementDefaultTenantPath}/secrets`,async route=>{
      const response={secret:"llmp_invalid_response",profile:managementProfile(false,true)};
      corrupt(response);await route.fulfill({json:response});
    });
    await page.goto(baseURL+applicationPath);
    await page.locator("connection-dashboard").getByRole("button",{name:"API access",exact:true}).click();
    await page.getByRole("dialog").getByRole("button",{name:"Create API key"}).click();
    await expect(page.getByRole("dialog").getByRole("alert")).toHaveText("App data integrity error");
    await expect(page.getByRole("textbox",{name:"Tenant API key",exact:true})).toHaveCount(0);
    expect(await browserStorageContains(page,"llmp_invalid_response")).toBe(false);
  });
}

test("fresh tenants keep the dashboard available and create keys only on request", async ({ page }) => {
  const generatedSecret="llmp_explicit_key";
  let attempts=0;
  page.on("request",request=>{if(request.url().endsWith("/secrets"))attempts++;});
  await installAssetRoutes(page);
  await installManagementRoutes(page,{hasSecret:false,generatedSecret,savedProviderIDs:[]});
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await expect(dashboard.getByRole("button",{name:"Create connection",exact:true})).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(attempts).toBe(0);
  await dashboard.getByRole("button",{name:"API access",exact:true}).click();
  const access=page.getByRole("dialog");
  await expect(access.getByRole("button",{name:"Create API key"})).toBeVisible();
  expect(attempts).toBe(0);
  await access.getByRole("button",{name:"Create API key"}).click();
  await expect(page.getByRole("textbox",{name:"Tenant API key",exact:true})).toHaveValue(generatedSecret);
  await expect(page.getByRole("textbox",{name:"Tenant API key",exact:true})).toHaveAttribute("readonly","");
  expect(attempts).toBe(1);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(await browserStorageContains(page,generatedSecret)).toBe(false);
  await page.reload();
  await expect(dashboard.getByRole("button",{name:"API access",exact:true})).toBeVisible();
  expect(attempts).toBe(1);
});

test("I342 links the app to the Developers guide and API reference", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page,{hasSecret:false,savedProviderIDs:[]});
  await page.goto(baseURL+applicationPath);
  const navigation=page.locator("#llm-proxy-header").getByRole("navigation",{name:"Utility links"});
  await expect(navigation.getByRole("link",{name:"Developers",exact:true})).toHaveAttribute("href",developersPath);
  await expect(navigation.getByRole("link",{name:"API docs",exact:true})).toHaveAttribute("href","/docs/");
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"API access",exact:true}).click();
  await page.getByRole("dialog").getByRole("button",{name:"Create API key"}).click();
  const keyDialog=page.getByRole("dialog",{name:"Save your tenant API key"});
  await expect(keyDialog.getByRole("link",{name:"Developers guide",exact:true})).toHaveAttribute("href",developersPath);
  await expect(keyDialog.getByRole("link",{name:"API reference",exact:true})).toHaveAttribute("href","/docs/");
});

test("failed explicit key creation retains a retry action without exposing server details", async ({ page }) => {
  let attempts=0;
  await installAssetRoutes(page);
  await installManagementRoutes(page,{hasSecret:false,savedProviderIDs:[],generatedSecret:"llmp_retry_key"});
  await page.route(`${baseURL}${managementDefaultTenantPath}/secrets`,async route=>{
    attempts++;
    if(attempts===1)await route.fulfill({status:500,body:"internal credential sk-never-render-this-value"});
    else await route.fallback();
  });
  await page.goto(baseURL+applicationPath);
  await page.locator("connection-dashboard").getByRole("button",{name:"API access",exact:true}).click();
  const dialog=page.getByRole("dialog");
  await dialog.getByRole("button",{name:"Create API key"}).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  await expect(dialog).not.toContainText("sk-never-render-this-value");
  await dialog.getByRole("button",{name:"Create API key"}).click();
  await expect(page.getByRole("textbox",{name:"Tenant API key",exact:true})).toHaveValue("llmp_retry_key");
  expect(attempts).toBe(2);
});

test("pending key replacement needs confirmation and keeps the dialog open", async ({ page }) => {
  let releaseSave,saveStarted;
  const released=new Promise(resolve=>{releaseSave=resolve;});
  const started=new Promise(resolve=>{saveStarted=resolve;});
  let attempts=0;
  await installAssetRoutes(page);
  await installManagementRoutes(page,{savedProviderIDs:[],generatedSecret:"llmp_replaced_key"});
  await page.route(`${baseURL}${managementDefaultTenantPath}/secrets`,async route=>{
    attempts++;saveStarted();await released;await route.fallback();
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"API access",exact:true}).click();
  await page.getByRole("dialog").getByRole("button",{name:"Replace API key"}).click();
  const confirmation=page.getByRole("dialog",{name:"Replace API key",exact:true});
  await expect(confirmation).toContainText("Existing clients must use the new key");
  expect(attempts).toBe(0);
  await confirmation.getByRole("button",{name:"Confirm",exact:true}).click();
  await started;
  await expect(confirmation.getByRole("button",{name:"Confirm",exact:true})).toBeDisabled();
  await page.keyboard.press("Escape");
  await expect(confirmation).toBeVisible();
  releaseSave();
  await expect(page.getByRole("textbox",{name:"Tenant API key",exact:true})).toHaveValue("llmp_replaced_key");
  expect(attempts).toBe(1);
  await page.keyboard.press("Escape");
  await expect(dashboard.getByRole("button",{name:"API access",exact:true})).toBeFocused();
});

test("session cleanup cancels a pending key response before it can restore a secret", async ({ page }) => {
  let releaseSave,saveStarted;
  const released=new Promise(resolve=>{releaseSave=resolve;});
  const started=new Promise(resolve=>{saveStarted=resolve;});
  await installAssetRoutes(page);
  await installManagementRoutes(page,{hasSecret:false,savedProviderIDs:[],generatedSecret:"llmp_late_secret"});
  await page.route(`${baseURL}${managementDefaultTenantPath}/secrets`,async route=>{
    saveStarted();await released;await route.fallback();
  });
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator("connection-dashboard");
  await dashboard.getByRole("button",{name:"API access",exact:true}).click();
  await page.getByRole("dialog").getByRole("button",{name:"Create API key"}).click();
  await started;
  const cancelled=page.waitForEvent("requestfailed",request=>request.url().endsWith("/secrets"));
  await page.evaluate(()=>{
    sessionStorage.setItem("llm-proxy-test-auth-status","unauthenticated");
    document.dispatchEvent(new CustomEvent("mpr-ui:auth:unauthenticated"));
  });
  await cancelled;releaseSave();
  await expect(page).toHaveURL(baseURL+"/");
  await expect(page.locator("body")).not.toContainText("llmp_late_secret");
  expect(await browserStorageContains(page,"llmp_late_secret")).toBe(false);
});

test("API access dialogs fit supported widths and copy one-time keys with safe examples", async ({ page }) => {
  await installClipboardMock(page);
  await installAssetRoutes(page);
  await installManagementRoutes(page,{generatedSecret:"llmp_copyable_secret"});
  for(const viewport of settingsLayerViewports) {
    await page.setViewportSize({width:viewport.width,height:viewport.height});
    await page.goto(baseURL+applicationPath);
    const dashboard=page.locator("connection-dashboard");
    await dashboard.getByRole("button",{name:"Tenant details and API access"}).click();
    await dashboard.getByRole("button",{name:"API access",exact:true}).click();
    await page.getByRole("dialog").getByRole("button",{name:"Replace API key"}).click();
    await page.getByRole("dialog").getByRole("button",{name:"Confirm",exact:true}).click();
    const dialog=page.getByRole("dialog",{name:"Save your tenant API key"});
    const key=dialog.getByRole("textbox",{name:"Tenant API key",exact:true});
    await expect(key).toHaveValue("llmp_copyable_secret");
    expect(await key.evaluate(element=>element.outerHTML)).not.toContain("llmp_copyable_secret");
    await dialog.getByRole("button",{name:"Copy API key"}).click();
    expect(await copiedText(page)).toBe("llmp_copyable_secret");
    await expect(dialog.locator("pre")).not.toContainText("llmp_copyable_secret");
    await dialog.getByRole("button",{name:"Copy request example"}).click();
    const example=await copiedText(page);
    expect(example).toContain("/v2?");
    expect(example).toContain('-H "Authorization: Bearer $LLM_PROXY_API_KEY"');
    expect(example).not.toContain("key=");
    expect(example).not.toContain("llmp_copyable_secret");
    const box=await dialog.boundingBox();
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x+box.width).toBeLessThanOrEqual(viewport.width);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
    await page.keyboard.press("Escape");
    await expect(dashboard.getByRole("button",{name:"API access",exact:true})).toBeFocused();
    await dashboard.getByRole("button",{name:"API access",exact:true}).click();
    await expect(page.getByRole("dialog").getByRole("textbox",{name:"Tenant API key",exact:true})).toHaveCount(0);
    expect(await browserStorageContains(page,"llmp_copyable_secret")).toBe(false);
  }
});

test("automatic refresh errors keep the header notice geometry", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-07-21T12:00:00Z") });
  await installAssetRoutes(page);
  await installManagementRoutes(page);

  for (const viewport of settingsLayerViewports) {
    await installUsageResponse(page, httpOK, managementUsage("30d"));
    await page.setViewportSize({ width: viewport.width, height: viewport.height });
    await page.goto(`${baseURL}${applicationPath}`);

    const notificationRegion = page.locator("#llm-proxy-header notification-region");
    const notice = notificationRegion.locator(".notice");
    await expect(notificationRegion).toHaveAttribute("role", "status");
    await expect(notificationRegion).toHaveAttribute("aria-live", "polite");
    await expect(notificationRegion).toHaveAttribute("aria-atomic", "true");
    await expect(page.getByRole("button", { name: "Refresh", exact: true })).toHaveCount(0);
    await expect(notificationRegion).toBeHidden();
    await installUsageResponse(page, httpInternalServerError);
    await page.clock.fastForward(30_001);
    await expect(notice).toHaveText("Request failed");
    await expect(notice).toHaveAttribute("data-kind", "error");
    await expectHeaderNoticeGeometry(page);
  }
});

test("public Log In stays keyboard accessible at every supported width", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });

  for (const viewport of settingsLayerViewports) {
    await page.setViewportSize({ width: viewport.width, height: viewport.height });
    await page.goto(baseURL);

    const logIn = page.getByRole("button", { name: "Log In" });
    await expect(logIn).toBeVisible();
    await logIn.focus();
    await expect(logIn).toBeFocused();
  }
});

test("automatic refresh clears stale usage after a temporary summary failure", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-07-21T12:00:00Z") });
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);

  const notificationRegion = page.locator("#llm-proxy-header notification-region");
  const notice = notificationRegion.locator(".notice");
  const requests = page.locator("usage-metrics usage-card").first().locator("strong");
  await installUsageResponse(page, httpInternalServerError);
  await page.clock.fastForward(30_001);
  await expect(notice).toHaveText("Request failed");
  await expect(requests).toHaveText("0");
  await page.clock.fastForward(10_000);
  await expect(notificationRegion).toBeHidden();

  await installUsageResponse(page, httpOK, managementUsage("30d", {
    requests: 38,
    successful_requests: 36,
    text_requests: 36,
  }));
  await page.clock.fastForward(30_001);
  await expect(requests).toHaveText("38");
  await expect(notificationRegion).toBeHidden();
});

test("the shared footer project catalog opens as a keyboard-dismissible drop-up", async ({ page }) => {
  await installAssetRoutes(page, { initialAuthStatus: "unauthenticated" });
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto(baseURL);

  const footer = page.locator("mpr-footer");
  const projectCatalog = footer.getByRole("button", { name: "Built by Marco Polo Research Lab" });
  await footer.scrollIntoViewIfNeeded();
  await projectCatalog.focus();
  await expect(projectCatalog).toBeFocused();
  await projectCatalog.click();
  await expect(projectCatalog).toHaveAttribute("aria-expanded", "true");
  await expect(footer.locator("ul a")).toHaveCount(10);
  await expect(footer.getByRole("link", { name: "Marco Polo Research Lab" })).toHaveAttribute(
    "href",
    "https://mprlab.com",
  );
  const openCatalog = await controlLayoutSnapshot(page, { "project links": ["mpr-footer ul a"] });
  expect(openCatalog.scrollWidth, "page width with the catalog open").toBeLessThanOrEqual(390);
  expect(openCatalog.rows["project links"].boxes).toHaveLength(10);
  for (const box of openCatalog.rows["project links"].boxes) {
    expect(box.x, "project link start").toBeGreaterThanOrEqual(0);
    expect(box.x + box.width, "project link end").toBeLessThanOrEqual(390);
  }
  await page.keyboard.press("Escape");
  await expect(projectCatalog).toHaveAttribute("aria-expanded", "false");
  await expectCompactFooterGeometry(footer);
});

const footerThemeChoices = Object.freeze([
  { corner: "topLeft", mode: "default-light", theme: "light", palette: "default", canvas: "rgb(248, 250, 252)" },
  { corner: "topRight", mode: "sunrise-light", theme: "light", palette: "sunrise", canvas: "rgb(255, 247, 237)" },
  { corner: "bottomLeft", mode: "default-dark", theme: "dark", palette: "default", canvas: "rgb(15, 17, 20)" },
  { corner: "bottomRight", mode: "forest-dark", theme: "dark", palette: "forest", canvas: "rgb(5, 46, 43)" },
]);

for (const surface of ["public", "management"]) {
  test(`each footer theme quadrant applies its own palette and page canvas on the ${surface} page`, async ({ page }) => {
    await installAssetRoutes(page, { initialAuthStatus: surface === "public" ? "unauthenticated" : "authenticated" });
    if (surface === "management") await installManagementRoutes(page);
    await page.goto(surface === "management" ? `${baseURL}${applicationPath}` : baseURL);

    const footer = page.locator("mpr-footer");
    const themeControl = JSON.parse(await footer.getAttribute("theme-control") || "null");
    const themeConfig = JSON.parse(await footer.getAttribute("theme-config") || "null");
    expect(themeControl).toEqual({
      kind: "quadrant",
      choices: Object.fromEntries(footerThemeChoices.map((choice) => [choice.corner, choice.mode])),
    });
    expect(themeConfig).toMatchObject({ attribute: "data-mpr-theme", targets: ["document", "body"] });
    expect(themeConfig.modes).toHaveLength(footerThemeChoices.length);
    for (const choice of footerThemeChoices) {
      const mode = themeConfig.modes.find((entry) => entry.value === choice.mode);
      expect(mode, choice.mode).toEqual({
        value: choice.mode,
        attributeValue: choice.theme,
        dataset: { "data-llm-proxy-palette": choice.palette },
      });
      // Apply the configured mode to its configured targets, as the shared theme control does.
      await page.evaluate(({ attribute, targets, mode }) => {
        const elements = { document: document.documentElement, body: document.body };
        for (const target of targets) {
          elements[target].setAttribute(attribute, mode.attributeValue);
          for (const [name, value] of Object.entries(mode.dataset)) elements[target].setAttribute(name, value);
        }
      }, { attribute: themeConfig.attribute, targets: themeConfig.targets, mode });
      await expect(page.locator("html"), choice.mode).toHaveAttribute("data-mpr-theme", choice.theme);
      await expect(page.locator("body"), choice.mode).toHaveAttribute("data-llm-proxy-palette", choice.palette);
      await expect(page.locator("body"), choice.mode).toHaveCSS("background-color", choice.canvas);
    }
  });
}

test("header brand uses the local logo before its title without crowding the notice or avatar", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await installUsageResponse(page, httpInternalServerError);

  for (const viewport of settingsLayerViewports) {
    await page.setViewportSize({ width: viewport.width, height: viewport.height });
    await page.goto(`${baseURL}${applicationPath}`);

    const brand = page.locator("#llm-proxy-header .llm-proxy-header-brand");
    const logo = brand.locator(".llm-proxy-header-brand__logo");
    const title = brand.locator(".llm-proxy-header-brand__title");
    await expect(brand).toHaveCount(1);
    await expect(brand).toHaveAttribute("slot", "brand");
    await expect(brand).toHaveAttribute("href", "/");
    await expect(brand).toHaveAttribute("aria-label", "LLM Proxy home");
    await expect(page.getByRole("link", { name: "LLM Proxy home" })).toHaveCount(1);
    await expect(logo).toHaveAttribute("src", appIconPath);
    await expect(logo).toHaveAttribute("alt", "");
    await expect(logo).toHaveAttribute("aria-hidden", "true");
    await expect(title).toHaveText("LLM Proxy");
    await expect(page.getByText("LLM Proxy", { exact: true })).toHaveCount(1);
    await brand.focus();
    await expect(brand).toBeFocused();
    await expect(page.getByRole("button", { name: "Refresh", exact: true })).toHaveCount(0);
    await expect(page.locator("#llm-proxy-header notification-region .notice")).toHaveText("Request failed");
    await expectHeaderBrandGeometry(page);

  }
});

test("tenant configuration stays reachable when usage fails", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page,{usageStatus:httpInternalServerError});
  await page.goto(baseURL+applicationPath);
  await expect(page.locator("#llm-proxy-header .notice")).toHaveText("Request failed");
  await page.locator("connection-dashboard").getByRole("button",{name:"Create tenant",exact:true}).click();
  await expect(page.getByRole("dialog",{name:"Create tenant"})).toBeVisible();
});


test("admin menu opens all users dashboard", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-07-21T12:00:00Z") });
  let adminUserRequests = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/management/admin/users") {
      adminUserRequests += 1;
    }
  });
  await installAssetRoutes(page);
  await installManagementRoutes(page, { admin: true });

  await page.goto(`${baseURL}${applicationPath}`);

  await page.getByTestId("avatar-menu").click();
  await expect(page.getByTestId("avatar-menu-item").nth(0)).toHaveText("Admin");
  await expect(page.getByTestId("avatar-menu-item").nth(1)).toHaveText("Manage tenants");

  await page.getByTestId("avatar-menu-item").nth(0).click();

  await expect(page.getByRole("heading", { name: "All users" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Refresh", exact: true })).toHaveCount(0);
  const adminRequestsBeforeAutoRefresh = adminUserRequests;
  await page.clock.fastForward(30_001);
  await expect.poll(() => adminUserRequests).toBe(adminRequestsBeforeAutoRefresh + 1);
  const ownerCard = page.locator("admin-user-card").filter({ hasText: "owner@example.com" });
  await expect(ownerCard).toContainText("2 tenants");
  await expect(ownerCard.locator("admin-tenant-card")).toHaveCount(2);
  await expect(ownerCard).toContainText("Default");
  await expect(ownerCard).toContainText("Research");
  await expect(ownerCard).toContainText("37");
  await expect(ownerCard).toContainText("5");
  await expect(page.locator("admin-user-card").filter({ hasText: "teammate@example.com" })).toContainText("0");
  await expect(page.locator("admin-dashboard")).not.toContainText("sk-");
  await expect(page.locator("admin-dashboard")).not.toContainText("masked_key");
  await expect(page.getByRole("button", { name: /failed request/ })).toHaveCount(0);
  await expect(page.getByRole("dialog", { name: "Failed request details" })).toHaveCount(0);
  await expect(page.locator(".usage-breakdown-toggle")).toHaveCount(0);
});

/**
 * Serve one funded prepaid account with a paid funding order, two pages of financial history, and one completed journal request.
 * A test replaces the balance or funding order list response through `overrides.balance` or `overrides.fundingOrders`,
 * changes the second ledger entry through `fundsHistory.spendCents`, and changes the stored tenant limit through `tenantLimit`.
 * A limit save with a stale revision receives the 409 conflict response.
 * @param {import("@playwright/test").Page} page
 * @param {{ profile?: ReturnType<typeof managementProfile>, savedProviderIDs?: string[] }} [options]
 */
async function installPrepaidAccountRoutes(page, options = {}) {
  const accountID = `billing-${"a".repeat(32)}`;
  const orderID = `funding-${"b".repeat(32)}`;
  const accountPath = `${baseURL}/api/management/billing-accounts/${accountID}`;
  const limitSaves = [];
  /** @type {{ balance?: Parameters<import("@playwright/test").Route["fulfill"]>[0], fundingOrders?: Parameters<import("@playwright/test").Route["fulfill"]>[0] }} */
  const overrides = {};
  const fundsHistory = { spendCents: "-1" };
  let balanceReads = 0;
  let tenantLimit = { tenant_id: defaultTenantID, currency: "USD", limit_cents: null, remaining_cents: null, reserved_cents: "0", spent: { numerator: "0", denominator: "1" }, revision: 1 };
  /** @type {Record<string, PromiseWithResolvers<void>>} */
  const holds = {};
  /** Hold reads of one resource until the returned release runs. */
  const hold = resource => {
    const gate = Promise.withResolvers();
    holds[resource] = gate;
    return () => { delete holds[resource]; gate.resolve(); };
  };
  await installAssetRoutes(page);
  await installManagementRoutes(page, { profile: options.profile, savedProviderIDs: options.savedProviderIDs ?? ["openai"] });
  await page.route(`${baseURL}/api/management/billing-accounts`, route => route.fulfill({ json: { billing_accounts: [{ id: accountID, currency: "USD", created_at: "2026-12-01T10:00:00Z" }] } }));
  await page.route(`${accountPath}/balance`, async route => {
    balanceReads++;
    await holds.balance?.promise;
    return route.fulfill(overrides.balance ?? { json: {
      currency: "USD", state: "active", posted_cents: "499", available_cents: "499", reserved_cents: "0", spent_cents: "1", pending_cents: "0",
      unsettled_fraction: { numerator: "3", denominator: "1000" },
    } });
  });
  await page.route(`${accountPath}/reservations?*`, route => {
    const more = new URL(route.request().url()).searchParams.has("cursor");
    const id = `request-${(more ? "e" : "d").repeat(32)}`;
    return route.fulfill({ json: { reservations: [{
      id, currency: "USD", maximum_cents: more ? "200" : "300", state: more ? "reconciliation_required" : "held", revision: 1,
      created_at: "2026-12-02T10:02:00Z", updated_at: "2026-12-02T10:02:01Z",
    }], next_cursor: more ? "" : id } });
  });
  await page.route(`${accountPath}/ledger-entries?*`, route => {
    const more = new URL(route.request().url()).searchParams.has("cursor");
    const id = more ? "22222222-2222-4222-8222-222222222222" : "11111111-1111-4111-8111-111111111111";
    return route.fulfill({ json: { entries: [{
      id, currency: "USD", type: more ? "spend" : "grant", amount_cents: more ? fundsHistory.spendCents : "500",
      reservation_id: null, refund_of_entry_id: null, created_at: "2026-12-02T10:00:00Z",
    }], next_cursor: more ? "" : id } });
  });
  await page.route(`${accountPath}/tenant-limits/${defaultTenantID}`, async route => {
    if (route.request().method() === "PUT") {
      const change = route.request().postDataJSON();
      limitSaves.push(change);
      if (change.revision !== tenantLimit.revision) return route.fulfill({ status: 409, json: { error: { code: "billing_account_conflict" } } });
      tenantLimit = { ...tenantLimit, limit_cents: change.limit_cents, remaining_cents: change.limit_cents, revision: tenantLimit.revision + 1 };
    }
    await route.fulfill({ json: tenantLimit });
  });
  await page.route(`${accountPath}/funding-offers`, route => route.fulfill({ json: {
    provider: "paddle", environment: "sandbox", client_token: "test_billingwidgets", offers: [{ code: "five", funding_cents: "500", currency: "USD" }],
  } }));
  await page.route(`${accountPath}/funding-orders?*`, async route => {
    await holds.fundingOrders?.promise;
    await route.fulfill(overrides.fundingOrders ?? { json: { orders: [{
      id: orderID, offer_code: "five", funding_cents: "500", currency: "USD", environment: "sandbox", state: "paid", created_at: "2026-12-02T10:00:00Z",
    }], next_cursor: "" } });
  });
  await page.route(`${accountPath}/funding-orders/${orderID}/receipt`, route => route.fulfill({ json: {
    funding_order_id: orderID, currency: "USD", environment: "sandbox", state: "paid", invoice_number: "INV-1", paid_at: "2026-12-02T10:01:00Z",
    credit_cents: "500", gross_cents: "500", tax_cents: "0", adjusted_gross_cents: "500", adjusted_tax_cents: "0", reversed_cents: "0", pending_refund_cents: "0",
  } }));
  const requestID = `request-${"d".repeat(32)}`;
  const requestPath = `${accountPath}/requests/${requestID}`;
  const journalRequest = {
    id: requestID, tenant_id: defaultTenantID, grant_id: `grant-${"c".repeat(32)}`, grant_revision: 1,
    provider: "openai", model: "gpt-6.2-sol", operation: "text", catalog_revision: `sha256-${"e".repeat(64)}`,
    execution_kind: "text_request", execution_id: "execution-1", state: "completed", usage_state: "complete",
    created_at: "2026-12-02T10:02:00Z", updated_at: "2026-12-02T10:02:01Z",
  };
  const usd = (numerator, denominator) => ({ numerator, denominator });
  await page.route(`${accountPath}/requests?*`, route => route.fulfill({ json: { requests: [journalRequest], next_cursor: "" } }));
  await page.route(requestPath, route => route.fulfill({ json: journalRequest }));
  await page.route(`${requestPath}/attempts?*`, route => route.fulfill({ json: { attempts: [], next_cursor: "" } }));
  await page.route(`${requestPath}/observations?*`, route => route.fulfill({ json: { observations: [], next_cursor: "" } }));
  await page.route(`${requestPath}/reconciliation-cases?*`, route => route.fulfill({ json: { cases: [], next_cursor: "" } }));
  await page.route(`${requestPath}/charge-summary`, route => route.fulfill({ json: {
    request_id: requestID, state: "rated", attempt_count: 1, charge_count: 1, provider_cost: usd("1", "100"),
    customer_charge: usd("13", "1000"), customer_credits: usd("3", "1000"), net_customer_charge: usd("10", "1000"),
  } }));
  await page.route(`${accountPath}/charges?*`, route => route.fulfill({ json: { charges: [{
    id: `charge-${"f".repeat(32)}`, request_id: requestID, attempt_id: `attempt-${"1".repeat(32)}`, observation_id: `observation-${"2".repeat(32)}`,
    price_snapshot_id: `price-${"3".repeat(32)}`, state: "rated", created_at: "2026-12-02T10:02:02Z",
    rating: {
      state: "resolved", provider_cost: usd("1", "100"), customer_charge: usd("13", "1000"), minimum_adjustment: usd("0", "1"), unresolved_dimensions: [],
      lines: [{
        dimension: "output_tokens", component: "output_tokens", quantity: "3", quantity_unit: "tokens", rate_unit: "USD/1M_tokens", provider_rate: "2000",
        provider_cost: usd("1", "100"), customer_rate: usd("2600", "1"), customer_charge: usd("13", "1000"),
      }],
    },
    customer_charge: usd("13", "1000"), net_customer_charge: usd("10", "1000"),
    customer_adjustments: [{ id: "credit-1", credit: usd("3", "1000"), reason: "approved_correction", created_at: "2026-12-02T10:03:00Z" }],
  }], next_cursor: "" } }));
  return {
    accountID,
    accountPath,
    fundingOrderID: orderID,
    limitSaves,
    overrides,
    fundsHistory,
    get balanceReads() { return balanceReads; },
    get tenantLimit() { return tenantLimit; },
    set tenantLimit(limit) { tenantLimit = limit; },
    /** Hold funding order reads until the returned release runs. */
    holdFundingOrders() { return hold("fundingOrders"); },
    /** Hold balance reads until the returned release runs. */
    holdBalance() { return hold("balance"); },
  };
}

/** Session storage key of the payment link that the page bootstrap captures. */
const paymentContinuationKey = "llm-proxy:payment-continuation";

/**
 * Serve retained funding orders, their Paddle checkouts, order creation, and funding offers from a mutable store, and serve the controlled Paddle SDK.
 * Layer it over `installPrepaidAccountRoutes`: it replaces that fixture's funding offers and funding order list.
 * `add(state)` retains an order and returns `{ order, transactionID, link }`; a test changes `order.state` directly.
 * `overrides` replaces the `offers`, `order:<id>`, or `checkout:<id>` response, `loseCreationResponses` drops the responses of that many creations
 * after the order is stored, `historyPageSize` pages the order list, and `blockSDK` or `holdSDK()` controls the Paddle script download.
 * @param {import("@playwright/test").Page} page
 * @param {string} accountPath
 */
async function installFundingCheckoutRoutes(page, accountPath) {
  /** @type {Map<string, { order: Record<string, string>, transactionID: string, link: string }>} */
  const records = new Map();
  let nextNumber = 1;
  /** @type {{ started: PromiseWithResolvers<void>, released: PromiseWithResolvers<void> } | null} */
  let heldSDK = null;
  const add = state => {
    const number = String(nextNumber++);
    const order = { id: `funding-${number.padStart(32, "0")}`, offer_code: "five", funding_cents: "500", currency: "USD", environment: "sandbox", state, created_at: "2026-12-02T10:00:00Z" };
    const transactionID = `txn_${number.padStart(26, "0")}`;
    const record = { order, transactionID, link: `${baseURL}${applicationPath}?funding_order_id=${order.id}&_ptxn=${transactionID}` };
    records.set(order.id, record);
    return record;
  };
  const fixture = {
    add,
    /** Orders created through the page by idempotency key. */
    created: new Map(),
    /** The idempotency key of each creation request. */
    creationKeys: [],
    loseCreationResponses: 0,
    historyPageSize: 50,
    /** @type {Record<string, Parameters<import("@playwright/test").Route["fulfill"]>[0]>} */
    overrides: {},
    offersReads: 0,
    sdkRequests: 0,
    blockSDK: false,
    /** Hold the next Paddle script download; `started` resolves when the page requests it. */
    holdSDK() {
      const hold = { started: Promise.withResolvers(), released: Promise.withResolvers() };
      heldSDK = hold;
      return { started: hold.started.promise, release: () => { heldSDK = null; hold.released.resolve(); } };
    },
  };
  await page.route(`${accountPath}/funding-offers`, route => {
    fixture.offersReads++;
    return route.fulfill(fixture.overrides.offers ?? { json: {
      provider: "paddle", environment: "sandbox", client_token: "test_billingwidgets", offers: [{ code: "five", funding_cents: "500", currency: "USD" }],
    } });
  });
  await page.route(url => url.href.startsWith(`${accountPath}/funding-orders`), async route => {
    const request = route.request();
    const url = new URL(request.url());
    const [orderID, resource = "order"] = url.pathname.split("/funding-orders")[1].split("/").filter(Boolean);
    if (!orderID && request.method() === "POST") {
      const key = request.headers()["idempotency-key"];
      fixture.creationKeys.push(key);
      if (!fixture.created.has(key)) fixture.created.set(key, add("pending"));
      if (fixture.loseCreationResponses > 0) {
        fixture.loseCreationResponses--;
        return route.abort("failed");
      }
      return route.fulfill({ status: 201, json: fixture.created.get(key).order });
    }
    if (!orderID) {
      const cursor = url.searchParams.get("cursor") ?? "";
      const following = [...records.keys()].filter(id => id > cursor).sort().map(id => records.get(id).order);
      const orders = following.slice(0, fixture.historyPageSize);
      return route.fulfill({ json: { orders, next_cursor: following.length > orders.length ? orders.at(-1).id : "" } });
    }
    if (resource === "receipt") return route.fallback();
    const override = fixture.overrides[`${resource}:${orderID}`];
    if (override) return route.fulfill(override);
    const record = records.get(orderID);
    if (!record) return route.fulfill({ status: 404, json: { error: { code: "funding_not_found" } } });
    return route.fulfill({ json: resource === "checkout" ? { provider: "paddle", environment: "sandbox", transaction_id: record.transactionID } : record.order });
  });
  await page.route("https://cdn.paddle.com/paddle/v2/paddle.js", async route => {
    fixture.sdkRequests++;
    const hold = heldSDK;
    if (hold) {
      hold.started.resolve();
      await hold.released.promise;
    }
    if (fixture.blockSDK) return route.abort("failed");
    return route.fulfill({ path: path.join(repoRoot, "tests/blackbox/paddleBrowserFixture.js"), contentType: "application/javascript" });
  });
  return fixture;
}

/**
 * Open Billing history from the account menu.
 * @param {import("@playwright/test").Page} page
 */
async function openBillingHistory(page) {
  await page.getByTestId("avatar-menu").click();
  await page.getByTestId("avatar-menu-item").getByText("Billing history", { exact: true }).click();
  await expect(page.getByRole("heading", { name: "Billing history", exact: true })).toBeVisible();
}

/**
 * List each visible action button that occupies its row alone.
 * A button passes when a heading, text, field, or another control in its section overlaps its row.
 * Selectable cards and pressed-state options are list items, not actions; text-styled buttons read as links.
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<string[]>}
 */
async function loneButtons(page) {
  return page.evaluate(() => {
    const visible = element => {
      const box = element.getBoundingClientRect();
      return box.width > 1 && box.height > 1 && getComputedStyle(element).visibility !== "hidden";
    };
    const textStyled = element => {
      const style = getComputedStyle(element);
      return style.borderTopStyle === "none" && style.backgroundColor === "rgba(0, 0, 0, 0)";
    };
    const content = element => ["INPUT", "SELECT", "TEXTAREA", "BUTTON", "IMG", "svg", "A", "CODE", "TIME", "LABEL"].includes(element.tagName) ||
      [...element.childNodes].some(node => node.nodeType === Node.TEXT_NODE && node.textContent.trim());
    const section = button => {
      let node = button.parentElement;
      while (!node.matches("section, li, form, dialog, header, footer, article, nav, aside, main, body") || getComputedStyle(node).display === "contents") node = node.parentElement;
      return node;
    };
    return [...document.querySelectorAll("button, a.button")]
      .filter(button => visible(button) && !button.matches(".cw-node, .cw-name, .routing-tree__branch, [aria-pressed]") && !textStyled(button))
      .filter(button => {
        const box = button.getBoundingClientRect();
        return ![...section(button).querySelectorAll("*")].some(element => {
          if (button.contains(element) || element.contains(button) || !content(element) || !visible(element)) return false;
          const other = element.getBoundingClientRect();
          return Math.min(box.bottom, other.bottom) - Math.max(box.top, other.top) > 4;
        });
      })
      .map(button => `${button.textContent.trim().replace(/\s+/g, " ") || button.getAttribute("aria-label")} at ${innerWidth}px`);
  });
}

/**
 * Locate the funding checkout controls of a prepaid account page and read its saved checkout state.
 * @param {import("@playwright/test").Page} page
 * @param {string} accountID
 */
function fundingCheckoutView(page, accountID) {
  const intentKey = `llm-proxy:funding-intent:${accountID}`;
  return {
    funding: page.getByRole("region", { name: "Add funds", exact: true }),
    history: page.getByRole("region", { name: "Funding history", exact: true }),
    paddle: page.getByRole("dialog", { name: "Controlled Paddle checkout", exact: true }),
    closePaddle: () => page.getByRole("button", { name: "Close controlled checkout", exact: true }).click(),
    /** Open Billing history, where funding history lists every order. */
    showHistory: () => openBillingHistory(page),
    /**
     * Continue a funding order from Billing history, which returns to the dashboard checkout and brings its controls into view.
     * @param {{ order: { id: string } }} record
     */
    continueOrder: async record => {
      await openBillingHistory(page);
      await page.locator(`payment-history [data-payment-order="${record.order.id}"]`).getByRole("button", { name: "Continue payment", exact: true }).click();
      await expect(page.locator("connection-dashboard")).toBeVisible();
      await expect(page.locator("funding-checkout .funding-primary")).toBeInViewport();
    },
    /** Transaction identifiers that the controlled Paddle overlay opened on this page, in order. */
    opened: () => page.evaluate(() => (window.paddleFixture?.opened ?? []).map(options => options.transactionId)),
    /** The saved funding intent exactly as stored. */
    intent: () => page.evaluate(key => sessionStorage.getItem(key), intentKey),
    /** @param {string | null} value */
    setIntent: value => page.evaluate(([key, value]) => value === null ? sessionStorage.removeItem(key) : sessionStorage.setItem(key, value), [intentKey, value]),
    continuation: () => page.evaluate(key => JSON.parse(sessionStorage.getItem(key)), paymentContinuationKey),
  };
}

/** Reconciliation cases of the journal evidence fixture in page order, with their rendered labels; the last case is on the second page. */
const journalCaseFixtures = Object.freeze([
  { reason: "usage_unknown", state: "open", label: "Usage unknown · Open" },
  { reason: "usage_unresolved", state: "open", label: "Usage unresolved · Open" },
  { reason: "policy_unresolved", state: "open", label: "Policy unresolved · Open" },
  { reason: "limit_unresolved", state: "open", label: "Limit unresolved · Open" },
  { reason: "platform_exposure", state: "open", label: "Platform exposure · Open" },
  { reason: "execution_result_unknown", state: "resolved", label: "Execution result unknown · Resolved" },
]);

/**
 * Serve two pages of journal requests, two pages of each kind of request evidence, and two pages of itemized charges.
 * A test changes `requests` and `summary` records, or replaces one resource response through `overrides[resource]`.
 * @param {import("@playwright/test").Page} page
 * @param {string} accountPath
 */
async function installJournalEvidenceRoutes(page, accountPath) {
  const recordID = (kind, digit) => `${kind}-${digit.repeat(32)}`;
  const usd = (numerator, denominator) => ({ numerator, denominator });
  const recordedAt = "2026-12-02T10:02:00Z";
  const text = {
    id: recordID("request", "1"), tenant_id: defaultTenantID, grant_id: recordID("grant", "c"), grant_revision: 1,
    provider: "openai", model: "gpt-6.2-sol", operation: "text", catalog_revision: `sha256-${"e".repeat(64)}`,
    execution_kind: "text_request", execution_id: "retained-text", state: "completed", usage_state: "unknown", created_at: recordedAt, updated_at: recordedAt,
  };
  const service = {
    ...text, id: recordID("request", "2"), grant_id: recordID("grant", "d"), provider: "elevenlabs", operation: "audio_alignment",
    execution_kind: "media_operation", execution_id: "retained-media", state: "uncertain",
  };
  delete service.model;
  const attempt = (digit, number) => ({ id: recordID("attempt", digit), number, state: "observed", dispatched_at: recordedAt, observed_at: recordedAt, created_at: recordedAt, updated_at: recordedAt });
  const cases = journalCaseFixtures.map(({ reason, state }, index) => ({
    id: recordID("case", String(index + 1)), reason, state, created_at: recordedAt, ...(state === "resolved" ? { resolved_at: recordedAt } : {}),
  }));
  const evidencePages = {
    attempts: { key: "attempts", pages: [[attempt("1", 1)], [attempt("2", 2)]] },
    observations: { key: "observations", pages: [
      [{ id: recordID("observation", "1"), attempt_id: recordID("attempt", "1"), completeness: "unknown", outcome: "continue", observed_at: recordedAt, created_at: recordedAt, quantities: [
        { dimension: "input_tokens", unit: "token", value: "9007199254740993" },
        { dimension: "output_tokens", unit: "token", value: "0" },
        { dimension: "cache_read_tokens", unit: "token", unknown_reason: "not_reported", included_in: "input_tokens" },
      ] }],
      [{ id: recordID("observation", "2"), attempt_id: recordID("attempt", "2"), completeness: "complete", outcome: "complete", observed_at: recordedAt, created_at: recordedAt, quantities: [
        { dimension: "output_tokens", unit: "token", value: "1.25" },
      ] }],
    ] },
    "reconciliation-cases": { key: "cases", pages: [cases.slice(0, -1), cases.slice(-1)] },
  };
  const providerCost = usd("1", "100"), grossCharge = usd("13", "1000");
  const chargePages = [
    [{
      id: recordID("charge", "1"), request_id: text.id, attempt_id: recordID("attempt", "1"), observation_id: recordID("observation", "1"),
      price_snapshot_id: recordID("price", "1"), state: "rated", created_at: recordedAt,
      rating: {
        state: "resolved", provider_cost: providerCost, customer_charge: grossCharge, minimum_adjustment: usd("0", "1"), unresolved_dimensions: [],
        lines: [{
          dimension: "input_tokens", component: "input_tokens", quantity: "10", quantity_unit: "token", rate_unit: "USD/1M_tokens", provider_rate: "1000",
          provider_cost: providerCost, customer_rate: usd("1300", "1"), customer_charge: grossCharge,
        }],
      },
      customer_charge: grossCharge, net_customer_charge: usd("3", "250"),
      customer_adjustments: [{ id: recordID("credit", "1"), credit: usd("1", "1000"), reason: "Approved correction", created_at: recordedAt }],
    }],
    [{
      id: recordID("charge", "2"), request_id: service.id, attempt_id: recordID("attempt", "2"), observation_id: recordID("observation", "2"),
      price_snapshot_id: recordID("price", "1"), state: "usage_unresolved", created_at: recordedAt,
      rating: { state: "unresolved", lines: [], provider_cost: null, customer_charge: null, minimum_adjustment: null, unresolved_dimensions: ["input_tokens"] },
      customer_charge: null, net_customer_charge: null, customer_adjustments: [],
    }],
  ];
  const fixture = {
    requests: { text, service },
    summary: { state: "unresolved", provider_cost: providerCost, customer_charge: null, customer_credits: null, net_customer_charge: null },
    /** @type {Record<string, Parameters<import("@playwright/test").Route["fulfill"]>[0]>} */
    overrides: {},
  };
  /** Serve page one without a cursor and page two after it. */
  const pageAt = (pages, cursor, key) => cursor ? { [key]: pages[1], next_cursor: "" } : { [key]: pages[0], next_cursor: pages[0].at(-1).id };
  const serve = (route, resource, body) => route.fulfill(fixture.overrides[resource] ?? { json: body });
  await page.route(`${accountPath}/requests**`, route => {
    const url = new URL(route.request().url());
    const cursor = url.searchParams.get("cursor");
    const [requestID, resource] = url.pathname.split("/requests")[1].split("/").filter(Boolean);
    if (!requestID) return serve(route, "requests", pageAt([[fixture.requests.text], [fixture.requests.service]], cursor, "requests"));
    if (!resource) return serve(route, "request", Object.values(fixture.requests).find(request => request.id === requestID));
    if (resource === "charge-summary") return serve(route, resource, { request_id: requestID, attempt_count: 1, charge_count: 1, ...fixture.summary });
    return serve(route, resource, pageAt(evidencePages[resource].pages, cursor, evidencePages[resource].key));
  });
  await page.route(`${accountPath}/charges?*`, route => serve(route, "charges", pageAt(chargePages, new URL(route.request().url()).searchParams.get("cursor"), "charges")));
  return fixture;
}

/**
 * Open Balance activity in Billing history and load the second page of reservations and of ledger entries.
 * @param {import("@playwright/test").Page} page
 */
async function openBalanceActivity(page) {
  await openBillingHistory(page);
  const activity = page.getByRole("region", { name: "Balance activity", exact: true });
  for (const name of ["Load more reservations", "Load more ledger entries"]) {
    const nextPage = activity.locator(".funds-history + .action-row > button").and(activity.getByRole("button", { name, exact: true }));
    await nextPage.click();
    await expect(nextPage).toHaveCount(0);
  }
  await expect(activity.locator("[data-funds-reservation]")).toHaveCount(2);
  await expect(activity.locator("[data-funds-entry]")).toHaveCount(2);
  return activity;
}

/** Read the named control rows, the usage metric grid, and page overflow in one synchronous page read. */
async function controlLayoutSnapshot(page, rows) {
  return page.evaluate(rows => {
    const measure = element => {
      const box = element.getBoundingClientRect();
      return { x: box.x, y: box.y, width: box.width, height: box.height };
    };
    const cards = [...document.querySelectorAll("usage-metrics > usage-card")].map(measure);
    return {
      rows: Object.fromEntries(Object.entries(rows).map(([name, selectors]) => {
        const matches = selectors.map(selector => [...document.querySelectorAll(selector)]);
        return [name, { missing: selectors.filter((_, index) => !matches[index].length), boxes: matches.flat().map(measure) }];
      })),
      metrics: { count: cards.length, columns: new Set(cards.map(card => card.x)).size, rows: new Set(cards.map(card => card.y)).size },
      scrollWidth: document.documentElement.scrollWidth,
    };
  }, rows);
}

/** Assert that visible controls share one row in order, or continue on a following row when the layout wraps. */
function expectControlRow(layout, name, row) {
  expect(row.missing, `${name} controls`).toEqual([]);
  for (const box of row.boxes) expect(box.width > 0 && box.height > 0, `${name} controls are visible`).toBe(true);
  for (let index = 1; index < row.boxes.length; index++) {
    const previous = row.boxes[index - 1];
    const current = row.boxes[index];
    if (layout === "wrap" && current.y >= previous.y + previous.height - 1) continue;
    expect(Math.abs(current.y + current.height / 2 - previous.y - previous.height / 2), `${name} alignment`).toBeLessThanOrEqual(1);
    expect(current.x, `${name} order`).toBeGreaterThanOrEqual(previous.x + previous.width - 1);
  }
}

/**
 * Build configured management provider profiles from the controlled protocol catalog.
 * @param {string} providerID
 * @returns {Promise<object>}
 */
async function catalogMediaProviderProfile(providerID) {
  const catalog = loadYAML(await readFile(path.join(protocolRoot, "providers.yml"), "utf8"));
  const provider = catalog.providers.find((entry) => entry.id === providerID);
  const settings = { grpc_address: "localhost:50051", grpc_tls: "false" };
  const modelsFor = (operation) => provider.offerings.filter((offering) => offering.operations.includes(operation)).map((offering) => offering.model);
  const transcriptionModels = modelsFor("audio_transcription");
  const speechModels = modelsFor("speech_generation");
  const families = new Set(provider.offerings.map((offering) => catalog.models.find((model) => model.id === offering.model).family));
  return {
    id: provider.id,
    label: provider.label,
    api_service_label: provider.api_service_label,
    key_acquisition_url: provider.key_acquisition_url,
    aliases: [],
    configured: true,
    capabilities: [...new Set(provider.offerings.flatMap((offering) => offering.operations))],
    resources: (provider.resources || []).map((resource) => resource.kind),
    services: (provider.services || []).map(({ operation, controls, limits, price }) => ({ operation, controls, limits, price })),
    model_families: [...families].map((family) => ({ id: family, label: family })),
    fields: provider.fields.map(({ environment, ...field }) => field.secret
      ? { ...field, configured: true, masked_value: "configured" }
      : { ...field, configured: true, value: settings[field.id] }),
    text_model: "",
    system_prompt: "",
    text_default_model: "",
    text_models: [],
    supports_dictation: transcriptionModels.length > 0,
    ...(transcriptionModels.length ? { transcription_default_model: transcriptionModels[0] } : {}),
    transcription_models: transcriptionModels,
    supports_speech: speechModels.length > 0,
    ...(speechModels.length ? { speech_default_model: speechModels[0] } : {}),
    speech_models: speechModels,
    prepaid_offerings: [],
  };
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {{ initialAuthStatus?: "authenticated" | "unauthenticated", emitInitialAuthEvent?: boolean, alpineModuleFailure?: boolean, backendModuleMismatch?: boolean }} options
 * @returns {Promise<void>}
 */
async function installAssetRoutes(page, options = {}) {
  await page.route("https://loopaware.mprlab.com/**", async (route) =>
    route.fulfill({ body: "", contentType: "application/javascript" }),
  );
  await page.route("https://accounts.google.com/**", async (route) => route.abort());
  await page.route("**/alpinejs@3.17.1/dist/module.esm.js", async (route) => {
    if (options.alpineModuleFailure) {
      await route.abort("blockedbyclient");
      return;
    }
    await fulfillFile(route, "node_modules/alpinejs/dist/module.esm.js", "application/javascript");
  });
  if (options.backendModuleMismatch) {
    await page.route("**/assets/llm-proxy/js/core/backendClient.js*", async (route) =>
      route.fulfill({ body: "export {};", contentType: "application/javascript" }),
    );
  }
  await page.route("**/js-yaml@5.4.1/dist/browser/js-yaml.umd.min.js", async (route) =>
    fulfillFile(route, "node_modules/js-yaml/dist/browser/js-yaml.umd.min.js", "application/javascript"),
  );
  await page.route("**/mpr-ui.css", async (route) =>
    route.fulfill({ body: mprShellLayerCSS(), contentType: "text/css" }),
  );
  await page.route("**/mpr-ui-config.js", async (route) =>
    route.fulfill({
      body: mprUIConfigMock(),
      contentType: "application/javascript",
    }),
  );
  await page.route("**/mpr-ui.js", async (route) =>
    route.fulfill({
      body: mprUIBundleMock(options.initialAuthStatus || "authenticated", options.emitInitialAuthEvent !== false),
      contentType: "application/javascript",
    }),
  );
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {import("@playwright/test").Locator} footer
 * @returns {Promise<void>}
 */
async function expectStickyFooterGeometry(page, footer) {
  await page.evaluate(async () => {
    const rootElement = document.documentElement;
    const previousScrollBehavior = rootElement.style.scrollBehavior;
    rootElement.style.scrollBehavior = "auto";
    window.scrollTo(0, rootElement.scrollHeight);
    await new Promise((resolve) => requestAnimationFrame(resolve));
    rootElement.style.scrollBehavior = previousScrollBehavior;
  });
  const geometry = await footer.getByRole("contentinfo").evaluate((footerSurfaceElement) => {
    const footerBounds = footerSurfaceElement.getBoundingClientRect();
    const mainElement = document.querySelector("body > main");
    if (!mainElement) {
      throw new Error("public_site_main_missing");
    }
    const mainBounds = mainElement.getBoundingClientRect();
    return {
      anchoredBottom: Math.abs(footerBounds.bottom - window.innerHeight) <= 0.5,
      anchoredLeft: Math.abs(footerBounds.left) <= 0.5,
      anchoredRight: Math.abs(footerBounds.right - document.documentElement.clientWidth) <= 0.5,
      mainFooterOverlap: mainBounds.bottom - footerBounds.top,
      position: getComputedStyle(footerSurfaceElement).position,
    };
  });
  expect(geometry.position).toBe("fixed");
  expect(geometry.anchoredBottom).toBe(true);
  expect(geometry.anchoredLeft).toBe(true);
  expect(geometry.anchoredRight).toBe(true);
  expect(geometry.mainFooterOverlap).toBeLessThanOrEqual(0.5);
  await expectCompactFooterGeometry(footer);
}

/**
 * @param {import("@playwright/test").Locator} footer
 * @returns {Promise<void>}
 */
async function expectCompactFooterGeometry(footer) {
  const geometry = await footer.getByRole("contentinfo").evaluate((footerSurfaceElement) => ({
    clientWidth: footerSurfaceElement.clientWidth,
    height: footerSurfaceElement.getBoundingClientRect().height,
    scrollWidth: footerSurfaceElement.scrollWidth,
  }));
  expect(geometry.height).toBeLessThanOrEqual(PUBLIC_FOOTER_COMPACT_MAX_HEIGHT);
  expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.clientWidth);
}

/**
 * @param {string} html
 * @returns {{ header: string, footer: string, headerOffset: number, mainOffset: number, footerOffset: number }}
 */
function publicShellMarkup(html) {
  const header = html.match(/    <mpr-header[\s\S]*?    <\/mpr-header>/)?.[0] || "";
  const footer = html.match(/    <mpr-footer[\s\S]*?    <\/mpr-footer>/)?.[0] || "";
  const headerOffset = html.indexOf(header);
  const mainOffset = html.indexOf("<main");
  const footerOffset = html.indexOf(footer);
  if (!header || !footer || headerOffset === -1 || mainOffset === -1 || footerOffset === -1) {
    throw new Error("public_site_shell_missing");
  }
  return { header, footer, headerOffset, mainOffset, footerOffset };
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<void>}
 */
async function expectCenteredValueStrip(page) {
  const facts = await page.locator("#routing-overview").evaluate((overviewElement) => {
    const gridElement = overviewElement.querySelector(".value-strip__grid");
    if (!gridElement) {
      throw new Error("landing_value_strip_grid_missing");
    }
    const stripStyle = getComputedStyle(overviewElement);
    const gridStyle = getComputedStyle(gridElement);
    const gridRect = gridElement.getBoundingClientRect();
    const followingSection = overviewElement.nextElementSibling;
    if (!followingSection) {
      throw new Error("landing_routing_overview_following_section_missing");
    }
    const followingSectionStyle = getComputedStyle(followingSection);
    const pageStyle = getComputedStyle(document.body);
    return {
      followsSectionContract: overviewElement.classList.contains("section"),
      gridBackground: gridStyle.backgroundColor,
      gridBorderTopWidth: gridStyle.borderTopWidth,
      itemCount: gridElement.querySelectorAll(":scope > p").length,
      leftGap: gridRect.left,
      pageBackground: pageStyle.backgroundColor,
      paddingBottom: parseFloat(stripStyle.paddingBottom),
      paddingTop: parseFloat(stripStyle.paddingTop),
      rightGap: document.documentElement.clientWidth - gridRect.right,
      stripBackground: stripStyle.backgroundColor,
      stripBorderBottomWidth: stripStyle.borderBottomWidth,
      stripBorderTopWidth: stripStyle.borderTopWidth,
      followingSectionBackground: followingSectionStyle.backgroundColor,
    };
  });
  expect(facts.itemCount).toBe(3);
  expect(facts.followsSectionContract).toBe(true);
  expect(facts.stripBorderTopWidth).toBe("1px");
  expect(facts.stripBorderBottomWidth).toBe("1px");
  expect(facts.gridBorderTopWidth).toBe("1px");
  expect(facts.stripBackground).not.toBe(facts.gridBackground);
  expect(facts.stripBackground).not.toBe(facts.pageBackground);
  expect(facts.stripBackground).not.toBe(facts.followingSectionBackground);
  expect(facts.paddingTop).toBeGreaterThanOrEqual(48);
  expect(facts.paddingBottom).toBeGreaterThanOrEqual(48);
  expect(facts.leftGap).toBeGreaterThan(0);
  expect(facts.rightGap).toBeGreaterThan(0);
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<void>}
 */
async function expectAlignedCatalogRows(page) {
  const rowsAreAligned = await page.locator("[data-catalog-row]").evaluateAll((rowElements, expectedColumnCount) =>
    rowElements.every((rowElement) => {
      const rowBounds = rowElement.getBoundingClientRect();
      const cellElements = Array.from(rowElement.querySelectorAll(":scope > td"));
      return cellElements.length === expectedColumnCount && cellElements.every((cellElement) => {
        const cellBounds = cellElement.getBoundingClientRect();
        return getComputedStyle(cellElement).display === "table-cell" &&
          cellBounds.top === rowBounds.top &&
          cellBounds.bottom === rowBounds.bottom;
      });
    }), catalogColumnCount);
  expect(rowsAreAligned).toBe(true);
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<void>}
 */
async function installClipboardMock(page) {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        writeText: async (text) => {
          window.__llmProxyCopiedText = String(text);
        },
      },
    });
  });
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<string>}
 */
async function copiedText(page) {
  return page.evaluate(() => window.__llmProxyCopiedText || "");
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<void>}
 */
async function expectHeaderNoticeGeometry(page) {
  const noticeFacts = await headerNoticeFacts(page);
  expect(noticeFacts.regionSlot).toBe("aux");
  expect(noticeFacts.regionBeforeAvatar).toBe(true);
  expect(noticeFacts.regionPointerEvents).toBe("none");
  expect(noticeFacts.noticePointerEvents).toBe("none");
  expect(noticeFacts.notice.top).toBeGreaterThanOrEqual(noticeFacts.header.top);
  expect(noticeFacts.notice.bottom).toBeLessThanOrEqual(noticeFacts.header.bottom);
  expect(noticeFacts.notice.left).toBeGreaterThanOrEqual(noticeFacts.header.left);
  expect(noticeFacts.notice.right).toBeLessThanOrEqual(noticeFacts.header.right);
  expect(noticeFacts.notice.right).toBeLessThanOrEqual(noticeFacts.avatar.left);
  expect(noticeFacts.avatar.right).toBeLessThanOrEqual(noticeFacts.header.right);
  expect(noticeFacts.avatar.top).toBeGreaterThanOrEqual(noticeFacts.header.top);
  expect(noticeFacts.avatar.bottom).toBeLessThanOrEqual(noticeFacts.header.bottom);
  expect(noticeFacts.avatarHit.inUser).toBe(true);
  expect(noticeFacts.avatarHit.inNotice).toBe(false);
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<void>}
 */
async function expectHeaderNoticeSignInGeometry(page) {
  const noticeFacts = await page.evaluate(() => {
    const headerElement = document.querySelector("#llm-proxy-header");
    const notificationRegion = headerElement?.querySelector("notification-region");
    const noticeElement = notificationRegion?.querySelector(".notice");
    const signInButton = headerElement?.querySelector('[data-testid="sign-in"]');
    if (!headerElement || !notificationRegion || !noticeElement || !signInButton) {
      throw new Error("header_sign_in_notification_elements_missing");
    }
    const noticeRect = noticeElement.getBoundingClientRect();
    const signInRect = signInButton.getBoundingClientRect();
    const headerRect = headerElement.getBoundingClientRect();
    const hit = document.elementFromPoint(signInRect.left + signInRect.width / 2, signInRect.top + signInRect.height / 2);
    return {
      header: { top: headerRect.top, right: headerRect.right, bottom: headerRect.bottom, left: headerRect.left },
      notice: { top: noticeRect.top, right: noticeRect.right, bottom: noticeRect.bottom, left: noticeRect.left },
      signIn: { top: signInRect.top, right: signInRect.right, bottom: signInRect.bottom, left: signInRect.left },
      signInHit: Boolean(hit?.closest('[data-testid="sign-in"]')),
    };
  });
  expect(noticeFacts.notice.top).toBeGreaterThanOrEqual(noticeFacts.header.top);
  expect(noticeFacts.notice.bottom).toBeLessThanOrEqual(noticeFacts.header.bottom);
  expect(noticeFacts.notice.right).toBeLessThanOrEqual(noticeFacts.signIn.left);
  expect(noticeFacts.signIn.right).toBeLessThanOrEqual(noticeFacts.header.right);
  expect(noticeFacts.signInHit).toBe(true);
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<{
 *   regionSlot: string | null,
 *   regionBeforeAvatar: boolean,
 *   regionPointerEvents: string,
 *   noticePointerEvents: string,
 *   header: { top: number, right: number, bottom: number, left: number },
 *   notice: { top: number, right: number, bottom: number, left: number },
 *   avatar: { top: number, right: number, bottom: number, left: number },
 *   avatarHit: { inUser: boolean, inNotice: boolean },
 * }>}
 */
async function headerNoticeFacts(page) {
  return page.evaluate(() => {
    const headerElement = document.querySelector("#llm-proxy-header");
    const notificationRegion = headerElement?.querySelector("notification-region");
    const noticeElement = notificationRegion?.querySelector(".notice");
    const userMenu = headerElement?.querySelector("mpr-user");
    const avatarButton = userMenu?.querySelector('[data-testid="avatar-menu"]');
    if (!headerElement || !notificationRegion || !noticeElement || !userMenu || !avatarButton) {
      throw new Error("header_notification_elements_missing");
    }

    const noticeRect = noticeElement.getBoundingClientRect();
    const headerRect = headerElement.getBoundingClientRect();
    const avatarRect = avatarButton.getBoundingClientRect();
    const hitAtElementCenter = (element) => {
      const rect = element.getBoundingClientRect();
      return document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
    };
    const avatarHit = hitAtElementCenter(avatarButton);

    return {
      regionSlot: notificationRegion.getAttribute("slot"),
      regionBeforeAvatar: Boolean(notificationRegion.compareDocumentPosition(userMenu) & Node.DOCUMENT_POSITION_FOLLOWING),
      regionPointerEvents: getComputedStyle(notificationRegion).pointerEvents,
      noticePointerEvents: getComputedStyle(noticeElement).pointerEvents,
      header: {
        top: headerRect.top,
        right: headerRect.right,
        bottom: headerRect.bottom,
        left: headerRect.left,
      },
      notice: {
        top: noticeRect.top,
        right: noticeRect.right,
        bottom: noticeRect.bottom,
        left: noticeRect.left,
      },
      avatar: {
        top: avatarRect.top,
        right: avatarRect.right,
        bottom: avatarRect.bottom,
        left: avatarRect.left,
      },
      avatarHit: {
        inUser: Boolean(avatarHit?.closest("mpr-user")),
        inNotice: Boolean(avatarHit?.closest(".notice")),
      },
    };
  });
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<void>}
 */
async function expectHeaderBrandGeometry(page) {
  const brandFacts = await headerBrandFacts(page);
  expect(brandFacts.logoBeforeTitle).toBe(true);
  expect(brandFacts.brand.top).toBeGreaterThanOrEqual(brandFacts.header.top);
  expect(brandFacts.brand.bottom).toBeLessThanOrEqual(brandFacts.header.bottom);
  expect(brandFacts.brand.left).toBeGreaterThanOrEqual(brandFacts.header.left);
  expect(brandFacts.logo.left).toBeGreaterThanOrEqual(brandFacts.brand.left);
  expect(brandFacts.logo.right).toBeLessThanOrEqual(brandFacts.title.left);
  expect(brandFacts.title.right).toBeLessThanOrEqual(brandFacts.brand.right);
  expect(brandFacts.brand.right).toBeLessThanOrEqual(brandFacts.notice.left);
  expect(brandFacts.notice.right).toBeLessThanOrEqual(brandFacts.avatar.left);
  expect(brandFacts.avatar.right).toBeLessThanOrEqual(brandFacts.header.right);
}

/**
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<{
 *   logoBeforeTitle: boolean,
 *   header: { top: number, right: number, bottom: number, left: number },
 *   brand: { top: number, right: number, bottom: number, left: number },
 *   logo: { top: number, right: number, bottom: number, left: number },
 *   title: { top: number, right: number, bottom: number, left: number },
 *   notice: { top: number, right: number, bottom: number, left: number },
 *   avatar: { top: number, right: number, bottom: number, left: number },
 * }>}
 */
async function headerBrandFacts(page) {
  return page.evaluate(() => {
    const headerElement = document.querySelector("#llm-proxy-header");
    const brandElement = headerElement?.querySelector(".llm-proxy-header-brand");
    const logoElement = brandElement?.querySelector(".llm-proxy-header-brand__logo");
    const titleElement = brandElement?.querySelector(".llm-proxy-header-brand__title");
    const noticeElement = headerElement?.querySelector(".notice");
    const avatarButton = headerElement?.querySelector('[data-testid="avatar-menu"]');
    if (!headerElement || !brandElement || !logoElement || !titleElement || !noticeElement || !avatarButton) {
      throw new Error("header_brand_elements_missing");
    }

    const headerRect = headerElement.getBoundingClientRect();
    const brandRect = brandElement.getBoundingClientRect();
    const logoRect = logoElement.getBoundingClientRect();
    const titleRect = titleElement.getBoundingClientRect();
    const noticeRect = noticeElement.getBoundingClientRect();
    const avatarRect = avatarButton.getBoundingClientRect();
    const rectFacts = (rect) => ({
      top: rect.top,
      right: rect.right,
      bottom: rect.bottom,
      left: rect.left,
    });

    return {
      logoBeforeTitle: Boolean(logoElement.compareDocumentPosition(titleElement) & Node.DOCUMENT_POSITION_FOLLOWING),
      header: rectFacts(headerRect),
      brand: rectFacts(brandRect),
      logo: rectFacts(logoRect),
      title: rectFacts(titleRect),
      notice: rectFacts(noticeRect),
      avatar: rectFacts(avatarRect),
    };
  });
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {number} status
 * @param {object} [usage]
 * @returns {Promise<void>}
 */
async function installUsageResponse(page, status, usage = managementUsage("30d")) {
  await page.unroute(usageRequestPattern());
  await page.route(usageRequestPattern(), async (route) => {
    await route.fulfill({ status, json: usage });
  });
}

/**
 * @returns {string}
 */
function usageRequestPattern() {
  return new RegExp(`${baseURL}/api/management/(?:tenants/[^/]+/)?usage\\?interval=[^/]*$`);
}

/**
 * @returns {string}
 */
function usageFailuresRequestPattern() {
  return new RegExp(`${baseURL}/api/management/(?:tenants/[^/]+/)?usage/failures\\?`);
}

/**
 * @returns {string}
 */
function usageRejectionsRequestPattern() {
  return new RegExp(`${baseURL}/api/management/(?:tenants/[^/]+/)?usage/rejections\\?`);
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {object} response
 * @returns {Promise<void>}
 */
async function installUsageFailuresResponse(page, response) {
  await page.route(usageFailuresRequestPattern(), async (route) => {
    const requestURL = new URL(route.request().url());
    expect(requestURL.searchParams.get("interval")).toBe(response.interval);
    expect(requestURL.searchParams.get("limit")).toBe("25");
    expect(requestURL.searchParams.getAll("interval")).toHaveLength(1);
    expect(requestURL.searchParams.getAll("limit")).toHaveLength(1);
    await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: response });
  });
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {object} response
 * @returns {Promise<void>}
 */
async function installUsageRejectionsResponse(page, response) {
  await page.route(usageRejectionsRequestPattern(), async (route) => {
    const requestURL = new URL(route.request().url());
    expect(requestURL.searchParams.get("interval")).toBe(response.interval);
    expect(requestURL.searchParams.get("limit")).toBe("25");
    await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: response });
  });
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {() => any[]} profiles
 * @param {(body: any) => any} [transform]
 * @returns {Promise<void>}
 */
async function installConnectionInventoryRoute(page, profiles, transform = (body) => body) {
  await page.route(`${baseURL}/api/management/billing-accounts`, route=>route.fulfill({json:{billing_accounts:[]}}));
  await page.route(`${baseURL}/api/management/tenants/*/connections`, async route=>{
    const tenantID=new URL(route.request().url()).pathname.split('/')[4];
    const profile=profiles().find(profile=>profile.tenant.id===tenantID);
    if(!profile){await route.fulfill({status:404});return;}
    const assignments=profile.providers.filter(provider=>provider.configured).map(provider=>({provider:provider.id,kind:'account_connection',resource_id:fixtureConnectionID(profile,provider.id)}));
    await route.fulfill({json:{assignments}});
  });
  await page.route(`${baseURL}/api/management/connections`, async (route) => {
    if (route.request().method() !== "GET") { await route.fulfill({status:405}); return; }
    const tenants = profiles();
    const connections = tenants.flatMap((profile) => profile.providers.filter((provider) => provider.configured).map((provider) => ({
      id: fixtureConnectionID(profile,provider.id),
      name: `${profile.tenant.name} ${provider.label}`,
      provider: provider.id,
      version: 1,
      tenant_ids: [profile.tenant.id],
      fields: provider.fields,
      created_at: profile.tenant.created_at,
      updated_at: profile.tenant.updated_at,
    })));
    await route.fulfill({json: transform({connections, providers: tenants[0].providers, next_cursor: ""})});
  });
}

function fixtureConnectionID(profile,providerID) {
  return `connection-${createHash("sha256").update(`${profile.tenant.id}/${providerID}`).digest("hex").slice(0,32)}`;
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {{ profiles?: object[], usageRequests?: Record<string, number>, accountUsageRequests?: number, admin?: boolean }} [options]
 * @returns {Promise<{
 *   order: string[],
 *   profiles: Map<string, any>,
 *   requests: Array<{ method: string, path: string }>
 * }>}
 */
async function installMultiTenantRoutes(page, options = {}) {
  const initialProfiles = options.profiles || [
    managementTenantProfile("tenant_1", "Default"),
    managementTenantProfile("tenant_2", "Research"),
  ];
  const state = {
    order: initialProfiles.map((profile) => profile.tenant.id),
    profiles: new Map(initialProfiles.map((profile) => [profile.tenant.id, profile])),
    requests: [],
  };
  let createdTenantSequence = initialProfiles.length + 1;
  await installConnectionInventoryRoute(page, () => [...state.profiles.values()]);
  const tenantRoutePattern = new RegExp(`${baseURL.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/api/management/tenants/[^/]+(?:/.*)?$`);

  await page.route(tenantRoutePattern, async (route) => {
    const request = route.request();
    const requestURL = new URL(request.url());
    const path = requestURL.pathname;
    state.requests.push({ method: request.method(), path });
    const relativePath = path.slice("/api/management/tenants/".length);
    const [tenantID, resource, providerID] = relativePath.split("/");
    if(resource==='connections' && !providerID) {await route.fallback();return;}
    const profile = state.profiles.get(tenantID);
    if (!profile) {
      await route.fulfill({ status: 404 });
      return;
    }
    if (!resource) {
      if (request.method() === "GET") {
        await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
        return;
      }
      if (request.method() === "PUT") {
        const { name } = request.postDataJSON();
        if (state.order.some((candidateID) => (
          candidateID !== tenantID &&
          state.profiles.get(candidateID).tenant.name.toLocaleLowerCase("en-US") === String(name).trim().toLocaleLowerCase("en-US")
        ))) {
          await route.fulfill({ status: 409, body: "managed_tenant_name_conflict" });
          return;
        }
        profile.tenant.name = String(name).trim();
        profile.tenant.updated_at = "2026-07-25T12:00:00Z";
        await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
        return;
      }
      if (request.method() === "DELETE") {
        if (state.order.length === 1) {
          await route.fulfill({ status: 409, body: "managed_final_tenant_deletion" });
          return;
        }
        state.order = state.order.filter((candidateID) => candidateID !== tenantID);
        state.profiles.delete(tenantID);
        await route.fulfill({ status: 204, body: "" });
        return;
      }
    }
    if (resource === "usage" && !providerID && request.method() === "GET") {
      const interval = requestURL.searchParams.get("interval") || "";
      await route.fulfill({
        json: managementUsage(interval, {
          requests: options.usageRequests?.[tenantID] ?? (tenantID === "tenant_1" ? 37 : 7),
        }),
      });
      return;
    }
    if (resource === "secrets") {
      if (request.method() === "POST") {
        profile.tenant.has_secret = true;
        await route.fulfill({
          headers: { "Cache-Control": "no-store" },
          json: { secret: `llmp_${tenantID}_generated`, profile },
        });
        return;
      }
    }
    if (resource === "defaults" && request.method() === "PUT") {
      profile.tenant.defaults = request.postDataJSON();
      await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
      return;
    }
    await route.fulfill({ status: httpInternalServerError });
  });

  await page.route(`${baseURL}/api/management/tenants`, async (route) => {
    const request = route.request();
    state.requests.push({ method: request.method(), path: new URL(request.url()).pathname });
    if (request.method() !== "POST") {
      await route.fulfill({ status: 405 });
      return;
    }
    const name = String(request.postDataJSON().name || "").trim();
    if (state.order.some((tenantID) => (
      state.profiles.get(tenantID).tenant.name.toLocaleLowerCase("en-US") === name.toLocaleLowerCase("en-US")
    ))) {
      await route.fulfill({ status: 409, body: "managed_tenant_name_conflict" });
      return;
    }
    const tenantID = `tenant_${createdTenantSequence}`;
    createdTenantSequence += 1;
    const profile = managementTenantProfile(tenantID, name, false);
    for (const provider of profile.providers) {
      clearFixtureProviderConnection(provider);
    }
    reconcileManagementProfileRoutingDefaults(profile);
    state.order.push(tenantID);
    state.profiles.set(tenantID, profile);
    await route.fulfill({ status: 201, headers: { "Cache-Control": "no-store" }, json: profile });
  });

  await page.route(`${baseURL}/api/management/account`, async (route) => {
    state.requests.push({ method: route.request().method(), path: new URL(route.request().url()).pathname });
    await route.fulfill({
      headers: { "Cache-Control": "no-store" },
      json: {
        user: {
          id: "user_1",
          email: "owner@example.com",
          display_name: "Owner",
          is_admin: options.admin || false,
        },
        tenants: state.order.map((tenantID) => {
          const tenant = state.profiles.get(tenantID).tenant;
          return {
            id: tenant.id,
            name: tenant.name,
            has_secret: tenant.has_secret,
            created_at: tenant.created_at,
            updated_at: tenant.updated_at,
          };
        }),
      },
    });
  });

  await page.route(`${baseURL}/api/management/usage?interval=*`, async (route) => {
    const requestURL = new URL(route.request().url());
    const interval = requestURL.searchParams.get("interval") || "";
    const accountRequests = options.accountUsageRequests ?? state.order.reduce(
      (total, tenantID) => total + (options.usageRequests?.[tenantID] ?? (tenantID === "tenant_1" ? 37 : 7)),
      0,
    );
    state.requests.push({ method: route.request().method(), path: requestURL.pathname });
    await route.fulfill({
      headers: { "Cache-Control": "no-store" },
      json: managementUsage(interval, { requests: accountRequests }),
    });
  });

  await page.route(`${baseURL}/api/management/admin/users`, async (route) => {
    await route.fulfill({ json: managementAdminUsers() });
  });
  return state;
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {{ usageStatus?: number, admin?: boolean, hasSecret?: boolean, generatedSecret?: string, profile?: object, profileStatus?: number, profileStatuses?: number[], profileError?: string, malformedProviderField?: boolean, malformedRoutingDefaults?: boolean, maskedKeys?: Record<string, string>, savedProviderIDs?: string[] }} options
 * @returns {Promise<void>}
 */
async function installManagementRoutes(page, options = {}) {
  const profileStatuses = [...(options.profileStatuses || [])];
  const profile = options.profile || managementProfile(options.admin || false, options.hasSecret !== false);
  await installConnectionInventoryRoute(page, () => [profile]);
  if (options.savedProviderIDs) {
    for (const provider of profile.providers) {
      if (options.savedProviderIDs.includes(provider.id)) {
        const fieldValues = Object.fromEntries(provider.fields.map((field) => [
          field.id,
          field.secret ? `sk-owner-${provider.id}` : fixtureProviderSettingValue(provider.id, field),
        ]));
        applyFixtureProviderConnection(provider, fieldValues, "sk-...saved");
      } else {
        clearFixtureProviderConnection(provider);
      }
    }
    reconcileManagementProfileRoutingDefaults(profile);
  }
  for (const [providerID, maskedKey] of Object.entries(options.maskedKeys || {})) {
    const provider = profile.providers.find((candidateProvider) => candidateProvider.id === providerID);
    if (!provider) {
      throw new Error(`management_fixture_provider_missing:${providerID}`);
    }
    const secretField = provider.fields.find((field) => field.secret);
    if (!secretField) {
      throw new Error(`management_fixture_provider_secret_field_missing:${providerID}`);
    }
    secretField.masked_value = maskedKey;
  }
  if (options.malformedRoutingDefaults) {
    profile.providers.push({
      id: "anthropic",
      label: "Anthropic",
      aliases: [],
      configured: false,
      fields: [providerAPIKeyField("Anthropic API key")],
      text_model: "claude-sonnet-5",
      system_prompt: "",
      text_default_model: "claude-sonnet-5",
      text_models: [{ id: "claude-sonnet-5" }],
      supports_dictation: false,
      transcription_models: [],
      prepaid_offerings: [],
    });
    profile.tenant.defaults.provider = "anthropic";
  }
  if (options.malformedProviderField) {
    const dashScopeProvider = profile.providers.find((provider) => provider.id === "dashscope");
    if (!dashScopeProvider) {
      throw new Error("management_fixture_provider_missing:dashscope");
    }
    const baseURLField = dashScopeProvider.fields.find((field) => field.id === "base_url");
    if (!baseURLField) {
      throw new Error("management_fixture_provider_field_missing:dashscope:base_url");
    }
    Reflect.deleteProperty(baseURLField, "value");
  }
  await page.route(`${baseURL}/api/management/account`, async (route) => {
    await route.fulfill({
      headers: { "Cache-Control": "no-store" },
      json: {
        user: {
          id: "user_1",
          email: "owner@example.com",
          display_name: "Owner",
          is_admin: options.admin || false,
        },
        tenants: [{
          id: profile.tenant.id,
          name: profile.tenant.name,
          has_secret: profile.tenant.has_secret,
          created_at: profile.tenant.created_at,
          updated_at: profile.tenant.updated_at,
        }],
      },
    });
  });
  await page.route(`${baseURL}${managementDefaultTenantPath}`, async (route) => {
    const profileStatus = profileStatuses.length > 0 ? profileStatuses.shift() : options.profileStatus;
    if (profileStatus && profileStatus !== httpOK) {
      await route.fulfill({ status: profileStatus, body: options.profileError || "authentication_required" });
      return;
    }
    await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
  });
  await page.route(usageRequestPattern(), async (route) => {
    const interval = new URL(route.request().url()).searchParams.get("interval") || "";
    const supportedInterval = usageIntervals.some((candidate) => candidate.id === interval);
    if (!supportedInterval) {
      await route.fulfill({ status: 400, json: { error: "managed_usage_interval_invalid" } });
      return;
    }
    await route.fulfill({ status: options.usageStatus || httpOK, json: managementUsage(interval) });
  });
  await page.route(`${baseURL}${managementDefaultTenantPath}/usage?interval=*`, async (route) => {
    const interval = new URL(route.request().url()).searchParams.get("interval") || "";
    await route.fulfill({ status: options.usageStatus || httpOK, json: managementUsage(interval) });
  });
  await page.route(`${baseURL}/api/management/admin/users`, async (route) => {
    await route.fulfill({ json: managementAdminUsers() });
  });
  await page.route(`${baseURL}${managementDefaultTenantPath}/secrets`, async (route) => {
    if (route.request().method() === "POST") {
      profile.tenant.has_secret = true;
      await route.fulfill({
        headers: { "Cache-Control": "no-store" },
        json: {
          secret: options.generatedSecret || "llmp_test_generated_secret",
          profile,
        },
      });
      return;
    }
    profile.tenant.has_secret = false;
    await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
  });
	await page.route(`${baseURL}${managementDefaultTenantPath}/defaults`, async (route) => {
    const defaults = /** @type {typeof profile.tenant.defaults} */ (route.request().postDataJSON());
    profile.tenant.defaults = defaults;
		await route.fulfill({ headers: { "Cache-Control": "no-store" }, json: profile });
	});

}

/**
 * @param {ReturnType<typeof managementProfile>} profile
 * @returns {void}
 */
function reconcileManagementProfileRoutingDefaults(profile) {
  const keyedProviders = profile.providers
    .filter((provider) => provider.configured)
    .toSorted((first, second) => first.id.localeCompare(second.id));
  const currentTextProvider = keyedProviders.find((provider) => provider.id === profile.tenant.defaults.provider);
  if (!currentTextProvider) {
    const nextTextProvider = keyedProviders[0];
    profile.tenant.defaults.provider = nextTextProvider ? nextTextProvider.id : "";
    profile.tenant.defaults.model = nextTextProvider ? nextTextProvider.text_model : "";
    profile.tenant.defaults.reasoning_effort = "";
  }
  const keyedDictationProviders = keyedProviders.filter((provider) => provider.supports_dictation);
  const currentDictationProvider = keyedDictationProviders.find(
    (provider) => provider.id === profile.tenant.defaults.transcription_provider,
  );
  if (!currentDictationProvider) {
    const nextDictationProvider = keyedDictationProviders[0];
    profile.tenant.defaults.transcription_provider = nextDictationProvider ? nextDictationProvider.id : "";
    profile.tenant.defaults.transcription_model = nextDictationProvider ? nextDictationProvider.transcription_default_model : "";
  }
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {string} value
 * @returns {Promise<boolean>}
 */
async function browserStorageContains(page, value) {
	return page.evaluate((candidateValue) => {
		const browserStorageValues = [
			...Object.values(localStorage),
			...Object.values(sessionStorage),
		];
		return browserStorageValues.some((storedValue) => storedValue.includes(candidateValue));
	}, value);
}

/**
 * @param {import("@playwright/test").Route} route
 * @param {string} relativePath
 * @param {string} contentType
 * @returns {Promise<void>}
 */
async function fulfillFile(route, relativePath, contentType) {
  await route.fulfill({
    body: await readFile(path.join(repoRoot, relativePath), "utf8"),
    contentType,
  });
}

/**
 * @param {http.IncomingMessage} request
 * @param {http.ServerResponse} response
 * @returns {Promise<void>}
 */
async function staticSiteHandler(request, response) {
  const requestURL = new URL(request.url || "/", baseURL);
  if (requestURL.pathname === publicCapabilitiesPath) {
    response.writeHead(200, { "Content-Type": "application/json", "Access-Control-Allow-Origin": "*" });
    response.end(JSON.stringify(publicCapabilities));
    return;
  }
  if (requestURL.pathname === configPath) {
    response.writeHead(200, { "Content-Type": mimeTypes[".yaml"] });
    response.end(`llmProxy:\n  managementApiOrigin: ${baseURL}\n  proxyOrigin: ${baseURL}\n`);
    return;
  }
  const routePath =
    requestURL.pathname === "/" || requestURL.pathname.endsWith("/")
      ? path.join(requestURL.pathname, "index.html")
      : requestURL.pathname;
  const filePath = path.normalize(path.join(siteRoot, routePath));
  if (!filePath.startsWith(siteRoot)) {
    response.writeHead(404);
    response.end();
    return;
  }
  const fileStats = await stat(filePath).catch(() => null);
  if (!fileStats || fileStats.isDirectory()) {
    response.writeHead(404);
    response.end();
    return;
  }

  if (path.basename(filePath) === "index.html") {
    const html = await readFile(filePath, "utf8");
    response.writeHead(200, { "Content-Type": mimeTypes[".html"] });
    response.end(html);
    return;
  }

  response.writeHead(200, { "Content-Type": mimeTypes[path.extname(filePath)] || "application/octet-stream" });
  createReadStream(filePath).pipe(response);
}

/**
 * @param {string} label
 * @param {boolean} [configured]
 * @param {string} [maskedValue]
 * @returns {object}
 */
function providerAPIKeyField(label, configured = false, maskedValue = "") {
  return {
    id: "api_key",
    label,
    kind: "credential",
    type: "opaque",
    required: true,
    default: "",
    secret: true,
    validation: { minimum_length: 1 },
    configured,
    ...(configured ? { masked_value: maskedValue } : {}),
  };
}

/** @returns {object} */
function dashScopeBaseURLField() {
  return {
    id: "base_url",
    label: "Alibaba Cloud API URL",
    kind: "setting",
    type: "url",
    required: true,
    default: "",
    secret: false,
    validation: {
      pattern: "^https://[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\\.ap-southeast-1\\.maas\\.aliyuncs\\.com/compatible-mode/v1$",
      allowed_schemes: ["https"],
    },
    configured: false,
    value: "",
  };
}

/**
 * @param {string} providerID
 * @param {object} field
 * @returns {string}
 */
function fixtureProviderSettingValue(providerID, field) {
  if (providerID === "dictator" && field.id === "grpc_address") {
    return "localhost:50051";
  }
  if (providerID === "dashscope" && field.id === "base_url") {
    return "https://fixture.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1";
  }
  if (providerID === "vertex-project" && field.id === "project_base_url") {
    return "https://aiplatform.googleapis.com/v1/projects/customer-fixture/locations/global";
  }
  if (field.default) {
    return field.default;
  }
  throw new Error(`management_fixture_provider_setting_missing:${providerID}:${field.id}`);
}

/**
 * @param {object} provider
 * @param {Record<string, string>} fieldValues
 * @param {string} maskedValue
 */
function applyFixtureProviderConnection(provider, fieldValues, maskedValue) {
  for (const field of provider.fields) {
    const value = String(fieldValues[field.id] ?? "");
    if (field.secret) {
      if (value) {
        field.configured = true;
        field.masked_value = maskedValue;
      }
      continue;
    }
    field.value = value;
    field.configured = value !== "";
  }
  provider.configured = provider.fields.every((field) => !field.required || field.configured);
}

/** @param {object} provider */
function clearFixtureProviderConnection(provider) {
  provider.configured = false;
  for (const field of provider.fields) {
    if (field.secret) {
      field.configured = false;
      Reflect.deleteProperty(field, "masked_value");
    }
  }
}

/**
 * @param {boolean} isAdmin
 * @param {boolean} hasSecret
 * @returns {object}
 */
function managementProfile(isAdmin = false, hasSecret = true) {
  const profile = {
    tenant: {
      id: "tenant_1",
      name: "Default",
      has_secret: hasSecret,
      created_at: "2026-07-01T00:00:00Z",
      updated_at: "2026-07-01T00:00:00Z",
      defaults: {
        provider: "openai",
        model: "gpt-6.2-sol",
        transcription_provider: "openai",
        transcription_model: "gpt-transcribe",
        speech_provider: "",
        speech_model: "",
        system_prompt: "",
        reasoning_effort: "",
      },
    },
    providers: [
      {
        id: "anthropic",
        label: "Anthropic",
        aliases: ["claude"],
        configured: false,
        fields: [providerAPIKeyField("Anthropic API key")],
        text_model: "claude-sonnet-4-6",
        system_prompt: "",
        text_default_model: "claude-sonnet-4-6",
        text_models: [
          { id: "claude-sonnet-4-6" },
          ...["claude-fable-5-1", "claude-opus-5"].map((id) => ({
            id,
            reasoning_effort: { adapter: "anthropic_messages", efforts: ["low", "medium", "high", "xhigh", "max"] },
          })),
        ],
        supports_dictation: false,
        transcription_models: [],
      },
      {
        id: "openai",
        label: "OpenAI",
        aliases: [],
        configured: true,
        fields: [providerAPIKeyField("OpenAI API key", true, "sk-...1234")],
        text_model: "gpt-6.2-sol",
        system_prompt: "Use concise answers.",
        text_default_model: "gpt-6.2-sol",
        text_models: publicCapabilities.offerings
          .filter(offering => offering.provider === "openai" && offering.capabilities.includes("text"))
          .map(offering => ({
            id: offering.model,
            ...(offering.reasoning_efforts.length ? {
              reasoning_effort: { adapter: offering.wire_contract, efforts: [...offering.reasoning_efforts] },
            } : {}),
          })),
        supports_dictation: true,
        transcription_default_model: "gpt-transcribe",
        transcription_models: ["gpt-transcribe"],
      },
      {
        id: "deepseek",
        label: "DeepSeek",
        aliases: [],
        configured: true,
        fields: [providerAPIKeyField("DeepSeek API key", true, "sk-...5678")],
        text_model: "deepseek-flash",
        system_prompt: "",
        text_default_model: "deepseek-flash",
        text_models: [
          { id: "deepseek-flash", reasoning_effort: { adapter: "chat_completions_thinking", efforts: ["none", "low", "high", "max"] } },
          { id: "deepseek-v4-pro", reasoning_effort: { adapter: "chat_completions_thinking", efforts: ["none", "low", "high", "max"] } },
        ],
        supports_dictation: false,
        transcription_models: [],
      },
      {
        id: "gemini",
        label: "Gemini",
        aliases: [],
        configured: false,
        fields: [providerAPIKeyField("Gemini API key")],
        text_model: "gemini-3.6-flash",
        system_prompt: "",
        text_default_model: "gemini-3.6-flash",
        text_models: [
 { id: "gemini-3.6-flash", reasoning_effort: { adapter: "gemini_interactions", efforts: ["minimal", "low", "medium", "high"] } },
 { id: "gemini-3.8-flash", reasoning_effort: { adapter: "gemini_interactions", efforts: ["low", "medium", "high"] } },
 ],
        supports_dictation: true,
        transcription_default_model: "gemini-3.5-transcribe",
        transcription_models: ["gemini-3.5-transcribe"],
      },
      {
        id: "dashscope",
        label: "Alibaba Cloud",
        aliases: ["qwen"],
        configured: false,
        fields: [providerAPIKeyField("Alibaba Cloud API key"), dashScopeBaseURLField()],
        text_model: "qwen-plus",
        system_prompt: "",
        text_default_model: "qwen-plus",
        text_models: [
          { id: "qwen-plus" },
          { id: "qwen3.6-flash" },
          { id: "qwen3.7-max" },
          { id: "qwen3.7-plus" },
        ],
        supports_dictation: false,
        transcription_models: [],
      },
      {
        id: "meta",
        label: "Meta",
        aliases: [],
        configured: true,
        fields: [providerAPIKeyField("Meta API key", true, "sk-...meta")],
        text_model: "muse-spark-1.1",
        system_prompt: "",
        text_default_model: "muse-spark-1.1",
        text_models: [{ id: "muse-spark-1.1" }, { id: "muse-spark-1.2" }, { id: "muse-spark-1.3", reasoning_effort: { adapter: "openai_chat_completions", efforts: ["minimal", "low", "medium", "high", "xhigh", "max"] } }],
        supports_dictation: false,
        transcription_models: [],
      },
      {
        id: "minimax",
        label: "MiniMax",
        aliases: [],
        configured: false,
        fields: [providerAPIKeyField("MiniMax API key")],
        text_model: "minimax-m2.7",
        system_prompt: "",
        text_default_model: "minimax-m2.7",
        text_models: [
          { id: "minimax-m2" },
          { id: "minimax-m2.1" },
          { id: "minimax-m2.1-highspeed" },
          { id: "minimax-m2.5" },
          { id: "minimax-m2.5-highspeed" },
          { id: "minimax-m2.7" },
          { id: "minimax-m2.7-highspeed" },
        ],
        supports_dictation: false,
        transcription_models: [],
      },
      {
        id: "moonshot",
        label: "Moonshot",
        aliases: ["kimi"],
        configured: false,
        fields: [providerAPIKeyField("Moonshot API key")],
        text_model: "kimi-k3",
        system_prompt: "",
        text_default_model: "kimi-k3",
        text_models: [
          { id: "kimi-k2.6" },
          { id: "kimi-k2.7-code" },
          { id: "kimi-k2.7-code-highspeed" },
          {
            id: "kimi-k3",
            reasoning_effort: {
              adapter: "moonshot_chat_completions",
              efforts: ["low", "high", "max"],
            },
          },
        ],
        supports_dictation: false,
        transcription_models: [],
      },
      {
        id: "xai",
        label: "xAI",
        aliases: ["xai"],
        configured: false,
        fields: [providerAPIKeyField("xAI API key")],
        text_model: "grok-4.3",
        system_prompt: "",
        text_default_model: "grok-4.3",
        text_models: [{ id: "grok-4.3" }],
        supports_dictation: true,
        transcription_default_model: "xai-stt",
        transcription_models: ["xai-stt"],
      },
      {
        id: "zai",
        label: "Z.AI",
        aliases: [],
        configured: false,
        fields: [providerAPIKeyField("Z.AI API key")],
        text_model: "glm-5.1",
        system_prompt: "",
        text_default_model: "glm-5.1",
        text_models: [{ id: "glm-5.1" }, { id: "glm-5.2" }],
        supports_dictation: true,
        transcription_default_model: "glm-asr-2512",
        transcription_models: ["glm-asr-2512"],
      },
    ],
    proxy: {
      text_path: "/",
      v2_path: "/v2",
      dictation_path: "/dictate",
    },
  };
  profile.providers.push({
    id: "baidu", label: "Baidu Qianfan", aliases: [], configured: false,
    fields: [providerAPIKeyField("Baidu Qianfan API key"), {
      id: "base_url", label: "Qianfan API URL", kind: "setting", type: "url",
      required: true, default: "https://api.baiduqianfan.ai/v1", secret: false,
      validation: { allowed_schemes: ["https"] }, configured: false,
      value: "https://api.baiduqianfan.ai/v1",
    }],
    text_model: "ernie-5.0", system_prompt: "", text_default_model: "ernie-5.0",
    text_models: ["ernie-5.0", "deepseek-v4-pro", "deepseek-v4-flash", "deepseek-v3.2"].map((id) => ({ id })),
    supports_dictation: false, transcription_models: [],
  });
  profile.providers.push({
    id: "siliconflow",
    label: "SiliconFlow",
    aliases: [],
    configured: false,
    fields: [providerAPIKeyField("SiliconFlow API key")],
    text_model: "deepseek-reasoner",
    system_prompt: "",
    text_default_model: "deepseek-reasoner",
    text_models: [{ id: "deepseek-reasoner" }],
    supports_dictation: true,
    transcription_default_model: "sensevoice-small",
    transcription_models: ["sensevoice-small"],
  });
  /** @type {Record<string, {api_service_label: string, model_families: Array<{id: string, label: string}>}>} */
  const providerIdentities = {
    baidu: { api_service_label: "Qianfan API", model_families: [
      { id: "ernie-5", label: "ERNIE 5" },
      { id: "deepseek-v4", label: "DeepSeek V4" },
      { id: "deepseek-v3", label: "DeepSeek V3" },
    ] },
    openai: {
      api_service_label: "OpenAI API",
      model_families: [
        { id: "gpt-6", label: "GPT-6" },
        { id: "gpt-5", label: "GPT-5" },
        { id: "gpt-transcribe", label: "GPT Transcribe" },
      ],
    },
    deepseek: {
      api_service_label: "DeepSeek API",
      model_families: [
        { id: "deepseek-v4", label: "DeepSeek V4" },
        { id: "deepseek-v3", label: "DeepSeek V3" },
        { id: "deepseek-r1", label: "DeepSeek R1" },
      ],
    },
    dashscope: {
      api_service_label: "Alibaba Cloud",
      model_families: [{ id: "qwen", label: "Qwen" }],
    },
    moonshot: {
      api_service_label: "Moonshot API",
      model_families: [
        { id: "kimi-k2", label: "Kimi K2" },
        { id: "kimi-k3", label: "Kimi K3" },
      ],
    },
    minimax: {
      api_service_label: "MiniMax API",
      model_families: [{ id: "minimax-m2", label: "MiniMax M2" }],
    },
    siliconflow: {
      api_service_label: "SiliconFlow API",
      model_families: [
        { id: "deepseek-r1", label: "DeepSeek R1" },
        { id: "sensevoice", label: "SenseVoice" },
      ],
    },
    zai: {
      api_service_label: "Z.AI API",
      model_families: [
        { id: "glm-5", label: "GLM-5" },
        { id: "glm-asr", label: "GLM ASR" },
      ],
    },
    gemini: {
      api_service_label: "Gemini API",
      model_families: [{ id: "gemini", label: "Gemini" }],
    },
    anthropic: {
      api_service_label: "Anthropic API",
      model_families: [
        { id: "claude-fable", label: "Claude Fable" },
        { id: "claude-sonnet", label: "Claude Sonnet" },
        { id: "claude-opus", label: "Claude Opus" },
        { id: "claude-haiku", label: "Claude Haiku" },
      ],
    },
    meta: {
      api_service_label: "Meta API",
      model_families: [{ id: "muse-spark", label: "Muse Spark" }],
    },
    xai: {
      api_service_label: "xAI API",
      model_families: [
        { id: "grok", label: "Grok" },
        { id: "grok-build", label: "Grok Build" },
        { id: "grok-code", label: "Grok Code" },
        { id: "grok-imagine", label: "Grok Imagine" },
        { id: "xai-stt", label: "xAI STT" },
      ],
    },
  };
  const catalogOrder = ["openai", "deepseek", "dashscope", "moonshot", "minimax", "siliconflow", "zai", "gemini", "anthropic", "meta", "xai", "baidu"];
  const acquisitionURLs = {
    baidu: "https://intl.cloud.baidu.com/en/doc/qianfan/s/qm8qxemze-intl-en",
    openai: "https://platform.openai.com/api-keys",
    deepseek: "https://platform.deepseek.com/api_keys",
    dashscope: "https://www.alibabacloud.com/help/en/model-studio/get-api-key",
    moonshot: "https://platform.kimi.ai/console/api-keys",
    minimax: "https://platform.minimax.io/docs/guides/quickstart-preparation",
    siliconflow: "https://cloud.siliconflow.com/account/ak",
    zai: "https://z.ai/manage-apikey/apikey-list",
    gemini: "https://aistudio.google.com/app/apikey",
    anthropic: "https://platform.claude.com/settings/keys",
    meta: "https://dev.meta.ai/",
    xai: "https://console.x.ai/team/default/api-keys",
  };
  /** @type {Record<string, string[]>} */
  const mediaCapabilities = {
    openai: ["image_input"],
    dashscope: ["image_input"],
    moonshot: ["image_input"],
    gemini: ["image_input", "audio_input"],
    anthropic: ["image_input"],
    xai: ["image_input"],
  };
  for (const provider of profile.providers) {
    const identity = providerIdentities[provider.id];
    if (!identity) throw new Error(`management_fixture_provider_identity_missing:${provider.id}`);
    Object.assign(provider, identity);
    Object.assign(provider, {supports_speech: false, speech_models: [], resources: [], services: [], prepaid_offerings: []});
    provider.key_acquisition_url = acquisitionURLs[provider.id];
    provider.capabilities = ["text", ...(mediaCapabilities[provider.id] || []), ...(provider.supports_dictation ? ["dictation"] : []), ...(provider.id === "xai" ? ["video_generation"] : [])];
  }
  profile.providers.sort((first, second) => catalogOrder.indexOf(first.id) - catalogOrder.indexOf(second.id));
  return profile;
}

/**
 * @param {string} tenantID
 * @param {string} name
 * @param {boolean} [hasSecret]
 * @returns {object}
 */
function managementTenantProfile(tenantID, name, hasSecret = true) {
  const profile = managementProfile(false, hasSecret);
  profile.tenant.id = tenantID;
  profile.tenant.name = name;
  return profile;
}

/**
 * @returns {object}
 */
function managementAdminUsers() {
  return {
    period_days: 30,
    users: [
      {
        user: {
          id: "user_1",
          email: "owner@example.com",
          display_name: "Owner",
          is_admin: true,
        },
        tenant_count: 2,
        tenants: [
          {
            id: "tenant_1",
            name: "Default",
            has_secret: true,
            created_at: "2026-06-01T00:00:00Z",
            updated_at: "2026-06-29T00:00:00Z",
            usage: managementAdminUsage(),
          },
          {
            id: "tenant_3",
            name: "Research",
            has_secret: false,
            created_at: "2026-06-15T00:00:00Z",
            updated_at: "2026-06-20T00:00:00Z",
            usage: {
              ...managementAdminUsage(),
              totals: usageAggregate({
                requests: 5,
                successful_requests: 4,
                failed_requests: 1,
                total_tokens: 500,
              }),
            },
          },
        ],
      },
      {
        user: {
          id: "user_2",
          email: "teammate@example.com",
          display_name: "Teammate",
          is_admin: false,
        },
        tenant_count: 1,
        tenants: [{
          id: "tenant_2",
          name: "Default",
          has_secret: false,
          created_at: "2026-06-10T00:00:00Z",
          updated_at: "2026-06-10T00:00:00Z",
          usage: {
            ...managementAdminUsage(),
            totals: usageAggregate(),
            providers: [],
            models: [],
            status_codes: [],
          },
        }],
      },
    ],
  };
}

/**
 * @param {string} [interval]
 * @param {Partial<Record<string, number>>} [totalOverrides]
 * @returns {object}
 */
function managementUsage(interval = "30d", totalOverrides = {}) {
  const intervalFixture = usageIntervals.find((candidate) => candidate.id === interval);
  if (!intervalFixture) {
    throw new Error(`management_usage_interval_invalid:${interval}`);
  }
  const bucketCount = interval === "all" ? 1 : interval === "1d" ? 24 : Number.parseInt(interval, 10);
  const bucketUnit = interval === "1d" ? "hour" : "day";
  const buckets = Array.from({ length: bucketCount }, (_, index) => ({
    start: new Date(Date.UTC(2026, 5, interval === "1d" ? 1 : index + 1, interval === "1d" ? index : 0)).toISOString(),
    data: usageAggregate(),
  }));
  buckets[buckets.length - 1].data = usageAggregate({
    requests: intervalFixture.requests,
    successful_requests: intervalFixture.requests,
    text_requests: intervalFixture.requests,
    total_tokens: intervalFixture.totalTokens,
  });
  const isDefaultInterval = interval === "30d";
  if (isDefaultInterval) {
    buckets[28].data = usageAggregate({
      requests: 17,
      successful_requests: 17,
      text_requests: 17,
      total_tokens: 6000,
    });
    buckets[29].data = usageAggregate({
      requests: 20,
      successful_requests: 18,
      failed_requests: 2,
      text_requests: 18,
      dictation_requests: 2,
      total_tokens: 6345,
    });
  }
  const providerBreakdown = isDefaultInterval
    ? [
        { provider: "openai", data: usageAggregate({ requests: 24 }) },
        { provider: "deepseek", data: usageAggregate({ requests: 13 }) },
      ]
    : [
        {
          provider: `provider-${interval}`,
          data: usageAggregate({ requests: intervalFixture.requests }),
        },
      ];
  const modelBreakdown = isDefaultInterval
    ? [
        { provider: "openai", model: "gpt-4.1", data: usageAggregate({ requests: 21 }) },
        { provider: "deepseek", model: "deepseek-chat", data: usageAggregate({ requests: 13 }) },
        { provider: "openai", model: "gpt-4o-mini-transcribe", data: usageAggregate({ requests: 3 }) },
      ]
    : [
        {
          provider: `provider-${interval}`,
          model: `model-${interval}`,
          data: usageAggregate({ requests: intervalFixture.requests }),
        },
      ];
  return {
    interval,
    bucket_unit: bucketUnit,
    rejected_requests: 0,
    totals: usageAggregate({
      requests: intervalFixture.requests,
      successful_requests: isDefaultInterval ? 35 : intervalFixture.requests,
      failed_requests: isDefaultInterval ? 2 : 0,
      text_requests: isDefaultInterval ? 35 : intervalFixture.requests,
      dictation_requests: isDefaultInterval ? 2 : 0,
      request_tokens: 4567,
      response_tokens: 7778,
      total_tokens: intervalFixture.totalTokens,
      average_latency_ms: 312,
      ...totalOverrides,
    }),
    buckets,
    providers: providerBreakdown,
    models: modelBreakdown,
    status_codes: [
      { status_code: 200, requests: isDefaultInterval ? 35 : intervalFixture.requests },
      ...(isDefaultInterval ? [{ status_code: 502, requests: 2 }] : []),
    ],
  };
}

/**
 * @param {string} interval
 * @param {number} count
 * @param {string} [nextCursor]
 * @param {number} [offset]
 * @returns {object}
 */
function managementUsageFailures(interval, count, nextCursor = "", offset = 0) {
  const failureTemplates = [
    {
      endpoint: "v2",
      provider: "openai",
      model: "gpt-4.1",
      status_code: 502,
      outcome_code: "upstream_error",
      latency_ms: 245,
    },
    {
      endpoint: "dictation",
      provider: "openai",
      model: "gpt-4o-mini-transcribe",
      status_code: 429,
      outcome_code: "rate_limited",
      latency_ms: 81,
    },
    {
      endpoint: "v2",
      provider: "meta",
      model: "muse-spark-1.1",
      status_code: 503,
      outcome_code: "service_unavailable",
      latency_ms: 9,
    },
    {
      endpoint: "text",
      provider: "deepseek",
      model: "deepseek-chat",
      status_code: 504,
      outcome_code: "request_timeout",
      latency_ms: 1_000,
    },
    {
      endpoint: "text",
      provider: "deepseek",
      model: "deepseek-chat",
      status_code: 499,
      outcome_code: "request_timeout",
      latency_ms: 17,
    },
    {
      endpoint: "v2",
      provider: "openai",
      model: "gpt-4.1",
      status_code: 500,
      outcome_code: "proxy_error",
      latency_ms: 2,
    },
  ];
  const failures = Array.from({ length: count }, (_, index) => {
    const template = failureTemplates[(offset + index) % failureTemplates.length];
    return {
      tenant_id: (offset + index) % 2 === 0 ? "tenant_1" : "tenant_2",
      tenant_name: (offset + index) % 2 === 0 ? "Default" : "Research",
      occurred_at: new Date(Date.UTC(2026, 6, 25, 12, 0, 0) - ((offset + index) * 1_000)).toISOString(),
      ...template,
      ...(index === 0 && offset === 0
        ? {
            provider_error: "raw-provider-body",
            credential: "sk-never-render",
            prompt: "private prompt",
          }
        : {}),
    };
  });
  return {
    interval,
    failures,
    ...(nextCursor ? { next_cursor: nextCursor } : {}),
  };
}

/**
 * @param {string} interval
 * @returns {object}
 */
function managementUsageRejections(interval) {
  return {
    interval,
    rejections: [
      {
        tenant_id: "tenant_1",
        tenant_name: "Default",
        occurred_at: "2026-07-25T12:00:00Z",
        endpoint: "v2",
        provider: "deepseek",
        model: "deepseek-v4-flash",
        status_code: 409,
        outcome_code: "provider_not_configured",
        latency_ms: 2,
      },
      {
        tenant_id: "tenant_1",
        tenant_name: "Default",
        occurred_at: "2026-07-25T11:59:59Z",
        endpoint: "text",
        provider: "",
        model: "",
        status_code: 400,
        outcome_code: "invalid_request",
        latency_ms: 1,
      },
      {
        tenant_id: "tenant_2",
        tenant_name: "Research",
        occurred_at: "2026-07-25T11:59:58Z",
        endpoint: "v2",
        provider: "",
        model: "",
        status_code: 413,
        outcome_code: "payload_too_large",
        latency_ms: 3,
      },
    ],
  };
}

/**
 * @returns {object}
 */
function managementAdminUsage() {
  const summary = managementUsage("30d");
  return {
    period_days: 30,
    rejected_requests: summary.rejected_requests,
    totals: summary.totals,
    daily: summary.buckets.map((bucket) => ({
      date: bucket.start.slice(0, 10),
      data: bucket.data,
    })),
    providers: summary.providers,
    models: summary.models,
    status_codes: summary.status_codes,
  };
}

/**
 * @param {Partial<Record<string, number>>} overrides
 * @returns {object}
 */
function usageAggregate(overrides = {}) {
  return {
    requests: 0,
    successful_requests: 0,
    failed_requests: 0,
    text_requests: 0,
    dictation_requests: 0,
    request_tokens: 0,
    response_tokens: 0,
    total_tokens: 0,
    average_latency_ms: 0,
    token_coverage: Object.fromEntries(["request_tokens", "response_tokens", "total_tokens"].map((metric) => [metric, {
      measured_requests: overrides.requests || 0,
      partial_requests: 0,
      unknown_requests: 0,
      historical_requests: 0,
    }])) ,
    ...overrides,
  };
}

/**
 * @param {"authenticated" | "unauthenticated"} initialAuthStatus
 * @param {boolean} emitInitialAuthEvent
 * @returns {string}
 */
function mprUIBundleMock(initialAuthStatus, emitInitialAuthEvent) {
  return `
class MprHeader extends HTMLElement {
  connectedCallback() {
    this.mountActions();
    if (!this.hasAttribute("data-config-url")) {
      return;
    }
    const restoredStatus = sessionStorage.getItem("llm-proxy-test-auth-status") || ${JSON.stringify(initialAuthStatus)};
    this.setAuthStatus(restoredStatus);
    queueMicrotask(() => {
      this.dispatchEvent(new CustomEvent("mpr-ui:auth:status-change", {
        bubbles: true,
        detail: { status: restoredStatus }
      }));
      if (restoredStatus === "authenticated" && ${JSON.stringify(emitInitialAuthEvent)}) {
        this.dispatchEvent(new CustomEvent("mpr-ui:auth:authenticated", {
          bubbles: true,
          detail: { profile: { user_id: "user-1", user_email: "user@example.com" } }
        }));
      }
    });
  }

  mountActions() {
    const horizontalLinks = JSON.parse(this.getAttribute("horizontal-links") || '{"links":[]}');
    if (horizontalLinks.links.length > 0) {
      const navigation = document.createElement("nav");
      navigation.setAttribute("aria-label", "Utility links");
      horizontalLinks.links.forEach((item) => {
        const anchor = document.createElement("a");
        anchor.textContent = item.label;
        anchor.setAttribute("href", item.href || item.url);
        navigation.append(anchor);
      });
      this.append(navigation);
    }
    const actions = document.createElement("div");
    actions.className = "mpr-header__actions";
    if (this.hasAttribute("data-config-url")) {
      const signIn = document.createElement("button");
      signIn.type = "button";
      signIn.dataset.testid = "sign-in";
      signIn.textContent = this.getAttribute("sign-in-label") || "Sign in";
      signIn.addEventListener("click", () => {
        this.__signInIntent = true;
      });
      actions.append(signIn);
    }
    actions.append(...this.querySelectorAll('[slot="aux"]'));
    if (actions.childElementCount > 0) {
      this.append(actions);
    }
  }

  setAuthStatus(status) {
    this.setAttribute("data-mpr-auth-status", status);
    const signIn = this.querySelector('[data-testid="sign-in"]');
    const userMenu = this.querySelector("mpr-user");
    if (signIn) {
      signIn.hidden = status === "authenticated";
    }
    if (userMenu) {
      userMenu.hidden = status !== "authenticated";
    }
  }
}
class MprFooter extends HTMLElement {
  connectedCallback() {
    const horizontalLinks = JSON.parse(this.getAttribute("horizontal-links") || '{"links":[]}');
    const projectMenu = JSON.parse(this.getAttribute("menu"));
    const footer = document.createElement("footer");
    footer.setAttribute("role", "contentinfo");
    const navigation = document.createElement("nav");
    navigation.setAttribute("aria-label", "Utility links");
    horizontalLinks.links.forEach((item) => {
      const anchor = document.createElement("a");
      anchor.textContent = item.label;
      anchor.setAttribute("href", item.href || item.url);
      navigation.append(anchor);
    });
    const privacy = document.createElement("a");
    privacy.textContent = this.getAttribute("privacy-link-label") || "Privacy";
    privacy.setAttribute("href", this.getAttribute("privacy-link-href") || "/privacy/");
    const theme = document.createElement("button");
    theme.type = "button";
    theme.setAttribute("aria-label", "Toggle theme");
    theme.textContent = "◩";
    const menuWrapper = document.createElement("div");
    const menuToggle = document.createElement("button");
    menuToggle.type = "button";
    menuToggle.textContent = projectMenu.label;
    menuToggle.setAttribute("aria-haspopup", "true");
    menuToggle.setAttribute("aria-expanded", "false");
    const menu = document.createElement("ul");
    menu.hidden = true;
    projectMenu.sections.flatMap(section => section.links).forEach((item) => {
      const menuItem = document.createElement("li");
      const anchor = document.createElement("a");
      anchor.textContent = item.label;
      anchor.setAttribute("href", item.href);
      menuItem.append(anchor);
      menu.append(menuItem);
    });
    const closeMenu = () => {
      menu.hidden = true;
      menuToggle.setAttribute("aria-expanded", "false");
    };
    menuToggle.addEventListener("click", () => {
      const opening = menu.hidden;
      menu.hidden = !opening;
      menuToggle.setAttribute("aria-expanded", opening ? "true" : "false");
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        closeMenu();
      }
    });
    menuWrapper.append(theme, menuToggle, menu);
    footer.append(privacy, navigation, menuWrapper);
    this.replaceChildren(footer);
  }
}
class MprLegalDocument extends HTMLElement {
  connectedCallback() {
    this.setAttribute("data-mpr-legal-document-type", this.getAttribute("type") || "terms");
    const sections = JSON.parse(this.getAttribute("sections") || "[]");
    this.setAttribute("data-mpr-legal-document-section-count", String(sections.length));
  }
}
class MprUser extends HTMLElement {
  static get observedAttributes() {
    return ["menu-items"];
  }

  connectedCallback() {
    this.render();
  }

  attributeChangedCallback() {
    if (this.isConnected) {
      this.render();
    }
  }

  render() {
    const menuItems = JSON.parse(this.getAttribute("menu-items") || "[]");
    const logoutLabel = this.getAttribute("logout-label") || "Sign out";
    this.innerHTML = [
      '<button type="button" data-testid="avatar-menu">User</button>',
      '<div data-testid="avatar-dropdown" hidden>',
      ...menuItems.map((item, index) => '<button type="button" data-testid="avatar-menu-item" data-index="' + index + '">' + item.label + '</button>'),
      '<button type="button" data-testid="sign-out">' + logoutLabel + '</button>',
      '</div>'
    ].join("");
    const dropdown = this.querySelector('[data-testid="avatar-dropdown"]');
    this.querySelector('[data-testid="avatar-menu"]').addEventListener("click", () => {
      dropdown.hidden = false;
    });
    this.querySelectorAll('[data-testid="avatar-menu-item"]').forEach((button) => {
      button.addEventListener("click", () => {
        const item = menuItems[Number(button.dataset.index)];
        this.dispatchEvent(new CustomEvent("mpr-user:menu-item", { bubbles: true, detail: item }));
      });
    });
  }
}
customElements.define("mpr-header", MprHeader);
customElements.define("mpr-footer", MprFooter);
customElements.define("mpr-user", MprUser);
customElements.define("mpr-legal-document", MprLegalDocument);
window.__llmProxyMprAuthenticate = () => {
  const header = document.querySelector("mpr-header");
  if (!header) {
    throw new Error("mpr_header_missing");
  }
  sessionStorage.setItem("llm-proxy-test-auth-status", "authenticated");
  header.setAuthStatus("authenticated");
  header.dispatchEvent(new CustomEvent("mpr-ui:auth:status-change", {
    bubbles: true,
    detail: { status: "authenticated" }
  }));
  header.dispatchEvent(new CustomEvent("mpr-ui:auth:authenticated", {
    bubbles: true,
    detail: { profile: { user_id: "user-1", user_email: "user@example.com" } }
  }));
  const redirectURL = header.getAttribute("sign-in-redirect-url");
  if (header.__signInIntent && redirectURL) {
    location.assign(redirectURL);
  }
};
`;
}

/**
 * @returns {string}
 */
function mprUIConfigMock() {
  return `
(() => {
  let orchestrationPromise = null;

  function autoOrchestrate() {
    const header = document.querySelector("mpr-header[data-config-url]");
    const bundleMarker = document.querySelector("script[data-mpr-ui-bundle-src]");
    if (!header || !bundleMarker) {
      throw new Error("mpr_ui_declarative_contract_missing");
    }
    const configUrl = header.getAttribute("data-config-url");
    const bundleUrl = bundleMarker.getAttribute("data-mpr-ui-bundle-src");
    orchestrationPromise = fetch(configUrl, { cache: "no-store" })
      .then((response) => {
        if (!response.ok) {
          throw new Error("mpr_ui_config_request_failed");
        }
        return response.text();
      })
      .then(() => new Promise((resolve, reject) => {
        const bundleScript = document.createElement("script");
        bundleScript.src = bundleUrl;
        bundleScript.onload = resolve;
        bundleScript.onerror = () => reject(new Error("mpr_ui_bundle_request_failed"));
        document.head.appendChild(bundleScript);
      }));
    return orchestrationPromise;
  }

  window.MPRUI = {
    whenAutoOrchestrationReady: () => orchestrationPromise || Promise.resolve(),
    authenticatedFetch: (_host, input, init) => fetch(input, init)
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", autoOrchestrate, { once: true });
  } else {
    autoOrchestrate();
  }
})();
`;
}

/**
 * @returns {string}
 */
function mprShellLayerCSS() {
  return `
mpr-header {
  position: sticky;
  top: 0;
  z-index: 1200;
  display: flex;
  min-height: 56px;
  align-items: center;
  justify-content: flex-end;
  box-sizing: border-box;
  padding: 0 16px;
  background: rgba(3, 23, 32, 0.95);
}

mpr-header .mpr-header__actions {
  display: flex;
  min-inline-size: 0;
  align-items: center;
}

mpr-header > nav {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
  font-size: 10px;
  white-space: nowrap;
}

mpr-footer {
  position: relative;
  display: block;
  min-height: 64px;
  background: rgba(3, 23, 32, 0.95);
}

mpr-footer[size="small"] {
  min-height: 48px;
}

mpr-footer footer {
  position: fixed;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 1200;
  display: flex;
  min-height: inherit;
  box-sizing: border-box;
  padding: 8px 12px;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-top: 1px solid rgba(148, 163, 184, 0.25);
}

mpr-footer[sticky="false"] footer {
  position: relative;
}

mpr-footer footer > div {
  position: relative;
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 6px;
  font-size: 10px;
  white-space: nowrap;
}

mpr-footer footer > div ul {
  position: absolute;
  right: 0;
  bottom: 100%;
  width: 180px;
  margin: 0;
  padding: 8px;
  background: rgba(3, 23, 32, 0.98);
}

mpr-footer footer > div ul[hidden] {
  display: none;
}

mpr-footer nav {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
  font-size: 10px;
  white-space: nowrap;
}

mpr-footer footer > a {
  flex: 0 0 auto;
  font-size: 10px;
  font-weight: 600;
  white-space: nowrap;
}
`;
}


test("model task taxonomy separates vision from image generation", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator('connection-dashboard');
  await expect(dashboard.locator('[data-task="text"]')).toHaveAttribute('aria-pressed','false');
  const textTask = dashboard.locator('[data-task="text"]');
  await expect(textTask).toHaveText('Text');
  await expect(textTask.locator('svg')).toBeVisible();
  await expect(textTask.getByText('Text', {exact:true})).toBeVisible();
  await expect(textTask).toHaveAccessibleName('Text: Generate text');
  await expect(textTask).toHaveAttribute('title', 'Generate text');
  for (const label of await dashboard.locator('[data-task-filter] [data-task]').allTextContents()) expect(label.trim()).not.toBe('');
  const taskBounds = await textTask.boundingBox();
  expect(taskBounds.height).toBeLessThanOrEqual(32);
  const headingBounds = await dashboard.getByRole('heading', {name:'Models', exact:true}).boundingBox();
  // The task filters share the Models heading row.
  expect(taskBounds.x).toBeGreaterThanOrEqual(headingBounds.x + headingBounds.width);
  expect(taskBounds.y).toBeLessThan(headingBounds.y + headingBounds.height);
  await selectModelTask(dashboard,'vision');
  await expect(dashboard.locator('[data-task="vision"]')).toHaveAttribute('aria-pressed','true');
  await expect(dashboard.locator('[data-task="text"]')).toHaveAttribute('aria-pressed','false');
  const card = dashboard.locator('[data-model]').first();
  await dashboard.locator('[data-task-filter] [data-task]').last().focus();
  await page.keyboard.press('Tab');
  await expect(card).toBeFocused();
  await expect(card.locator('.model-task-caption').first()).toBeVisible();
  await expect(card.getByRole('img', {name:'Understand images', exact:true})).toBeVisible();
  await expect(card.getByRole('img', {name:'Generate text', exact:true})).toBeVisible();
  await expect(card.locator('.model-flow')).toHaveCount(0);
  await expect(card.locator('.model-task-icon[aria-label="Understand images"]')).toHaveAttribute('title', 'Understand images');
  await card.click();
  await expect(dashboard.locator('[data-model-tasks]')).toContainText('Understand images');
  await expect(dashboard.locator('[data-model-tasks]')).toContainText('Generate text');
  await expect(dashboard.getByRole('button',{name:'Use as default',exact:true})).toBeVisible();
  await page.setViewportSize({width:320,height:844});
  await selectModelTask(dashboard,'image_generation');
  await expect(dashboard.locator('[data-model] [aria-label="Generate images"]').first()).toBeVisible();
  await expect(dashboard.locator('[data-model] [aria-label="Generate text"]')).toHaveCount(0);
  expect(await dashboard.evaluate(element=>element.scrollWidth <= element.clientWidth)).toBeTruthy();
  const filterBounds = await dashboard.locator('[data-task]').evaluateAll(buttons => buttons.map(button => button.getBoundingClientRect()).map(bounds => ({left:bounds.left,right:bounds.right})));
  for (const bounds of filterBounds) {
    expect(bounds.left).toBeGreaterThanOrEqual(0);
    expect(bounds.right).toBeLessThanOrEqual(320);
  }
  expect(await dashboard.locator('[data-task-filter]').evaluate(element=>element.scrollWidth <= element.clientWidth)).toBeTruthy();
});

test("F084 filters dashboard model tasks with independently selectable buttons", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  let defaultWrites = 0;
  await page.route(`${baseURL}${managementDefaultTenantPath}/defaults`, async route => {
    if (route.request().method() === "PUT") defaultWrites += 1;
    await route.fallback();
  });
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator('connection-dashboard');
  const filter = dashboard.locator('[data-task-filter]');
  await expect(filter).toBeVisible();
  await expect(dashboard.locator('[data-task-picker]')).toHaveCount(0);
  await expect(dashboard.locator('[data-task][aria-pressed="true"]')).toHaveCount(0);
  const allCount = await dashboard.locator('[data-model]').count();
  await dashboard.locator('[data-task="text"]').click();
  await expect(dashboard.locator('[data-task-filter] [data-task][disabled]')).toHaveCount(0);
  const textOnlyCount = await dashboard.locator('[data-model]').count();
  expect(textOnlyCount).toBeGreaterThan(0);
  const secondButton = dashboard.locator('[data-task-filter] [data-task][aria-pressed="false"]').first();
  await expect(secondButton).toBeVisible();
  const secondTask = await secondButton.getAttribute('data-task');
  expect(secondTask).toBeTruthy();
  await secondButton.click();
  await expect(dashboard.locator('[data-task="text"]')).toHaveAttribute('aria-pressed', 'true');
  await expect(dashboard.locator(`[data-task="${secondTask}"]`)).toHaveAttribute('aria-pressed', 'true');
  const combinedCount = await dashboard.locator('[data-model]').count();
  expect(combinedCount).toBeLessThanOrEqual(textOnlyCount);
  await dashboard.locator('[data-task="text"]').click();
  await expect(dashboard.locator('[data-task="text"]')).toHaveAttribute('aria-pressed', 'false');
  await expect(dashboard.locator(`[data-task="${secondTask}"]`)).toHaveAttribute('aria-pressed', 'true');
  const secondOnlyCount = await dashboard.locator('[data-model]').count();
  expect(secondOnlyCount).toBeGreaterThanOrEqual(0);
  const finalButton = dashboard.locator(`[data-task="${secondTask}"]`);
  await finalButton.click();
  await expect(finalButton).toHaveAttribute('aria-pressed', 'false');
  expect(await dashboard.locator('[data-model]').count()).toBe(allCount);
  await finalButton.focus();
  await page.keyboard.press('Enter');
  await expect(finalButton).toHaveAttribute('aria-pressed', 'true');
  expect(await dashboard.evaluate(element => element.scrollWidth <= element.clientWidth)).toBeTruthy();
  expect(defaultWrites).toBe(0);
});

async function selectRouteFilters(root, capability, input='', output='') {
  await root.locator(`[data-route-capability="${capability}"]`).click();
  await root.getByLabel('Input',{exact:true}).selectOption(input);
  await root.getByLabel('Output',{exact:true}).selectOption(output);
}

async function selectModelTask(root, task) {
  const target = root.locator(`[data-task="${task}"]`);
  await expect(target).toBeVisible();
  if (await target.getAttribute('aria-pressed') !== 'true') await target.click();
  const pressed = await root.locator('[data-task][aria-pressed="true"]').evaluateAll(elements=>elements.map(element=>element.getAttribute('data-task')));
  for (const id of pressed) {
    if (id && id !== task) await root.locator(`[data-task="${id}"]`).click();
  }
  await expect(target).toHaveAttribute('aria-pressed','true');
}


test("F085 shows all connection models until task filters are selected", async ({ page }) => {
  await installAssetRoutes(page);
  await installManagementRoutes(page);
  await page.goto(`${baseURL}${applicationPath}`);
  const dashboard = page.locator('connection-dashboard');
  const models = dashboard.locator('[data-model]');
  const selected = dashboard.locator('[data-task][aria-pressed="true"]');
  await expect(dashboard.locator('[data-task="text"]')).toBeVisible();
  await expect(selected).toHaveCount(0);
  const openaiModels = publicCapabilities.offerings.filter(offering => offering.provider === 'openai').map(offering => offering.model).sort();
  expect(await models.evaluateAll(cards => cards.map(card => card.getAttribute('data-model')).sort())).toEqual(openaiModels);
  await expect(dashboard.locator('[data-model="gpt-6.2-sol"]')).toContainText('★ Text default');
  await expect(dashboard.locator('[data-model="gpt-transcribe"]')).toContainText('★ Transcription default');
  await dashboard.locator('[data-model="gpt-transcribe"]').click();
  await expect(dashboard.getByRole('button', {name:'Use as default', exact:true})).toBeVisible();
  await expect(dashboard.locator('[data-default-form]')).toContainText('transcription default');
  await dashboard.locator('[data-model="gpt-image-2"]').click();
  await expect(dashboard.locator('[data-default-form]')).toHaveCount(0);
  await dashboard.locator('[data-model="gpt-6.2-sol"]').click();
  await expect(dashboard.getByRole('button',{name:'Use as default',exact:true})).toBeVisible();
  const tasks = await dashboard.locator('[data-task]').evaluateAll(buttons => buttons.map(button => button.getAttribute('data-task')));
  expect(tasks).toEqual(['text', 'vision', 'image_generation', 'image_editing', 'transcription']);
  await dashboard.getByRole('searchbox').fill('gpt-6.2-sol');
  await expect(models).toHaveCount(1);
  expect(await dashboard.locator('[data-task]').evaluateAll(buttons => buttons.map(button => button.getAttribute('data-task')))).toEqual(tasks);
  await dashboard.getByRole('searchbox').fill('');
  const text = dashboard.locator('[data-task="text"]');
  for (const activation of ['click', 'Enter', 'Space']) {
    await text.focus();
    if (activation === 'click') await text.click();
    else await page.keyboard.press(activation);
    await expect(text).toHaveAttribute('aria-pressed', 'true');
    await expect(dashboard.locator('[data-model="gpt-image-2"]')).toHaveCount(0);
    if (activation === 'click') await text.click();
    else await page.keyboard.press(activation);
    await expect(text).toHaveAttribute('aria-pressed', 'false');
    await expect(text).toBeFocused();
    await expect(models).toHaveCount(openaiModels.length);
  }
  await selectModelTask(dashboard, 'image_generation');
  await dashboard.getByRole('button', {name:'Default DeepSeek', exact:true}).click();
  await expect(dashboard.locator('[data-task]')).toHaveCount(1);
  await expect(text).toHaveAttribute('aria-pressed', 'false');
  const deepseekModels = publicCapabilities.offerings.filter(offering => offering.provider === 'deepseek').map(offering => offering.model).sort();
  expect(await models.evaluateAll(cards => cards.map(card => card.getAttribute('data-model')).sort())).toEqual(deepseekModels);
  await text.click();
  await dashboard.getByRole('button', {name:'Default OpenAI', exact:true}).click();
  await expect(text).toHaveAttribute('aria-pressed', 'true');
  await expect(dashboard.locator('[data-task="image_generation"]')).toBeVisible();
  await dashboard.locator('[data-task="image_generation"]').click();
  await expect(models).toHaveCount(0);
  await expect(dashboard).toContainText('No models for the selected tasks.');
  await expect(selected).toHaveCount(2);
  await text.click();
  await expect(dashboard.locator('[data-model="gpt-image-2"]')).toBeVisible();
});

for (const fixture of [
  { name: "unknown", measured: 0, partial: 0, unknown: 1, historical: 0, tokens: 0, label: "Unknown" },
  { name: "zero", measured: 1, partial: 0, unknown: 0, historical: 0, tokens: 0, label: "0" },
  { name: "partial", measured: 0, partial: 1, unknown: 0, historical: 0, tokens: 13, label: "13 subtotal (1 incomplete request)" },
  { name: "historical", measured: 0, partial: 0, unknown: 0, historical: 1, tokens: 13, label: "13 historical subtotal (measurement unknown)" },
  { name: "predecessor API", measured: 0, partial: 0, unknown: 0, historical: 1, tokens: 13, label: "13 historical subtotal (measurement unknown)" },
  { name: "mixed", measured: 1, partial: 0, unknown: 1, historical: 0, tokens: 13, label: "13 subtotal (1 incomplete request)" },
]) {
  test(`Token measurement evidence handles ${fixture.name} without invented zero`, async ({ page }) => {
    await installAssetRoutes(page);
    await installManagementRoutes(page, { admin: true });
    const requests = fixture.measured + fixture.partial + fixture.unknown + fixture.historical;
    const summary = managementUsage("30d", { requests, successful_requests: requests, failed_requests: 0, text_requests: requests, dictation_requests: 0, request_tokens: 0, response_tokens: 0, total_tokens: fixture.tokens });
    const evidence = { measured_requests: fixture.measured, partial_requests: fixture.partial, unknown_requests: fixture.unknown, historical_requests: fixture.historical };
    const coverage = { request_tokens: { ...evidence }, response_tokens: { ...evidence }, total_tokens: { ...evidence } };
    // Explicit current API fixtures qualify the same retained event scope in all buckets.
    summary.totals.token_coverage = coverage;
    for (const bucket of summary.buckets) bucket.data = usageAggregate();
    summary.buckets.at(-1).data = { ...summary.totals };
    summary.providers = [{ provider: "openai", data: { ...summary.totals } }];
    summary.models = [{ provider: "openai", model: "gpt-4.1", data: { ...summary.totals } }];
    summary.status_codes = [{ status_code: 200, requests }];
    if (fixture.name === "predecessor API") {
      for (const data of [summary.totals, ...summary.buckets.map(bucket => bucket.data), ...summary.providers.map(row => row.data), ...summary.models.map(row => row.data)]) delete data.token_coverage;
    }
    await page.route(`${baseURL}/api/management/admin/users`, async (route) => {
      const users = managementAdminUsers();
      users.users[0].tenants[0].usage.totals = { ...summary.totals };
      await route.fulfill({ json: users });
    });
    await installUsageResponse(page, httpOK, summary);
    await page.goto(`${baseURL}${applicationPath}`);
    if (fixture.name === "predecessor API") {
      await expect(page.getByText("Request failed", { exact: true })).toBeVisible();
      await expect(page.locator("usage-card").nth(1).locator("strong")).toHaveText("Unknown");
      await page.getByTestId("avatar-menu").click();
      await page.getByTestId("avatar-menu-item").nth(0).click();
      await expect(page.locator("admin-user-card")).toHaveCount(0);
      return;
    }
    await expect(page.locator("usage-card").first().locator("strong")).toHaveText(String(requests));
    await expect(page.getByText("Request failed", { exact: true })).not.toBeVisible();
    const tokenCard = page.locator("usage-card").nth(1);
    const [tokenValue, ...tokenNote] = fixture.label.split(" ");
    await expect(tokenCard.locator("strong")).toHaveText(tokenValue);
    if (tokenNote.length) {
      await expect(tokenCard.locator("small")).toBeVisible();
      await expect(tokenCard.locator("small")).toHaveText(tokenNote.join(" "));
    } else {
      await expect(tokenCard.locator("small")).toBeHidden();
    }
    const tokenPanel = page.locator("usage-chart-panel").nth(1);
    await expect(tokenPanel).toContainText(fixture.label);
    if (fixture.name === "unknown") {
      await expect(tokenPanel.locator(".usage-chart-svg")).toBeHidden();
      await expect(tokenPanel.locator(".usage-empty")).toBeVisible();
      await expect(tokenPanel.locator(".usage-empty")).toHaveText("No token measurements recorded");
    } else {
      await expect(tokenPanel.locator(".usage-chart-svg")).toBeVisible();
      await expect(tokenPanel.locator(".usage-empty")).toBeHidden();
    }
    await page.getByTestId("avatar-menu").click();
    await page.getByTestId("avatar-menu-item").nth(0).click();
    const card = page.locator("admin-user-card").filter({ hasText: "owner@example.com" }).locator("admin-tenant-card").first();
    await expect(card.locator("dd").nth(1)).toHaveText(fixture.label);
  });
}

test("F074 renders the TypeSafe decision connection and task through the public catalog", async ({ page }) => {
  await installAssetRoutes(page);
  const profile = managementProfile();
  const provider = structuredClone(profile.providers.find(provider => provider.id === 'openai'));
  Object.assign(provider, {
    id:'typesafe', label:'TypeSafe', api_service_label:'TypeSafe API', aliases:[],
    capabilities:['typed_decision','image_input'], model_families:[{id:'jev',label:'Jev'}],
    key_acquisition_url:'https://console.typesafe.ai/keys',
    text_model:'', text_default_model:'', system_prompt:'', text_models:[], supports_dictation:false, transcription_models:[],
    fields:[providerAPIKeyField('TypeSafe API key',true,'sk-...type')],
  });
  profile.providers.push(provider);
  await installManagementRoutes(page,{profile});
  await page.goto(baseURL+applicationPath);
  const dashboard=page.locator('connection-dashboard');
  await dashboard.locator('[data-connection]').filter({hasText:'TypeSafe'}).click();
  await selectModelTask(dashboard,'typed_decision');
  const model=dashboard.locator('[data-model="jev-1.14.0"]');
  await expect(model).toBeVisible();
  await model.click();
  await expect(dashboard.locator('[data-model-tasks]')).toContainText('Evaluate typed decisions');
  await expect(dashboard.getByRole('alert')).toHaveCount(0);
  for (const width of [390,1280]) {
    await page.setViewportSize({width,height:900});
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
  }
});

test("F074 renders the Jev decision route in the public explorer", async ({ page }) => {
  await installAssetRoutes(page,{initialAuthStatus:'unauthenticated'});
  await page.goto(baseURL);
  const tree=page.locator('routing-tree');
  await expect(tree).toHaveAttribute('data-enhanced','true');
  await selectRouteFilters(tree,'typed_decision','json','json');
  await tree.locator('[data-route-family="jev"]').click();
  await expect(tree.locator('[data-route-selected-model]')).toHaveText('jev-1.14.0');
  await expect(tree.locator('[data-route-selected-provider]')).toHaveText('typesafe');
  await expect(tree.locator('[data-route-task-details]')).toContainText('Evaluate typed decisions');
});

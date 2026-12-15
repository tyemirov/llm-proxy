// @ts-check

import {MODALITY_LABELS, tasksForOffering, renderTaskIcon, renderTaskDetails} from '../site/assets/llm-proxy/js/modelTasks.js';

import { cp, lstat, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { extname, isAbsolute, join, relative, resolve, sep } from "node:path";
import { renderBrandIcon as renderMappedBrandIcon } from "../site/assets/llm-proxy/js/brandIcons.js";
import { ROUTE_CAPABILITY_ALL, ROUTE_CAPABILITY_FILTERS } from "../site/assets/llm-proxy/js/constants.js";
import {
  capabilityDefinitions,
  capabilityDefinitionsByIdentifier,
  parseCapabilityCatalog,
  requireReference,
  weightAccessDefinitions,
} from "../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js";
import { readBrandIconManifest, validateBrandAssets } from "./brand_icon_validation.mjs";

const publicCapabilitiesPath = "/api/public/capabilities";
const managementConfigPath = "/config-ui.yaml";
const sourceConfigAttribute = `data-config-url="${managementConfigPath}"`;
const routingTreeMarker = "<!-- llm-proxy-routing-tree -->";
const capabilityCatalogMarker = "<!-- llm-proxy-capability-catalog -->";
const legacyRuntimeConfigFile = "llm-proxy-config.json";
const binaryBytesPerMiB = 1024 * 1024;

const options = parseArguments(process.argv.slice(2));
const brandIconManifest = await readBrandIconManifest(options.source);
const renderBrandIcon = renderMappedBrandIcon.bind(null, brandIconManifest);
await renderPublicSite(options);

/**
 * @typedef {{
 *   source: string,
 *   output: string,
 *   configURL: string,
 *   capabilitiesURL: string,
 * }} RenderOptions
 */

/** @typedef {import("../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js").PublicCapabilityCatalog} PublicCapabilityCatalog */
/** @typedef {import("../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js").PublicExactModelCapability} PublicExactModelCapability */
/** @typedef {import("../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js").PublicModelFamily} PublicModelFamily */
/** @typedef {import("../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js").PublicModelPublisher} PublicModelPublisher */
/** @typedef {import("../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js").PublicProviderCapability} PublicProviderCapability */
/** @typedef {import("../site/assets/llm-proxy/js/core/publicCapabilityCatalog.js").PublicProviderOffering} PublicProviderOffering */

/**
 * @param {string[]} rawArguments
 * @returns {RenderOptions}
 */
function parseArguments(rawArguments) {
  const values = new Map();
  for (let argumentIndex = 0; argumentIndex < rawArguments.length; argumentIndex += 2) {
    const option = rawArguments[argumentIndex];
    const value = rawArguments[argumentIndex + 1];
    if (!option?.startsWith("--") || value === undefined || value.startsWith("--")) {
      throw new Error(`public_site_argument_invalid: ${option ?? "missing"}`);
    }
    if (values.has(option)) {
      throw new Error(`public_site_argument_duplicate: ${option}`);
    }
    values.set(option, value);
  }
  const supportedOptions = new Set(["--source", "--output", "--config-url", "--capabilities-url"]);
  for (const option of values.keys()) {
    if (!supportedOptions.has(option)) {
      throw new Error(`public_site_argument_unknown: ${option}`);
    }
  }
  for (const option of supportedOptions) {
    if (!values.get(option)?.trim()) {
      throw new Error(`public_site_argument_required: ${option}`);
    }
  }
  return {
    source: values.get("--source")?.trim() ?? "",
    output: values.get("--output")?.trim() ?? "",
    configURL: validateConfigURL(values.get("--config-url")?.trim() ?? ""),
    capabilitiesURL: validateCapabilitiesURL(values.get("--capabilities-url")?.trim() ?? ""),
  };
}

/**
 * @param {RenderOptions} renderOptions
 */
async function renderPublicSite(renderOptions) {
  const sourceDirectory = resolve(renderOptions.source);
  const outputDirectory = resolve(renderOptions.output);
  const sourceStatus = await lstat(sourceDirectory);
  if (!sourceStatus.isDirectory()) {
    throw new Error(`public_site_source_not_directory: ${sourceDirectory}`);
  }
  const relativeOutput = relative(sourceDirectory, outputDirectory);
  if (relativeOutput === "" || (!relativeOutput.startsWith(`..${sep}`) && relativeOutput !== ".." && !isAbsolute(relativeOutput))) {
    throw new Error(`public_site_output_inside_source: source=${sourceDirectory} output=${outputDirectory}`);
  }
  if (await pathExists(outputDirectory)) {
    throw new Error(`public_site_output_exists: ${outputDirectory}`);
  }

  const capabilityCatalog = await fetchCapabilityCatalog(renderOptions.capabilitiesURL);
  await validateBrandAssets(join(sourceDirectory, "assets/llm-proxy/img/brands"), brandIconManifest);
  await cp(sourceDirectory, outputDirectory, { recursive: true, errorOnExist: true, force: false });
  await rm(join(outputDirectory, managementConfigPath.slice(1)), { force: true });
  await rm(join(outputDirectory, legacyRuntimeConfigFile), { force: true });
  await renderConfigURLs(outputDirectory, renderOptions.configURL);
  await renderLandingContent(outputDirectory, capabilityCatalog);
}

/**
 * @param {string} capabilitiesURL
 * @returns {Promise<PublicCapabilityCatalog>}
 */
async function fetchCapabilityCatalog(capabilitiesURL) {
  const response = await fetch(capabilitiesURL, {
    headers: { Accept: "application/json" },
    signal: AbortSignal.timeout(10_000),
  });
  if (!response.ok) {
    throw new Error(`public_capabilities_request_failed: status=${response.status}`);
  }
  return parseCapabilityCatalog(await response.json());
}

/**
 * @param {string} outputDirectory
 * @param {string} configURL
 */
async function renderConfigURLs(outputDirectory, configURL) {
  for (const htmlPath of await filesUnder(outputDirectory, ".html")) {
    const sourceHTML = await readFile(htmlPath, "utf8");
    if (countOccurrences(sourceHTML, sourceConfigAttribute) !== 1) {
      throw new Error(`public_site_config_attribute_invalid: path=${htmlPath}`);
    }
    await writeFile(
      htmlPath,
      sourceHTML.replace(sourceConfigAttribute, `data-config-url="${escapeAttribute(configURL)}"`),
      "utf8",
    );
  }
}

/**
 * @param {string} outputDirectory
 * @param {PublicCapabilityCatalog} capabilityCatalog
 */
async function renderLandingContent(outputDirectory, capabilityCatalog) {
  const landingPath = join(outputDirectory, "index.html");
  const sourceHTML = await readFile(landingPath, "utf8");
  for (const marker of [routingTreeMarker, capabilityCatalogMarker]) {
    if (countOccurrences(sourceHTML, marker) !== 1) {
      throw new Error(`public_site_marker_invalid: path=${landingPath} marker=${marker}`);
    }
  }
  const renderedHTML = sourceHTML
    .replace(routingTreeMarker, renderRoutingTree(capabilityCatalog))
    .replace(capabilityCatalogMarker, renderCapabilityCatalog(capabilityCatalog));
  await writeFile(landingPath, renderedHTML, "utf8");
}

/**
 * @param {PublicCapabilityCatalog} catalog
 * @returns {string}
 */
function renderRoutingTree(catalog) {
  const providersByIdentifier = new Map(catalog.providers.map((provider) => [provider.identifier, provider]));
  const offeringsByIdentifier = new Map(catalog.offerings.map((offering) => [offering.identifier, offering]));
  /** @type {Map<string, PublicExactModelCapability[]>} */
  const modelsByFamily = new Map(catalog.families.map((family) => [family.identifier, []]));
  for (const model of catalog.models) {
    modelsByFamily.get(model.family)?.push(model);
  }
  /** @type {Map<string, PublicProviderOffering[]>} */
  const defaultOfferingsByModel = new Map(catalog.models.map((model) => [
    model.identifier,
    model.provider_offerings.map((offeringIdentifier) => requireReference(
      offeringsByIdentifier,
      offeringIdentifier,
      `model=${model.identifier} offering`,
    )),
  ]));
  const selectedFamily = catalog.families.find((family) => (
    (modelsByFamily.get(family.identifier) ?? []).some((model) => (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0)
  ));
  if (!selectedFamily) {
    throw new Error("public_capabilities_invalid: catalog has no model family with an offering");
  }
  const selectedModel = modelsByFamily.get(selectedFamily.identifier)?.find(
    (model) => (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0,
  );
  if (!selectedModel) {
    throw new Error(`public_capabilities_invalid: family=${selectedFamily.identifier} has no exact models`);
  }
  const selectedOffering = defaultOfferingsByModel.get(selectedModel.identifier)?.[0];
  if (!selectedOffering) {
    throw new Error(`public_capabilities_invalid: model=${selectedModel.identifier} has no provider offering`);
  }
  const selectedProvider = providersByIdentifier.get(selectedOffering.provider);
  if (!selectedProvider) {
    throw new Error(`public_capabilities_invalid: offering=${selectedOffering.identifier} provider`);
  }
  const availableCapabilities = new Set(catalog.offerings.flatMap((offering) => offering.capabilities));
  const accessButtons = weightAccessDefinitions.map((definition) => (
    `<button type="button" class="routing-tree__filter" data-route-weight-access="${escapeAttribute(definition.identifier)}" aria-pressed="true" disabled>${escapeHTML(definition.label)}</button>`
  )).join("");
  const capabilityButtons = ROUTE_CAPABILITY_FILTERS.filter(filter=>filter.id===ROUTE_CAPABILITY_ALL || filter.capabilities.some(capability=>availableCapabilities.has(capability))).map(filter=>
    `<button type="button" class="routing-tree__filter" data-route-capability="${escapeAttribute(filter.id)}" aria-pressed="${filter.id===ROUTE_CAPABILITY_ALL}" disabled>${escapeHTML(filter.label)}</button>`
  ).join('');
  const modalityFilters = ['Input','Output'].map(direction=>`<label>${direction}<select aria-label="${direction}" data-route-${direction.toLowerCase()} disabled><option value="">Any</option>${Object.entries(MODALITY_LABELS).map(([value,label])=>`<option value="${value}">${label}</option>`).join('')}</select></label>`).join('');
  const familyButtons = catalog.families.map((family) => {
    const familyModels = modelsByFamily.get(family.identifier) ?? [];
    const matchingModels = familyModels.filter((model) => (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0);
    const visible = matchingModels.length > 0;
    return `        <button type="button" class="routing-tree__branch routing-tree__family" data-route-family="${escapeAttribute(family.identifier)}" data-route-family-weight-access="${escapeAttribute(family.weight_access)}" aria-controls="routing-tree-models-${escapeAttribute(family.identifier)}" aria-pressed="${family.identifier === selectedFamily.identifier ? "true" : "false"}"${visible ? "" : " hidden"} disabled>
          <strong class="brand-label">${renderBrandIcon("family", family.identifier)}${escapeHTML(family.label)}</strong><small data-route-family-model-count>${countLabel(matchingModels.length, "model")}</small>
        </button>`;
  }).join("");
  const modelGroups = catalog.families.map((family) => {
    const familyModels = modelsByFamily.get(family.identifier) ?? [];
    const matchingModels = familyModels.filter((model) => (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0);
    const modelButtons = familyModels.map((model) => {
      const visible = (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0;
      return `<button type="button" class="routing-tree__branch routing-tree__model" data-route-model="${escapeAttribute(model.identifier)}" data-route-model-family="${escapeAttribute(model.family)}" aria-pressed="${model.identifier === selectedModel.identifier ? "true" : "false"}"${visible ? "" : " hidden"} disabled><code>${escapeHTML(model.identifier)}</code><small data-route-model-tasks>${[...new Set(model.provider_offerings.flatMap(id=>tasksForOffering(requireReference(offeringsByIdentifier,id,"model tasks")).map(renderTaskIcon)))].join("")}</small></button>`;
    }).join("");
    return `      <section id="routing-tree-models-${escapeAttribute(family.identifier)}" class="routing-tree__model-group" data-route-model-group="${escapeAttribute(family.identifier)}" aria-label="${escapeAttribute(family.label)} exact models"${family.identifier === selectedFamily.identifier ? "" : " hidden"}>
        <p><strong>${escapeHTML(family.label)}</strong><span data-route-model-count>${countLabel(matchingModels.length, "exact model")}</span></p>
        <div class="routing-tree__branches routing-tree__model-branches" role="group" aria-label="Choose an exact ${escapeAttribute(family.label)} model">
          ${modelButtons}
        </div>
      </section>`;
  }).join("");
  const providerGroups = catalog.models.map((model) => {
    const modelOfferings = model.provider_offerings.map((offeringIdentifier) => requireReference(
      offeringsByIdentifier,
      offeringIdentifier,
      `model=${model.identifier} offering`,
    ));
    const matchingOfferings = defaultOfferingsByModel.get(model.identifier) ?? [];
    const providerButtons = modelOfferings.map((offering) => {
      const provider = providersByIdentifier.get(offering.provider);
      return `<button type="button" class="routing-tree__branch routing-tree__provider" data-route-provider="${escapeAttribute(offering.provider)}" data-route-offering="${escapeAttribute(offering.identifier)}" data-route-provider-capabilities="${escapeAttribute(offering.capabilities.join(" "))}" aria-pressed="${offering.identifier === selectedOffering.identifier ? "true" : "false"}" disabled><strong class="brand-label">${renderBrandIcon("provider", offering.provider)}${escapeHTML(provider?.label ?? offering.provider)}</strong><span data-route-task-flow>${tasksForOffering(offering).map(renderTaskIcon).join("")}</span></button>`;
    }).join("");
    return `      <section class="routing-tree__provider-group" data-route-provider-group="${escapeAttribute(model.identifier)}" aria-label="Providers offering ${escapeAttribute(model.identifier)}"${model.identifier === selectedModel.identifier ? "" : " hidden"}>
        <p><strong>Provider offerings</strong><span data-route-provider-count>${matchingOfferings.length} route${matchingOfferings.length === 1 ? "" : "s"}</span></p>
        <div class="routing-tree__branches routing-tree__provider-branches" role="group" aria-label="Choose a provider for ${escapeAttribute(model.identifier)}">
          ${providerButtons}
        </div>
      </section>`;
  }).join("");
  const defaultFamilies = catalog.families.filter((family) => (
    modelsByFamily.get(family.identifier) ?? []
  ).some((model) => (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0));
  const defaultModels = catalog.models.filter((model) => (
    (defaultOfferingsByModel.get(model.identifier)?.length ?? 0) > 0
  ));
  const defaultOfferings = defaultModels.flatMap((model) => defaultOfferingsByModel.get(model.identifier) ?? []);
  return `<routing-tree class="routing-tree" data-enhanced="false" aria-label="Interactive LLM routing map">
  <header class="routing-tree__header">
    <h2>One integration. Choose the exact route.</h2>
    <div class="routing-tree__filters" aria-label="Route filters">
      <div class="routing-tree__filter-options"><div class="routing-tree__filter-group" role="group" aria-label="Choose one or both weight access types">${accessButtons}</div>
      <span class="routing-tree__filter-divider" aria-hidden="true"></span>
      <div class="routing-tree__filter-group" role="group" aria-label="Capabilities">${capabilityButtons}</div></div>
      <div class="routing-tree__modalities">${modalityFilters}</div>
    </div>
    <output class="routing-tree__counts" aria-live="polite" data-route-counts>${countLabel(defaultFamilies.length, "family", "families")} · ${countLabel(defaultModels.length, "exact model")} · ${countLabel(defaultOfferings.length, "offering")}</output>
  </header>
  <div class="routing-tree__map" data-route-map>
    <canvas class="routing-tree__connectors" data-route-canvas aria-hidden="true"></canvas>
    <article class="routing-tree__node routing-tree__node--product" data-route-product>
      <strong>Your product</strong>
      <span>HTTP · Go · Python · CLI</span>
    </article>
    <article class="routing-tree__node routing-tree__node--proxy" data-route-proxy>
      <strong>LLM Proxy</strong>
      <span>Authenticate · validate · route</span>
    </article>
    <section class="routing-tree__stage routing-tree__stage--families" data-route-stage aria-labelledby="routing-tree-family-title">
      <h3 id="routing-tree-family-title">Choose a model family</h3>
      <div class="routing-tree__branches routing-tree__family-branches" role="group" aria-label="Model families">
${familyButtons}
      </div>
    </section>
    <section class="routing-tree__stage routing-tree__stage--models" data-route-stage aria-labelledby="routing-tree-model-title">
      <h3 id="routing-tree-model-title">Choose an exact model</h3>
${modelGroups}
    </section>
    <section class="routing-tree__stage routing-tree__stage--providers" data-route-stage aria-labelledby="routing-tree-provider-title">
      <h3 id="routing-tree-provider-title">Choose a provider offering</h3>
${providerGroups}
    </section>
    <p class="routing-tree__empty" data-route-empty hidden>No routes match these filters.</p>
    <footer class="routing-tree__selection" data-route-selection>
      <span>Selected route:</span>
      <output aria-live="polite"><code data-route-selected-provider>${escapeHTML(selectedProvider.identifier)}</code><i aria-hidden="true">/</i><code data-route-selected-model>${escapeHTML(selectedModel.identifier)}</code></output>
    </footer>
  </div>
<div data-route-task-details>${renderTaskDetails(selectedOffering)}</div>
</routing-tree>`;
}

/**
 * @param {PublicCapabilityCatalog} catalog
 * @returns {string}
 */
function renderCapabilityCatalog(catalog) {
  const providersByIdentifier = new Map(catalog.providers.map((provider) => [provider.identifier, provider]));
  const publishersByIdentifier = new Map(catalog.publishers.map((publisher) => [publisher.identifier, publisher]));
  const familiesByIdentifier = new Map(catalog.families.map((family) => [family.identifier, family]));
  const offeringsByIdentifier = new Map(catalog.offerings.map((offering) => [offering.identifier, offering]));
  const availableCapabilities = new Set(catalog.models.flatMap((model) => model.capabilities));
  const filters = capabilityDefinitions.filter((definition) => availableCapabilities.has(definition.identifier));
  const filterControls = filters.map((definition) => `<label class="catalog-filter"><input type="checkbox" name="catalog-capability" value="${escapeAttribute(definition.identifier)}" data-catalog-capability><span>${escapeHTML(definition.label)}</span></label>`).join("");
  const rows = catalog.models.map((model) => renderCapabilityRow(
    publishersByIdentifier.get(model.publisher),
    familiesByIdentifier.get(model.family),
    model,
    model.provider_offerings.map((offeringIdentifier) => requireReference(
      offeringsByIdentifier,
      offeringIdentifier,
      `model=${model.identifier} offering`,
    )),
    providersByIdentifier,
  )).join("");
  return `<capability-catalog data-enhanced="false">
  <div class="catalog-summary" aria-label="Catalog summary">
    <p><strong>${catalog.counts.providers}</strong><span>Providers</span></p>
    <p><strong>${catalog.counts.model_publishers}</strong><span>Publishers</span></p>
    <p><strong>${catalog.counts.model_families}</strong><span>Families</span></p>
    <p><strong>${catalog.counts.exact_models}</strong><span>Exact models</span></p>
    <p><strong>${catalog.counts.provider_offerings}</strong><span>Offerings</span></p>
  </div>
  <form class="catalog-toolbar" data-catalog-toolbar role="search" aria-label="Search and filter models">
    <div class="catalog-search-row">
      <input type="search" name="catalog-search" autocomplete="off" aria-label="Search all model characteristics" placeholder="Search provider, model, capability, contract, or limit" data-catalog-search>
      <button type="button" class="catalog-search-submit" aria-label="Toggle capability filters" aria-controls="catalog-capability-filters" aria-expanded="false" data-catalog-search-submit>
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5"></circle><path d="m15.5 15.5 4.5 4.5"></path></svg>
      </button>
    </div>
    <div id="catalog-capability-filters" class="catalog-filter-panel" data-catalog-filter-panel hidden>
      <fieldset class="catalog-filter-group">
        <legend>Capabilities <span>Match all selected</span></legend>
        <div class="catalog-filters">
          ${filterControls}
        </div>
      </fieldset>
      <div class="catalog-toolbar__status">
        <output aria-live="polite" data-catalog-result-count>${countLabel(catalog.models.length, "model")}</output>
        <button type="reset" data-catalog-reset>Reset</button>
      </div>
    </div>
  </form>
  <div class="catalog-table-wrap" tabindex="0" role="region" aria-label="Exact model provider offering matrix">
    <table class="catalog-table">
      <caption>Provider-independent exact models and every current provider offering.</caption>
      <thead>
        <tr>
          <th scope="col" aria-sort="ascending" data-catalog-sort-header="publisher"><button type="button" class="catalog-sort-button" data-catalog-sort="publisher" data-sort-label="Publisher" disabled>Publisher<span class="catalog-sort-indicator" aria-hidden="true"></span></button></th>
          <th scope="col" data-catalog-sort-header="model"><button type="button" class="catalog-sort-button" data-catalog-sort="model" data-sort-label="Model" disabled>Model<span class="catalog-sort-indicator" aria-hidden="true"></span></button></th>
          <th scope="col" data-catalog-sort-header="capabilities"><button type="button" class="catalog-sort-button" data-catalog-sort="capabilities" data-sort-label="Capabilities" disabled>Provider offerings and capabilities<span class="catalog-sort-indicator" aria-hidden="true"></span></button></th>
        </tr>
      </thead>
      <tbody data-catalog-body>
        ${rows}
      </tbody>
    </table>
    <p class="catalog-empty" data-catalog-empty hidden>No models match the selected filters.</p>
  </div>
</capability-catalog>
<section data-provider-services aria-label="Provider services">
  <h3>Provider services</h3>
  <p>These services use the same provider connection. No model selection is required.</p>
  <div class="catalog-table-wrap"><table class="catalog-table"><thead><tr><th scope="col">Provider</th><th scope="col">Service</th><th scope="col">Input limit</th><th scope="col">Price</th></tr></thead><tbody>${catalog.providers.flatMap(provider=>provider.services.map(service=>`<tr><th scope="row">${escapeHTML(provider.label)}</th><td>${escapeHTML(requireReference(capabilityDefinitionsByIdentifier,service.operation,"service operation").label)}</td><td>${service.limits.map(limit=>`${escapeHTML(limit.id)}: ${limit.value === null ? 'Account dependent' : escapeHTML(String(limit.value))} ${escapeHTML(limit.unit)}`).join('<br>')}</td><td>${escapeHTML(service.price.available ? service.price.rates.map(rate=>`${rate.rate} ${rate.currency}/${rate.unit}`).join(', ') : service.price.unavailable_reason)}</td></tr>`)).join('')}</tbody></table></div>
</section>
<div class="catalog-limits" aria-label="Proxy request limits">
  <p><strong>${formatBinarySize(catalog.max_prompt_bytes)}</strong>Maximum JSON request body</p>
  <p><strong>${formatBinarySize(catalog.max_input_audio_bytes)}</strong>Maximum input audio</p>
  <p><strong>${catalog.max_request_timeout_seconds} seconds</strong>Maximum request work budget</p>
</div>`;
}

/**
 * @param {PublicModelPublisher | undefined} publisher
 * @param {PublicModelFamily | undefined} family
 * @param {PublicExactModelCapability} model
 * @param {PublicProviderOffering[]} offerings
 * @param {Map<string, PublicProviderCapability>} providersByIdentifier
 * @returns {string}
 */
function renderCapabilityRow(publisher, family, model, offerings, providersByIdentifier) {
  if (!publisher || !family || offerings.length === 0) {
    throw new Error(`public_capabilities_invalid: model=${model.identifier} projection`);
  }
  const definitions = capabilityDefinitions.filter((definition) => model.capabilities.includes(definition.identifier));
  const providerIdentifiers = offerings.map((offering) => offering.provider);
  const searchText = [
    publisher.identifier,
    publisher.label,
    family.identifier,
    family.label,
    model.identifier,
    model.version,
    ...model.operations,
    ...model.media_inputs,
    ...model.capabilities,
    ...definitions.map((definition) => definition.label),
    ...offerings.flatMap((offering) => {
      const provider = providersByIdentifier.get(offering.provider);
      return [
        offering.identifier,
        offering.provider,
        provider?.label ?? "",
        offering.wire_contract,
        String(offering.output_token_limit),
        outputLimitLabel(offering),
        ...offering.capabilities,
        ...offering.reasoning_efforts,
      ];
    }),
  ].join(" ");
  const capabilityBadges = definitions.map((definition) => `<button type="button" class="capability-badge ${escapeAttribute(definition.className)}" aria-label="Filter by ${escapeAttribute(definition.label)}" data-catalog-capability-action="${escapeAttribute(definition.identifier)}" disabled>${escapeHTML(definition.label)}</button>`).join("");
  const providerOfferings = offerings.map((offering) => {
    const provider = providersByIdentifier.get(offering.provider);
    const outputLimit = outputLimitLabel(offering);
    const technicalDetails = [
      offering.wire_contract ? `<code>${escapeHTML(offering.wire_contract)}</code>` : "",
      offering.reasoning_efforts.length > 0 ? `<span>Reasoning: ${escapeHTML(offering.reasoning_efforts.join(", "))}</span>` : "",
      outputLimit ? `<span>${escapeHTML(outputLimit)}</span>` : "",
    ].join("");
    return `<li><span class="catalog-offering__provider"><strong class="brand-label brand-label--small">${renderBrandIcon("provider", offering.provider)}${escapeHTML(provider?.label ?? offering.provider)}</strong><code>${escapeHTML(offering.provider)}</code></span><span class="catalog-technical">${technicalDetails}</span></li>`;
  }).join("");
  return `<tr data-catalog-row data-publisher="${escapeAttribute(publisher.identifier)}" data-provider="${escapeAttribute(providerIdentifiers.join(" "))}" data-model="${escapeAttribute(model.identifier)}" data-capabilities="${escapeAttribute(model.capabilities.join(" "))}" data-capability-count="${definitions.length}" data-catalog-search-text="${escapeAttribute(searchText)}">
          <td class="catalog-publisher"><strong>${escapeHTML(publisher.label)}</strong><code>${escapeHTML(publisher.identifier)}</code></td>
          <td class="catalog-model"><span class="catalog-model__content"><code class="brand-label brand-label--small" data-catalog-model-id>${renderBrandIcon("family", model.family)}${escapeHTML(model.identifier)}</code><small>${escapeHTML(family.label)} · ${escapeHTML(model.version)}</small></span></td>
          <td><div class="catalog-capabilities">
            ${capabilityBadges}
          </div>
          <ul class="catalog-offerings">${providerOfferings}</ul></td>
        </tr>`;
}

/**
 * @param {PublicProviderOffering} offering
 */
function outputLimitLabel(offering) {
  if (!offering.capabilities.includes("text")) {
    return "";
  }
  if (offering.output_token_limit === 0) {
    return "Provider-enforced output";
  }
  return `${offering.output_token_limit} token output`;
}

/**
 * @param {number} byteCount
 */
function formatBinarySize(byteCount) {
  if (byteCount % binaryBytesPerMiB === 0) {
    return `${byteCount / binaryBytesPerMiB} MiB`;
  }
  return `${byteCount} bytes`;
}

/**
 * @param {string} root
 * @param {string} extension
 * @returns {Promise<string[]>}
 */
async function filesUnder(root, extension) {
  const entries = await readdir(root, { withFileTypes: true });
  const paths = [];
  for (const entry of entries) {
    const entryPath = join(root, entry.name);
    if (entry.isDirectory()) {
      paths.push(...await filesUnder(entryPath, extension));
    } else if (extname(entry.name) === extension) {
      paths.push(entryPath);
    }
  }
  return paths;
}

/**
 * @param {string} rawURL
 */
function validateConfigURL(rawURL) {
  if (rawURL === managementConfigPath) {
    return rawURL;
  }
  const parsedURL = new URL(rawURL);
  if (parsedURL.protocol !== "https:" || !parsedURL.hostname || parsedURL.pathname !== managementConfigPath || parsedURL.search || parsedURL.hash || parsedURL.username || parsedURL.password) {
    throw new Error(`public_site_config_url_invalid: ${rawURL}`);
  }
  return parsedURL.href;
}

/**
 * @param {string} rawURL
 */
function validateCapabilitiesURL(rawURL) {
  const parsedURL = new URL(rawURL);
  if ((parsedURL.protocol !== "http:" && parsedURL.protocol !== "https:") || !parsedURL.hostname || parsedURL.pathname !== publicCapabilitiesPath || parsedURL.search || parsedURL.hash || parsedURL.username || parsedURL.password) {
    throw new Error(`public_capabilities_url_invalid: ${rawURL}`);
  }
  return parsedURL.href;
}

/**
 * @param {number} count
 * @param {string} singular
 * @param {string} [plural]
 */
function countLabel(count, singular, plural = `${singular}s`) {
  return `${count} ${count === 1 ? singular : plural}`;
}

/**
 * @param {string} value
 */
function escapeHTML(value) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

/**
 * @param {string} value
 */
function escapeAttribute(value) {
  return escapeHTML(value).replaceAll("\n", "&#10;").replaceAll("\r", "&#13;");
}

/**
 * @param {string} value
 * @param {string} search
 */
function countOccurrences(value, search) {
  return value.split(search).length - 1;
}

/**
 * @param {string} path
 */
async function pathExists(path) {
  try {
    await lstat(path);
    return true;
  } catch (error) {
    if (error && typeof error === "object" && "code" in error && error.code === "ENOENT") {
      return false;
    }
    throw error;
  }
}

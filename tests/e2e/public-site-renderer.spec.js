// @ts-check

import { expect, test } from "@playwright/test";
import { execFile } from "node:child_process";
import { cp, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const executeFile = promisify(execFile);
const repositoryRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const publicCapabilitiesPath = "/api/public/capabilities";
const mappingPath = "assets/llm-proxy/js/brandIconMappings.json";

test("public site renders catalog speech conversion routes", async ({ page }) => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.operations = [{ id: "speech_conversion", input_artifacts: ["audio"], output_artifacts: ["audio", "text"] }];
  Object.assign(capabilities.models[0], {operations: ["speech_conversion"], capabilities: ["speech_conversion"], domains: ["speech"]});
  Object.assign(capabilities.offerings[0], {capabilities: ["speech_conversion"], domains: ["speech"], wire_contract: "elevenlabs_conversion"});
  capabilities.prices[0].operation = "speech_conversion";
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      await page.setContent(await readFile(path.join(fixture.output, "index.html"), "utf8"));
      await expect(page.locator('[data-route-model="example-model"]')).toBeVisible();
      await expect(page.locator('[data-route-provider="deepseek"]')).toBeVisible();
      await expect(page.locator('body')).toContainText('Voice conversion');
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site renders catalog number controls with decimal bounds", async ({ page }) => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.offerings[0].controls = [{ id: "speed", kind: "number", values: [], minimum: 0.7, maximum: 1.2, account_dependent: false }];
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      await page.setContent(await readFile(path.join(fixture.output, "index.html"), "utf8"));
      await expect(page.locator('[data-route-model="example-model"]')).toBeVisible();
      await expect(page.locator('[data-route-provider="deepseek"]')).toBeVisible();
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

for (const [kind, minimum, maximum] of [["number", 1.2, 0.7], ["integer", 0.7, 1.2], ["integer", -1, 2], ["number", null, 1.2]]) {
  test(`public site rejects invalid number controls: ${kind} ${minimum} ${maximum}`, async () => {
    const capabilities = normalizedCapabilityFixture();
    capabilities.offerings[0].controls = [{ id: "speed", kind, values: [], minimum, maximum, account_dependent: false }];
    await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
      const fixture = await siteFixture();
      try {
        await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/controls/u);
      } finally {
        await rm(fixture.root, { recursive: true, force: true });
      }
    });
  });
}

test("public site renders image generation with catalog dimension controls", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.operations.push({ id: "image_generation", input_artifacts: ["text"], output_artifacts: ["image"] });
  capabilities.operations.push({ id: "image_editing", input_artifacts: ["text", "image"], output_artifacts: ["image"] });
  capabilities.families[0].identifier = "gpt-image";
  capabilities.models[0].family = "gpt-image";
  const textModel = structuredClone(capabilities.models[0]);
  textModel.identifier = "text-model";
  textModel.provider_offerings = ["deepseek:text-model"];
  capabilities.models.push(textModel);
  const textOffering = structuredClone(capabilities.offerings[0]);
  textOffering.identifier = "deepseek:text-model";
  textOffering.model = "text-model";
  capabilities.offerings.push(textOffering);
  capabilities.prices.push({ ...capabilities.prices[0], model: "text-model" });
  capabilities.publishers[0].model_count = 2;
  capabilities.counts.exact_models = 2;
  capabilities.counts.provider_offerings = 2;
  capabilities.models[0].operations = ["image_generation", "image_editing"];
  capabilities.models[0].capabilities = ["image_generation", "image_editing"];
  capabilities.models[0].domains = ["image"];
  capabilities.offerings[0].capabilities = ["image_generation", "image_editing"];
  capabilities.offerings[0].domains = ["image"];
  capabilities.offerings[0].wire_contract = "openai_images";
  capabilities.offerings[0].controls = [{ id: "size", kind: "image_size", values: [], minimum: null, maximum: null, account_dependent: false,
    image_size: { automatic: true, dimension_multiple: 16, maximum_edge: 3840, minimum_pixels: 655360, maximum_pixels: 8294400, maximum_aspect_ratio: 3 } }];
  capabilities.prices[0].operation = "image_generation";
  capabilities.prices.push({ ...capabilities.prices[0], operation: "image_editing" });
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      const html = await readFile(path.join(fixture.output, "index.html"), "utf8");
      expect(html).toContain('data-route-capability="images"');
      expect(html).toContain("Image generation");
      expect(html).not.toContain('data-task=');
      expect(html).toContain("Image editing");
      expect(html).toContain('data-brand-id="gpt-image"');
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

for (const scope of ["models", "offerings"]) {
  for (const domains of [[], ["dictation"], ["speech", "speech"]]) {
    test(`public site rejects invalid domains for ${scope}: ${JSON.stringify(domains)}`, async () => {
      const capabilities = normalizedCapabilityFixture();
      capabilities[scope][0].domains = domains;
      await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
        const fixture = await siteFixture();
        try {
          await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(new RegExp(`catalog\\.${scope}\\[0\\]\\.domains`, "u"));
        } finally { await rm(fixture.root, { recursive: true, force: true }); }
      });
    });
  }
}

test("brand icons public renderer reads family changes from the site configuration", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.families[0].identifier = "replacement-family";
  capabilities.models[0].family = "replacement-family";
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      const mappings = { providers: { deepseek: "deepseek-color" }, families: { "replacement-family": null } };
      await writeFile(path.join(fixture.source, mappingPath), JSON.stringify(mappings));
      await renderFixture(fixture, capabilitiesURL);
      const html = await readFile(path.join(fixture.output, "index.html"), "utf8");
      expect(html).toContain('data-route-family="replacement-family"');
      expect(html).not.toContain('data-brand-id="replacement-family"');
      expect(html).toContain('data-brand-id="deepseek"');
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("brand icons public renderer rejects malformed mapping configuration", async () => {
  await withCapabilityServer(200, normalizedCapabilityFixture(), async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await writeFile(path.join(fixture.source, mappingPath), JSON.stringify({ providers: {}, families: [] }));
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/brand_icon_mappings_invalid/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("brand icons public renderer rejects an unmapped runtime family", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.families[0].identifier = "new-family";
  capabilities.models[0].family = "new-family";
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/brand_icon_mapping_missing: family=new-family/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rejects obsolete Google credential profile offerings", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.providers[0].credential_kinds = ["google_credential_profile"];
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/public_capabilities_invalid: catalog.providers\[0\].credential_kinds/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering rejects a missing capability REST resource", async () => {
  await withCapabilityServer(404, { error: "missing" }, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/public_capabilities_request_failed: status=404/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering rejects an invalid capability REST representation", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.providers = [];
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/catalog\.providers must not be empty/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering rejects an invalid model family weight access", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.families[0].weight_access = "restricted";
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/catalog\.families\[0\]\.weight_access value=restricted/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering requires a lifecycle for each media offering", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.models[0].media_inputs = ["image"];
  capabilities.models[0].capabilities = ["image_input", "text"];
  capabilities.offerings[0].capabilities = ["image_input", "text"];
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/catalog\.offerings\[0\] keys=/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering accepts an explicit media lifecycle", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.models[0].media_inputs = ["image"];
  capabilities.models[0].capabilities = ["image_input", "text"];
  capabilities.offerings[0].capabilities = ["image_input", "text"];
  capabilities.offerings[0].media_execution_lifecycle = "synchronous_completion";
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      const renderedLanding = await readFile(path.join(fixture.output, "index.html"), "utf8");
      expect(renderedLanding).toContain('data-route-provider-capabilities="image_input text"');
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering validates image formats and pixel dimensions", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.models[0].media_inputs = ["image"];
  capabilities.models[0].capabilities = ["image_input", "text"];
  const dimension = {id: "image_width_pixels", media_type: "image", transport: "any", status: "bounded", value: 6000,
    unit: "pixels", scope: "attachment", source: "https://docs.z.ai/openapi.json", last_verified: "2026-09-05"};
  const offering = Object.assign(capabilities.offerings[0], {
    capabilities: ["image_input", "text"], media_execution_lifecycle: "synchronous_completion",
    image_mime_types: ["image/jpeg", "image/png"], media_limits: [dimension],
  });
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      await rm(fixture.output, { recursive: true, force: true });
      dimension.unit = "bytes";
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/image dimension/u);
      await rm(fixture.output, { recursive: true, force: true });
      dimension.unit = "pixels";
      offering.image_mime_types = ["image/gif"];
      await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/image_mime_types/u);
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering writes the normalized exact model catalog", async () => {
  await withCapabilityServer(200, normalizedCapabilityFixture(), async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      const renderedLanding = await readFile(path.join(fixture.output, "index.html"), "utf8");
      expect(renderedLanding).toContain("1 family · 1 exact model · 1 offering");
      expect(renderedLanding).toContain('data-route-weight-access="proprietary" aria-pressed="true"');
      expect(renderedLanding).toContain('data-route-weight-access="open_weights" aria-pressed="true"');
      expect(renderedLanding).toContain('role="group" aria-label="Choose one or both weight access types"');
      expect(renderedLanding).toContain('role="group" aria-label="Capabilities"');
      expect(renderedLanding).toContain('data-route-capability="all" aria-pressed="true" disabled>All capabilities</button>');
      expect(renderedLanding).toContain('data-route-family-weight-access="proprietary"');
      expect(renderedLanding).toContain('data-route-provider-capabilities="text"');
      expect(renderedLanding).toContain('data-route-family="deepseek-v4"');
      expect(renderedLanding).toContain('data-route-model="example-model" data-route-model-family="deepseek-v4"');
      expect(renderedLanding).toContain('data-route-provider="deepseek"');
      expect(renderedLanding).not.toContain("data-route-publisher");
      expect(renderedLanding).toContain('<strong>1</strong><span>Exact models</span>');
      expect(renderedLanding).not.toContain("provider_model");
      expect(renderedLanding).not.toContain("default_operations");
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering exposes the caller tool capability", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.models[0].capabilities.push("caller_tools");
  capabilities.offerings[0].capabilities.push("caller_tools");
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      const html = await readFile(path.join(fixture.output, "index.html"), "utf8");
      expect(html).toContain('data-route-capability="caller_tools" aria-pressed="false" disabled>Tools</button>');
      expect(html).toContain("Caller tools");
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

test("public site rendering exposes the structured output capability", async ({ page }) => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.models[0].capabilities.push("structured_output");
  capabilities.offerings[0].capabilities.push("structured_output");
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      const html = await readFile(path.join(fixture.output, "index.html"), "utf8");
      await page.setContent(html);
      await expect(page.locator('[data-catalog-capability][value="structured_output"]')).toHaveCount(1);
      await expect(page.locator('[data-catalog-capability][value="structured_output"]')).not.toBeChecked();
      await expect(page.locator('[data-route-provider="deepseek"]')).toHaveAttribute("data-route-provider-capabilities", "text structured_output");
      await expect(page.locator("body")).toContainText("Structured JSON");
    } finally {
      await rm(fixture.root, { recursive: true, force: true });
    }
  });
});

function normalizedCapabilityFixture() {
  return {
    revision: "2026-08-10.test.1",
    operations: [
      { id: "text", input_artifacts: ["text"], output_artifacts: ["text"] },
      { id: "dictation", input_artifacts: ["audio"], output_artifacts: ["text"] },
      { id: "video_generation", input_artifacts: ["text", "image"], output_artifacts: ["video"] },
    ],
    providers: [{ identifier: "deepseek", label: "Example Provider", credential_kinds: ["api_key"], resources: /** @type {string[]} */ ([]), services: [] }],
    publishers: [{ identifier: "example-publisher", label: "Example Publisher", model_count: 1 }],
    families: [{
      identifier: "deepseek-v4",
      publisher: "example-publisher",
      label: "Example Family",
      weight_access: "proprietary",
    }],
    models: [{
      identifier: "example-model",
      publisher: "example-publisher",
      family: "deepseek-v4",
      version: "1",
      operations: ["text"],
      media_inputs: [],
      capabilities: ["text"],
      domains: ["text"],
      provider_offerings: ["deepseek:example-model"],
    }],
    offerings: [{
      identifier: "deepseek:example-model",
      provider: "deepseek",
      model: "example-model",
      capabilities: ["text"],
      domains: ["text"],
      wire_contract: "openai_chat_completions",
      execution_lifecycle: "synchronous_completion",
      output_token_limit: 0,
      reasoning_efforts: [],
      controls: [],
      limits: [],
      media_limits: [],
    }],
    prices: [{
      provider: "deepseek",
      model: "example-model",
      operation: "text",
      available: false,
      rates: [],
      minimum_charge: null,
      source: "https://example.com/pricing",
      last_verified: "2026-08-10",
      unavailable_reason: "Test price is unavailable.",
    }],
    counts: {
      providers: 1,
      model_publishers: 1,
      model_families: 1,
      exact_models: 1,
      provider_offerings: 1,
    },
    max_prompt_bytes: 4194304,
    max_input_audio_bytes: 26214400,
    max_request_timeout_seconds: 3600,
  };
}

/**
 * @param {{root: string, source: string, output: string}} fixture
 * @param {string} capabilitiesURL
 */
function renderFixture(fixture, capabilitiesURL) {
  return executeFile("node", [
    "scripts/render_public_site.mjs",
    "--source",
    fixture.source,
    "--output",
    fixture.output,
    "--config-url",
    "/config-ui.yaml",
    "--capabilities-url",
    capabilitiesURL,
  ], { cwd: repositoryRoot });
}

async function siteFixture() {
  const root = await mkdtemp(path.join(os.tmpdir(), "llm-proxy-renderer-"));
  const source = path.join(root, "source");
  await mkdir(path.join(source, "app"), { recursive: true });
  await writeFile(
    path.join(source, "index.html"),
    '<mpr-header data-config-url="/config-ui.yaml"></mpr-header><!-- llm-proxy-routing-tree --><!-- llm-proxy-capability-catalog -->',
    "utf8",
  );
  await writeFile(
    path.join(source, "app/index.html"),
    '<mpr-header data-config-url="/config-ui.yaml"></mpr-header>',
    "utf8",
  );
  await cp(path.join(repositoryRoot, "site/assets/llm-proxy/img/brands"), path.join(source, "assets/llm-proxy/img/brands"), { recursive: true });
  await cp(path.join(repositoryRoot, "tests/testdata/protocol/brandIconMappings.json"), path.join(source, mappingPath));
  return { root, source, output: path.join(root, "output") };
}

/**
 * @param {number} statusCode
 * @param {unknown} responseBody
 * @param {(capabilitiesURL: string) => Promise<void>} assertion
 */
async function withCapabilityServer(statusCode, responseBody, assertion) {
  const server = http.createServer((request, response) => {
    if (request.url !== publicCapabilitiesPath) {
      response.writeHead(404).end();
      return;
    }
    response.writeHead(statusCode, { "Content-Type": "application/json" });
    response.end(JSON.stringify(responseBody));
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  if (!address || typeof address === "string") {
    throw new Error("public_capability_fixture_address_missing");
  }
  try {
    await assertion(`http://127.0.0.1:${address.port}${publicCapabilitiesPath}`);
  } finally {
    await new Promise((resolve, reject) => {
      server.close((closeError) => closeError ? reject(closeError) : resolve(undefined));
    });
  }
}

for (const resources of [undefined, null, ["unknown"], ["voices", "voices"]]) {
  test(`public site rejects invalid provider resources: ${JSON.stringify(resources)}`, async () => {
    const capabilities = normalizedCapabilityFixture();
    Object.assign(capabilities.providers[0], {resources});
    await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
      const fixture = await siteFixture();
      try {
        await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow(/public_capabilities_invalid: catalog.providers\[0\]/u);
      } finally {
        await rm(fixture.root, {recursive: true, force: true});
      }
    });
  });
}

test("public site accepts catalog provider resources", async () => {
  const capabilities = normalizedCapabilityFixture();
  capabilities.providers[0].resources = ["voices"];
  await withCapabilityServer(200, capabilities, async (capabilitiesURL) => {
    const fixture = await siteFixture();
    try {
      await renderFixture(fixture, capabilitiesURL);
      expect(await readFile(path.join(fixture.output, "index.html"), "utf8")).toContain('data-route-provider="deepseek"');
    } finally {
      await rm(fixture.root, {recursive: true, force: true});
    }
  });
});

test("public site shows provider services without extra models", async ({page}) => {
  const capabilities=normalizedCapabilityFixture();
  Object.assign(capabilities.providers[0], {services:[{operation:'audio_alignment',controls:[],limits:[{id:'input_audio_bytes',value:1000000000,unit:'bytes',account_dependent:false}],price:{operation:'audio_alignment',available:false,rates:[],minimum_charge:null,source:'https://example.com/pricing',last_verified:'2026-09-20',unavailable_reason:'Exact price is unavailable.'}}]});
  capabilities.providers[0].services.push({operation:'pronunciation_dictionary_creation',controls:[],limits:[],price:{operation:'pronunciation_dictionary_creation',available:false,rates:[],minimum_charge:null,source:'https://example.com/pricing',last_verified:'2026-09-20',unavailable_reason:'Exact price is unavailable.'}});
  await withCapabilityServer(200,capabilities,async capabilitiesURL=>{
    const fixture=await siteFixture();
    try {
      await renderFixture(fixture,capabilitiesURL);
      await page.setContent(await readFile(path.join(fixture.output,'index.html'),'utf8'));
      await expect(page.locator('[data-provider-services]')).toContainText('Example Provider');
      await expect(page.locator('[data-provider-services]')).toContainText('Audio alignment');
      await expect(page.locator('[data-provider-services]')).toContainText('Pronunciation dictionary');
      await expect(page.locator('[data-provider-services]')).toContainText('Exact price is unavailable.');
      await expect(page.locator('[data-route-model]')).toHaveCount(1);
    } finally {await rm(fixture.root,{recursive:true,force:true});}
  });
});

for (const amount of ['9007199254740993.123456789012345678', '0.000000000000000001', '0']) {
  test(`public site preserves exact monetary strings: ${amount}`, async ({ page }) => {
    const capabilities = normalizedCapabilityFixture();
    const conditions = {input_tokens:{minimum:'0',maximum_exclusive:'200000',unresolved_reason:''},cache_class:'',service_tier:'standard',region:'global',effective_from:'2026-09-01T00:00:00Z',effective_until:'2026-10-01T00:00:00Z',resolution:'',generated_audio:'',input_media:'',output_media:'',duration:'',quantity:'',quality:'',mode:'',api_version:'',avatar_type:'',billing_mode:'',billing_outcome:''};
    const price = {operation:'audio_alignment',available:true,rates:[{component:'input_audio',currency:'USD',rate:amount,unit:'USD/minute',conditions}],minimum_charge:{currency:'USD',amount,unit:'USD/request'},source:'https://example.com/pricing',last_verified:'2026-09-23',unavailable_reason:''};
    Object.assign(capabilities.providers[0], {services:[{operation:'audio_alignment',controls:[],limits:[],price}]});
    await withCapabilityServer(200, capabilities, async capabilitiesURL => {
      const fixture = await siteFixture();
      try {
        await renderFixture(fixture, capabilitiesURL);
        await page.setContent(await readFile(path.join(fixture.output, 'index.html'), 'utf8'));
        await expect(page.locator('[data-provider-services]')).toContainText(amount);
      } finally {
        await rm(fixture.root, {recursive:true,force:true});
      }
    });
  });
}

for (const amount of [1.25, '01', '1.0', '1e3', '-1', '', '9'.repeat(129)]) {
  test(`public site rejects noncanonical monetary strings: ${String(amount).slice(0,20)}`, async () => {
    const capabilities = normalizedCapabilityFixture();
    Object.assign(capabilities.prices[0], {minimum_charge:{currency:'USD',amount,unit:'USD/request'}});
    await withCapabilityServer(200, capabilities, async capabilitiesURL => {
      const fixture = await siteFixture();
      try {
        await expect(renderFixture(fixture, capabilitiesURL)).rejects.toThrow('public_capabilities_invalid');
      } finally {
        await rm(fixture.root, {recursive:true,force:true});
      }
    });
  });
}

test("public site shows HeyGen v3 services and account resources", async ({page}) => {
  const capabilities = normalizedCapabilityFixture();
  const operations = ["video_lipsync", "video_translation", "avatar_creation", "avatar_video_generation"];
  capabilities.counts.providers = 2;
  capabilities.providers.push({identifier:"heygen",label:"HeyGen",credential_kinds:["api_key"],resources:["account"],services:operations.map(operation=>({operation,controls:[],limits:[],price:{operation,available:false,rates:[],minimum_charge:null,source:"https://app.heygen.com/developers/api?modal=pricing",last_verified:"2026-10-06",unavailable_reason:"Exact price is unavailable."}}))});
  await withCapabilityServer(200,capabilities,async capabilitiesURL=>{
    const fixture=await siteFixture();
    try {
      await renderFixture(fixture,capabilitiesURL);
      await page.setContent(await readFile(path.join(fixture.output,"index.html"),"utf8"));
      await expect(page.locator("[data-provider-services]")).toContainText("HeyGen");
      for (const label of ["Video lip sync","Video translation","Avatar creation","Avatar video generation"]) {
        await expect(page.locator("[data-provider-services]")).toContainText(label);
      }
      await expect(page.locator("[data-route-model]")).toHaveCount(1);
    } finally {await rm(fixture.root,{recursive:true,force:true});}
  });
});

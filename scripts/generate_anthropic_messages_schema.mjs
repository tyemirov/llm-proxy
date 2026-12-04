// @ts-check

import { readFile, writeFile } from "node:fs/promises";
import { load } from "js-yaml";

const sourcePath = "docs/openapi.yaml";
const outputPath = "internal/proxy/anthropic_messages_schema.json";
const requestName = "AnthropicMessagesRequest";
const referencePattern = /^#\/components\/schemas\/([A-Za-z0-9._-]+)(?:\/.*)?$/;
const document = /** @type {{components: {schemas: Record<string, unknown>}}} */ (load(await readFile(sourcePath, "utf8")));
const definitions = document.components.schemas;
/** @type {Map<string, unknown>} */
const reachable = new Map();

/** @param {string} name */
function includeSchema(name) {
  if (reachable.has(name)) return;
  if (!Object.hasOwn(definitions, name)) {
    throw new Error(`anthropic_messages_schema_missing: ${name}`);
  }
  const schema = definitions[name];
  reachable.set(name, schema);
  includeReferences(schema);
}

/** @param {unknown} value */
function includeReferences(value) {
  if (value === null || typeof value !== "object") return;
  for (const [key, nested] of Object.entries(value)) {
    if (key === "$ref" && typeof nested === "string") {
      const match = referencePattern.exec(nested);
      if (!match) throw new Error(`anthropic_messages_schema_reference_invalid: ${nested}`);
      includeSchema(match[1]);
    } else {
      includeReferences(nested);
    }
  }
}

includeSchema(requestName);
const schemas = Object.fromEntries([...reachable.keys()].sort().map((name) => [name, reachable.get(name)]));
const generated = JSON.stringify({
  $schema: "https://json-schema.org/draft/2020-12/schema",
  components: { schemas },
}, null, 2) + "\n";

if (process.argv.includes("--check")) {
  if (await readFile(outputPath, "utf8") !== generated) {
    throw new Error("anthropic_messages_schema_out_of_date: run make generate-api-docs");
  }
} else {
  await writeFile(outputPath, generated);
}

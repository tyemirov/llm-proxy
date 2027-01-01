// @ts-check

import { brandAssets } from "./brandIconManifest.js?v=20261216i378";

/** @typedef {import("./brandIconManifest.js").BrandIconMappings} BrandIconMappings */

export const brandAssetPath = "/assets/llm-proxy/img/brands/";

/** Resolve an external catalog identity to its declared brand presentation.
 * @param {BrandIconMappings} mappings
 * @param {string} kind
 * @param {string} identifier
 */
function brandIcon(mappings, kind, identifier) {
  if (kind !== "provider" && kind !== "family") {
    throw new Error(`brand_icon_kind_invalid: ${kind}`);
  }
  const records = kind === "provider" ? mappings.providers : mappings.families;
  if (!Object.hasOwn(records, identifier)) {
    throw new Error(`brand_icon_mapping_missing: ${kind}=${identifier}`);
  }
  const assetID = records[identifier];
  if (assetID === null) return null;
  if (typeof assetID !== "string" || !Object.hasOwn(brandAssets, assetID)) {
    throw new Error(`brand_icon_asset_reference_invalid: ${kind}=${identifier}`);
  }
  return brandAssets[assetID];
}

/** Render a decorative image from the validated asset manifest.
 * @param {BrandIconMappings} mappings
 * @param {string} kind
 * @param {string} identifier
 */
export function renderBrandIcon(mappings, kind, identifier) {
  const asset = brandIcon(mappings, kind, identifier);
  if (asset === null) return "";
  return `<img class="brand-icon brand-icon--${asset.surface}" data-brand-id="${identifier}" src="${brandAssetPath}${asset.file}?v=${asset.sha256.slice(0, 12)}" width="20" height="20" alt="" aria-hidden="true">`;
}

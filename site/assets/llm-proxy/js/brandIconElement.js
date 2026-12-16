// @ts-check

import { renderBrandIcon } from "./brandIcons.js?v=20261216i378";
import brandIconMappings from "./brandIconMappings.json" with { type: "json" };

/** Present a catalog logo when Alpine supplies its identity. */
class BrandIconElement extends HTMLElement {
  static observedAttributes = ["kind", "identifier"];

  connectedCallback() {
    this.render();
  }

  attributeChangedCallback() {
    this.render();
  }

  render() {
    const kind = this.getAttribute("kind");
    const identifier = this.getAttribute("identifier");
    if (kind === null || identifier === null) return;
    const markup = renderBrandIcon(brandIconMappings, kind, identifier);
    this.hidden = markup === "";
    this.innerHTML = markup;
  }
}

customElements.define("brand-icon", BrandIconElement);

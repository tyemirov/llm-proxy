// @ts-check

const reference = document.querySelector("main[data-api-reference]");

if (reference instanceof HTMLElement) {
  bindSearch(reference);
  bindExamples(reference);
  bindCatalog(reference);
}

/** @param {HTMLElement} reference */
function bindSearch(reference) {
  const search = reference.querySelector(".api-search input");
  const status = reference.querySelector("[data-api-search-status]");
  if (!(search instanceof HTMLInputElement) || !status) return;

  const operations = Array.from(reference.querySelectorAll("details[data-api-operation]"), (item) => {
    const protocolName = item.closest("[data-api-protocol]")?.querySelector("h2")?.textContent;
    const searchText = [protocolName, item.getAttribute("data-api-operation"), item.querySelector("summary")?.textContent];
    return { item, searchText: searchText.join(" ").toLowerCase() };
  });
  const groups = reference.querySelectorAll("[data-api-protocol], [data-api-category]");
  const filter = () => {
    const query = search.value.toLowerCase().trim();
    const terms = query.split(/\s+/u);
    let matches = 0;
    for (const { item, searchText } of operations) {
      const visible = terms.every((term) => searchText.includes(term));
      item.toggleAttribute("hidden", !visible);
      if (visible) matches += 1;
    }
    for (const group of groups) {
      const visible = group.querySelector("[data-api-operation]:not([hidden])") !== null;
      group.toggleAttribute("hidden", !visible);
      if (query && visible && group instanceof HTMLDetailsElement) group.open = true;
    }
    status.textContent = query ? (matches ? `${matches} matching operations` : "No matching operations") : "";
  };
  const revealFragment = () => {
    const target = document.getElementById(window.location.hash.slice(1));
    if (!target || !reference.contains(target)) return;
    const row = target.closest("details[data-api-operation]");
    if (!row && !target.matches("[data-api-protocol]")) return;

    if (search.value) {
      search.value = "";
      filter();
    }
    if (row instanceof HTMLDetailsElement) row.open = true;
    const category = target.closest("details[data-api-category]");
    if (category instanceof HTMLDetailsElement) category.open = true;
    target.scrollIntoView({ block: "start" });
  };
  search.closest(".api-search")?.removeAttribute("hidden");
  search.addEventListener("input", filter);
  reference.addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
    if (event.target instanceof Element &&
      event.target.closest('a[href^="#"]')?.getAttribute("href") === window.location.hash) {
      revealFragment();
    }
  });
  window.addEventListener("hashchange", revealFragment);
  revealFragment();
}

/** @param {HTMLElement} reference */
function bindExamples(reference) {
  if (!navigator.clipboard) return;
  for (const button of reference.querySelectorAll("button[data-api-copy]")) {
    const example = button.closest(".api-example");
    const source = example?.querySelector("[data-api-request]");
    const status = example?.querySelector("[data-api-copy-status]");
    if (!source || !status) continue;

    button.removeAttribute("hidden");
    button.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(source.textContent || "");
        status.textContent = "Request copied.";
      } catch {
        status.textContent = "Select the request text to copy it.";
      }
    });
  }
}

/** @param {HTMLElement} reference */
function bindCatalog(reference) {
  const catalog = reference.querySelector("[data-api-live-catalog]");
  const url = catalog?.getAttribute("data-api-live-catalog");
  const button = catalog?.querySelector("button");
  const status = catalog?.querySelector('[role="status"]');
  const result = catalog?.querySelector("section");
  const responseContent = result?.querySelector("code");
  if (!url || !button || !status || !result || !responseContent) return;

  button.hidden = false;
  button.addEventListener("click", async () => {
    button.disabled = true;
    result.hidden = true;
    status.textContent = "Requesting public capabilities…";
    try {
      const { fetchPublicCapabilityCatalog } = await import("../core/publicCapabilityCatalog.js?v=20261204referencefixes");
      const response = await fetchPublicCapabilityCatalog(url);
      if (!response.ok) {
        status.textContent = `Public catalog returned HTTP ${response.status}.`;
        return;
      }
      responseContent.textContent = JSON.stringify(response.catalog, null, 2);
      result.hidden = false;
      status.textContent = `HTTP ${response.status} · Public capability catalog`;
    } catch {
      status.textContent = "Could not read the public capability catalog.";
    } finally {
      button.disabled = false;
    }
  });
}

// @ts-check

import * as backend from '../core/backendClient.js?v=20261216i378';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261216i378';
import './prepaidBalance.js?v=20261216i378';

import {COPY, PROVIDER_CAPABILITY_LABELS, PROVIDER_RESOURCE_LABELS, CAPABILITY_DOMAINS, TENANT_DEFAULT_LABELS, DEVELOPERS_PATH, API_REFERENCE_PATH, API_KEY_ENVIRONMENT_VARIABLE} from '../constants.js?v=20261216i378';

import {MODEL_TASKS, tenantDashboardOfferings, tasksForOffering, offeringMatchesTasks, reconcileSelectedTasks, toggleSelectedTask, renderTaskIcon, renderTaskDetails, renderTaskPicker} from '../modelTasks.js?v=20261216i378';

import {startAutomaticUpdates, updateManagementData, focusedButtonSelector, restoreButtonFocus} from '../core/automaticUpdates.js?v=20261216i378';
import {assignedDefaultsNotice, tenantDefaultDomains} from '../core/assignmentDefaults.js?v=20261216i378';
import {PREPAID_ACCESS_VIEWS, prepaidAccessView} from '../core/billingVisibility.js?v=20261216i378';

const MCP_PATH = '/mcp';
const SVG_NAMESPACE = 'http://www.w3.org/2000/svg';
const SELECTED_TENANT_ROW = '[data-tenant][aria-pressed="true"]';
const SELECTED_ASSIGNED_CONNECTION_ROW = '[data-connection-node][data-assigned].selected';

const EDITOR_FORMS = ['[data-default-form]', '[data-provider-profile]'];

export const CONNECTION_CONTEXT_EVENT = 'llm-proxy:connection-context';
/** @param {unknown} value */
function escapeHTML(value) { return String(value).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c] || c)); }
/** @param {string} provider */
function providerIcon(provider) { return `<brand-icon kind="provider" identifier="${escapeHTML(provider)}"></brand-icon>`; }

/** @param {import('../types.d.js').AccountConnection} connection */
function connectionReady(connection) {
  return connection.fields.every(field => !field.required || field.configured || (!field.secret && Boolean(field.value?.trim())));
}

/** @typedef {HTMLTextAreaElement|HTMLSelectElement} EditorControl */

/** Read the saved value that a control was rendered with. @param {EditorControl} control */
function savedValue(control) {
  return control instanceof HTMLSelectElement
    ? Array.from(control.options).find(option => option.defaultSelected)?.value || ''
    : control.defaultValue.replace(/\r\n?/g, '\n');
}

/**
 * Show a newer saved value unless the user edited the control.
 * @param {RadioNodeList|Element|null} control
 * @param {string} saved
 */
function refreshControl(control, saved) {
  if (!(control instanceof HTMLTextAreaElement || control instanceof HTMLSelectElement)) return;
  const draft = control.value;
  const edited = draft !== savedValue(control);
  if (control instanceof HTMLSelectElement) {
    for (const option of control.options) option.defaultSelected = option.value === saved;
  } else {
    control.defaultValue = saved;
  }
  control.value = edited ? draft : savedValue(control);
}

/** @param {Element} row */
function listViewport(row) {
  const list = /** @type {HTMLElement} */ (row.parentElement);
  const top = list.getBoundingClientRect().top + list.clientTop;
  return {list, top, bottom: top + list.clientHeight};
}

/** @param {Element} row */
function revealListRow(row) {
  const {list, top, bottom} = listViewport(row);
  const bounds = row.getBoundingClientRect();
  if (bounds.top < top) {
    list.scrollTop += bounds.top - top;
  } else if (bounds.bottom > bottom) {
    list.scrollTop += Math.min(bounds.top - top, bounds.bottom - bottom);
  }
}

/**
 * @param {Element|null} row
 * @param {'left'|'right'} side
 * @param {DOMRect} origin
 */
function visibleRailPort(row, side, origin) {
  if (!row) return null;
  const bounds = row.getBoundingClientRect();
  const viewport = listViewport(row);
  const top = Math.max(bounds.top, viewport.top);
  const bottom = Math.min(bounds.bottom, viewport.bottom);
  if (bottom <= top) return null;
  return {x: bounds[side] - origin.left, y: (top + bottom) / 2 - origin.top};
}

/** @param {string} coordinates @param {string} appearance */
function railPath(coordinates, appearance) {
  const path = document.createElementNS(SVG_NAMESPACE, 'path');
  path.setAttribute('d', coordinates);
  path.classList.add(appearance);
  return path;
}

/**
 * @param {SVGGElement} rail
 * @param {DOMRect} origin
 * @param {Element|null} source
 * @param {NodeListOf<Element>} rows
 * @param {{row: Element|null, appearance: 'active'|'preview'}[]} highlights Later entries cover earlier entries on the shared spine.
 * @param {'between'|'left'|'right'} placement
 */
function drawRail(rail, origin, source, rows, highlights, placement) {
  rail.replaceChildren();
  const start = visibleRailPort(source, placement === 'left' ? 'left' : 'right', origin);
  if (!start) return;
  const targetSide = placement === 'right' ? 'right' : 'left';
  const branches = Array.from(rows).flatMap(row => {
    const port = visibleRailPort(row, targetSide, origin);
    return port ? [{row, port}] : [];
  });
  if (!branches.length) return;

  const gutterEdge = {left: 0, between: start.x, right: origin.width}[placement];
  const spineX = (gutterEdge + branches[0].port.x) / 2;
  const heights = [start.y, ...branches.map(({port}) => port.y)];
  const stem = `M ${start.x} ${start.y} H ${spineX}`;
  rail.append(railPath(`${stem} M ${spineX} ${Math.min(...heights)} V ${Math.max(...heights)}`, 'cw-spine'));
  for (const {port} of branches) {
    rail.append(railPath(`M ${spineX} ${port.y} H ${port.x}`, 'cw-branch'));
  }
  for (const highlight of highlights) {
    const port = branches.find(({row}) => row === highlight.row)?.port;
    if (port) rail.append(railPath(`${stem} V ${port.y} H ${port.x}`, highlight.appearance));
  }
}

/** The tenant dashboard owns configuration selection and emits its usage context. */
export class ConnectionDashboard extends HTMLElement {
  /** @type {import('../types.d.js').ManagementTenantSummary[]} */ tenants = [];
  /** @type {import('../types.d.js').AccountConnection[]} */ connections = [];
  /** @type {import('../types.d.js').ProviderProfile[]} */ providers = [];
  /** @type {import('../types.d.js').ManagementTenantProfile|null} */ profile = null;
  /** @type {Record<string, string>} */ modelFamilies = {};
  /** @type {import('../types.d.js').DashboardOffering[]} */ offerings = [];
  /** @type {import('../types.d.js').BillingAccount|null} */ billingAccount = null;
  /** @type {import('../types.d.js').ProviderAssignment[]} */ assignments = [];
  accessFailure='';
  billingCreationKey = crypto.randomUUID();
  tenantID = '';
  connectionID = '';
  modelID = '';
  /** @type {string[]} */ taskIDs = [];
  get tenantProvider() { return this.profile?.providers.find(provider => provider.id === this.connection?.provider); }
  get tenantOfferings() { return tenantDashboardOfferings(this.offerings, this.tenantProvider); }
  get capability() {
    const offering = this.tenantOfferings.find(offering => offering.model === this.modelID);
    if (!offering) return null;
    const tasks = tasksForOffering(offering);
    const selectedTasks = tasks.filter(task=>this.taskIDs.includes(task.id));
    return (selectedTasks.length ? selectedTasks : tasks)[0]?.defaultDomain;
  }
  get availableTasks() {
    const identifiers = new Set(this.tenantOfferings.flatMap(offering=>tasksForOffering(offering).map(task=>task.id)));
    return MODEL_TASKS.filter(task=>identifiers.has(task.id));
  }
  search = '';
  busy = false;
  refreshing = false;
  /** @type {MouseEvent|null} The latest click during an automatic refresh. */ heldClick = null;
  message = '';
  failure = '';
  secret = '';
  requestExample = '';
  controller = new AbortController();
  observer = new ResizeObserver(() => this.scheduleDraw());
  revision = 0;
  drawFrame = 0;
  /** @type {HTMLElement|null} */ returnFocus = null;
  /** @type {Map<string, boolean>} */ storageDrafts = new Map();
  /** @type {{id: string, message: string}|null} */ storageRefreshFailure = null;

  connectedCallback() {
    this.controller = new AbortController();
    this.addEventListener('click', event => this.handleClick(event), {signal:this.controller.signal});
    this.addEventListener('focusin', () => this.scheduleDraw(), {signal:this.controller.signal});
    this.addEventListener('focusout', () => this.scheduleDraw(), {signal:this.controller.signal});
    this.addEventListener('change', event => this.handleStorageChange(event), {signal:this.controller.signal});
    this.addEventListener('input', event => {
      if (event.target instanceof HTMLInputElement && event.target.name === 'dashboard-search') {
        this.search = event.target.value; this.renderMap();
      }
    }, {signal:this.controller.signal});
    this.observer.observe(this);
    startAutomaticUpdates(this, this.controller.signal, () => this.refreshDashboard());
    void this.run(async () => { const catalog = await backend.fetchDashboardModels(this.controller.signal); this.modelFamilies = catalog.families; this.offerings = catalog.offerings; await this.reload(); await this.selectTenant(this.defaultTenantID()); });
  }
  disconnectedCallback() { this.controller.abort(); this.observer.disconnect(); if (this.drawFrame) { cancelAnimationFrame(this.drawFrame); this.drawFrame = 0; } this.secret = ''; this.requestExample = ''; this.storageDrafts.clear(); this.storageRefreshFailure = null; this.revision += 1; }
  scheduleDraw() {
    if (this.drawFrame) return;
    this.drawFrame = requestAnimationFrame(() => { this.drawFrame = 0; this.drawRoutes(); });
  }
  get connection() { return this.connections.find(c => c.id === this.connectionID); }
  get provider() { return this.providers.find(p => p.id === this.connection?.provider); }
  get attached() { return Boolean(this.connection?.tenant_ids.includes(this.tenantID)); }
  get ready() { return Boolean(this.connection && connectionReady(this.connection)); }
  get tenantName() { return this.tenants.find(t => t.id === this.tenantID)?.name || 'Account'; }
  defaultTenantID() {
    return this.tenants.find(t => t.name === 'Default')?.id || this.tenants[0]?.id || '';
  }

  /** List the tenant defaults that route to a model of the selected connection. @param {string} id */
  defaultDomains(id) {
    return this.profile && this.connection ? tenantDefaultDomains(this.profile.tenant.defaults, this.connection.provider, id) : [];
  }
  get defaultStatus() {
    return this.defaultDomains(this.modelID).some(domain=>domain===this.capability)
      ? `Current ${this.capability} default for ${this.tenantName}.`
      : `Preview. Use as default to route ${this.tenantName}’s ${this.capability} requests here.`;
  }
  /** List the models of the selected connection for the selected tasks, with the tenant defaults first. */
  get listedModelIDs() {
    const modelIDs = this.attached && this.ready ? this.modelsForSelectedTasks(this.taskIDs) : [];
    const defaults = modelIDs.filter(id => this.defaultDomains(id).length);
    return [...defaults, ...modelIDs.filter(id => !defaults.includes(id))];
  }
  /** Identify the model order. A saved scroll position applies only to the same order. */
  get modelScrollContext() {
    const defaults = this.listedModelIDs.filter(id => this.defaultDomains(id).length);
    return `models:${[this.tenantID, this.connectionID, ...this.taskIDs, ...defaults].join(':')}`;
  }
  /** @param {string[]} selectedIDs */
  modelsForSelectedTasks(selectedIDs) {
    return this.tenantOfferings.filter(offering => offeringMatchesTasks(offering, selectedIDs)).map(offering=>offering.model);
  }
  get canSaveDefault() {
    return this.capability===CAPABILITY_DOMAINS.TEXT || this.capability===CAPABILITY_DOMAINS.TRANSCRIPTION ||
      (this.capability===CAPABILITY_DOMAINS.SPEECH && Boolean(this.tenantProvider?.speech_models.includes(this.modelID)));
  }

  async reload() {
    const [account, catalog, billing] = await Promise.all([backend.fetchAccount(this.controller.signal), backend.fetchConnections(this.controller.signal), backend.fetchBillingAccount(this.controller.signal)]);
    this.tenants = account.tenants; this.connections = catalog.connections; this.providers = catalog.providers;
    this.billingAccount = billing; this.accessFailure='';
    if (this.tenantID) {
      const [profile, assignments] = await Promise.all([backend.fetchTenant(this.tenantID, this.controller.signal),backend.fetchProviderAssignments(this.tenantID, this.controller.signal)]);
      this.profile = profile; this.assignments = assignments;
    }
    this.emitContext();
  }
  emitContext() {
    this.dispatchEvent(new CustomEvent(CONNECTION_CONTEXT_EVENT, {bubbles:true, detail:{tenantID:this.tenantID,tenants:this.tenants,profile:this.profile}}));
  }
  adaptCapabilityForConnection() {
    if (!this.connection || !this.provider) return;
    this.taskIDs = reconcileSelectedTasks(this.taskIDs, this.availableTasks);
  }

  /** @param {string} id */
  async selectTenant(id) {
    const revision = ++this.revision;
    this.secret = ''; this.requestExample = '';
    const initialSelection = !this.firstElementChild;
    if (initialSelection) {
      // The account inventory identifies the initial tenant and its connected cards.
      this.tenantID = id;
      this.render({includeBilling: false});
    }
    const [profile, assignments] = id ? await Promise.all([
      backend.fetchTenant(id, this.controller.signal),
      backend.fetchProviderAssignments(id, this.controller.signal),
    ]).catch(error => {
      if (initialSelection && revision === this.revision) this.emitContext();
      throw error;
    }) : [null, []];
    if (revision !== this.revision) return;

    this.tenantID = id;
    this.profile = profile;
    this.assignments = assignments;
    this.connectionID = this.connections.find(c => c.tenant_ids.includes(id))?.id || '';
    this.modelID = '';
    this.accessFailure = '';
    this.adaptCapabilityForConnection();
    this.emitContext();
  }
  /** @param {() => Promise<void>} action @param {() => void} [renderChange] */
  async run(action, renderChange) {
    if (this.busy) return;
    this.busy = true; this.failure = ''; this.message = ''; this.setBusy(); this.updateNotice();
    try { await action(); }
    catch (error) {
      if (this.controller.signal.aborted) return;
      const failure = profileFailureMessage(error) === COPY.appIntegrityError ? profileFailureMessage(error) : error instanceof backend.BackendClientError ? `The change failed (${error.status}). ${backend.managementFailureMessage(error)}` : 'Unable to complete this change. Try again.';
      this.failure = this.message ? `${this.message} ${failure}` : failure;
    } finally {
      this.busy = false;
      if (this.isConnected) {
        if (renderChange) {
          this.setBusy();
          renderChange();
          this.updateNotice();
        } else {
          this.render();
        }
        if(!this.querySelector('dialog'))this.restoreDialogFocus();
      }
    }
  }
  setBusy() {
    this.setAttribute('aria-busy',String(this.busy));
    this.querySelectorAll('button[data-connection]').forEach(button => {
      if (button instanceof HTMLButtonElement) button.disabled=this.busy;
    });
    const storage = this.querySelector('[data-store-responses]');
    if (storage instanceof HTMLInputElement) storage.disabled = this.busy;
  }
  /** @param {{includeBilling?: boolean}} [options] */
  render({includeBilling = true} = {}) {
    this.setBusy();
    const dialog = this.querySelector('dialog[open]');
    if (dialog) { this.updateNotice(); return; }
    const promptDisclosures = this.promptDisclosures();
    const edits = this.unsavedEdits();
    const focused = focusedButtonSelector(this);
    const tenantChanged = this.querySelector(SELECTED_TENANT_ROW)?.getAttribute('data-tenant') !== this.tenantID;
    const assignmentAdded = this.attached && this.querySelector(
      `[data-connection-node="${CSS.escape(this.connectionID)}"]:not([data-assigned])`);
    const scrollPositions = new Map(Array.from(this.querySelectorAll('.cw-list'), list =>
      [list.getAttribute('data-scroll-context'), list.scrollTop]));
    this.innerHTML = `<section class="connection-dashboard" aria-label="Tenant connections">
      <header class="cw-header"><h1 class="visually-hidden">Tenants → connections → models</h1>
      <label class="cw-search"><span class="visually-hidden">Search dashboard</span><input name="dashboard-search" type="search" placeholder="Find a tenant, connection, or model" value="${escapeHTML(this.search)}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true" focusable="false"><circle cx="10.5" cy="10.5" r="6.5"></circle><path d="m16 16 4 4"></path></svg></label><button data-action="copy-mcp" ${this.busy?'disabled':''}>Copy MCP URL</button></header>
      <div class="cw-map" data-map></div><footer class="cw-route" data-route></footer>
      <p class="cw-notice" role="status" aria-live="polite" data-notice></p>
      <section class="cw-details" aria-label="Selection details" data-details></section>
      <div class="billing-area">
        <section class="billing-card hosted-access" aria-label="Prepaid provider access" data-hosted-access></section>
        <div class="billing-widgets" data-billing-widgets>${includeBilling ? this.billingWidgets() : ''}</div>
      </div>
    </section>`;
    this.renderMap(scrollPositions);
    if (tenantChanged) {
      const tenantRow = this.querySelector(SELECTED_TENANT_ROW);
      if (tenantRow) revealListRow(tenantRow);
    }
    if (assignmentAdded) {
      const connectionRow = this.querySelector(SELECTED_ASSIGNED_CONNECTION_ROW);
      if (connectionRow) {
        listViewport(connectionRow).list.scrollTop = 0;
        revealListRow(connectionRow);
      }
    }
    this.renderDetails(promptDisclosures); this.restoreEdits(edits); this.renderHostedAccess(); this.updateNotice();
    restoreButtonFocus(this, focused);
  }
  updateNotice() {
    this.querySelectorAll('[data-notice]').forEach(notice => { notice.textContent = this.failure || (this.busy ? 'Saving…' : this.message); notice.setAttribute('role',this.failure ? 'alert':'status'); });
    this.querySelectorAll('dialog button[type="submit"]').forEach(button => { if (button instanceof HTMLButtonElement) button.disabled=this.busy; });
  }
  /** @param {Map<string|null, number>} [scrollPositions] */
  renderMap(scrollPositions = new Map()) {
    const map = this.querySelector('[data-map]'); if (!map) return;
    const matches = (/** @type {string} */ text) => text.toLowerCase().includes(this.search.toLowerCase());
    const disabled = this.busy ? 'disabled':'';
    const connections = this.connections.filter(connection => matches(`${connection.name} ${connection.provider}`));
    const offerings = this.tenantOfferings;
    const assignedConnections = connections.filter(connection => connection.tenant_ids.includes(this.tenantID));
    const otherConnections = connections.filter(connection => !connection.tenant_ids.includes(this.tenantID));
    map.innerHTML = `<svg class="cw-wires" aria-hidden="true"><g data-rail="connections"></g><g data-rail="models"></g></svg>
      <section class="cw-column"><header><h3>Tenants <span>${this.tenants.length}</span></h3><button data-action="create-tenant" ${disabled}>Create tenant</button></header>
      <div class="cw-list" data-scroll-context="tenants">
      ${this.tenants.filter(t=>matches(t.name)).map(t=>{const count=this.connections.filter(c=>c.tenant_ids.includes(t.id)).length;return `<button class="cw-node ${t.id===this.tenantID?'selected':''}" data-tenant="${escapeHTML(t.id)}" aria-pressed="${t.id===this.tenantID}" ${disabled}><strong>${escapeHTML(t.name)}</strong><small>${count ? `${count} connection${count===1?'':'s'}`:'No connections yet'}</small></button>`;}).join('')}</div></section>
      <section class="cw-column"><header><h3>Connections <span>${this.connections.length}</span></h3><button data-action="create-connection" ${disabled}>Create connection</button></header><div class="cw-list" data-scroll-context="connections:${escapeHTML(this.tenantID)}">
      ${[...assignedConnections, ...otherConnections].map(c=>{
        const assigned=c.tenant_ids.includes(this.tenantID); const occupied=this.assignments.some(assignment=>assignment.provider===c.provider);
        return `<article class="cw-node ${c.id===this.connectionID?(assigned?'selected':'browsing'):''}" data-connection-node="${escapeHTML(c.id)}" ${assigned ? 'data-assigned' : ''}><div class="cw-row"><button class="cw-name" data-connection="${escapeHTML(c.id)}" aria-pressed="${c.id===this.connectionID}" ${disabled}>${providerIcon(c.provider)}<strong>${escapeHTML(c.name)}</strong></button>${this.tenantID ? assigned ? '<span class="cw-connected">✓ Connected</span>' : occupied ? '<span class="cw-muted">Provider already connected</span>' : `<button class="cw-connect" data-connect="${escapeHTML(c.id)}" ${disabled}>Connect</button>` : ''}</div>
          <div class="cw-facts"><small>${escapeHTML(this.providers.find(p=>p.id===c.provider)?.api_service_label || c.provider)}</small><small>${c.tenant_ids.length ? `Used by ${c.tenant_ids.length} tenant${c.tenant_ids.length===1?'':'s'}`:'Unassigned'}</small>${connectionReady(c)?'':'<small>Credentials needed</small>'}</div></article>`;
      }).join('') || '<p class="cw-empty">Create a connection to add provider credentials.</p>'}</div></section>
      <section class="cw-column"><header class="cw-model-header"><h3>Models</h3>${renderTaskPicker(this.availableTasks,this.taskIDs,this.busy)}</header><div class="cw-list" data-model-list>
      ${this.listedModelIDs.filter(matches).map(id => {
        const offering = offerings.find(o => o.model === id);
        const offeringTasks = offering ? tasksForOffering(offering) : [];
        return `<button class="cw-node" data-model="${escapeHTML(id)}" aria-pressed="${this.modelID===id}" ${disabled}>
          <span class="cw-row"><brand-icon kind="family" identifier="${escapeHTML(this.modelFamilies[id])}"></brand-icon><code>${escapeHTML(id)}</code></span>
          <span class="model-task-icons">${offeringTasks.map(renderTaskIcon).join('')}</span></button>`;
      }).join('') || `<p class="cw-empty">${this.attached ? this.ready ? (this.provider?.capabilities.length===0 && this.provider.resources.length ? 'This connection provides account resources.' : 'No models for the selected tasks.') : 'Add credentials to choose models. Edit this connection to complete its setup.' : 'Connect to choose models. Use Connect in the Connections list.'}</p>`}</div></section>`;
    this.updateModelDefaults();
    for (const list of map.querySelectorAll('.cw-list')) {
      list.scrollTop = scrollPositions.get(list.getAttribute('data-scroll-context')) ?? 0;
      list.addEventListener('scroll', () => this.scheduleDraw(), {passive:true});
    }
    this.scheduleDraw();
  }
  /** Show which models the tenant and the provider use by default. The existing rows move but keep their state. */
  updateModelDefaults() {
    const list=this.querySelector('[data-model-list]');
    if (!(list instanceof HTMLElement)) return;
    list.dataset.scrollContext=this.modelScrollContext;
    const rows=Array.from(list.querySelectorAll('button[data-model]'));
    const listed=this.listedModelIDs;
    const position=(/** @type {Element} */ row)=>listed.indexOf(row.getAttribute('data-model') || '');
    const ordered=[...rows].sort((first,second)=>position(first)-position(second));
    if (ordered.some((row,index)=>row!==rows[index])) {
      // Moving the rows drops focus, and the refresh returns it without scrolling.
      const current=rows.find(row=>row===document.activeElement) || rows.find(row=>row.getAttribute('aria-pressed')==='true');
      const currentVisible=Boolean(current && visibleRailPort(current, 'left', list.getBoundingClientRect()));
      list.append(...ordered);
      if (current && currentVisible) revealListRow(current);
    }

    const openDefaults=this.defaultDomains(this.modelID).map(domain=>TENANT_DEFAULT_LABELS[domain]);
    const footer=this.querySelector('[data-route]');
    if (footer) footer.textContent=this.connection ? `${this.tenantName} ${this.attached?'→':'· Viewing'} ${this.connection.name}${this.attached?'':' · Not connected'}${this.modelID?` · ${openDefaults.join(', ') || 'Preview'}: ${this.modelID}`:''}` : `${this.tenantName} · Select a connection`;
    const status=this.querySelector('[data-default-status]');
    if (status) status.textContent=this.defaultStatus;
    const providerID = this.connection?.provider;
    const provider = this.profile?.providers.find(candidate => candidate.id === providerID);
    const providerDefaults = [
      {model: provider?.text_model, label: 'Provider text default'},
      {model: provider?.transcription_default_model, label: 'Provider transcription default'},
      {model: provider?.speech_default_model, label: 'Provider speech default'},
    ];
    for (const row of rows) {
      const model = row.getAttribute('data-model') || '';
      const domains = this.defaultDomains(model);
      row.classList.toggle('selected', domains.length > 0);
      row.classList.toggle('preview', domains.length === 0 && this.modelID === model);
      const labels = [
        ...domains.map(domain => ({label: `★ ${TENANT_DEFAULT_LABELS[domain]}`, className: 'cw-model-default cw-connected'})),
        ...providerDefaults.filter(entry => entry.model === model).map(entry => ({label: entry.label, className: 'cw-model-default'})),
      ];
      const badges = row.querySelectorAll('.cw-model-default');
      if (labels.length === badges.length && labels.every(({label}, index) => label === badges[index].textContent)) continue;

      for (const badge of badges) badge.remove();
      for (const {label, className} of labels) {
        const badge = document.createElement('small');
        badge.className = className;
        badge.textContent = label;
        row.append(badge);
      }
    }
    this.scheduleDraw();
  }
  /** Show newer saved values in the open forms. Controls that the user edited keep their drafts. */
  updateSavedFormValues() {
    const defaults=this.profile?.tenant.defaults;
    if (!defaults) return;
    const provider=this.profile?.providers.find(candidate=>candidate.id===this.connection?.provider);
    refreshControl(this.querySelector('[data-provider-profile] [name="provider_prompt"]'), provider?.system_prompt || '');
    refreshControl(this.querySelector('[data-default-form] [name="system_prompt"]'), defaults.system_prompt);
    refreshControl(this.querySelector('[data-default-form] [name="reasoning_effort"]'), defaults.reasoning_effort);
  }
  /** @returns {EditorControl[]} The prompt and reasoning effort controls. */
  get editorControls() {
    return EDITOR_FORMS.flatMap(form => /** @type {EditorControl[]} */ (Array.from(this.querySelectorAll(`${form} :is(textarea, select)`))));
  }
  /** Collect the edits that a rebuild must keep while the tenant, connection, and model stay the same. */
  unsavedEdits() {
    return {
      context: this.querySelector('[data-details]')?.getAttribute('data-editor-context'),
      values: new Map(this.editorControls.filter(control => control.value !== savedValue(control)).map(control => [control.name, control.value])),
    };
  }
  /** @param {ReturnType<ConnectionDashboard['unsavedEdits']>} edits */
  restoreEdits({context, values}) {
    if (context !== this.promptContext) return;
    for (const control of this.editorControls) {
      const edit = values.get(control.name);
      if (edit !== undefined) control.value = edit;
    }
  }
  drawRoutes() {
    const map = this.querySelector('[data-map]');
    const svg = map?.querySelector('.cw-wires');
    if (!map || !svg) return;
    const [connectionRail, modelRail] = svg.querySelectorAll('g');
    const [tenantStage, connectionStage] = map.querySelectorAll('.cw-column');
    const stacked = tenantStage.getBoundingClientRect().top < connectionStage.getBoundingClientRect().top;
    const origin = svg.getBoundingClientRect();
    const tenant = map.querySelector(SELECTED_TENANT_ROW);
    const connection = map.querySelector(SELECTED_ASSIGNED_CONNECTION_ROW);
    const models = map.querySelectorAll('[data-model]');

    drawRail(connectionRail, origin, tenant, map.querySelectorAll('[data-connection-node][data-assigned]'), [
      {row: connection, appearance: 'active'},
    ], stacked ? 'left' : 'between');
    drawRail(modelRail, origin, connection, models, [
      ...Array.from(map.querySelectorAll('[data-model].selected'), row => ({row, appearance: /** @type {const} */ ('active')})),
      {row: map.querySelector('[data-model].preview'), appearance: 'preview'},
    ], stacked ? 'right' : 'between');
  }
  promptDisclosures() {
    return Array.from(this.querySelectorAll('details[data-prompt-scope]'), element => {
      const details = /** @type {HTMLDetailsElement} */ (element);
      return {scope:details.dataset.promptScope, context:details.dataset.promptContext, expanded:details.open};
    });
  }
  get promptContext() { return `${this.tenantID}:${this.connectionID}:${this.modelID}`; }
  /** @param {ReturnType<ConnectionDashboard['promptDisclosures']>} [disclosures] */
  renderDetails(disclosures = this.promptDisclosures()) {
    const details=this.querySelector('[data-details]');if(!details)return;
    details.setAttribute('data-editor-context',this.promptContext);
    details.setAttribute('data-attached',String(this.attached));
    const disabled=this.busy?'disabled':'';
    const c=this.connection;
    if(c) {
      details.innerHTML=`<header class="cw-detail-header"><h3>${escapeHTML(c.name)}</h3><div class="cw-actions"><button data-action="edit-connection" ${disabled}>Edit connection</button>${this.attached?`<button data-action="detach" ${disabled}>Detach from ${escapeHTML(this.tenantName)}</button>`:''}${c.tenant_ids.length===0?`<button data-action="delete-connection" ${disabled}>Delete connection</button>`:''}${this.tenantID?`<button data-action="tenant-details" ${disabled}>Tenant details and API access</button>`:''}</div></header>
      <p class="cw-muted">${c.tenant_ids.length?'Used by '+c.tenant_ids.map(id=>escapeHTML(this.tenants.find(t=>t.id===id)?.name || id)).join(', '):'Unassigned'}</p>
      <dl class="cw-fields">${c.fields.map(f=>`<div><dt>${escapeHTML(f.label)}</dt><dd>${escapeHTML(f.secret?(f.masked_value||'Not configured'):f.value)}</dd></div>`).join('')}</dl>
      ${c.response_storage ? `
        <label class="cw-inline-field"><input type="checkbox" data-store-responses ${disabled}>Store responses with OpenAI</label>
        <p class="cw-muted" data-storage-pending hidden>Response storage change pending.</p>
        <p data-storage-refresh-failure role="alert" hidden></p>
      ` : ''}
      ${this.provider?.services.length ? `<section class="cw-facts" data-provider-services><h4>Provider services</h4><ul class="cw-facts cw-inline-list">${this.provider.services.map(service=>`<li>${escapeHTML(PROVIDER_CAPABILITY_LABELS[/** @type {keyof typeof PROVIDER_CAPABILITY_LABELS} */(service.operation)])}</li>`).join('')}</ul></section>` : ''}
      ${this.provider?.resources.length ? `<section class="cw-facts" data-provider-resources><h4>Provider resources</h4><ul class="cw-facts cw-inline-list">${this.provider.resources.map(kind=>`<li>${escapeHTML(PROVIDER_RESOURCE_LABELS[/** @type {keyof typeof PROVIDER_RESOURCE_LABELS} */(kind)])}</li>`).join('')}</ul></section>` : ''}
      ${this.attached && this.modelID ? this.modelDetails() : ''}
      ${this.attached && this.provider?.text_models.length ? `<details class="cw-prompt" data-prompt-scope="provider" data-prompt-context="${escapeHTML(this.promptContext)}"><summary>Provider system prompt for ${escapeHTML(this.tenantName)}</summary><form data-provider-profile><label><span class="visually-hidden">Provider system prompt for ${escapeHTML(this.tenantName)}</span><textarea name="provider_prompt">${escapeHTML(this.profile?.providers.find(p=>p.id===c.provider)?.system_prompt || '')}</textarea></label><div class="action-row"><p class="cw-muted">Sent with every request ${escapeHTML(this.tenantName)} routes to this provider.</p><button type="button" data-action="save-provider-profile" ${disabled}>Save provider prompt</button></div></form></details>` : ''}`;
    } else {
      details.innerHTML=`<header class="cw-detail-header"><h3>${escapeHTML(this.tenantName)}</h3>${this.tenantID?`<div class="cw-actions"><button data-action="rename-tenant" ${disabled}>Rename tenant</button><button data-action="tenant-access" ${disabled}>API access</button><button data-action="delete-tenant" ${this.tenants.length===1?'disabled':disabled}>Delete tenant</button></div>`:''}</header><p class="cw-muted">${this.tenantID?'Connect providers to keep this tenant’s usage separate.':'Choose a tenant to manage its connections.'}</p>`;
    }
    this.updateStorageControl();
    for (const disclosure of disclosures) {
      const prompt = details.querySelector(`details[data-prompt-scope="${disclosure.scope}"]`);
      if (prompt instanceof HTMLDetailsElement && prompt.dataset.promptContext === disclosure.context) prompt.open = disclosure.expanded;
    }
  }
  billingWidgets() {
    return this.billingAccount?`<prepaid-balance billing-account-id="${escapeHTML(this.billingAccount.id)}" tenant-id="${escapeHTML(this.tenantID)}" tenant-name="${escapeHTML(this.tenantName)}"></prepaid-balance>`:'';
  }
  /** Update the dashboard automatically. A click during the update waits for it, because the buttons stay enabled. */
  async refreshDashboard() {
    const signal = this.controller.signal;
    this.refreshing = true;
    try { await this.updateDashboardData(); }
    finally { this.refreshing = false; }
    const click = this.heldClick;
    this.heldClick = null;
    if (click && !signal.aborted) this.handleClick(click);
  }
  async updateDashboardData() {
    const tenantID=this.tenantID,revision=this.revision,accountID=this.billingAccount?.id;
    const previousOfferings = JSON.stringify(this.tenantOfferings);
    const connection = this.connection;
    const signal = this.controller.signal;
    /** @type {import('../types.d.js').AccountConnection|null} */ let refreshedConnection = null;
    await updateManagementData(this,async()=>{
      const [access, storage] = await Promise.allSettled([
        Promise.all([
          backend.fetchBillingAccount(signal),
          tenantID?backend.fetchProviderAssignments(tenantID,signal):Promise.resolve([]),
          tenantID?backend.fetchTenant(tenantID,signal):Promise.resolve(null),
        ]),
        connection?.response_storage ? backend.fetchConnection(connection.id, signal) : null,
      ]);
      if (signal.aborted || revision!==this.revision || tenantID!==this.tenantID) return;
      if (connection?.response_storage && this.connection === connection) {
        if (storage.status === 'fulfilled' && storage.value?.response_storage) {
          refreshedConnection = storage.value;
          this.rememberConnection(refreshedConnection);
          this.storageRefreshFailure = null;
        } else {
          const integrityError = storage.status === 'fulfilled' || profileFailureMessage(storage.reason) === COPY.appIntegrityError;
          this.storageRefreshFailure = {
            id: connection.id,
            message: integrityError ? COPY.appIntegrityError : 'Unable to refresh OpenAI response storage.',
          };
        }
        this.updateStorageControl();
      }
      if (access.status === 'rejected') throw access.reason;
      const [billing,assignments,profile] = access.value;
      this.billingAccount=billing;this.assignments=assignments;this.profile=profile;this.accessFailure='';
    },()=>{
      const drafts=[...this.querySelectorAll('form[data-prepaid-default]')].map(element=>{
        const form=/** @type {HTMLFormElement} */(element);
        return {provider:form.dataset.prepaidDefault||'',domain:form.querySelector('[data-save-prepaid-default]')?.getAttribute('data-save-prepaid-default')||'',values:new FormData(form)};
      });
      if (previousOfferings !== JSON.stringify(this.tenantOfferings)) {
        this.adaptCapabilityForConnection();
        if (!this.listedModelIDs.includes(this.modelID)) this.modelID = '';
        this.render();
      } else if (this.querySelector('[data-details]')?.getAttribute('data-attached') === String(this.attached)) {
        this.updateModelDefaults();
        this.updateSavedFormValues();
        this.renderHostedAccess();
      } else {
        this.modelID = '';
        this.render();
      }
      for(const draft of drafts) {
        const form=this.querySelector(`form[data-prepaid-default="${CSS.escape(draft.provider)}"]:has([data-save-prepaid-default="${CSS.escape(draft.domain)}"])`);
        if(form instanceof HTMLFormElement)for(const [name,value] of draft.values) {
          const input=form.elements.namedItem(name);
          if(input instanceof HTMLSelectElement && typeof value==='string')input.value=value;
        }
      }
      if (accountID!==this.billingAccount?.id) {
        const widgets=this.querySelector('[data-billing-widgets]');
        if (widgets) widgets.innerHTML=this.billingWidgets();
      }
    },error=>{if(revision===this.revision && tenantID===this.tenantID)this.accessFailure=profileFailureMessage(error);});
    if (!signal.aborted && refreshedConnection && this.connection === refreshedConnection) {
      await this.saveStorageChange(refreshedConnection);
    }
  }
  /** Providers that accept prepaid balance, and providers the tenant uses prepaid balance for after their offerings are disabled. */
  get prepaidProviders() {
    return (this.profile?.providers||[]).filter(provider=>provider.prepaid_offerings.length>0||this.assignments.some(assignment=>assignment.provider===provider.id&&assignment.kind==='prepaid_access'));
  }
  renderHostedAccess() {
    const section=this.querySelector('[data-hosted-access]');if(!section)return;
    const disabled=this.busy?'disabled':'';
    const providers=this.prepaidProviders;
    const view=prepaidAccessView(Boolean(this.billingAccount),providers.length,this.accessFailure);
    section.setAttribute('data-view',view);
    if(view===PREPAID_ACCESS_VIEWS.STATUS) {
      section.innerHTML=`<p class="billing-note">${escapeHTML(COPY.prepaidProvidersUnavailable)}</p>`;
      return;
    }
    section.innerHTML=`<header class="billing-card-header"><h3>Prepaid provider access</h3>${this.billingAccount ? '<span class="billing-pill" data-tone="muted">USD prepaid account</span>' : `<button class="cw-primary" data-action="create-billing" ${disabled}>Set up prepaid balance</button>`}</header>
      <p class="billing-hint">Pay for each provider with your own API key or with your prepaid balance. Prepaid balance needs no provider API key.</p>
      ${this.accessFailure?`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(this.accessFailure)}</p>`:''}
      ${providers.map(provider=>{
        const assignment=this.assignments.find(assignment=>assignment.provider===provider.id);
        const assigned=assignment?.kind==='prepaid_access';
        const action=assigned?`<button class="cw-trailing" data-detach-prepaid="${escapeHTML(provider.id)}" ${disabled}>Stop using prepaid balance</button>`:
          !assignment&&this.billingAccount?`<button class="cw-trailing" data-use-prepaid="${escapeHTML(provider.id)}" ${disabled}>Use prepaid balance</button>`:'';
        return `<article class="cw-node" data-prepaid-provider="${escapeHTML(provider.id)}">
          <header class="action-row">
            <div class="cw-facts"><strong>${escapeHTML(provider.label)}</strong>${assigned?'<span>Uses prepaid balance</span>':''}</div>
            ${action}
          </header>
          <ul class="cw-facts cw-inline-list">${provider.prepaid_offerings.map(offering=>`<li><code>${escapeHTML(offering.model === undefined ? 'Provider services' : offering.model)}</code> · ${escapeHTML(offering.operations.join(', '))}</li>`).join('')}</ul>
          ${assignment&&!assigned?'<p>This tenant uses your own API key for this provider. Detach that connection to use prepaid balance.</p>':''}
          ${!assignment&&!this.billingAccount?'<p>Set up a prepaid balance to use this provider.</p>':''}
          ${assigned?this.prepaidDefaultForms(provider):''}</article>`;
      }).join('')}`;
  }
  /** @param {import('../types.d.js').ProviderProfile} provider */
  prepaidDefaultForms(provider) {
    const defaults=this.profile?.tenant.defaults;
    if (!defaults) return '';
    const selections=[
      {domain:CAPABILITY_DOMAINS.TEXT,operation:'text',models:provider.text_models.map(model=>model.id),savedProvider:defaults.provider,savedModel:defaults.model},
      {domain:CAPABILITY_DOMAINS.TRANSCRIPTION,operation:'dictation',models:provider.transcription_models,savedProvider:defaults.transcription_provider,savedModel:defaults.transcription_model},
      {domain:CAPABILITY_DOMAINS.SPEECH,operation:'speech_generation',models:provider.speech_models,savedProvider:defaults.speech_provider,savedModel:defaults.speech_model},
    ];
    return selections.map(selection=>{
      const models=selection.models.filter(model=>provider.prepaid_offerings.some(offering=>offering.model===model&&offering.operations.includes(selection.operation)));
      if(!models.length)return '';
      const saved=selection.savedProvider===provider.id&&models.includes(selection.savedModel)?selection.savedModel:'';
      return `<form data-prepaid-default="${escapeHTML(provider.id)}">
        <label class="cw-muted" for="prepaid-default-${escapeHTML(provider.id)}-${selection.domain}">Prepaid ${selection.domain} model</label>
        <div class="action-row">
          <select id="prepaid-default-${escapeHTML(provider.id)}-${selection.domain}" name="model"><option value="">Choose a model</option>${models.map(model=>`<option value="${escapeHTML(model)}" ${model===saved?'selected':''}>${escapeHTML(model)}</option>`).join('')}</select>
          <button type="button" data-save-prepaid-default="${selection.domain}" ${this.busy?'disabled':''}>Use as prepaid ${selection.domain} default</button>
        </div>
        ${saved?`<p>Current ${selection.domain} default: ${escapeHTML(saved)}</p>`:''}
      </form>`;
    }).join('');
  }
  modelDetails() {
    const offering = this.tenantOfferings.find(o => o.model === this.modelID);
    if (!offering) return '';
    const offeringDetails=renderTaskDetails(offering)+(this.capability===CAPABILITY_DOMAINS.TEXT?'':`<section data-media-details><h4>${escapeHTML(this.modelID)}</h4><p>Available through this tenant’s API key.</p><ul>${(offering?.capabilities||[]).map(capability=>`<li>${escapeHTML(PROVIDER_CAPABILITY_LABELS[/** @type {keyof typeof PROVIDER_CAPABILITY_LABELS} */(capability)]||capability)}</li>`).join('')}</ul></section>`);
    if(!this.canSaveDefault) return offeringDetails;
    const model=this.provider?.text_models.find(m=>m.id===this.modelID);
    const efforts=this.capability==='text'?(model?.reasoning_effort?.efforts||[]):[];
    const defaults=this.profile?.tenant.defaults;
    return `${offeringDetails}<form data-default-form><header class="action-row"><div><h4>${escapeHTML(this.modelID)}</h4><p class="cw-muted" data-default-status>${escapeHTML(this.defaultStatus)}</p></div><button class="cw-primary" data-action="save-default" type="button" ${this.busy?'disabled':''}>Use as default</button></header>
    ${efforts.length?`<label class="cw-inline-field">Reasoning effort<select aria-label="Reasoning effort" name="reasoning_effort"><option value="">Provider default</option>${efforts.map(e=>`<option ${e===defaults?.reasoning_effort?'selected':''}>${escapeHTML(e)}</option>`).join('')}</select></label>`:''}
    ${this.capability==='text'?`<details class="cw-prompt" data-prompt-scope="tenant" data-prompt-context="${escapeHTML(this.promptContext)}"><summary>Tenant system prompt</summary><label><span class="visually-hidden">Tenant system prompt</span><textarea name="system_prompt">${escapeHTML(defaults?.system_prompt||'')}</textarea></label></details>`:''}
</form>`;
  }
  /** @param {MouseEvent} event */
  handleClick(event) {
    if (!(event.target instanceof Element)) return;
    if (this.busy) {
      if (this.refreshing && event.target.closest('button, [data-connection-node]')) this.heldClick = event;
      return;
    }
    const connectButton = event.target.closest('button[data-connect]');
    if (connectButton instanceof HTMLElement && connectButton.dataset.connect) {
      const id = connectButton.dataset.connect;
      void this.run(async () => {
        const c = this.connections.find(c => c.id === id);
        if (!c) return;
        const defaultsNotice = await this.assignProvider(() => backend.assignConnection(this.tenantID, c.provider, c.id, this.controller.signal));
        this.message = `Connected ${this.tenantName} to ${c.name}. ${defaultsNotice || 'Choose a model.'}`;
        this.connectionID = id;
        this.modelID = '';
        await this.reload();
        this.adaptCapabilityForConnection();
      });
      return;
    }
    const connectionNode = event.target.closest('[data-connection-node]');
    if (connectionNode instanceof HTMLElement && connectionNode.dataset.connectionNode) {
      this.connectionID = connectionNode.dataset.connectionNode;
      this.modelID = '';
      this.adaptCapabilityForConnection();
      this.render();
      return;
    }
    const button = event.target.closest('button');
    if (!button) return;
    if(button.dataset.savePrepaidDefault) {
      const form=button.closest('form[data-prepaid-default]');
      if(form instanceof HTMLFormElement) {
        const provider=this.prepaidProviders.find(provider=>provider.id===form.dataset.prepaidDefault);
        const model=String(new FormData(form).get('model')||'');
        if(provider&&model)void this.run(()=>this.saveRoutingDefault(provider.id,model,/** @type {import('../types.d.js').CapabilityDomain} */(button.dataset.savePrepaidDefault),form));
      }
      return;
    }
    const prepaidID=button.dataset.usePrepaid || button.dataset.detachPrepaid;
    if(prepaidID) {
      const provider=this.prepaidProviders.find(provider=>provider.id===prepaidID);
      if(!provider)return;
      if(button.dataset.usePrepaid) void this.run(async()=>{const defaultsNotice=await this.assignProvider(()=>backend.assignPrepaidAccess(this.tenantID,provider.id,this.controller.signal));this.message=`${provider.label} uses your prepaid balance.${defaultsNotice?` ${defaultsNotice}`:''}`;await this.reload();});
      else this.confirm('Stop using prepaid balance',`Stop using prepaid balance for ${provider.label} in ${this.tenantName}? Saved defaults for this provider will be cleared.`,async()=>{await backend.detachConnection(this.tenantID,provider.id,true,this.controller.signal);this.message=`${provider.label} no longer uses your prepaid balance.`;await this.reload();});
      return;
    }
    if (button.dataset.tenant) { void this.run(() => this.selectTenant(button.dataset.tenant || '')); return; }
    if (button.dataset.model && this.listedModelIDs.includes(button.dataset.model)) {
      this.modelID = button.dataset.model;
      this.render();
      return;
    }
    const taskID = button.dataset.task;
    if (taskID && this.availableTasks.some(value=>value.id===taskID)) {
      const selectedTasks = toggleSelectedTask(this.taskIDs, taskID, this.availableTasks);
      if (selectedTasks === this.taskIDs) return;
      this.taskIDs = selectedTasks;
      this.modelID = '';
      this.render();
      const taskButton = this.querySelector(`[data-task="${CSS.escape(taskID)}"]`);
      if (taskButton instanceof HTMLElement) taskButton.focus();
      return;
    }
    switch (button.dataset.action) {
      case 'create-billing':void this.run(async()=>{await backend.createBillingAccount(this.billingCreationKey,this.controller.signal);await this.reload();this.message='Prepaid balance is ready.';});break;
      case 'copy-mcp':void this.run(async()=>{const runtime=await backend.loadFrontendRuntimeConfig();await navigator.clipboard.writeText(new URL(MCP_PATH,runtime.proxyOrigin).href);this.message='MCP URL copied.';});break;
      case 'tenant-details':this.connectionID='';this.modelID='';this.render();break;
      case 'create-tenant':this.tenantForm(false);break;
      case 'rename-tenant':this.tenantForm(true);break;
      case 'create-connection':this.connectionForm(false);break;
      case 'edit-connection':this.connectionForm(true);break;
      case 'detach':this.confirmDetach();break;
      case 'delete-connection':this.confirm('Delete connection',`Delete ${this.connection?.name}?`,async()=>{await backend.deleteConnection(this.connectionID,this.controller.signal);this.connectionID='';await this.reload();});break;
      case 'delete-tenant':this.confirm('Delete tenant',`Delete ${this.tenantName} and its usage history? Shared connections remain available.`,async()=>{await backend.deleteTenant(this.tenantID,this.controller.signal);this.tenantID='';await this.reload();await this.selectTenant(this.defaultTenantID());});break;
      case 'save-default':void this.run(()=>this.saveDefault());break;
      case 'save-provider-profile':void this.run(()=>this.saveProviderPrompt());break;
      case 'tenant-access':this.accessDialog();break;
      case 'close-dialog':this.closeDialog();break;
      case 'copy-secret':void navigator.clipboard.writeText(this.secret).then(()=>{this.message='API key copied.';this.updateNotice();}).catch(()=>{this.failure='Unable to copy the key.';this.updateNotice();});break;
      case 'copy-example':void navigator.clipboard.writeText(this.requestExample).then(()=>{this.message='Request example copied.';this.updateNotice();}).catch(()=>{this.failure='Unable to copy the example.';this.updateNotice();});break;
      case 'rotate-secret':if(this.profile?.tenant.has_secret)this.confirm('Replace API key','Existing clients must use the new key after replacement.',()=>this.rotateSecret());else void this.run(()=>this.rotateSecret());break;
    }
  }
  /** @param {Event} event */
  handleStorageChange(event) {
    const input = event.target;
    const connection = this.connection;
    if (!(input instanceof HTMLInputElement) || input.disabled || !input.hasAttribute('data-store-responses') || !connection?.response_storage) return;
    this.storageDrafts.set(connection.id, input.checked);
    this.updateStorageControl();
    if (!this.busy) void this.saveStorageChange(connection);
  }
  updateStorageControl() {
    const connection = this.connection;
    if (!connection?.response_storage) return;
    const {default: defaultStorage, override} = connection.response_storage;
    const draft = this.storageDrafts.get(connection.id);
    const checkbox = this.querySelector('[data-store-responses]');
    if (checkbox instanceof HTMLInputElement) checkbox.checked = draft ?? override ?? defaultStorage;
    const pending = this.querySelector('[data-storage-pending]');
    if (pending instanceof HTMLElement) pending.hidden = draft === undefined;
    const failure = this.querySelector('[data-storage-refresh-failure]');
    if (failure instanceof HTMLElement) {
      failure.textContent = this.storageRefreshFailure?.id === connection.id ? this.storageRefreshFailure.message : '';
      failure.hidden = !failure.textContent;
    }
  }
  /** @param {import('../types.d.js').AccountConnection} connection */
  rememberConnection(connection) {
    this.connections = this.connections.map(value => value.id === connection.id ? connection : value);
  }
  /** @param {import('../types.d.js').AccountConnection} connection */
  async saveStorageChange(connection) {
    const checked = this.storageDrafts.get(connection.id);
    if (checked === undefined) return;
    const signal = this.controller.signal;
    const checkbox = this.querySelector('[data-store-responses]');
    const restoreFocus = document.activeElement === checkbox;
    /** @param {import('../types.d.js').AccountConnection} current */
    const save = async current => {
      const storage = current.response_storage;
      if (!storage) throw new Error(COPY.appIntegrityError);
      const override = checked === storage.default ? null : checked;
      return override === storage.override ? current : backend.saveConnectionStorage(current, override, signal);
    };
    await this.run(async () => {
      let updated;
      try { updated = await save(connection); }
      catch (error) {
        if (!(error instanceof backend.BackendClientError) || error.status !== 409) throw error;
        const current = await backend.fetchConnection(connection.id, signal);
        if (signal.aborted) return;
        this.rememberConnection(current);
        updated = await save(current);
      }
      if (signal.aborted) return;
      this.rememberConnection(updated);
      if (this.storageDrafts.get(connection.id) === checked) this.storageDrafts.delete(connection.id);
      this.storageRefreshFailure = null;
      this.message = 'OpenAI response storage saved.';
    }, () => this.updateStorageControl());
    if (restoreFocus && this.connectionID === connection.id && document.activeElement === document.body && checkbox instanceof HTMLInputElement) {
      checkbox.focus();
    }
  }
  /** Read the newest tenant profile, so that a save replaces only the values that the user changed. */
  async refreshProfile() {
    this.profile=await backend.fetchTenant(this.tenantID,this.controller.signal);
    this.updateSavedFormValues();
  }
  async saveProviderPrompt() {
    const c=this.connection;const prompt=this.querySelector('[data-provider-profile] [name="provider_prompt"]');
    if(!c || !this.attached || !(prompt instanceof HTMLTextAreaElement))return;
    await this.refreshProfile();
    const provider=this.profile?.providers.find(p=>p.id===c.provider);if(!provider)return;
    const saved=prompt.value;
    await backend.saveTenantProviderProfile(this.tenantID,c.provider,{text_model:provider.text_model,system_prompt:saved},this.controller.signal);
    await this.reload();prompt.defaultValue=saved;this.message='Provider prompt saved for this tenant.';
  }
  /**
   * Assign a provider to the selected tenant and describe the tenant defaults the assignment set.
   * @param {() => Promise<import('../types.d.js').ManagementTenantProfile>} assign
   * @returns {Promise<string>}
   */
  async assignProvider(assign) {
    const before=this.profile?.tenant.defaults;
    const assigned=await assign();
    return before?assignedDefaultsNotice(before,assigned.tenant.defaults):'';
  }
  async saveDefault() {
    if(!this.profile || !this.connection || !this.attached || !this.canSaveDefault)return;
    const form=this.querySelector('[data-default-form]');if(!(form instanceof HTMLFormElement))return;
    await this.saveRoutingDefault(this.connection.provider,this.modelID,/** @type {import('../types.d.js').CapabilityDomain} */(this.capability),form);
    this.modelID='';
  }
  /** @param {string} provider @param {string} model @param {import('../types.d.js').CapabilityDomain} domain @param {HTMLFormElement} form */
  async saveRoutingDefault(provider,model,domain,form) {
    await this.refreshProfile();
    if(!this.profile)return;
    const values=new FormData(form);
    const defaults={...this.profile.tenant.defaults};
    if(domain===CAPABILITY_DOMAINS.TEXT) {
      const efforts=this.profile.providers.find(candidate=>candidate.id===provider)?.text_models.find(candidate=>candidate.id===model)?.reasoning_effort?.efforts||[];
      defaults.provider=provider;defaults.model=model;
      if(values.has('reasoning_effort'))defaults.reasoning_effort=String(values.get('reasoning_effort'));
      else if(!efforts.includes(defaults.reasoning_effort))defaults.reasoning_effort='';
      if(values.has('system_prompt'))defaults.system_prompt=String(values.get('system_prompt'));
    } else if(domain===CAPABILITY_DOMAINS.TRANSCRIPTION) {defaults.transcription_provider=provider;defaults.transcription_model=model;}
    else if(domain===CAPABILITY_DOMAINS.SPEECH) {defaults.speech_provider=provider;defaults.speech_model=model;}
    else throw new Error(COPY.appIntegrityError);
    await backend.updateDefaults(this.tenantID,defaults,this.controller.signal);await this.reload();this.message='Default saved.';
  }
  /** @param {string} title @param {string} body @param {(form: HTMLFormElement)=>Promise<void>} [submit] */
  dialog(title,body,submit) {
    const previousDialog=this.querySelector('dialog');
    if(!previousDialog)this.returnFocus=document.activeElement instanceof HTMLElement?document.activeElement:null;
    previousDialog?.remove();
    const dialog=document.createElement('dialog');dialog.className='cw-dialog';
    dialog.setAttribute('aria-label',title);
    dialog.innerHTML=`<form><header class="cw-row"><h3>${escapeHTML(title)}</h3><button type="button" data-action="close-dialog" aria-label="Close dialog" class="icon-only"><svg class="utility-icon close-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true" focusable="false"><path d="M6 6l12 12"></path><path d="M18 6L6 18"></path></svg></button></header>${body}<p data-notice role="status" aria-live="polite"></p></form>`;
    this.append(dialog);dialog.showModal();
    dialog.addEventListener('cancel',e=>{e.preventDefault();if(!this.busy)this.closeDialog();});
    const form=dialog.querySelector('form');
    if(submit && form)form.addEventListener('submit',e=>{e.preventDefault();void this.run(async()=>{await submit(form);if(dialog.isConnected)this.closeDialog();});});
  }
  closeDialog() {
    this.querySelector('dialog')?.remove();this.secret='';this.requestExample='';
    if(this.busy)return;
    this.render();this.restoreDialogFocus();
  }
  restoreDialogFocus() {
    if(!this.returnFocus)return;
    const action=this.returnFocus.dataset.action;
    const currentButton=Array.from(this.querySelectorAll('button')).find(button=>action && button.dataset.action===action);
    if(currentButton)currentButton.focus();
    else if(this.returnFocus?.isConnected)this.returnFocus.focus();
    else this.querySelector('button')?.focus();
    this.returnFocus=null;
  }
  /** @param {string} title @param {string} message @param {()=>Promise<void>} action */
  confirm(title,message,action) {this.dialog(title,`<div class="action-row"><p>${escapeHTML(message)}</p><button type="submit" class="cw-primary">Confirm</button></div>`,action);}
  confirmDetach() {
    const c=this.connection;if(!c)return;
    const d=this.profile?.tenant.defaults;const affected=d?.provider===c.provider || d?.transcription_provider===c.provider || d?.speech_provider===c.provider;
    this.confirm('Detach connection',`Detach ${c.name} from ${this.tenantName}? ${affected?'Its saved default routes will be cleared. ':''}Other tenants keep their assignments.`,async()=>{await backend.detachConnection(this.tenantID,c.provider,affected,this.controller.signal);this.connectionID='';this.modelID='';this.message='Connection detached.';await this.reload();});
  }
  /** @param {boolean} rename */
  tenantForm(rename) {
    const name=`<label>Tenant name<input name="name" required maxlength="80" value="${rename?escapeHTML(this.tenantName):''}" autofocus></label>`;
    const submit=`<button class="cw-primary" type="submit">${rename?'Save name':'Create tenant'}</button>`;
    this.dialog(rename?'Rename tenant':'Create tenant',rename?`<div class="action-row">${name}${submit}</div>`:`${name}<div class="action-row"><label>Next step<select aria-label="Next step" name="next"><option value="existing">Use an existing connection</option><option value="new">Create a new connection</option><option value="later">Configure later</option></select></label>${submit}</div>`,async form=>{
      const data=new FormData(form);const name=String(data.get('name'));
      const profile=rename?await backend.renameTenant(this.tenantID,name,this.controller.signal):await backend.createTenant(name,this.controller.signal);
      this.tenantID=profile.tenant.id;await this.reload();this.connectionID='';this.modelID='';this.message=data.get('next')==='later'?'Tenant created. You can connect providers later.':'Tenant ready. Use Connect on an existing connection.';
      if(data.get('next')==='new') {setTimeout(()=>this.connectionForm(false),0);}
    });
  }
  /** @param {boolean} edit */
  connectionForm(edit) {
    const idempotencyKey=edit?undefined:crypto.randomUUID();
    const c=edit?this.connection:null;let provider=this.providers.find(p=>p.id===c?.provider)||this.providers[0];if(!provider)return;
    const body=`<label>Connection name<input name="name" required maxlength="80" value="${escapeHTML(c?.name||'')}" autofocus></label><label>Provider<select aria-label="Provider" name="provider" ${edit?'disabled':''}>${this.providers.map(p=>`<option value="${escapeHTML(p.id)}" ${p.id===provider.id?'selected':''}>${escapeHTML(p.api_service_label)}</option>`).join('')}</select></label><div data-credential-fields></div><div class="action-row">${c?`<p>Changes affect: ${c.tenant_ids.map(id=>escapeHTML(this.tenants.find(t=>t.id===id)?.name||id)).join(', ')||'No tenants'}</p>`:this.tenantID?`<label class="cw-row"><input type="checkbox" name="attach" checked>Connect to ${escapeHTML(this.tenantName)}</label>`:'<p class="cw-muted">Connect it to tenants after creation.</p>'}<button class="cw-primary" type="submit">${edit?'Save connection':'Create connection'}</button></div>`;
    this.dialog(edit?'Edit connection':'Create connection',body,async form=>{
      const data=new FormData(form);
      /** @type {Record<string,string>} */
      const fields={};for(const field of provider.fields)fields[field.id]=String(data.get('field-'+field.id)||'');
      const result=await backend.saveConnection(c?.id||'',{name:String(data.get('name')),provider:provider.id,fields,version:c?.version||0},this.controller.signal,idempotencyKey);
      this.connectionID=result.id;
      this.connections=[...this.connections.filter(connection=>connection.id!==result.id),result];
      this.closeDialog();
      const attach=!edit && data.get('attach')==='on';
      this.message=edit?'Connection saved.':'Connection created. Use Connect to attach it to this tenant.';
      if(attach){
        const defaultsNotice=await this.assignProvider(()=>backend.assignConnection(this.tenantID,result.provider,result.id,this.controller.signal));
        this.message=`Connection created and connected to ${this.tenantName}.${defaultsNotice?` ${defaultsNotice}`:''}`;
      }
      await this.reload();this.adaptCapabilityForConnection();
    });
    const renderFields=()=>{
      const host=this.querySelector('[data-credential-fields]');if(!host)return;
      host.innerHTML=`<p><a href="${escapeHTML(provider.key_acquisition_url)}" target="_blank" rel="noopener noreferrer">Get ${escapeHTML(provider.label)} credentials ↗</a></p>${provider.fields.map(field=>{const saved=c?.fields.find(f=>f.id===field.id);if(field.type==='boolean')return `<label>${escapeHTML(field.label)}<select aria-label="${escapeHTML(field.label)}" name="field-${escapeHTML(field.id)}" required><option value="">Choose TLS setting</option><option value="true" ${(saved?.value||field.default)==='true'?'selected':''}>TLS enabled</option><option value="false" ${(saved?.value||field.default)==='false'?'selected':''}>TLS disabled</option></select></label>`;return `<label>${escapeHTML(field.label)}<input name="field-${escapeHTML(field.id)}" type="${field.secret?'password':field.type==='url'?'url':'text'}" autocomplete="off" ${field.required && !(edit&&field.secret&&saved?.configured)?'required':''} value="${field.secret?'':escapeHTML(saved?.value||field.default)}" placeholder="${escapeHTML(saved?.masked_value||(field.secret?'Enter credential':''))}"></label>`;}).join('')}${edit?'<p class="cw-muted">Leave a saved credential blank to retain it.</p>':''}`;
    };
    renderFields();this.querySelector('select[name="provider"]')?.addEventListener('change',event=>{if(event.target instanceof HTMLSelectElement){const value=event.target.value;const next=this.providers.find(p=>p.id===value);if(next){provider=next;renderFields();}}});
  }
  accessDialog() {
    this.dialog(`${this.tenantName} API access`,`<div class="action-row"><p>${this.profile?.tenant.has_secret?'This tenant has an API key. Replace it to get a new key.':'Create an API key for requests through this tenant.'}</p><button type="button" data-action="rotate-secret">${this.profile?.tenant.has_secret?'Replace API key':'Create API key'}</button></div><p>Usage is recorded for ${escapeHTML(this.tenantName)} regardless of shared provider connections.</p>`);
  }
  async rotateSecret() {
    const response=await backend.generateSecret(this.tenantID,this.controller.signal);this.secret=response.secret;await this.reload();
    const config=await backend.loadFrontendRuntimeConfig();
    const profile=this.profile;
    const defaults=profile?.tenant.defaults;
    if(profile && defaults?.provider && defaults.model) {
      const url=new URL(profile.proxy.v2_path,config.proxyOrigin);
      url.searchParams.set('provider',defaults.provider);
      const body=JSON.stringify({model:defaults.model,messages:[{role:'user',content:'Hello'}]});
      const hosted=this.assignments.some(assignment=>assignment.provider===defaults.provider&&assignment.kind==='prepaid_access');
      this.requestExample=`curl '${url}' -H "Authorization: Bearer $${API_KEY_ENVIRONMENT_VARIABLE}" -H 'Content-Type: application/json'${hosted?" -H 'Idempotency-Key: <unique-request-id>'":''} -d '${body}'`;
    } else this.requestExample='';
    this.dialog('Save your tenant API key',`<p>This key is shown once. Copy it before closing and store it as <code>${API_KEY_ENVIRONMENT_VARIABLE}</code>.</p><div class="action-row"><input readonly aria-label="Tenant API key"><button type="button" data-action="copy-secret">Copy API key</button></div>${this.requestExample?`<div class="action-row"><p class="cw-muted">Request example</p><button type="button" data-action="copy-example">Copy request example</button></div><pre>${escapeHTML(this.requestExample)}</pre>`:'<p>Choose a text default to get a request example for this tenant.</p>'}<p>Next steps: <a href="${DEVELOPERS_PATH}">Developers guide</a> · <a href="${API_REFERENCE_PATH}">API reference</a></p>`);
    const keyInput=this.querySelector('input[aria-label="Tenant API key"]');
    if(keyInput instanceof HTMLInputElement)keyInput.value=this.secret;
  }
}

customElements.define('connection-dashboard', ConnectionDashboard);

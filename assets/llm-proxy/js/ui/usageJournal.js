// @ts-check
import {startAutomaticUpdates, updateManagementData, reloadVisibleCollection} from '../core/automaticUpdates.js?v=20261208f132';
import * as backend from '../core/backendClient.js?v=20261208f132';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261208f132';
import {formatExactUSD} from '../core/exactMoney.js?v=20261208f132';
import {formatUTCTimestamp} from '../core/timestamps.js?v=20261208f132';

/** @param {unknown} value */
function escapeHTML(value) { return String(value).replace(/[&<>"']/g, character=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[character] || character)); }
/** @param {string} value */
function label(value) { return value.replaceAll('_',' '); }
/** @param {string} value */
function title(value) { const text=label(value); return text.charAt(0).toUpperCase()+text.slice(1); }
/** @param {import('../types.d.js').ExactMoney} value */
function money(value) { return `<span title="Exact: ${escapeHTML(value.numerator)}/${escapeHTML(value.denominator)} USD">${escapeHTML(formatExactUSD(value))}</span>`; }
/** @param {string} value */
function timestamp(value) { return `<time datetime="${escapeHTML(value)}">${escapeHTML(formatUTCTimestamp(value))}</time>`; }

export class UsageJournal extends HTMLElement {
  accountID='';
  controller=new AbortController();
  busy=false;
  loaded=false;
  failure='';
  /** @type {import('../types.d.js').JournalRequestPage} */ page={requests:[],next_cursor:''};
  /** @type {import('../types.d.js').JournalEvidence|null} */ evidence=null;
  /** @type {import('../types.d.js').CustomerChargePage|null} */ charges=null;
  chargesRequested=false;
  /** @type {Map<string,string>} */ tenantNames=new Map();

  /** @param {import('../types.d.js').ManagementTenantSummary[]} tenants */
  set tenants(tenants) {
    this.tenantNames=new Map(tenants.map(tenant=>[tenant.id,tenant.name]));
    if (this.isConnected) this.render();
  }

  connectedCallback() {
    this.accountID=this.getAttribute('billing-account-id') || '';
    this.controller=new AbortController();
    this.addEventListener('click',event=>{
      if (!(event.target instanceof Element)) return;
      const button=event.target.closest('button');
      if (!button || this.busy) return;
      const requestID=button.dataset.journalRequest;
      if (requestID) { void this.run(()=>this.selectRequest(requestID)); return; }
      switch(button.dataset.journalAction) {
        case 'requests':void this.run(()=>this.loadRequests(this.page.next_cursor));break;
        case 'attempts':void this.run(()=>this.loadMoreAttempts());break;
        case 'observations':void this.run(()=>this.loadMoreObservations());break;
        case 'cases':void this.run(()=>this.loadMoreCases());break;
        case 'charges':void this.run(()=>this.loadCharges());break;
        case 'more-charges':void this.run(()=>this.loadCharges(this.charges?.next_cursor));break;
      }
    },{signal:this.controller.signal});
    this.render();
    startAutomaticUpdates(this,this.controller.signal,()=>this.updateLiveData());
    void this.updateLiveData();
  }
  disconnectedCallback() { this.controller.abort(); this.page={requests:[],next_cursor:''}; this.evidence=null; this.charges=null; this.chargesRequested=false; }
  /** @param {()=>Promise<void>} action */
  async run(action) {
    const focus=document.activeElement instanceof HTMLButtonElement ? document.activeElement : null;
    const selector=focus?.dataset.journalRequest ? `[data-journal-request="${CSS.escape(focus.dataset.journalRequest)}"]` : focus?.dataset.journalAction ? `[data-journal-action="${CSS.escape(focus.dataset.journalAction)}"]` : '';
    this.busy=true; this.failure=''; this.render();
    try { await action(); }
    catch(error) { if (!this.controller.signal.aborted) this.failure=profileFailureMessage(error); }
    finally {
      if (this.isConnected) {
        this.busy=false; this.render();
        const replacement=selector ? this.querySelector(selector) : null;
        if (replacement instanceof HTMLButtonElement) replacement.focus();
      }
    }
  }
  async updateLiveData() {
    await updateManagementData(this,async()=>{
      const page=await reloadVisibleCollection(async cursor=>{const value=await backend.fetchJournalRequests(this.accountID,cursor,this.controller.signal);return {items:value.requests,next_cursor:value.next_cursor};},this.page.requests.length);
      let evidence=this.evidence;
      if (evidence) {
        const id=evidence.request.id;
        const [request,summary,attempts,observations,cases]=await Promise.all([
          backend.fetchJournalRequest(this.accountID,id,this.controller.signal),backend.fetchRequestChargeSummary(this.accountID,id,this.controller.signal),
          reloadVisibleCollection(async cursor=>{const value=await backend.fetchJournalAttempts(this.accountID,id,cursor,this.controller.signal);return {items:value.attempts,next_cursor:value.next_cursor};},evidence.attempts.attempts.length),
          reloadVisibleCollection(async cursor=>{const value=await backend.fetchJournalObservations(this.accountID,id,cursor,this.controller.signal);return {items:value.observations,next_cursor:value.next_cursor};},evidence.observations.observations.length),
          reloadVisibleCollection(async cursor=>{const value=await backend.fetchJournalCases(this.accountID,id,cursor,this.controller.signal);return {items:value.cases,next_cursor:value.next_cursor};},evidence.cases.cases.length),
        ]);
        evidence={request,summary,attempts:{attempts:attempts.items,next_cursor:attempts.next_cursor},observations:{observations:observations.items,next_cursor:observations.next_cursor},cases:{cases:cases.items,next_cursor:cases.next_cursor}};
      }
      let charges=this.charges;
      if(this.chargesRequested) {
        const values=await reloadVisibleCollection(async cursor=>{const value=await backend.fetchCustomerCharges(this.accountID,cursor,this.controller.signal);return {items:value.charges,next_cursor:value.next_cursor};},charges?.charges.length || 0);
        charges={charges:values.items,next_cursor:values.next_cursor};
      }
      this.page={requests:page.items,next_cursor:page.next_cursor};this.evidence=evidence;this.charges=charges;this.failure='';this.loaded=true;
    },()=>this.render(),error=>{this.page={requests:[],next_cursor:''};this.evidence=null;this.charges=null;this.loaded=true;this.failure=profileFailureMessage(error);});
  }
  /** @param {string} [cursor] */
  async loadRequests(cursor='') {
    if (!cursor) {this.evidence=null;this.page={requests:[],next_cursor:''};}
    const page=await backend.fetchJournalRequests(this.accountID,cursor,this.controller.signal);
    this.page={requests:[...this.page.requests,...page.requests],next_cursor:page.next_cursor};
  }
  /** @param {string} requestID */
  async selectRequest(requestID) {
    this.evidence=null;
    const [request,attempts,observations,cases,summary]=await Promise.all([
      backend.fetchJournalRequest(this.accountID,requestID,this.controller.signal),
      backend.fetchJournalAttempts(this.accountID,requestID,'',this.controller.signal),
      backend.fetchJournalObservations(this.accountID,requestID,'',this.controller.signal),
      backend.fetchJournalCases(this.accountID,requestID,'',this.controller.signal),
      backend.fetchRequestChargeSummary(this.accountID,requestID,this.controller.signal),
    ]);
    this.evidence={request,attempts,observations,cases,summary};
    this.page.requests=this.page.requests.map(value=>value.id===request.id?request:value);
  }
  async loadMoreAttempts() {
    if (!this.evidence) return;
    const page=await backend.fetchJournalAttempts(this.accountID,this.evidence.request.id,this.evidence.attempts.next_cursor,this.controller.signal);
    this.evidence.attempts={attempts:[...this.evidence.attempts.attempts,...page.attempts],next_cursor:page.next_cursor};
  }
  async loadMoreObservations() {
    if (!this.evidence) return;
    const page=await backend.fetchJournalObservations(this.accountID,this.evidence.request.id,this.evidence.observations.next_cursor,this.controller.signal);
    this.evidence.observations={observations:[...this.evidence.observations.observations,...page.observations],next_cursor:page.next_cursor};
  }
  async loadMoreCases() {
    if (!this.evidence) return;
    const page=await backend.fetchJournalCases(this.accountID,this.evidence.request.id,this.evidence.cases.next_cursor,this.controller.signal);
    this.evidence.cases={cases:[...this.evidence.cases.cases,...page.cases],next_cursor:page.next_cursor};
  }
  /** @param {string} [cursor] */
  async loadCharges(cursor='') {
    this.chargesRequested=true;
    if (!cursor) this.charges=null;
    const page=await backend.fetchCustomerCharges(this.accountID,cursor,this.controller.signal);
    this.charges={charges:[...(this.charges?.charges || []),...page.charges],next_cursor:page.next_cursor};
  }
  /** @param {string} kind @param {string} cursor @param {number} shown */
  moreButton(kind,cursor,shown) { return cursor?`<div class="action-row"><span class="billing-hint">Showing ${shown}</span><button data-journal-action="${kind}" ${this.busy?'disabled':''}>Load more ${kind}</button></div>`:''; }
  render() {
    this.innerHTML=`<section class="usage-journal billing-card" aria-label="Usage journal" aria-busy="${this.busy}">
      <header class="billing-card-header"><h3>Usage journal</h3>
        ${!this.chargesRequested?`<button data-journal-action="charges" ${this.busy?'disabled':''}>Load charges</button>`:''}
      </header>
      ${this.failure?`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(this.failure)}</p>`:''}
      ${this.busy?'<p class="billing-status" role="status">Loading journal…</p>':''}
      ${this.loaded && !this.busy && !this.failure && !this.page.requests.length?'<p class="billing-hint">No prepaid requests yet.</p>':''}
      <ul class="journal-list billing-records">${this.page.requests.map(request=>`<li class="billing-record">
        <div class="billing-record-main">
          <p class="billing-record-title"><strong>${escapeHTML(request.provider)} · ${escapeHTML(request.model || 'Provider service')}</strong></p>
          <p class="billing-record-meta"><span>${escapeHTML(label(request.operation))} · ${escapeHTML(title(request.state))} · Usage ${escapeHTML(request.usage_state)}</span><span>Tenant: ${escapeHTML(this.tenantNames.get(request.tenant_id) ?? 'Deleted tenant')}</span><code>${escapeHTML(request.id)}</code></p>
        </div>
        <button data-journal-request="${escapeHTML(request.id)}" ${this.busy?'disabled':''}>View request</button>
      </li>`).join('')}</ul>
      ${this.moreButton('requests',this.page.next_cursor,this.page.requests.length)}
      ${this.evidence?this.renderEvidence(this.evidence):''}
      ${this.chargesRequested?this.renderCharges():''}
    </section>`;
  }
  /** @param {import('../types.d.js').JournalEvidence} evidence */
  renderEvidence(evidence) {
    const {request,attempts,observations,cases,summary}=evidence;
    return `<section class="journal-evidence" aria-label="Request evidence">
      <header class="cw-facts"><h4>Request evidence</h4><code>${escapeHTML(request.id)}</code>
        <p>${escapeHTML(title(request.state))} · Usage ${escapeHTML(request.usage_state)}</p>${request.failure_code?`<p>${escapeHTML(label(request.failure_code))}</p>`:''}
      </header>
      <section aria-label="Request charges">
        <header class="cw-row"><h4>Request charges</h4><span>${summary.state==='rated'?'Charge complete':summary.state==='pending'?'Charge pending':'Charge unresolved'}</span></header>
        <div class="cw-facts">
          ${summary.provider_cost?`<p>Provider cost: ${money(summary.provider_cost)}</p>`:''}
          ${summary.customer_charge&&summary.customer_credits&&summary.net_customer_charge?`<p>Customer charge: ${money(summary.customer_charge)}</p><p>Credits: ${money(summary.customer_credits)}</p><p>Net charge: ${money(summary.net_customer_charge)}</p>`:'<p>The final customer charge is not available yet.</p>'}
        </div>
      </section>
      <h4>Attempts</h4>
      ${!attempts.attempts.length?'<p>No provider attempts recorded.</p>':''}
      <ul class="journal-list">${attempts.attempts.map(attempt=>`<li class="cw-facts"><strong>Attempt ${attempt.number} · ${escapeHTML(title(attempt.state))}</strong><code>${escapeHTML(attempt.id)}</code>${timestamp(attempt.created_at)}</li>`).join('')}</ul>
      ${this.moreButton('attempts',attempts.next_cursor,attempts.attempts.length)}
      <h4>Usage observations</h4>
      ${!observations.observations.length?'<p>No usage measurements recorded.</p>':''}
      <ul class="journal-list">${observations.observations.map(observation=>`<li>
        <div class="cw-facts"><strong>${escapeHTML(title(observation.completeness))} usage</strong><code>${escapeHTML(observation.id)}</code><p>Attempt: <code>${escapeHTML(observation.attempt_id)}</code></p></div>
        <dl>${observation.quantities.map(quantity=>`<dt>${escapeHTML(label(quantity.dimension))}</dt><dd>${quantity.value===undefined?`Unknown (${escapeHTML(label(quantity.unknown_reason || ''))})`:`${escapeHTML(quantity.value)} ${escapeHTML(quantity.unit)}`}${quantity.included_in?`<p class="cw-muted">Included in ${escapeHTML(label(quantity.included_in))}</p>`:''}</dd>`).join('')}</dl>
      </li>`).join('')}</ul>
      ${this.moreButton('observations',observations.next_cursor,observations.observations.length)}
      <h4>Reconciliation cases</h4>
      ${!cases.cases.length?'<p>No reconciliation cases recorded.</p>':''}
      <ul class="journal-list">${cases.cases.map(record=>`<li class="cw-facts"><strong>${escapeHTML(title(record.reason))} · ${escapeHTML(title(record.state))}</strong><code>${escapeHTML(record.id)}</code>${record.resolved_at?timestamp(record.resolved_at):''}</li>`).join('')}</ul>
      ${this.moreButton('cases',cases.next_cursor,cases.cases.length)}
    </section>`;
  }
  renderCharges() {
    return `<section aria-label="Itemized charges">
      <h4>Itemized charges</h4>
      ${this.charges&&!this.charges.charges.length?'<p>No charges yet.</p>':''}
      <ul class="journal-list">${(this.charges?.charges || []).map(charge=>`<li data-charge-id="${escapeHTML(charge.id)}">
        <div class="cw-facts">
          <strong>${charge.state==='rated'?'Charge complete':'Charge unresolved'}</strong><code>${escapeHTML(charge.id)}</code>
          <p>Request: <code>${escapeHTML(charge.request_id)}</code></p>${timestamp(charge.created_at)}
        </div>
        <div class="cw-facts">
          ${charge.rating.provider_cost?`<p>Provider cost: ${money(charge.rating.provider_cost)}</p>`:''}
          ${charge.customer_charge&&charge.net_customer_charge?`<p>Customer charge: ${money(charge.customer_charge)}</p><p>Net charge: ${money(charge.net_customer_charge)}</p>`:'<p>The final customer charge is not available yet.</p>'}
        </div>
        <ul>${charge.rating.lines.map(line=>`<li class="cw-facts"><span>${escapeHTML(label(line.dimension))}: ${escapeHTML(line.quantity)} ${escapeHTML(line.quantity_unit)}</span>
          <p>Customer rate: ${money(line.customer_rate)} (${escapeHTML(line.rate_unit)})</p><p>Customer charge: ${money(line.customer_charge)}</p></li>`).join('')}</ul>
        ${charge.rating.minimum_adjustment&&charge.rating.minimum_adjustment.numerator!=='0'?`<p>Minimum charge adjustment: ${money(charge.rating.minimum_adjustment)}</p>`:''}
        ${charge.rating.unresolved_dimensions.length?`<p>Unresolved usage: ${escapeHTML(charge.rating.unresolved_dimensions.map(label).join(', '))}</p>`:''}
        <ul>${charge.customer_adjustments.map(credit=>`<li>Credit: ${money(credit.credit)} · ${escapeHTML(credit.reason)}</li>`).join('')}</ul>
      </li>`).join('')}</ul>
      ${this.charges?.next_cursor?`<div class="action-row"><span class="billing-hint">Showing ${this.charges.charges.length}</span><button data-journal-action="more-charges" ${this.busy?'disabled':''}>Load more charges</button></div>`:''}
      </section>`;
  }
}
customElements.define('usage-journal',UsageJournal);

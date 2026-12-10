// @ts-check
import {startAutomaticUpdates, updateManagementData} from '../core/automaticUpdates.js?v=20261208f132';
import {FUNDING_CHANGED_EVENT,APP_INTEGRITY_ERROR} from '../constants.js?v=20261208f132';
import * as backend from '../core/backendClient.js?v=20261208f132';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261208f132';
import './fundingCheckout.js?v=20261208f132';

/** @param {unknown} value */
function escapeHTML(value) { return String(value).replace(/[&<>"']/g, character=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[character] || character)); }
/** @param {string} cents */
function dollars(cents) {
  const value=BigInt(cents), absolute=value<0n?-value:value;
  return `${value<0n?'-':''}$${absolute/100n}.${String(absolute%100n).padStart(2,'0')}`;
}
/** @param {string} value */
function title(value) { const text=value.replaceAll('_',' ');return text.charAt(0).toUpperCase()+text.slice(1); }

const TENANT_LIMIT_INPUT_ID='funds-tenant-limit';
const SUMMARY_SELECTOR='[data-balance-summary]',LIMIT_SELECTOR='[data-balance-limit]';

/** The account balance with its Add funds checkout and the selected tenant's spending limit. */

class PrepaidBalance extends HTMLElement {
  accountID='';
  tenantID='';
  tenantName='';
  limitDraft='';
  limitFailure='';
  /** @type {import('../types.d.js').FundsTenantLimit|null} */ tenantLimit=null;
  controller=new AbortController();
  busy=false;
  failure='';
  refreshRequested=false;
  /** @type {import('../types.d.js').FundsBalance|null} */ balance=null;

  connectedCallback() {
    this.accountID=this.getAttribute('billing-account-id') || '';
    this.tenantID=this.getAttribute('tenant-id') || '';
    this.tenantName=this.getAttribute('tenant-name') || '';
    this.controller=new AbortController();
    window.addEventListener(FUNDING_CHANGED_EVENT,event=>{
      if (!(event instanceof CustomEvent) || event.detail.accountID!==this.accountID) return;
      if (this.busy) this.refreshRequested=true;
      else void this.updateLiveData();
    },{signal:this.controller.signal});
    this.addEventListener('input',event=>{
      if (event.target instanceof HTMLInputElement && event.target.name==='tenant-limit') this.limitDraft=event.target.value;
    },{signal:this.controller.signal});
    this.addEventListener('click',event=>{
      if (!(event.target instanceof Element) || this.busy) return;
      switch(event.target.closest('button')?.dataset.fundsAction) {
        case 'save-limit':void this.run(()=>this.saveLimit(false));break;
        case 'remove-limit':void this.run(()=>this.saveLimit(true));break;
      }
    },{signal:this.controller.signal});
    // The checkout keeps its own payment state, so balance updates render around it.
    this.innerHTML=`<section class="prepaid-balance billing-card" aria-label="Prepaid balance" aria-busy="false">
      <div class="billing-card-region" data-balance-summary></div>
      <funding-checkout billing-account-id="${escapeHTML(this.accountID)}"></funding-checkout>
      <div class="billing-card-region" data-balance-limit></div>
    </section>`;
    startAutomaticUpdates(this,this.controller.signal,()=>this.updateLiveData());
    void this.run(()=>this.loadBalance());
  }
  disconnectedCallback() { this.controller.abort();this.balance=null; }
  /** @param {()=>Promise<void>} action */
  async run(action) {
    const focused=document.activeElement instanceof HTMLButtonElement ? document.activeElement.dataset.fundsAction : '';
    this.busy=true;this.failure='';this.limitFailure='';
    const pending=action();this.render();
    try { await pending; }
    catch(error) {
      if (!this.controller.signal.aborted) this.failure=error instanceof backend.BackendClientError?backend.managementFailureMessage(error):profileFailureMessage(error);
    } finally {
      if (this.isConnected) {
        this.busy=false;this.render();
        const button=focused?this.querySelector(`[data-funds-action="${CSS.escape(focused)}"]`):null;
        if (button instanceof HTMLButtonElement) button.focus();
        if (this.refreshRequested) {this.refreshRequested=false;void this.updateLiveData();}
      }
    }
  }
  async updateLiveData() {
    const updating=updateManagementData(this,async()=>{
      const [balance,limit]=await Promise.all([
        backend.fetchFundsBalance(this.accountID,this.controller.signal),
        this.tenantID?backend.fetchFundsTenantLimit(this.accountID,this.tenantID,this.controller.signal):Promise.resolve(null),
      ]);
      const saved=this.tenantLimit?.limit_cents;
      const savedDraft=saved===null || saved===undefined?'':dollars(saved).slice(1);
      const dirty=this.limitDraft!==savedDraft || Boolean(this.limitFailure);
      this.balance=balance;if(limit && !dirty)this.setTenantLimit(limit);this.failure='';
    },()=>this.render(),error=>{this.balance=null;this.failure=error instanceof backend.BackendClientError?backend.managementFailureMessage(error):profileFailureMessage(error);});
    this.renderBusyState();
    await updating;
    this.renderBusyState();
    if(this.refreshRequested && !this.controller.signal.aborted){this.refreshRequested=false;void this.updateLiveData();}
  }
  /** @param {string} selector @returns {Element} A part of the card that connectedCallback rendered. */
  cardPart(selector) {
    const element=this.querySelector(selector);
    if (!element) throw new Error(APP_INTEGRITY_ERROR);
    return element;
  }
  renderBusyState() {
    this.cardPart('.prepaid-balance').setAttribute('aria-busy',String(this.busy));
    for(const button of this.querySelectorAll(`${SUMMARY_SELECTOR} button,${LIMIT_SELECTOR} button`))if(button instanceof HTMLButtonElement)button.disabled=this.busy;
  }
  async loadBalance() {
    this.balance=null;this.tenantLimit=null;
    this.balance=await backend.fetchFundsBalance(this.accountID,this.controller.signal);
    if (this.tenantID) this.setTenantLimit(await backend.fetchFundsTenantLimit(this.accountID,this.tenantID,this.controller.signal));
  }
  /** @param {import('../types.d.js').FundsTenantLimit} value */
  setTenantLimit(value) { this.tenantLimit=value;this.limitDraft=value.limit_cents===null?'':dollars(value.limit_cents).slice(1); }
  /** @param {boolean} remove */
  async saveLimit(remove) {
    if (!this.tenantLimit) return;
    let cents=null;
    if (!remove) {
      const match=/^(0|[1-9][0-9]*)(?:\.([0-9]{1,2}))?$/.exec(this.limitDraft);
      if (!match) { this.limitFailure='Use a nonnegative USD amount with at most two decimal places.';return; }
      cents=(BigInt(match[1])*100n+BigInt((match[2]||'').padEnd(2,'0'))).toString();
      if (BigInt(cents)>9223372036854775807n) { this.limitFailure='This limit is too large.';return; }
    }
    try {
      this.setTenantLimit(await backend.saveFundsTenantLimit(this.accountID,this.tenantID,cents,this.tenantLimit.revision,this.controller.signal));
    } catch(error) {
      if (!(error instanceof backend.BackendClientError) || error.status!==409) throw error;
      this.tenantLimit=null;
      this.setTenantLimit(await backend.fetchFundsTenantLimit(this.accountID,this.tenantID,this.controller.signal));
      this.limitFailure='The limit changed in another session. Review the current value before saving again.';
    }
  }
  render() {
    const balance=this.balance,summary=this.cardPart(SUMMARY_SELECTOR),limit=this.cardPart(LIMIT_SELECTOR);
    this.cardPart('.prepaid-balance').setAttribute('aria-busy',String(this.busy));
    summary.innerHTML=`<header class="billing-card-title"><h3>Prepaid balance</h3>
        ${balance?`<span class="billing-pill" data-tone="${balance.state==='active'?'good':'danger'}">${escapeHTML(title(balance.state))}</span>`:''}
      </header>
      ${this.failure?`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(this.failure)}</p>`:''}
      ${this.busy?'<p class="billing-status" role="status">Loading funds…</p>':''}
      ${balance?this.renderBalance(balance):''}`;
    limit.innerHTML=this.tenantID?this.renderTenantLimit():'';
  }
  renderTenantLimit() {
    const value=this.tenantLimit,disabled=this.busy?'disabled':'';
    return `<section class="funds-limit" aria-label="Tenant spending limit">
      <header class="billing-section-header"><h4>Spending limit for ${escapeHTML(this.tenantName)}</h4>
        ${value?`<span class="billing-pill" data-tone="${value.remaining_cents===null?'muted':'accent'}">${value.remaining_cents===null?'No tenant limit':`Remaining allowance: ${dollars(value.remaining_cents)}`}</span>`:''}
      </header>
      <p class="billing-hint">Caps this tenant’s net usage and active reservations. It does not reset automatically, and lowering it keeps existing reservations authorized.</p>
      ${this.limitFailure?`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(this.limitFailure)}</p>`:''}
      ${value?`<div class="funds-limit-form">
        <label class="visually-hidden" for="${TENANT_LIMIT_INPUT_ID}">Limit in USD</label>
        <span class="billing-currency-input"><span aria-hidden="true">$</span><input id="${TENANT_LIMIT_INPUT_ID}" name="tenant-limit" inputmode="decimal" placeholder="No limit" value="${escapeHTML(this.limitDraft)}" ${disabled}></span>
        <button class="cw-primary" data-funds-action="save-limit" ${disabled}>Save limit</button>
        ${value.limit_cents!==null?`<button data-funds-action="remove-limit" ${disabled}>Remove limit</button>`:''}
      </div>`:''}
    </section>`;
  }
  /** @param {import('../types.d.js').FundsBalance} balance */
  renderBalance(balance) {
    /** @type {[keyof Pick<import('../types.d.js').FundsBalance,'posted_cents'|'reserved_cents'|'spent_cents'>,string][]} */
    const fields=[['reserved_cents','Reserved'],['spent_cents','Spent before credits'],['posted_cents','Posted balance']];
    return `<div class="funds-summary">
        <p class="funds-available"><strong data-funds-value="available_cents">${dollars(balance.available_cents)}</strong><span>Available</span></p>
        <dl class="funds-totals">${fields.map(([field,label])=>`<div><dt>${label}</dt><dd data-funds-value="${field}">${dollars(balance[field])}</dd></div>`).join('')}</dl>
      </div>
      ${balance.pending_cents!=='0'?`<p class="billing-hint">Reserved includes <span data-funds-value="pending_cents">${dollars(balance.pending_cents)}</span> pending reconciliation.</p>`:''}
      ${balance.state!=='active'?'<p class="billing-callout" data-tone="danger" role="alert">Prepaid usage is suspended for this account.</p>':BigInt(balance.available_cents)<=0n?'<p class="billing-callout">No funds available for prepaid usage.</p>':''}
      ${balance.unsettled_fraction.numerator!=='0'?`<p class="billing-hint">Unsettled usage: ${escapeHTML(balance.unsettled_fraction.numerator)}/${escapeHTML(balance.unsettled_fraction.denominator)} USD (less than $0.01), carried to the next settlement.</p>`:''}`;
  }
}
customElements.define('prepaid-balance',PrepaidBalance);

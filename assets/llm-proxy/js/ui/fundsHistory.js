// @ts-check
import {startAutomaticUpdates, updateManagementData, reloadVisibleCollection} from '../core/automaticUpdates.js?v=20261208f132';
import {FUNDING_CHANGED_EVENT} from '../constants.js?v=20261208f132';
import * as backend from '../core/backendClient.js?v=20261208f132';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261208f132';
import {formatUTCTimestamp} from '../core/timestamps.js?v=20261208f132';

/** @param {unknown} value */
function escapeHTML(value) { return String(value).replace(/[&<>"']/g,character=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[character] || character)); }
/** @param {string} cents */
function dollars(cents) {
  const value=BigInt(cents),absolute=value<0n?-value:value;
  return `${value<0n?'-':''}$${absolute/100n}.${String(absolute%100n).padStart(2,'0')}`;
}
/** @param {string} value */
function title(value) { const text=value.replaceAll('_',' ');return text.charAt(0).toUpperCase()+text.slice(1); }
/** @param {string} value */
function timestamp(value) { return `<time datetime="${escapeHTML(value)}">${escapeHTML(formatUTCTimestamp(value))}</time>`; }

/** Reservations and ledger entries of one billing account, loaded and refreshed automatically. */
class FundsHistory extends HTMLElement {
  accountID='';
  controller=new AbortController();
  busy=false;
  failure='';
  refreshRequested=false;
  /** @type {import('../types.d.js').FundsReservationPage} */ reservations={reservations:[],next_cursor:''};
  /** @type {import('../types.d.js').FundsEntryPage} */ entries={entries:[],next_cursor:''};

  connectedCallback() {
    this.accountID=this.getAttribute('billing-account-id') || '';
    this.controller=new AbortController();
    window.addEventListener(FUNDING_CHANGED_EVENT,event=>{
      if (!(event instanceof CustomEvent) || event.detail.accountID!==this.accountID) return;
      if (this.busy) this.refreshRequested=true;
      else void this.updateLiveData();
    },{signal:this.controller.signal});
    this.addEventListener('click',event=>{
      if (!(event.target instanceof Element) || this.busy) return;
      switch(event.target.closest('button')?.dataset.fundsAction) {
        case 'reservations':void this.run(()=>this.moreReservations());break;
        case 'entries':void this.run(()=>this.moreEntries());break;
      }
    },{signal:this.controller.signal});
    this.render();
    startAutomaticUpdates(this,this.controller.signal,()=>this.updateLiveData());
    void this.updateLiveData();
  }
  disconnectedCallback() { this.controller.abort();this.clear(); }
  clear() { this.reservations={reservations:[],next_cursor:''};this.entries={entries:[],next_cursor:''}; }
  /** @param {()=>Promise<void>} action */
  async run(action) {
    const focused=document.activeElement instanceof HTMLButtonElement ? document.activeElement.dataset.fundsAction : '';
    this.busy=true;this.failure='';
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
      const [reservations,entries]=await Promise.all([
        reloadVisibleCollection(async cursor=>{const page=await backend.fetchFundsReservations(this.accountID,cursor,this.controller.signal);return {items:page.reservations,next_cursor:page.next_cursor};},this.reservations.reservations.length),
        reloadVisibleCollection(async cursor=>{const page=await backend.fetchFundsEntries(this.accountID,cursor,this.controller.signal);return {items:page.entries,next_cursor:page.next_cursor};},this.entries.entries.length),
      ]);
      this.reservations={reservations:reservations.items,next_cursor:reservations.next_cursor};
      this.entries={entries:entries.items,next_cursor:entries.next_cursor};
      this.failure='';
    },()=>this.render(),error=>{this.clear();this.failure=error instanceof backend.BackendClientError?backend.managementFailureMessage(error):profileFailureMessage(error);});
    this.renderBusyState();
    await updating;
    this.renderBusyState();
    if(this.refreshRequested && !this.controller.signal.aborted){this.refreshRequested=false;void this.updateLiveData();}
  }
  renderBusyState() {
    this.querySelector('[aria-busy]')?.setAttribute('aria-busy',String(this.busy));
    for(const button of this.querySelectorAll('button'))button.disabled=this.busy;
  }
  async moreReservations() {
    const page=await backend.fetchFundsReservations(this.accountID,this.reservations.next_cursor,this.controller.signal);
    this.reservations={reservations:[...this.reservations.reservations,...page.reservations],next_cursor:page.next_cursor};
  }
  async moreEntries() {
    const page=await backend.fetchFundsEntries(this.accountID,this.entries.next_cursor,this.controller.signal);
    this.entries={entries:[...this.entries.entries,...page.entries],next_cursor:page.next_cursor};
  }
  render() {
    const disabled=this.busy?'disabled':'';
    this.innerHTML=`<section class="funds-history-panel billing-card" aria-label="Balance activity" aria-busy="${this.busy}">
      <header class="billing-card-header"><h3>Balance activity</h3></header>
      <p class="billing-hint">Reservations hold funds while requests run. Ledger entries record each change to the balance.</p>
      ${this.failure?`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(this.failure)}</p>`:''}
      ${this.busy?'<p class="billing-status" role="status">Loading balance activity…</p>':''}
      <h4>Reservations</h4>
      ${!this.busy && !this.failure && !this.reservations.reservations.length?'<p class="billing-hint">No reservations yet.</p>':''}
      <ul class="funds-history billing-records">${this.reservations.reservations.map(record=>`<li class="billing-record" data-funds-reservation="${escapeHTML(record.id)}">
        <strong>${escapeHTML(title(record.state))} · ${dollars(record.maximum_cents)}</strong><code>${escapeHTML(record.id)}</code>${timestamp(record.updated_at)}
      </li>`).join('')}</ul>
      ${this.reservations.next_cursor?`<div class="action-row"><span class="billing-hint">Showing ${this.reservations.reservations.length}</span><button data-funds-action="reservations" ${disabled}>Load more reservations</button></div>`:''}
      <h4>Ledger entries</h4>
      ${!this.busy && !this.failure && !this.entries.entries.length?'<p class="billing-hint">No ledger entries yet.</p>':''}
      <ul class="funds-history billing-records">${this.entries.entries.map(record=>`<li class="billing-record" data-funds-entry="${escapeHTML(record.id)}">
        <strong>${escapeHTML(title(record.type))} · ${dollars(record.amount_cents)}</strong><code>${escapeHTML(record.id)}</code>${timestamp(record.created_at)}
        ${record.reservation_id?`<span class="billing-record-note">Reservation: <code>${escapeHTML(record.reservation_id)}</code></span>`:''}${record.refund_of_entry_id?`<span class="billing-record-note">Credit for entry: <code>${escapeHTML(record.refund_of_entry_id)}</code></span>`:''}
      </li>`).join('')}</ul>
      ${this.entries.next_cursor?`<div class="action-row"><span class="billing-hint">Showing ${this.entries.entries.length}</span><button data-funds-action="entries" ${disabled}>Load more ledger entries</button></div>`:''}
    </section>`;
  }
}
customElements.define('funds-history',FundsHistory);

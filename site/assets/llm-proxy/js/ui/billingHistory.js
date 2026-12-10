// @ts-check
import * as backend from '../core/backendClient.js?v=20261208f132';
import {startAutomaticUpdates} from '../core/automaticUpdates.js?v=20261208f132';
import {cancelFundingResume} from '../core/fundingResume.js?v=20261208f132';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261208f132';
import {APP_INTEGRITY_ERROR} from '../constants.js?v=20261208f132';
import {UsageJournal} from './usageJournal.js?v=20261208f132';
import './paymentHistory.js?v=20261208f132';
import './fundsHistory.js?v=20261208f132';

/** @param {unknown} value */
function escapeHTML(value) { return String(value).replace(/[&<>"']/g,character=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[character] || character)); }

/** The account's payments, balance activity, and prepaid requests, away from the working dashboard. */
class BillingHistory extends HTMLElement {
  controller=new AbortController();
  /** The record panels update themselves once shown; until then this view reads the account again. */
  showsRecords=false;
  /** @type {Promise<void>|null} */ reading=null;
  rendered='';

  connectedCallback() {
    this.controller=new AbortController();this.showsRecords=false;this.reading=null;this.rendered='';
    // A continuation that no checkout took is abandoned when the customer returns here.
    cancelFundingResume();
    this.show('<p class="billing-status" role="status">Loading billing history…</p>');
    startAutomaticUpdates(this,this.controller.signal,()=>this.showsRecords?Promise.resolve():this.load());
    void this.load();
  }
  disconnectedCallback() { this.controller.abort(); }
  /** @returns {Promise<void>} */
  load() {
    if (!this.reading) {
      const reading=this.read(this.controller.signal).finally(()=>{if (this.reading===reading) this.reading=null;});
      this.reading=reading;
    }
    return this.reading;
  }
  /** @param {AbortSignal} signal */
  async read(signal) {
    try {
      const [account,billing]=await Promise.all([backend.fetchAccount(signal),backend.fetchBillingAccount(signal)]);
      if (signal.aborted) return;
      if (!billing) {
        this.show('<p class="billing-note">No prepaid balance yet. Set one up on the dashboard.</p>');
        return;
      }
      const id=escapeHTML(billing.id);
      this.show(`<payment-history billing-account-id="${id}"></payment-history><funds-history billing-account-id="${id}"></funds-history><usage-journal billing-account-id="${id}"></usage-journal>`);
      const journal=this.querySelector('usage-journal');
      if (!(journal instanceof UsageJournal)) throw new Error(APP_INTEGRITY_ERROR);
      journal.tenants=account.tenants;
      this.showsRecords=true;
    } catch(error) {
      if (signal.aborted) return;
      const failure=error instanceof backend.BackendClientError?backend.managementFailureMessage(error):profileFailureMessage(error);
      this.show(`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(failure)}</p>`);
    }
  }
  /** Replace the view only when its content changes, so a repeated failure is not announced again. @param {string} markup */
  show(markup) {
    if (markup===this.rendered) return;
    this.rendered=markup;this.innerHTML=markup;
  }
}
customElements.define('billing-history',BillingHistory);

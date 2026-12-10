// @ts-check
import * as backend from '../core/backendClient.js?v=20261208f132';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261208f132';
import {UsageJournal} from './usageJournal.js?v=20261208f132';
import './paymentHistory.js?v=20261208f132';
import './fundsHistory.js?v=20261208f132';

/** @param {unknown} value */
function escapeHTML(value) { return String(value).replace(/[&<>"']/g,character=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[character] || character)); }

/** The account's payments, balance activity, and prepaid requests, away from the working dashboard. */
class BillingHistory extends HTMLElement {
  controller=new AbortController();

  connectedCallback() {
    this.controller=new AbortController();
    this.innerHTML='<p class="billing-status" role="status">Loading billing history…</p>';
    void this.load();
  }
  disconnectedCallback() { this.controller.abort(); }
  async load() {
    const signal=this.controller.signal;
    try {
      const [account,billing]=await Promise.all([backend.fetchAccount(signal),backend.fetchBillingAccount(signal)]);
      if (signal.aborted) return;
      if (!billing) {
        this.innerHTML='<p class="billing-note">No prepaid balance yet. Set one up on the dashboard.</p>';
        return;
      }
      const id=escapeHTML(billing.id);
      this.innerHTML=`<payment-history billing-account-id="${id}"></payment-history><funds-history billing-account-id="${id}"></funds-history><usage-journal billing-account-id="${id}"></usage-journal>`;
      const journal=this.querySelector('usage-journal');
      if (journal instanceof UsageJournal) journal.tenants=account.tenants;
    } catch(error) {
      if (signal.aborted) return;
      const failure=error instanceof backend.BackendClientError?backend.managementFailureMessage(error):profileFailureMessage(error);
      this.innerHTML=`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(failure)}</p>`;
    }
  }
}
customElements.define('billing-history',BillingHistory);

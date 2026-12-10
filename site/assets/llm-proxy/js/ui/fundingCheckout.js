// @ts-check
import * as backend from '../core/backendClient.js?v=20261208f132';
import {readPaymentContinuation,clearPaymentContinuation} from '../core/paymentContinuation.js?v=20261208f132';
import {openPaddleCheckout,PaymentLinkAddressError} from '../core/paddleCheckout.js?v=20261208f132';
import {profileFailureMessage} from '../core/managementProfile.js?v=20261208f132';
import {takeFundingResume} from '../core/fundingResume.js?v=20261208f132';
import {FUNDING_CHANGED_EVENT,APP_INTEGRITY_ERROR} from '../constants.js?v=20261208f132';

const INTENT_PREFIX='llm-proxy:funding-intent:';
const POLL_MILLISECONDS=1000,POLL_LIMIT=30;
const CHECKOUT_FAILURE='Unable to complete checkout. Retry this funding request or check its payment status.';
/** @param {unknown} error @returns {string} */
function checkoutFailureMessage(error) {
  if (error instanceof backend.BackendClientError) return backend.managementFailureMessage(error);
  if (error instanceof PaymentLinkAddressError) return error.message;
  return CHECKOUT_FAILURE;
}
/** @param {unknown} value */
function escapeHTML(value) {return String(value).replace(/[&<>"']/g,character=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[character] || character));}
/** @param {string} cents */
function dollars(cents) {const value=BigInt(cents);return `$${value/100n}.${String(value%100n).padStart(2,'0')}`;}
/** @param {AbortSignal} signal */
function nextPoll(signal) {
  return new Promise((resolve,reject)=>{
    signal.throwIfAborted();
    const cancel=()=>{clearTimeout(timer);reject(signal.reason);};
    const timer=setTimeout(()=>{signal.removeEventListener('abort',cancel);resolve(undefined);},POLL_MILLISECONDS);
    signal.addEventListener('abort',cancel,{once:true});
  });
}
/** @param {string} accountID @returns {import('../types.d.js').FundingIntent|null} */
function readIntent(accountID) {
  const encoded=sessionStorage.getItem(INTENT_PREFIX+accountID);
  if (encoded===null) return null;
  const value=JSON.parse(encoded);
  if (!value || typeof value.key!=='string' || !/^[a-f0-9-]{36}$/.test(value.key) || typeof value.offer_code!=='string' || !/^[a-z][a-z0-9_]{0,63}$/.test(value.offer_code) ||
      (value.order_id!==null && (typeof value.order_id!=='string' || !/^funding-[a-f0-9]{32}$/.test(value.order_id)))) throw new Error(APP_INTEGRITY_ERROR);
  return value;
}

class FundingCheckout extends HTMLElement {
  accountID='';controller=new AbortController();busy=false;failure='';message='';statusRequested=false;storageFailure=false;
  /** @type {import('../types.d.js').FundingOffers|null} */ offers=null;
  /** @type {import('../types.d.js').FundingIntent|null} */ intent=null;
  /** @type {import('../core/paymentContinuation.js').PaymentContinuation|null} */ continuation=null;
  /** @type {()=>void} */ closeCheckout=()=>{};
  connectedCallback() {
    this.accountID=this.getAttribute('billing-account-id') || '';this.controller=new AbortController();
    const resumeOrderID=takeFundingResume(this.accountID);
    try {this.intent=readIntent(this.accountID);}
    catch(error) {this.storageFailure=true;this.failure=profileFailureMessage(error);this.render();return;}
    this.addEventListener('click',event=>{
      if (!(event.target instanceof Element) || this.busy || this.storageFailure) return;
      const button=event.target.closest('button');
      switch(button?.dataset.fundingAction) {
        case 'link':void this.run(()=>this.continueSavedLink());break;
        case 'offers':
          if(this.offers) {this.offers=null;this.message='';this.failure='';this.render();}
          else void this.run(()=>this.loadOffers());
          break;
        case 'create':void this.run(()=>this.create(button.dataset.offer || ''));break;
        case 'resume':void this.run(()=>this.resume());break;
        case 'status':void this.run(()=>this.checkStatus());break;
      }
    },{signal:this.controller.signal});
    this.render();
    try {this.continuation=readPaymentContinuation();}
    catch(error) {clearPaymentContinuation();this.failure=profileFailureMessage(error);this.render();return;}
    if(resumeOrderID) {
      // The dashboard fills the sections above this card after it mounts the card.
      requestAnimationFrame(()=>{if(!this.controller.signal.aborted)/** @type {HTMLElement} */(this.querySelector('.funding-primary')).scrollIntoView({block:'center'});});
      void this.run(()=>this.resumeOrder(resumeOrderID));
    } else if(this.continuation)void this.run(()=>this.continueSavedLink());
  }
  disconnectedCallback() {this.controller.abort();this.closeCheckout();}
  /** @param {()=>Promise<unknown>} action */
  async run(action) {
    this.busy=true;this.failure='';this.message='';this.render();
    try {await action();}
    catch(error) {if (!this.controller.signal.aborted) this.failure=checkoutFailureMessage(error);}
    finally {if (this.isConnected) {this.busy=false;this.render();if(this.statusRequested) {this.statusRequested=false;if(this.intent?.order_id)void this.run(()=>this.checkStatus());}}}
  }
  async loadOffers() {this.offers=null;this.offers=await backend.fetchFundingOffers(this.accountID,this.controller.signal);return this.offers;}
  /** @param {import('../types.d.js').FundingIntent|null} intent */
  saveIntent(intent) {
    if (intent) sessionStorage.setItem(INTENT_PREFIX+this.accountID,JSON.stringify(intent));
    else sessionStorage.removeItem(INTENT_PREFIX+this.accountID);
    this.intent=intent;this.storageFailure=false;
  }
  /** @param {string} code */
  async create(code) {
    if (!this.offers?.offers.some(offer=>offer.code===code) || this.intent) throw new Error(APP_INTEGRITY_ERROR);
    this.saveIntent({key:crypto.randomUUID(),offer_code:code,order_id:null});await this.resume();
  }
  async resume() {
    if (!this.intent) throw new Error(APP_INTEGRITY_ERROR);
    if (!this.intent.order_id) {
      const order=await backend.createFundingOrder(this.accountID,this.intent.offer_code,this.intent.key,this.controller.signal);
      this.saveIntent({...this.intent,order_id:order.id});
    }
    await this.resumeOrder(/** @type {string} */(this.intent.order_id));
  }
  /** @param {string} orderID */
  async resumeOrder(orderID) {
    for(let attempt=0;attempt<POLL_LIMIT;attempt++) {
      if(await this.resolveCheckout(orderID)==='handled')return;
      this.message='Preparing checkout. Your funding order is retained.';this.render();await nextPoll(this.controller.signal);
    }
    this.message='Checkout is still being prepared. Resume this payment later.';
  }
  /** Preserve the original creation key until the server identifies the order.
   * @param {import('../types.d.js').FundingOrder} order
   */
  selectRetainedOrder(order) {
    if(this.intent?.order_id===null) {
      this.message='Finish the retained funding request before continuing another payment.';
      return false;
    }
    if(this.intent?.order_id!==order.id) {
      this.saveIntent({key:crypto.randomUUID(),offer_code:order.offer_code,order_id:order.id});
      this.closeCheckout();
      this.statusRequested=false;
    }
    return true;
  }
  async continueSavedLink() {
    const candidate=this.continuation;
    if(!candidate)throw new Error(APP_INTEGRITY_ERROR);
    if(await this.resolveCheckout(candidate.order_id,candidate)==='preparing')this.message='Checkout is being prepared. Retry this payment link shortly.';
  }
  /** Resolve all checkout entries through the same owned resources and current admission.
   * @param {string} orderID
   * @param {import('../core/paymentContinuation.js').PaymentContinuation|null} candidate
   * @returns {Promise<'preparing'|'handled'>}
   */
  async resolveCheckout(orderID,candidate=null) {
    try {
      let order;
      try {order=await backend.fetchFundingOrder(this.accountID,orderID,this.controller.signal);}
      catch(error) {
        // An absent/denied owned order is definitive; checkout absence can still be pending delivery.
        if(candidate && error instanceof backend.BackendClientError && [400,403,404,422].includes(error.status))this.discardContinuation(candidate);
        throw error;
      }
      let checkout=null;
      if(candidate || order.state==='pending') {
        try {checkout=await backend.fetchPaymentCheckout(this.accountID,orderID,this.controller.signal);}
        catch(error) {
          if(candidate && error instanceof backend.BackendClientError && [400,403,422].includes(error.status))this.discardContinuation(candidate);
          throw error;
        }
        if(checkout.environment!==order.environment || (candidate && checkout.transaction_id!==candidate.transaction_id))throw new Error(APP_INTEGRITY_ERROR);
      }
      if(this.finish(order)) {
        if(candidate)this.discardContinuation(candidate);
        return 'handled';
      }
      // A created snapshot remains preparation even if checkout delivery committed after that read.
      if(order.state==='created') {
        if(!candidate && !this.selectRetainedOrder(order))return 'handled';
        return 'preparing';
      }
      // Resolve configuration before changing any saved intent or closing another checkout.
      const offers=await this.loadOffers();
      if(offers.environment!==order.environment || checkout?.environment!==offers.environment)throw new Error(APP_INTEGRITY_ERROR);
      if(!this.selectRetainedOrder(order))return 'handled';
      await this.openCheckout(/** @type {import('../types.d.js').PaymentCheckout} */(checkout));
      if(candidate)this.discardContinuation(candidate);
      return 'handled';
    } catch(error) {
      if(candidate && !this.controller.signal.aborted && error instanceof Error && error.message===APP_INTEGRITY_ERROR)this.discardContinuation(candidate);
      throw error;
    }
  }
  /** @param {import('../core/paymentContinuation.js').PaymentContinuation} candidate */
  discardContinuation(candidate) {
    clearPaymentContinuation(candidate);
    if(this.continuation===candidate)this.continuation=null;
  }
  /** @param {import('../types.d.js').PaymentCheckout} checkout */
  async openCheckout(checkout) {
    this.closeCheckout();
    this.closeCheckout=await openPaddleCheckout(/** @type {import('../types.d.js').FundingOffers} */(this.offers),checkout,name=>{
      if(name==='checkout.completed') {if(this.busy)this.statusRequested=true;else void this.run(()=>this.checkStatus());}
      else {this.message='Checkout closed. You can resume this payment or check its status.';this.render();}
    },this.controller.signal);
    this.message='Checkout is open. Funds require server verification.';
  }
  /** @param {import('../types.d.js').FundingOrder} order */
  finish(order) {
    if(['created','pending'].includes(order.state))return false;
    if(this.intent?.order_id===order.id) {this.closeCheckout();this.saveIntent(null);}
    this.message=order.state==='failed'?'Payment failed. You can add funds again.':`Payment verified: ${order.state.replaceAll('_',' ')}. View its receipt in billing history.`;
    window.dispatchEvent(new CustomEvent(FUNDING_CHANGED_EVENT,{detail:{accountID:this.accountID}}));return true;
  }
  async checkStatus() {
    if(!this.intent?.order_id)throw new Error(APP_INTEGRITY_ERROR);
    for(let attempt=0;attempt<POLL_LIMIT;attempt++) {
      const order=await backend.fetchFundingOrder(this.accountID,this.intent.order_id,this.controller.signal);
      if(this.finish(order))return;
      this.message='Waiting for verified payment. Checkout alone does not add funds.';this.render();await nextPoll(this.controller.signal);
    }
    this.message='Payment is still pending. Check payment status again later.';
  }
  /** The checkout shows its terms and progress once the customer starts funding or a payment needs attention. */
  get expanded() {return Boolean(this.offers || this.intent || this.continuation || this.message || this.failure);}
  /** The single next step for this balance. The balance card shows it beside its title. */
  primaryAction() {
    const disabled=this.busy||this.storageFailure?'disabled':'';
    if(this.intent)return `<button class="cw-primary funding-primary" data-funding-action="resume" ${disabled}>${this.intent.order_id?'Resume checkout':'Retry funding request'}</button>`;
    if(this.continuation)return `<button class="cw-primary funding-primary" data-funding-action="link" ${disabled}>Retry payment link</button>`;
    return `<button class="cw-primary funding-primary" data-funding-action="offers" aria-expanded="${Boolean(this.offers)}" ${disabled}>Add funds</button>`;
  }
  render() {
    const disabled=this.busy||this.storageFailure?'disabled':'';
    const pendingOrder=Boolean(this.intent?.order_id);
    this.innerHTML=`<section class="funding-checkout" aria-label="Add funds" aria-busy="${this.busy}" data-expanded="${this.expanded}">
      ${this.primaryAction()}
      ${pendingOrder?`<div class="action-row billing-callout"><p role="status">${escapeHTML(this.message || 'This payment is not finished.')}</p><button data-funding-action="status" ${disabled}>Check payment status</button></div>`:
        this.message?`<p class="billing-callout" role="status">${escapeHTML(this.message)}</p>`:''}
      ${this.intent&&this.continuation?`<div class="action-row billing-callout"><p>A payment link is also waiting.</p><button data-funding-action="link" ${disabled}>Retry payment link</button></div>`:''}
      ${this.offers&&!this.intent?`<div class="funding-offers"><span class="billing-label">Amount</span>${this.offers.offers.map(offer=>`<button class="cw-primary" data-funding-action="create" data-offer="${escapeHTML(offer.code)}" ${disabled}>Add ${dollars(offer.funding_cents)}</button>`).join('')}</div>`:''}
      ${this.failure?`<p class="billing-callout" data-tone="danger" role="alert">${escapeHTML(this.failure)}</p>`:''}
      ${this.expanded?`<p class="billing-hint">Minimum funding: $5.00. You can spend the full balance. Paddle handles payment. Taxes and the final payment total appear in checkout.</p>
        <p class="billing-legal"><a href="https://www.paddle.com/legal/buyer-terms" target="_blank" rel="noopener noreferrer">Paddle Buyer Terms</a><a href="https://www.paddle.com/legal/refund-policy" target="_blank" rel="noopener noreferrer">Paddle Refund Policy</a><a href="https://paddle.net" target="_blank" rel="noopener noreferrer">Payment and refund support</a></p>`:''}
    </section>`;
  }
}
customElements.define('funding-checkout',FundingCheckout);

// @ts-check
import {FUNDING_RESUME_EVENT} from '../constants.js?v=20261208f132';

/** The order that billing history asked the dashboard checkout to continue. @type {{accountID:string,orderID:string}|null} */
let requested=null;

/**
 * Ask the dashboard's Add funds checkout to continue an order chosen in billing history.
 * The application shows the dashboard when it receives FUNDING_RESUME_EVENT.
 * @param {string} accountID
 * @param {string} orderID
 */
export function requestFundingResume(accountID,orderID) {
  requested={accountID,orderID};
  window.dispatchEvent(new CustomEvent(FUNDING_RESUME_EVENT));
}

/** Drop a continuation request that no checkout took. Billing history drops it when it opens again. */
export function cancelFundingResume() {
  requested=null;
}

/**
 * Remove the pending continuation request and return its order when it belongs to this account.
 * @param {string} accountID
 * @returns {string} The order to continue, or an empty string.
 */
export function takeFundingResume(accountID) {
  const value=requested;
  requested=null;
  return value?.accountID===accountID?value.orderID:'';
}

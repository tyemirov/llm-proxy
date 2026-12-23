// @ts-check
import {MANAGEMENT_AUTO_REFRESH_INTERVAL_MILLISECONDS} from '../constants.js?v=20261216i378';

/** @param {HTMLElement} host */
function isEditing(host) {
  const focus=document.activeElement;
  return Boolean(host.querySelector('dialog[open]')) ||
    (host.contains(focus) && ((focus instanceof HTMLInputElement && focus.type !== 'checkbox') ||
      focus instanceof HTMLTextAreaElement || focus instanceof HTMLSelectElement));
}
/** @param {HTMLElement} host @param {AbortSignal} signal @param {()=>Promise<void>} update */
export function startAutomaticUpdates(host, signal, update) {
  let pending=false;
  const tick=async()=>{
    if (pending || signal.aborted || document.hidden || isEditing(host)) return;
    pending=true;
    try { await update(); } finally { pending=false; }
  };
  const timer=window.setInterval(()=>void tick(),MANAGEMENT_AUTO_REFRESH_INTERVAL_MILLISECONDS);
  window.addEventListener('focus',()=>void tick(),{signal});
  window.addEventListener('online',()=>void tick(),{signal});
  document.addEventListener('visibilitychange',()=>void tick(),{signal});
  signal.addEventListener('abort',()=>window.clearInterval(timer),{once:true});
}

/**
 * Describe a focused button by its data attributes, so that focus can return to the rebuilt button.
 * @param {HTMLElement} owner
 * @returns {string} A selector, or an empty string when no button of the owner has focus.
 */
export function focusedButtonSelector(owner) {
  const focused=document.activeElement;
  if (!(focused instanceof HTMLButtonElement) || !owner.contains(focused)) return '';
  const identity=[...focused.attributes].filter(attribute=>attribute.name.startsWith('data-')).map(attribute=>`[${attribute.name}="${CSS.escape(attribute.value)}"]`).join('');
  return identity ? `button${identity}` : '';
}

/** @param {HTMLElement} owner @param {string} selector The focusedButtonSelector result from before the rebuild. */
export function restoreButtonFocus(owner, selector) {
  const button=selector ? owner.querySelector(selector) : null;
  if (button instanceof HTMLButtonElement && !button.disabled) button.focus({preventScroll:true});
}

/**
 * @param {HTMLElement & {busy:boolean,controller:AbortController}} owner
 * @param {()=>Promise<void>} read
 * @param {()=>void} render
 * @param {(error:unknown)=>void} failed
 */
export async function updateManagementData(owner, read, render, failed) {
  if (owner.busy) return;
  const signal=owner.controller.signal;
  owner.busy=true;
  const initial=focusedButtonSelector(owner);
  try { await read(); }
  catch(error) { if (!signal.aborted) failed(error); }
  finally {
    if (signal!==owner.controller.signal) return;
    owner.busy=false;
    if (!signal.aborted && !isEditing(owner)) {
      // A panel that disables its buttons loses focus during the read. Otherwise the user decides where focus is.
      const focused=document.activeElement===document.body ? initial : focusedButtonSelector(owner);
      render();
      restoreButtonFocus(owner, focused);
    }
  }
}

/**
 * @template T
 * @param {(cursor:string)=>Promise<{items:T[],next_cursor:string}>} read
 * @param {number} visibleCount
 * @returns {Promise<{items:T[],next_cursor:string}>}
 */
export async function reloadVisibleCollection(read, visibleCount) {
  /** @type {T[]} */ const items=[];
  let cursor='';
  do {
    const page=await read(cursor);
    items.push(...page.items);cursor=page.next_cursor;
  } while(cursor && items.length<visibleCount);
  return {items,next_cursor:cursor};
}

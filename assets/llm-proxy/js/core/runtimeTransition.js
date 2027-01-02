// @ts-check

import { EVENTS } from "../constants.js?v=20270102f140";
import { waitForMprUIAutoOrchestrationReady } from "./mprShell.js?v=20270102f140";

/**
 * @returns {Promise<void>}
 */
export async function dispatchManagementReady() {
  await waitForMprUIAutoOrchestrationReady();
  document.dispatchEvent(new CustomEvent(EVENTS.MANAGEMENT_READY));
}

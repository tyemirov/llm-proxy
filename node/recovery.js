// @ts-check

import { setTimeout as wait } from "node:timers/promises";
import { LLMProxyClientError, LLMProxyHTTPError, LLMProxyTransportError } from "./index.js";
import { Operation } from "./operations.js";

/** @typedef {import('./index.js').Client} Client */
/** @typedef {import('./index.js').SDKRequest} SDKRequest */
/** @typedef {import('./index.js').SDKResponse} SDKResponse */
/** @typedef {import('./operations.js').Operation} OperationID */
/** @typedef {{maxReads:number, timeoutMs:number}} RecoveryPolicy */
/** @typedef {{operationId: OperationID, identity:string}} RecoveryTarget */
/** @typedef {{identity:string, observedOperation?:OperationID, response?:SDKResponse}} RecoveryObservation */
/** @typedef {'uncertain'|'exhausted'|'deadline'|'cancelled'|'http_failure'} RecoveryOutcome */
/** @typedef {{signal?:AbortSignal, allowConfirmedRetry?:boolean}} RecoveryOptions */

const idempotency = "idempotency-key";
const providerFailure = "structured_request_failed";
const uncertainFailure = "structured_request_outcome_unknown";
const terminalCodes = new Set([providerFailure, uncertainFailure, "hosted_result_expired"]);
/** @type {Map<OperationID,string>} */
const statusFields = new Map([
  [Operation.GetV2StructuredRequest, ""], [Operation.GetFinancialQuoteByKey, ""],
  [Operation.GetApplicationFinancialRequestByIdempotency, ""], [Operation.GetTenantMediaOperation, "operation_id"],
  [Operation.GetQuotedExecution, "quote_id"],
]);
const minimumDelay = 25;

/** A bounded recovery failure retaining the original identity and last complete response. */
export class RecoveryError extends Error {
  /** @param {RecoveryOutcome} outcome @param {RecoveryObservation} observation @param {unknown} [cause] */
  constructor(outcome, observation, cause) {
    super(`SDK request recovery: ${outcome}`, {cause});
    this.outcome = outcome;
    this.observation = observation;
  }
}

/** @param {SDKRequest} request @param {string} name */
function requestHeader(request, name) {
  return Object.entries(request.headers ?? {}).find(([key]) => key.toLowerCase() === name)?.[1];
}

/** @param {SDKResponse|undefined} response */
function delay(response) {
  const value = response?.headers["retry-after"]?.trim() ?? "";
  const milliseconds = /^\d+$/.test(value) ? Number(value) * 1000 : Date.parse(value) - Date.now();
  return Math.max(minimumDelay, Number.isFinite(milliseconds) ? milliseconds : 0);
}

/** @param {unknown} error @param {OperationID} operation */
function stillUnconfirmed(error, operation) {
  if (error instanceof LLMProxyTransportError) return true;
  if (!(error instanceof LLMProxyHTTPError) || terminalCodes.has(error.code ?? "")) return false;
  return error.status === 408 || error.status === 429 || error.status >= 500 ||
    operation === Operation.GetV2StructuredRequest && error.status === 404 && error.code === "structured_request_not_found";
}

/** @param {unknown} error @returns {RecoveryOutcome} */
function terminal(error) {
  return error instanceof LLMProxyHTTPError && error.code === uncertainFailure ? "uncertain" : "http_failure";
}

/** @param {OperationID} operation @param {SDKResponse} response */
function pending(operation, response) {
  if (operation !== Operation.GetTenantMediaOperation) return response.status === 202;
  const json = response.json();
  const state = json && typeof json === "object" && !Array.isArray(json) ? json.state : undefined;
  if (state === "queued" || state === "running") return true;
  if (["succeeded", "failed", "cancelled", "uncertain"].some((value) => value === state)) return false;
  throw new LLMProxyTransportError(new Error("unexpected media recovery state"));
}

class RecoverySession {
  /** @param {Client} client @param {RecoveryTarget} target @param {RecoveryPolicy} policy @param {AbortSignal|undefined} signal */
  constructor(client, target, policy, signal) {
    if (!statusFields.has(target.operationId) || !target.identity || !Number.isSafeInteger(policy.maxReads) || policy.maxReads < 1 || policy.maxReads > 64 ||
      !Number.isSafeInteger(policy.timeoutMs) || policy.timeoutMs < 1 || policy.timeoutMs > 2_147_483_647) throw new LLMProxyClientError("invalid recovery target or policy");
    this.client = client;
    this.target = target;
    this.abort = signal;
    this.deadline = AbortSignal.timeout(policy.timeoutMs);
    this.signal = signal ? AbortSignal.any([signal, this.deadline]) : this.deadline;
    this.remaining = policy.maxReads;
    /** @type {RecoveryObservation} */ this.observation = {identity:target.identity};
  }

  /** @param {RecoveryOutcome} outcome @param {unknown} [cause] @returns {never} */
  fail(outcome, cause) {
    throw new RecoveryError(outcome, this.observation, cause);
  }

  checkInterrupted() {
    if (this.signal.aborted) this.fail(this.abort?.aborted ? "cancelled" : "deadline", this.signal.reason);
  }

  /** @param {OperationID} operation @param {SDKRequest} request */
  async exchange(operation, request) {
    this.checkInterrupted();
    try {
      const response = await this.client.call(operation,{...request,signal:this.signal});
      this.observation = {...this.observation,observedOperation:operation,response};
      this.checkInterrupted();
      return response;
    } catch(error) {
      if (error instanceof LLMProxyHTTPError) this.observation = {...this.observation,observedOperation:operation,response:error.response};
      this.checkInterrupted();
      throw error;
    }
  }

  /** @param {SDKResponse|undefined} response */
  async wait(response) {
    try { await wait(Math.min(delay(response), 2_147_483_647),undefined,{signal:this.signal}); }
    catch(error) { this.checkInterrupted(); throw error; }
  }

  async reconcile() {
    const operation = this.target.operationId;
    const path = statusFields.get(operation);
    const request = path ? {path:{[path]:this.target.identity}} : {headers:{[idempotency]:this.target.identity}};
    /** @type {RecoveryOutcome} */ let outcome = "uncertain";
    /** @type {unknown} */ let cause;
    while (this.remaining > 0) {
      this.remaining--;
      /** @type {SDKResponse|undefined} */ let response;
      try { response = await this.exchange(operation,request); }
      catch(error) {
        if (error instanceof RecoveryError) throw error;
        if (!stillUnconfirmed(error,operation)) this.fail(terminal(error),error);
        outcome = "uncertain";
        cause = error;
        response = error instanceof LLMProxyHTTPError ? error.response : undefined;
      }
      if (response && response.status < 300) {
        try { if (!pending(operation,response)) return this.observation; }
        catch(error) { this.fail("uncertain",error); }
        outcome = "exhausted";
        cause = undefined;
      }
      if (this.remaining > 0) await this.wait(response);
    }
    return this.fail(outcome,cause);
  }
}

/** Read the original status resource within a fixed deadline and read budget.
 * @param {Client} client @param {RecoveryTarget} target @param {RecoveryPolicy} policy @param {RecoveryOptions} [options]
 */
export async function recoverStatus(client,target,policy,options={}) {
  return new RecoverySession(client,target,policy,options.signal).reconcile();
}

/** Submit a native request and reconcile ambiguous delivery with the original key.
 * @param {Client} client @param {SDKRequest} request @param {RecoveryPolicy} policy @param {RecoveryOptions} [options]
 */
export async function submitAndRecoverNative(client,request,policy,options={}) {
  const identity = requestHeader(request,idempotency);
  if (!identity) throw new LLMProxyClientError("native recovery requires an idempotency key");
  const session = new RecoverySession(client,{operationId:Operation.GetV2StructuredRequest,identity},policy,options.signal ?? request.signal);
  let retry = options.allowConfirmedRetry === true && requestHeader(request,"prefer") !== "respond-async";
  for (;;) {
    try {
      const response = await session.exchange(Operation.PostV2Messages,request);
      if (response.status !== 202) return session.observation;
    } catch(error) {
      if (error instanceof RecoveryError) throw error;
      if (!stillUnconfirmed(error,Operation.PostV2Messages)) session.fail(terminal(error),error);
    }
    try { return await session.reconcile(); }
    catch(error) {
      if (!retry || !(error instanceof RecoveryError) || !(error.cause instanceof LLMProxyHTTPError) ||
        error.cause.code !== providerFailure || error.observation.response?.headers["x-llm-proxy-retry-allowed"] !== "same-intent") throw error;
      retry = false;
      await session.wait(error.observation.response);
    }
  }
}

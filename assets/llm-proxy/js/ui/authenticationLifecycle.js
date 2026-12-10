// @ts-check

import {
  AUTH_STATES,
  COPY,
  DASHBOARD_VIEWS,
  DEFAULT_USAGE_INTERVAL,
  EVENTS,
  FUNDING_RESUME_EVENT,
  NOTICE_KINDS,
  NOTICE_SURFACES,
  PUBLIC_SITE_PATH,
} from "../constants.js?v=20261208f132";
import {
  fetchAccount,
  FrontendConfigRateLimitError,
  loadFrontendRuntimeConfig,
} from "../core/backendClient.js?v=20261208f132";
import {
  emptyDefaults,
  isAbortError,
  profileFailureMessage,
} from "../core/managementProfile.js?v=20261208f132";
import {
  applyUserMenuItems,
  readMprUIAuthStatus,
  waitForMprUIAutoOrchestrationReady,
} from "../core/mprShell.js?v=20261208f132";
import { dispatchManagementReady } from "../core/runtimeTransition.js?v=20261208f132";
import {
  isRetryableLoadFailure,
  loadRecoveryBackoffDelay,
  loadRecoveryEventDelay,
} from "../core/loadRecovery.js?v=20261208f132";

const EMPTY_STRING = "";
const MAX_TIMER_DELAY_MS = 2147483647;

/** @typedef {ReturnType<typeof import("./managementApplicationState.js").createManagementApplicationState>} ManagementApplicationState */
/** @typedef {ManagementApplicationState & {
 *   applyProfile: (profile: import("../types.d.js").ManagementTenantProfile, preserveProviderEditor?: boolean, preserveRoutingDefaults?: boolean) => void,
 *   clearNotice: () => void,
 *   clearUsageState: () => void,
 *   resetUsageBreakdownViews: () => void,
 *   startAutoRefresh: () => void,
 *   stopAutoRefresh: () => void,
 *   handleUserMenuItem: (event: Event) => void,
 *   openUsageDashboard: () => void,
 *   loadUsageSummary: () => Promise<void>,
 *   setNotice: (kind: string, message: string, surface: string) => void,
 *   setPageNotice: (kind: string, message: string) => void
 * }} AuthenticationLifecycleHost */

/**
 * @template {object} Responsibility
 * @param {Responsibility & ThisType<AuthenticationLifecycleHost & Responsibility>} responsibility
 * @returns {Responsibility}
 */
function authenticationLifecycleResponsibility(responsibility) {
  return responsibility;
}

/** Create MPR UI authentication lifecycle, application hydration, and boundary cleanup. */
export function createAuthenticationLifecycleResponsibility() {
  /** @type {Promise<void> | null} */
  let startupPromise = null;
  /** @type {{ retryAt: number } | null} */
  let pendingRecovery = null;
  let consecutiveLoadFailures = 0;
  /** @type {number | null} */
  let recoveryTimer = null;
  let recoveryDueAt = 0;
  const lifetime = new AbortController();
  return authenticationLifecycleResponsibility({
    init() {
      document.addEventListener(EVENTS.AUTHENTICATED, () => {
        void this.resumeAuthenticatedApp();
      }, { signal: lifetime.signal });
      document.addEventListener(EVENTS.UNAUTHENTICATED, () => {
        this.setUnauthenticated();
      }, { signal: lifetime.signal });
      document.addEventListener(EVENTS.AUTH_STATUS_CHANGE, (event) => {
        const customEvent = /** @type {CustomEvent<{ status?: string }>} */ (event);
        const status = customEvent.detail ? customEvent.detail.status : EMPTY_STRING;
        if (status === AUTH_STATES.UNAUTHENTICATED) {
          this.setUnauthenticated();
        }
      }, { signal: lifetime.signal });
      document.addEventListener(EVENTS.USER_MENU_ITEM, (event) => {
        this.handleUserMenuItem(event);
      }, { signal: lifetime.signal });
      // Billing history continues a payment in the dashboard's Add funds checkout.
      window.addEventListener(FUNDING_RESUME_EVENT, () => {
        this.openUsageDashboard();
      }, { signal: lifetime.signal });
      window.addEventListener("focus", () => void this.scheduleLoadRecovery("event"), { signal: lifetime.signal });
      window.addEventListener("online", () => void this.scheduleLoadRecovery("event"), { signal: lifetime.signal });
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible") void this.scheduleLoadRecovery("event");
      }, { signal: lifetime.signal });
      void this.start();
    },

    destroy() {
      lifetime.abort();
      this.clearAuthenticatedState();
    },

    async resumeAuthenticatedApp() {
      if (startupPromise) await startupPromise;
      if (lifetime.signal.aborted) return;
      if (pendingRecovery) {
        await this.scheduleLoadRecovery("event");
      } else if (this.authState !== AUTH_STATES.ERROR) {
        await this.loadAuthenticatedApp();
      }
    },

    /**
     * Record a failed application load and schedule its automatic recovery when it is retryable.
     * @param {unknown} requestError
     */
    recordLoadFailure(requestError) {
      if (!isRetryableLoadFailure(requestError)) {
        this.loadRecoveryPending = false;
        return;
      }
      consecutiveLoadFailures += 1;
      pendingRecovery = { retryAt: requestError instanceof FrontendConfigRateLimitError ? requestError.retryAt : 0 };
      void this.scheduleLoadRecovery("backoff");
    },

    /**
     * Schedule the pending load recovery. Backoff follows a failure; focus, visibility, and reconnection
     * events retry at once unless the server's retry deadline is still pending.
     * @param {"backoff" | "event"} trigger
     */
    async scheduleLoadRecovery(trigger) {
      if (!pendingRecovery || lifetime.signal.aborted) return;
      const appVersion = this.appVersion;
      try {
        await waitForMprUIAutoOrchestrationReady();
      } catch {
        this.setPageNotice(NOTICE_KINDS.ERROR, COPY.requestFailed);
        return;
      }
      if (appVersion !== this.appVersion || !pendingRecovery || lifetime.signal.aborted ||
          readMprUIAuthStatus() !== AUTH_STATES.AUTHENTICATED) return;
      const now = Date.now();
      const delay = trigger === "event"
        ? loadRecoveryEventDelay(pendingRecovery.retryAt, now)
        : loadRecoveryBackoffDelay(consecutiveLoadFailures, pendingRecovery.retryAt, now);
      if (recoveryTimer !== null) {
        if (recoveryDueAt <= now + delay) return;
        window.clearTimeout(recoveryTimer);
      }
      recoveryDueAt = now + delay;
      recoveryTimer = window.setTimeout(() => {
        recoveryTimer = null;
        if (appVersion !== this.appVersion || lifetime.signal.aborted || readMprUIAuthStatus() !== AUTH_STATES.AUTHENTICATED) {
          this.loadRecoveryPending = false;
          return;
        }
        pendingRecovery = null;
        void this.start("recovery");
      }, Math.min(delay, MAX_TIMER_DELAY_MS));
      this.loadRecoveryPending = true;
    },

    /** @param {"initial" | "recovery"} [origin] */
    async start(origin = "initial") {
      if (startupPromise) return startupPromise;
      const attempt = this.startOnce(origin);
      startupPromise = attempt;
      try { await attempt; }
      finally { if (startupPromise === attempt) startupPromise = null; }
    },

    /** @param {"initial" | "recovery"} origin */
    async startOnce(origin) {
      const appVersion = this.appVersion;
      try {
        const runtimeConfig = await loadFrontendRuntimeConfig();
        await waitForMprUIAutoOrchestrationReady();
        if (appVersion !== this.appVersion || lifetime.signal.aborted) return;
        this.runtimeConfig = runtimeConfig;
        if (origin === "recovery") this.authState = AUTH_STATES.LOADING;
        this.clearNotice();
        const authStatus = readMprUIAuthStatus();
        if (authStatus === AUTH_STATES.AUTHENTICATED) {
          await this.loadAuthenticatedApp();
        } else if (authStatus === AUTH_STATES.UNAUTHENTICATED) {
          this.setUnauthenticated();
        }
      } catch (requestError) {
        if (appVersion !== this.appVersion || lifetime.signal.aborted) return;
        this.clearAuthenticatedState();
        this.authState = AUTH_STATES.ERROR;
        this.setPageNotice(NOTICE_KINDS.ERROR, COPY.requestFailed);
        dispatchManagementReady();
        this.recordLoadFailure(requestError);
      }
    },

    async loadApp() {
      if (this.appLoadPromise) {
        return this.appLoadPromise;
      }
      this.appLoadPromise = this.loadAppOnce();
      try {
        await this.appLoadPromise;
      } finally {
        this.appLoadPromise = null;
      }
    },

    async loadAuthenticatedApp() {
      if (this.authState === AUTH_STATES.AUTHENTICATED || this.authState === AUTH_STATES.ERROR) {
        await dispatchManagementReady();
        return;
      }
      this.authState = AUTH_STATES.LOADING;
      await this.loadApp();
      if (this.authState === AUTH_STATES.LOADING && readMprUIAuthStatus() === AUTH_STATES.AUTHENTICATED) {
        await this.loadApp();
      }
    },

    async loadAppOnce() {
      const appVersion = this.appVersion;
      if (this.accountRequestController) {
        this.accountRequestController.abort();
      }
      const accountRequestController = new AbortController();
      this.accountRequestController = accountRequestController;
      this.busy = true;
      try {
        const loadedAccount = await fetchAccount(accountRequestController.signal);
        if (!this.canApplyAuthenticatedApp(appVersion)) {
          return;
        }
        this.account = loadedAccount;
        this.tenants = loadedAccount.tenants;
        applyUserMenuItems(Boolean(loadedAccount.user.is_admin));
        consecutiveLoadFailures = 0;
        this.loadRecoveryPending = false;
        this.authState = AUTH_STATES.AUTHENTICATED;
        if (this.authState === AUTH_STATES.AUTHENTICATED) {
          await this.loadUsageSummary();
          this.startAutoRefresh();
        }
      } catch (requestError) {
        if (!isAbortError(requestError) && this.canApplyAuthenticatedApp(appVersion)) {
          this.clearAuthenticatedState();
          this.authState = AUTH_STATES.ERROR;
          this.setPageNotice(NOTICE_KINDS.ERROR, profileFailureMessage(requestError));
          this.recordLoadFailure(requestError);
        }
      } finally {
        if (this.accountRequestController === accountRequestController) {
          this.accountRequestController = null;
        }
        this.busy = false;
        dispatchManagementReady();
      }
    },

    /**
     * @param {number} appVersion
     * @returns {boolean}
     */
    canApplyAuthenticatedApp(appVersion) {
      return (
        this.appVersion === appVersion &&
        readMprUIAuthStatus() === AUTH_STATES.AUTHENTICATED
      );
    },

    /**
     * @param {number} appVersion
     * @param {string} tenantID
     * @returns {boolean}
     */
    canApplySettingsTenant(appVersion, tenantID) {
      return this.canApplyAuthenticatedApp(appVersion) && this.settingsTenantID === tenantID;
    },

    setUnauthenticated() {
      if (this.authState === AUTH_STATES.UNAUTHENTICATED) {
        return;
      }
      consecutiveLoadFailures = 0;
      this.clearAuthenticatedState();
      this.authState = AUTH_STATES.UNAUTHENTICATED;
      window.location.replace(PUBLIC_SITE_PATH);
    },

    clearAuthenticatedState() {
      pendingRecovery = null;
      this.loadRecoveryPending = false;
      if (recoveryTimer !== null) {
        window.clearTimeout(recoveryTimer);
        recoveryTimer = null;
      }
      this.appVersion += 1;
      this.stopAutoRefresh();
      if (this.accountRequestController) {
        this.accountRequestController.abort();
        this.accountRequestController = null;
      }
      if (this.tenantRequestController) {
        this.tenantRequestController.abort();
        this.tenantRequestController = null;
      }
      if (this.usageRequestController) {
        this.usageRequestController.abort();
        this.usageRequestController = null;
      }
      if (this.usageDetailsRequestController) {
        this.usageDetailsRequestController.abort();
        this.usageDetailsRequestController = null;
      }
      if (this.tenantLifetimeController) {
        this.tenantLifetimeController.abort();
        this.tenantLifetimeController = null;
      }
      this.selectedUsageInterval = DEFAULT_USAGE_INTERVAL;
      this.selectedUsageTenantID = EMPTY_STRING;
      this.resetUsageBreakdownViews();
      this.clearNotice();
      this.profile = null;
      this.providers = [];
      this.defaults = emptyDefaults();
      this.clearUsageState();
      this.account = null;
      this.tenants = [];
      this.settingsTenantID = EMPTY_STRING;
      this.adminUsers = [];
      this.dashboardView = DASHBOARD_VIEWS.USAGE;
      applyUserMenuItems(false);
    },
  });
}

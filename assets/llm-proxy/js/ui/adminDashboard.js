// @ts-check

import {
  COPY,
  DASHBOARD_VIEWS,
  NOTICE_KINDS,
} from "../constants.js?v=20261202connections";
import { fetchAdminUsers } from "../core/backendClient.js?v=20261202connections";
import { formatNumber } from "./usageFailurePresentation.js?v=20261202connections";
import { successRateLabel, tokenTotalLabel } from "./usagePresentation.js?v=20261202connections";

/** @typedef {ReturnType<typeof import("./managementApplicationState.js").createManagementApplicationState>} ManagementApplicationState */
/** @typedef {ManagementApplicationState & {
 *   clearUsageDetails: (restoreFocus: boolean) => void,
 *   setPageNotice: (kind: string, message: string) => void
 * }} AdminDashboardHost */

/**
 * @template {object} Responsibility
 * @param {Responsibility & ThisType<AdminDashboardHost & Responsibility>} responsibility
 * @returns {Responsibility}
 */
function adminDashboardResponsibility(responsibility) {
  return responsibility;
}

/** Create administrator usage-dashboard behavior and presentation. */
export function createAdminDashboardResponsibility() {
  return adminDashboardResponsibility({
    get isAdmin() {
      return Boolean(this.account && this.account.user.is_admin);
    },

    get hasAdminUsers() {
      return this.adminUsers.length > 0;
    },

    async loadAdminUsers() {
      if (!this.isAdmin) {
        return;
      }
      this.busy = true;
      try {
        const adminUsersResponse = await fetchAdminUsers();
        this.adminUsers = adminUsersResponse.users;
      } catch (requestError) {
        this.adminUsers = [];
        this.setPageNotice(NOTICE_KINDS.ERROR, COPY.requestFailed);
      } finally {
        this.busy = false;
      }
    },

    async openAdminDashboard() {
      if (!this.isAdmin) {
        return;
      }
      this.clearUsageDetails(false);
      this.dashboardView = DASHBOARD_VIEWS.ADMIN;
      await this.loadAdminUsers();
    },

    openUsageDashboard() {
      this.dashboardView = DASHBOARD_VIEWS.USAGE;
    },

    /**
     * @param {import("../types.d.js").ManagementAdminUser} adminUser
     * @returns {string}
     */
    adminUserLabel(adminUser) {
      return adminUser.user.email || adminUser.user.display_name || adminUser.user.id || COPY.adminUserFallback;
    },

    /**
     * @param {{ usage: import("../types.d.js").ManagementAdminUsageSummary }} adminTenant
     * @returns {string}
     */
    adminTenantRequests(adminTenant) {
      return formatNumber(adminTenant.usage.totals.requests);
    },

    /**
     * @param {{ usage: import("../types.d.js").ManagementAdminUsageSummary }} adminTenant
     * @returns {string}
     */
    adminTenantTokens(adminTenant) {
      return tokenTotalLabel(adminTenant.usage.totals);
    },

    /**
     * @param {{ usage: import("../types.d.js").ManagementAdminUsageSummary }} adminTenant
     * @returns {string}
     */
    adminTenantSuccessRate(adminTenant) {
      return successRateLabel(adminTenant.usage.totals);
    },
  });
}

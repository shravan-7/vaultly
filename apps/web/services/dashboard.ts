import { apiClient } from "./api-client";
import type {
  ApiResponse,
  DashboardActivity,
  DashboardAttention,
  DashboardInsights,
  DashboardSummary,
  DashboardUpcoming,
} from "@/types";

/** The browser's, so the API starts days when the reader does. */
const timeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

export const dashboardService = {
  /** The dashboard's counts in the effective workspace, in one call. */
  async summary(): Promise<DashboardSummary> {
    const response = await apiClient.get<ApiResponse<DashboardSummary>>("/dashboard");
    return response.data.data as DashboardSummary;
  },

  /** What needs doing, in the vaults the caller can open. */
  async attention(): Promise<DashboardAttention> {
    const response = await apiClient.get<ApiResponse<DashboardAttention>>("/dashboard/attention");
    return response.data.data as DashboardAttention;
  },

  /** How much was done with secrets in the last days, where the browser is. */
  async activity(days: number): Promise<DashboardActivity> {
    const response = await apiClient.get<ApiResponse<DashboardActivity>>("/dashboard/activity", {
      params: { days, timeZone: timeZone() },
    });
    return response.data.data as DashboardActivity;
  },

  /** What the next 30 days bring, in the vaults the caller can open. */
  async upcoming(): Promise<DashboardUpcoming> {
    const response = await apiClient.get<ApiResponse<DashboardUpcoming>>("/dashboard/upcoming");
    return response.data.data as DashboardUpcoming;
  },

  /** What stands out in the audit log, and who can open what. */
  async insights(): Promise<DashboardInsights> {
    const response = await apiClient.get<ApiResponse<DashboardInsights>>("/dashboard/insights", {
      params: { timeZone: timeZone() },
    });
    return response.data.data as DashboardInsights;
  },
};

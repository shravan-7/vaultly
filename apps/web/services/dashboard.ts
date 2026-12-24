import { apiClient } from "./api-client";
import type {
  ApiResponse,
  DashboardActivity,
  DashboardAttention,
  DashboardSummary,
  DashboardUpcoming,
} from "@/types";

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
      params: { days, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone },
    });
    return response.data.data as DashboardActivity;
  },

  /** What the next 30 days bring, in the vaults the caller can open. */
  async upcoming(): Promise<DashboardUpcoming> {
    const response = await apiClient.get<ApiResponse<DashboardUpcoming>>("/dashboard/upcoming");
    return response.data.data as DashboardUpcoming;
  },
};

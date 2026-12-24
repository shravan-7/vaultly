import { apiClient } from "./api-client";
import type { ApiResponse, DashboardAttention, DashboardSummary } from "@/types";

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
};

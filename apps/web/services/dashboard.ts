import { apiClient } from "./api-client";
import type { ApiResponse, DashboardSummary } from "@/types";

export const dashboardService = {
  /** The dashboard's counts in the effective workspace, in one call. */
  async summary(): Promise<DashboardSummary> {
    const response = await apiClient.get<ApiResponse<DashboardSummary>>("/dashboard");
    return response.data.data as DashboardSummary;
  },
};

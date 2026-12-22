import { apiClient } from "./api-client";
import type { ApiResponse } from "@/types";

/** How a delivery's body is written (Slice 10.3). */
export type WebhookFormat = "json" | "slack" | "discord" | "teams";

export type WebhookDeliveryStatus = "pending" | "delivered" | "failed";

/** A webhook (Slice 10.2). Its URL is shown only as its host: the rest may be a credential. */
export interface Webhook {
  id: string;
  name: string;
  /** Newer servers may add more. */
  format: WebhookFormat;
  host: string;
  events: string[];
  enabled: boolean;
  /** Why Vaultly turned it off; null when a person did, or it's on. */
  disabledReason: "failing" | "gone" | null;
  failingSince: string | null;
  lastStatus: WebhookDeliveryStatus | null;
  lastDeliveryAt: string | null;
  createdByName: string;
  createdAt: string;
}

export interface WebhookDelivery {
  id: string;
  event: string;
  status: WebhookDeliveryStatus;
  attempts: number;
  nextAttemptAt: string | null;
  lastAttemptAt: string | null;
  responseStatus: number | null;
  responseBody: string;
  error: string;
  durationMs: number | null;
  createdAt: string;
}

export interface WebhookDetail extends Webhook {
  deliveries: WebhookDelivery[];
}

export type CreatedWebhook = Webhook & { secret: string | null };

export interface WebhookInput {
  name: string;
  /** Can't be changed later. */
  format: WebhookFormat;
  url: string;
  events: string[];
}

export type WebhookChanges = Partial<Omit<WebhookInput, "format">> & { enabled?: boolean };

const path = (id: string, rest = "") => `/webhooks/${encodeURIComponent(id)}${rest}`;

/** Webhooks. Workspace-scoped; creating, changing and rotating need recent re-verification. */
export const webhookService = {
  async list(): Promise<Webhook[]> {
    const response = await apiClient.get<ApiResponse<{ webhooks: Webhook[] }>>("/webhooks");
    return response.data.data?.webhooks ?? [];
  },

  async get(id: string): Promise<WebhookDetail> {
    const response = await apiClient.get<ApiResponse<WebhookDetail>>(path(id));
    return response.data.data as WebhookDetail;
  },

  /** The signing secret is returned this once; null for a chat format, which isn't signed. */
  async create(input: WebhookInput): Promise<CreatedWebhook> {
    const response = await apiClient.post<ApiResponse<CreatedWebhook>>("/webhooks", input);
    return response.data.data as CreatedWebhook;
  },

  async update(id: string, changes: WebhookChanges) {
    const response = await apiClient.patch<ApiResponse<Webhook>>(path(id), changes);
    return response.data.data as Webhook;
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(path(id));
  },

  /** The new signing secret, returned this once. */
  async rotateSecret(id: string): Promise<string> {
    const response = await apiClient.post<ApiResponse<{ secret: string }>>(
      path(id, "/rotate-secret"),
    );
    return (response.data.data as { secret: string }).secret;
  },

  async test(id: string): Promise<void> {
    await apiClient.post(path(id, "/test"));
  },

  async redeliver(id: string, deliveryId: string): Promise<void> {
    await apiClient.post(path(id, `/deliveries/${encodeURIComponent(deliveryId)}/redeliver`));
  },
};

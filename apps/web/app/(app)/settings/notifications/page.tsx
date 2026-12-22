import type { Metadata } from "next";
import { NotificationSettings } from "@/components/account/notification-settings";

/**
 * Notification Settings - which notifications also come by email, per kind
 * (Slice 10.1).
 */
export const metadata: Metadata = { title: "Notifications" };

export default function NotificationSettingsPage() {
  return <NotificationSettings />;
}

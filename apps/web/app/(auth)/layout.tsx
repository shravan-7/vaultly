/**
 * Auth Layout - Authentication pages (login, register, magic link)
 *
 * This layout provides a centered card layout for authentication flows.
 * Pages within this route group use Client Components for form interactions.
 *
 * @see apps/web/app/(auth)/login/page.tsx - Login page
 * @see apps/web/app/(auth)/register/page.tsx - Registration page
 */
export default function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div className="bg-background flex min-h-screen flex-col items-center justify-center p-4">
      <div className="w-full max-w-md">{children}</div>
    </div>
  );
}

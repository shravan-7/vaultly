/**
 * Auth Layout - Authentication pages (signin, signup, magic link)
 *
 * This layout provides a centered card layout for authentication flows.
 * Pages within this route group use Client Components for form interactions.
 *
 * @see apps/web/app/(auth)/signin/page.tsx - Login page
 * @see apps/web/app/(auth)/signup/page.tsx - Registration page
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

import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function SignInPage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />

      <main className="flex flex-1 items-center justify-center px-4">
        <div className="w-full max-w-md">
          <div className="mb-8 text-center">
            <h1 className="mb-2 text-2xl font-semibold">Sign in to Vaultly</h1>
            <p className="text-muted-foreground">Welcome back</p>
          </div>

          <div className="border-border bg-card rounded-xl border p-8">
            <form className="space-y-6">
              <div>
                <label
                  htmlFor="email"
                  className="mb-2 block text-sm font-medium"
                >
                  Email
                </label>
                <input
                  type="email"
                  id="email"
                  name="email"
                  autoComplete="email"
                  required
                  className="border-border bg-background focus-visible:ring-accent/50 focus-visible:ring-offset-background w-full rounded-lg border px-4 py-3 text-sm focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                  placeholder="you@example.com"
                />
              </div>

              <div>
                <label
                  htmlFor="password"
                  className="mb-2 block text-sm font-medium"
                >
                  Password
                </label>
                <input
                  type="password"
                  id="password"
                  name="password"
                  autoComplete="current-password"
                  required
                  className="border-border bg-background focus-visible:ring-accent/50 focus-visible:ring-offset-background w-full rounded-lg border px-4 py-3 text-sm focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                  placeholder="••••••••"
                />
              </div>

              <div className="flex items-center justify-between">
                <label className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    name="remember"
                    className="border-border bg-background rounded"
                  />
                  <span>Remember me</span>
                </label>
                <a href="#" className="text-accent text-sm hover:underline">
                  Forgot password?
                </a>
              </div>

              <button
                type="submit"
                className="bg-accent text-accent-foreground hover:bg-accent-hover focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-6 text-sm font-medium transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
              >
                Sign in
              </button>
            </form>

            <div className="mt-6 text-center text-sm">
              <span className="text-muted-foreground">
                Don&apos;t have an account?
              </span>{" "}
              <a href="/signup" className="text-accent hover:underline">
                Sign up
              </a>
            </div>
          </div>
        </div>
      </main>

      <MarketingFooter />
    </div>
  );
}

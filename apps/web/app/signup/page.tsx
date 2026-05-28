import { MarketingHeader, MarketingFooter } from "@/components/marketing";

export default function SignUpPage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      <MarketingHeader />

      <main className="flex flex-1 items-center justify-center px-4">
        <div className="w-full max-w-md">
          <div className="mb-8 text-center">
            <h1 className="mb-2 text-2xl font-semibold">
              Create your Vaultly account
            </h1>
            <p className="text-muted-foreground">
              Start securing your secrets today
            </p>
          </div>

          <div className="border-border bg-card rounded-xl border p-8">
            <form className="space-y-6">
              <div>
                <label
                  htmlFor="name"
                  className="mb-2 block text-sm font-medium"
                >
                  Full name
                </label>
                <input
                  type="text"
                  id="name"
                  name="name"
                  autoComplete="name"
                  required
                  className="border-border bg-background focus-visible:ring-accent/50 focus-visible:ring-offset-background w-full rounded-lg border px-4 py-3 text-sm focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                  placeholder="Jane Doe"
                />
              </div>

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
                  autoComplete="new-password"
                  required
                  minLength={8}
                  className="border-border bg-background focus-visible:ring-accent/50 focus-visible:ring-offset-background w-full rounded-lg border px-4 py-3 text-sm focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
                  placeholder="••••••••"
                />
                <p className="text-muted-foreground mt-2 text-xs">
                  Must be at least 8 characters
                </p>
              </div>

              <div>
                <label className="flex items-start gap-2 text-sm">
                  <input
                    type="checkbox"
                    name="terms"
                    required
                    className="border-border bg-background mt-1 rounded"
                  />
                  <span>
                    I agree to the{" "}
                    <a href="/terms" className="text-accent hover:underline">
                      Terms of Service
                    </a>{" "}
                    and{" "}
                    <a href="/privacy" className="text-accent hover:underline">
                      Privacy Policy
                    </a>
                  </span>
                </label>
              </div>

              <button
                type="submit"
                className="bg-accent text-accent-foreground hover:bg-accent-hover focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-6 text-sm font-medium transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none"
              >
                Create account
              </button>
            </form>

            <div className="mt-6 text-center text-sm">
              <span className="text-muted-foreground">
                Already have an account?
              </span>{" "}
              <a href="/signin" className="text-accent hover:underline">
                Sign in
              </a>
            </div>
          </div>

          <p className="text-muted-foreground mt-6 text-center text-xs">
            No credit card required. Start free today.
          </p>
        </div>
      </main>

      <MarketingFooter />
    </div>
  );
}

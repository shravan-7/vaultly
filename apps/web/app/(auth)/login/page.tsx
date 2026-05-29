"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Lock } from "lucide-react";
import { useAuthStore } from "@/lib/auth-store";
import { authService } from "@/lib/auth-service";

const loginSchema = z.object({
  email: z.string().min(1, "Email is required").email("Invalid email address"),
  password: z.string().min(1, "Password is required"),
});

type LoginForm = z.infer<typeof loginSchema>;

export default function LoginPage() {
  const router = useRouter();
  const { setAuth } = useAuthStore();
  const [error, setError] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginForm>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: "",
      password: "",
    },
  });

  const onSubmit = async (data: LoginForm) => {
    setError(null);
    setIsLoading(true);

    try {
      const response = await authService.login(data);

      // Store auth state in memory (refresh token is set by backend as HttpOnly cookie)
      setAuth(response.data.accessToken, response.data.user);

      // Redirect to dashboard (app routes have /app prefix per PRD)
      router.push("/app/dashboard");
    } catch (err) {
      const errorCode = authService.getErrorCode(err);
      if (errorCode === "email_not_verified") {
        setError("Please verify your email before signing in.");
      } else if (errorCode === "invalid_credentials") {
        setError("Invalid email or password.");
      } else if (errorCode === "account_locked") {
        setError(
          "Account temporarily locked due to too many failed attempts. Please try again later."
        );
      } else {
        setError(authService.getErrorMessage(err));
      }
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      {/* Subtle background treatment - emerald accent */}
      <div className="pointer-events-none absolute inset-0 overflow-hidden">
        <div className="bg-accent/5 absolute top-0 -right-20 size-60 rounded-full blur-[80px]"></div>
        <div className="bg-accent/5 absolute -bottom-20 -left-20 size-60 rounded-full blur-[80px]"></div>
      </div>

      <div className="relative flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-md">
          {/* Logo/Brand */}
          <div className="mb-8 flex items-center justify-center gap-3">
            <Link
              href="/"
              className="group flex items-center gap-3 transition-opacity hover:opacity-90"
            >
              <div className="bg-accent text-accent-foreground shadow-accent/20 group-hover:shadow-accent/30 flex size-11 items-center justify-center rounded-xl shadow-lg transition-all">
                <Lock className="size-6" strokeWidth={1.5} />
              </div>
              <span className="text-xl font-semibold tracking-tight">
                Vaultly
              </span>
            </Link>
          </div>

          {/* Header */}
          <div className="mb-8 text-center">
            <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">
              Welcome back
            </h1>
            <p className="text-muted-foreground mt-2 text-base">
              Sign in to your account to continue
            </p>
          </div>

          {/* Error alert */}
          {error && (
            <div className="bg-error/10 border-error/30 text-error mb-6 flex items-start gap-3 rounded-lg border p-4">
              <svg
                className="size-5 shrink-0"
                fill="none"
                stroke="currentColor"
                viewBox="0 0 24 24"
              >
                <circle
                  cx="12"
                  cy="12"
                  r="10"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
                <path
                  d="M12 8v4m0 4h.01"
                  strokeWidth="2.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
              <p className="text-sm leading-relaxed">{error}</p>
            </div>
          )}

          {/* Form */}
          <form onSubmit={handleSubmit(onSubmit)} className="space-y-6">
            {/* Email field */}
            <div className="space-y-2">
              <label
                htmlFor="email"
                className="text-muted-foreground block text-sm font-medium"
              >
                Email
              </label>
              <input
                id="email"
                type="email"
                autoComplete="email"
                disabled={isLoading}
                {...register("email")}
                className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                placeholder="you@example.com"
              />
              {errors.email && (
                <p className="text-error text-sm">{errors.email.message}</p>
              )}
            </div>

            {/* Password field */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <label
                  htmlFor="password"
                  className="text-muted-foreground block text-sm font-medium"
                >
                  Password
                </label>
                <Link
                  href="/forgot-password"
                  className="text-accent hover:text-accent-hover text-sm font-medium transition-colors"
                >
                  Forgot password?
                </Link>
              </div>
              <input
                id="password"
                type="password"
                autoComplete="current-password"
                disabled={isLoading}
                {...register("password")}
                className="border-input bg-card text-foreground focus-visible:ring-accent/50 focus-visible:ring-offset-background placeholder:text-muted-foreground/60 w-full rounded-lg border px-4 py-2.5 text-sm transition-all focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                placeholder="••••••••"
              />
              {errors.password && (
                <p className="text-error text-sm">{errors.password.message}</p>
              )}
            </div>

            {/* Submit button */}
            <button
              type="submit"
              disabled={isLoading}
              className="group bg-accent text-accent-foreground hover:bg-accent-hover hover:shadow-accent/25 active:bg-accent-active focus-visible:ring-accent/50 focus-visible:ring-offset-background inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-6 text-sm font-medium transition-all hover:-translate-y-px hover:shadow-lg focus-visible:ring-2 focus-visible:ring-offset-2 focus-visible:outline-none active:translate-y-0 disabled:pointer-events-none disabled:opacity-50"
            >
              {isLoading ? (
                <>
                  <svg
                    className="size-4 animate-spin"
                    fill="none"
                    viewBox="0 0 24 24"
                  >
                    <circle
                      className="opacity-25"
                      cx="12"
                      cy="12"
                      r="10"
                      stroke="currentColor"
                      strokeWidth="4"
                    />
                    <path
                      className="opacity-75"
                      fill="currentColor"
                      d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                    />
                  </svg>
                  Signing in...
                </>
              ) : (
                "Sign in"
              )}
            </button>
          </form>

          {/* Sign up link */}
          <div className="mt-8 text-center text-sm">
            <span className="text-muted-foreground">
              Don&apos;t have an account?
            </span>{" "}
            <Link
              href="/register"
              className="text-accent hover:text-accent-hover font-medium transition-colors"
            >
              Sign up
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}

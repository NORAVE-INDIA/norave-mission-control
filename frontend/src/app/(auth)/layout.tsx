import { AuthWordmark } from "@/features/auth/components/auth-wordmark";

export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <main id="main" className="flex min-h-dvh flex-col items-center justify-center px-3 py-10 sm:px-4">
      <AuthWordmark />
      <div className="w-full max-w-md border border-border bg-background p-4 duration-500 animate-in fade-in-0 slide-in-from-bottom-2 motion-reduce:animate-none sm:p-8">
        {children}
      </div>
      <p className="mt-6 text-center text-xs text-muted-foreground">Private to the NORAVE team.</p>
    </main>
  );
}

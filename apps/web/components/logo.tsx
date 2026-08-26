import Image from "next/image";

interface LogoProps {
  className?: string;
  size?: number;
  showText?: boolean;
  /** Preload the mark (use once, on the above-the-fold instance). */
  priority?: boolean;
}

export function Logo({ className = "", size = 44, showText = true, priority = false }: LogoProps) {
  return (
    <div className={`flex items-center gap-3 ${className}`}>
      <Image
        src="/logo.svg"
        // Adjacent visible text says "Vaultly"; naming it here too would
        // read twice to screen readers.
        alt={showText ? "" : "Vaultly"}
        width={size}
        height={size}
        className="flex-shrink-0"
        priority={priority}
      />
      {showText && <span className="text-xl font-semibold tracking-tight">Vaultly</span>}
    </div>
  );
}

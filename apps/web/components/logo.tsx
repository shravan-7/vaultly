interface LogoProps {
  className?: string;
  size?: number;
  showText?: boolean;
}

export function Logo({ className = "", size = 44, showText = true }: LogoProps) {
  return (
    <div className={`flex items-center gap-3 ${className}`}>
      <img
        src="/logo.svg"
        // Adjacent visible text says "Vaultly"; naming it here too would
        // read twice to screen readers.
        alt={showText ? "" : "Vaultly"}
        width={size}
        height={size}
        className="flex-shrink-0"
      />
      {showText && <span className="text-xl font-semibold tracking-tight">Vaultly</span>}
    </div>
  );
}

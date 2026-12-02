export function Logo({ light = false }: { light?: boolean }) {
  return (
    <div className="flex items-center gap-2">
      <svg viewBox="0 0 32 32" className="size-8" aria-hidden>
        <rect width="32" height="32" rx="9" fill="#ffc83d" />
        <path d="M9 12h14l-1.4 10.2a2 2 0 0 1-2 1.8h-7.2a2 2 0 0 1-2-1.8L9 12Z" fill="#0b7a3e" />
        <path d="M12.5 12V10.5a3.5 3.5 0 0 1 7 0V12" stroke="#0b7a3e" strokeWidth="2" fill="none" strokeLinecap="round" />
      </svg>
      <span className={`text-lg font-bold tracking-tight ${light ? "text-white" : "text-ink"}`}>
        Bin<span className={light ? "text-accent" : "text-brand"}>Store</span>
      </span>
    </div>
  );
}

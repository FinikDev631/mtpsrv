// Clean Material Design 3 subtle tonal backdrop for mtpsrv (no legacy gramsrv icon field).
export function AppBackground({ className = "" }: { className?: string }) {
  return (
    <div className={`mtpsrv-md3-bg ${className}`.trim()} aria-hidden="true">
      <div className="mtpsrv-md3-glow mtpsrv-md3-glow--a" />
      <div className="mtpsrv-md3-glow mtpsrv-md3-glow--b" />
    </div>
  );
}

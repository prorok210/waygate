export function InlineActivityBadge({
  label,
  compact = false
}: {
  label: string;
  compact?: boolean;
}) {
  return (
    <span
      className={`wg-inline-activity ${compact ? "is-compact" : ""}`.trim()}
      role="status"
      aria-live="polite"
    >
      <svg className="wg-inline-activity-svg" viewBox="0 0 34 12" aria-hidden="true">
        <line className="wg-inline-activity-base" x1="2" y1="6" x2="25" y2="6" />
        <line className="wg-inline-activity-beam" x1="2" y1="6" x2="25" y2="6" />
        <polygon className="wg-inline-activity-head" points="23,2.5 32,6 23,9.5" />
      </svg>
      <span>{label}</span>
    </span>
  );
}

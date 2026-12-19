// Figma brand block: the post-it square with the leaf stroke. Decorative by default, so the
// product name next to it is the accessible label; pass `label` when it stands alone.
export type BrandMarkProps = {
  className?: string;
  /** Accessible name for the mark; omit when the visible name is beside it. */
  label?: string;
};

export function BrandMark({ className, label }: BrandMarkProps) {
  return (
    <svg
      viewBox="0 0 32 32"
      className={className ?? 'size-8 shrink-0'}
      role={label === undefined ? undefined : 'img'}
      aria-label={label}
      aria-hidden={label === undefined ? true : undefined}
    >
      <rect width="32" height="32" rx="8" fill="var(--calango-color-postit)" />
      <path
        d="M8 22c3-1 4-4 7-6s6-1 8-4M19 9l3 3M12 21l-2 3M17 17l1 3"
        fill="none"
        stroke="var(--calango-color-leaf)"
        strokeWidth="2.4"
        strokeLinecap="round"
      />
    </svg>
  );
}

import type { ReactNode, SelectHTMLAttributes } from "react";

import { fieldLook } from "@app/components/TextField";

/**
 * A control and the label that names it, which is also what a click on the words focuses. An
 * error, what is wrong with what was typed, takes the hint's place.
 */
export function Field({
  label,
  hint,
  error,
  className = "",
  children,
}: {
  label: string;
  hint?: string;
  error?: string;
  className?: string;
  children: ReactNode;
}) {
  // The hint outside the label, or a screen reader names the field by its hint as well.
  return (
    <div className={`flex flex-col gap-1 ${className}`}>
      <label className="flex flex-col gap-1">
        <span className="caps text-sm text-muted">{label}</span>
        {children}
      </label>
      {error ? (
        <span className="text-xs text-accent">{error}</span>
      ) : hint ? (
        <span className="text-xs text-faint">{hint}</span>
      ) : null}
    </div>
  );
}

/**
 * The platform's own select, dressed as a field, with its arrow drawn where a field's edge says
 * rather than wherever the platform puts it. h-8 as well as min-h-8: mobile Safari replaces a
 * select's min-height with its own unless it has a height.
 */
export function Select({
  className = "",
  ...props
}: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={`${fieldLook} chevron h-8 pr-8 ${className}`}
      {...props}
    />
  );
}

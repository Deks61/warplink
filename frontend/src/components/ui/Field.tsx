import { type ReactNode } from 'react';

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block space-y-1.5">
      <span className="text-[11px] font-medium text-mute tracking-wide">{label}</span>
      {children}
    </label>
  );
}

export function SectionTitle({
  eyebrow,
  title,
  desc,
  right,
}: {
  eyebrow?: string;
  title: string;
  desc?: string;
  right?: ReactNode;
}) {
  return (
    <div className="flex items-end justify-between gap-4 flex-wrap">
      <div>
        {eyebrow && (
          <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-emerald/90 mb-1">
            {eyebrow}
          </div>
        )}
        <h1 className="text-[20px] font-semibold tracking-tight text-ink leading-tight">{title}</h1>
        {desc && <p className="text-xs text-mute mt-1">{desc}</p>}
      </div>
      {right}
    </div>
  );
}

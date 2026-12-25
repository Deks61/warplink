import { type ReactNode } from 'react';

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block space-y-1.5">
      <span className="text-[13px] font-medium text-mute">{label}</span>
      {children}
    </label>
  );
}

export function SectionTitle({
  title,
  desc,
  right,
}: {
  title: string;
  desc?: string;
  right?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 className="text-[24px] font-semibold tracking-tight text-ink leading-tight">{title}</h1>
        {desc && <p className="text-[14px] text-mute mt-1">{desc}</p>}
      </div>
      {right}
    </div>
  );
}

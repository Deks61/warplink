import { motion } from 'motion/react';

interface ToggleSwitchProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  accent?: 'emerald' | 'crimson' | 'indigo';
}

const ACCENT_BG = {
  emerald: 'bg-emerald border-emerald/70',
  crimson: 'bg-crimson border-crimson/70',
  indigo: 'bg-indigo border-indigo/70',
};

export function ToggleSwitch({
  checked,
  onChange,
  disabled = false,
  accent = 'emerald',
}: ToggleSwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative w-9 h-5 rounded-full border transition-colors shrink-0 disabled:opacity-40 disabled:cursor-not-allowed ${
        checked ? ACCENT_BG[accent] : 'bg-void border-hairlineStrong hover:border-ash'
      }`}
    >
      <motion.span
        layout
        transition={{ type: 'spring', stiffness: 560, damping: 32 }}
        className={`block w-3.5 h-3.5 rounded-full shadow-sm absolute top-[2px] ${
          checked ? 'left-[18px] bg-[#06120c]' : 'left-[2px] bg-mute'
        }`}
      />
    </button>
  );
}

interface ToggleRowProps {
  label: string;
  desc?: string;
  checked: boolean;
  onChange: (next: boolean) => void;
  accent?: 'emerald' | 'crimson' | 'indigo';
}

export function ToggleRow({ label, desc, checked, onChange, accent = 'emerald' }: ToggleRowProps) {
  return (
    <div
      onClick={() => onChange(!checked)}
      className="flex items-center justify-between gap-3 rounded-lg bg-void/60 border border-hairline hover:border-hairlineStrong px-3 py-2.5 cursor-pointer transition-colors"
    >
      <div className="min-w-0">
        <div className="text-xs font-medium text-ink truncate">{label}</div>
        {desc && <div className="text-[11px] text-mute leading-snug mt-0.5">{desc}</div>}
      </div>
      <div onClick={(e) => e.stopPropagation()}>
        <ToggleSwitch checked={checked} onChange={onChange} accent={accent} />
      </div>
    </div>
  );
}

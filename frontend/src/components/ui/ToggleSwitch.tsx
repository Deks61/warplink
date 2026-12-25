import { motion } from 'motion/react';

interface ToggleSwitchProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
}

export function ToggleSwitch({ checked, onChange, disabled = false }: ToggleSwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative w-11 h-6 rounded-full border transition-colors shrink-0 disabled:opacity-40 disabled:cursor-not-allowed ${
        checked
          ? 'bg-[#4C82FB] border-[#4C82FB]'
          : 'bg-[#0E1014] border-white/[0.14] hover:border-white/[0.25]'
      }`}
    >
      <motion.span
        layout
        transition={{ duration: 0.14, ease: [0.25, 1, 0.5, 1] }}
        className={`block w-4 h-4 rounded-full bg-white shadow-sm absolute top-[3px] ${
          checked ? 'left-[22px]' : 'left-[3px]'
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
}

export function ToggleRow({ label, desc, checked, onChange }: ToggleRowProps) {
  return (
    <div
      onClick={() => onChange(!checked)}
      className="flex items-center justify-between gap-4 py-3 cursor-pointer"
    >
      <div className="min-w-0">
        <div className="text-[15px] font-medium text-ink">{label}</div>
        {desc && <div className="text-[13px] text-mute leading-snug mt-0.5">{desc}</div>}
      </div>
      <div onClick={(e) => e.stopPropagation()}>
        <ToggleSwitch checked={checked} onChange={onChange} />
      </div>
    </div>
  );
}

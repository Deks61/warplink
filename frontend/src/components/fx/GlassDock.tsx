import { type ComponentType } from 'react';
import { motion } from 'motion/react';
import { Power } from 'lucide-react';

export interface DockItem<T extends string> {
  id: T;
  label: string;
  icon: ComponentType<{ className?: string }>;
  badge?: number | string;
  accent?: 'emerald' | 'crimson' | 'indigo' | 'amber';
}

interface GlassDockProps<T extends string> {
  items: DockItem<T>[];
  active: T;
  onSelect: (id: T) => void;
  hosting: boolean;
  onToggleHosting: () => void;
}

/**
 * Floating Liquid Glass left dock capsule with spring layoutId highlight.
 */
export function GlassDock<T extends string>({
  items,
  active,
  onSelect,
  hosting,
  onToggleHosting,
}: GlassDockProps<T>) {
  return (
    <div className="relative z-10 shrink-0 p-3 pr-0 flex flex-col">
      <aside className="relative w-[74px] flex-1 rounded-2xl liquid-glass py-3 flex flex-col items-center gap-1.5 overflow-visible">
        <div
          aria-hidden
          className="liquid-specular pointer-events-none absolute top-0 left-3 right-3 h-px opacity-45"
        />

        {items.map((item) => {
          const Icon = item.icon;
          const isActive = active === item.id;
          return (
            <motion.button
              key={item.id}
              type="button"
              onClick={() => onSelect(item.id)}
              whileHover={{ scale: 1.06 }}
              whileTap={{ scale: 0.94 }}
              transition={{ type: 'spring', stiffness: 460, damping: 28 }}
              title={item.label}
              className={`relative w-[60px] py-2 rounded-xl flex flex-col items-center justify-center gap-1 transition-colors ${
                isActive ? 'text-ink' : 'text-mute hover:text-body'
              }`}
            >
              {isActive && (
                <>
                  <motion.div
                    layoutId="dock-active-pill"
                    transition={{ type: 'spring', stiffness: 420, damping: 32 }}
                    className="absolute inset-0 rounded-xl bg-white/[0.08] border border-white/[0.14] shadow-obsidian"
                  />
                  <motion.div
                    layoutId="dock-active-bar"
                    transition={{ type: 'spring', stiffness: 420, damping: 32 }}
                    className="absolute -left-[6px] top-2.5 bottom-2.5 w-[3px] rounded-r-full bg-crimson shadow-glowCrimson"
                  />
                </>
              )}
              <span className="relative z-10">
                <Icon className={`w-[18px] h-[18px] ${isActive ? 'text-crimson' : ''}`} />
                {item.badge !== undefined && item.badge !== 0 && item.badge !== '' && (
                  <span className="absolute -top-1.5 -right-2.5 min-w-[16px] h-4 px-1 rounded-full bg-emerald text-[#04140d] font-mono font-bold text-[9px] flex items-center justify-center leading-none">
                    {item.badge}
                  </span>
                )}
              </span>
              <span className="relative z-10 text-[9.5px] font-medium leading-none tracking-wide">
                {item.label}
              </span>
            </motion.button>
          );
        })}

        <div className="mt-auto pt-2 flex flex-col items-center gap-1.5">
          <motion.button
            type="button"
            whileHover={{ scale: 1.08 }}
            whileTap={{ scale: 0.92 }}
            onClick={onToggleHosting}
            title={hosting ? 'Выключить хостинг' : 'Включить хостинг'}
            className={`relative w-11 h-11 rounded-xl flex items-center justify-center transition-all ${
              hosting
                ? 'bg-crimson/20 text-crimson border border-crimson/50 shadow-glowCrimson'
                : 'bg-white/[0.04] text-mute hover:text-ink border border-white/[0.09] hover:border-white/[0.18]'
            }`}
          >
            {hosting && (
              <span
                aria-hidden
                className="animate-pulse-ring absolute inset-0 rounded-xl border border-crimson/60"
              />
            )}
            <Power className="w-[18px] h-[18px] relative z-10" />
          </motion.button>
          <span className={`text-[9px] font-mono uppercase tracking-wider ${hosting ? 'text-crimson' : 'text-ash'}`}>
            {hosting ? 'live' : 'off'}
          </span>
        </div>
      </aside>
    </div>
  );
}

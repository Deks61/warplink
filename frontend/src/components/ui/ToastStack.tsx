import { AnimatePresence, motion } from 'motion/react';
import { AlertCircle, CheckCircle2, Info, X } from 'lucide-react';
import { SPRING_MODAL, SPRING_TACTILE } from '../fx';

export interface ToastItem {
  id: number;
  kind: 'info' | 'ok' | 'err';
  text: string;
}

export function ToastStack({
  toasts,
  onDismiss,
}: {
  toasts: ToastItem[];
  onDismiss: (id: number) => void;
}) {
  return (
    <div className="fixed bottom-6 right-6 z-50 flex flex-col gap-2 pointer-events-none max-w-sm">
      <AnimatePresence initial={false}>
        {toasts.map((t) => {
          const durationSec = t.kind === 'err' ? 5.5 : 3.5;
          const barColor =
            t.kind === 'err' ? '#E5484D' : t.kind === 'ok' ? '#46C46E' : '#4C82FB';
          return (
            <motion.div
              key={t.id}
              layout
              initial={{ opacity: 0, y: 16, scale: 0.94 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, x: 24, scale: 0.94 }}
              transition={SPRING_MODAL}
              className={`pointer-events-auto relative overflow-hidden rounded-xl px-4 py-3 text-[13.5px] flex items-start gap-2.5 shadow-2xl border bg-[#20242E] ${
                t.kind === 'err'
                  ? 'border-[#E5484D]/50 text-[#FFD5D7]'
                  : t.kind === 'ok'
                  ? 'border-[#3BA55D]/45 text-[#DCFCE7]'
                  : 'border-white/10 text-ink'
              }`}
            >
              <motion.span
                initial={{ scale: 0.5, opacity: 0 }}
                animate={{ scale: 1, opacity: 1 }}
                transition={SPRING_TACTILE}
                className="shrink-0 mt-0.5"
              >
                {t.kind === 'err' ? (
                  <AlertCircle className="w-4 h-4 text-[#E5484D]" />
                ) : t.kind === 'ok' ? (
                  <CheckCircle2 className="w-4 h-4 text-[#46C46E]" />
                ) : (
                  <Info className="w-4 h-4 text-[#4C82FB]" />
                )}
              </motion.span>
              <span className="leading-snug flex-1">{t.text}</span>
              <button
                type="button"
                onClick={() => onDismiss(t.id)}
                className="text-mute hover:text-white transition-colors shrink-0"
              >
                <X className="w-4 h-4" />
              </button>
              <motion.span
                aria-hidden
                className="absolute bottom-0 left-0 right-0 h-[2px] origin-left opacity-70"
                style={{ backgroundColor: barColor }}
                initial={{ scaleX: 1 }}
                animate={{ scaleX: 0 }}
                transition={{ duration: durationSec, ease: 'linear' }}
              />
            </motion.div>
          );
        })}
      </AnimatePresence>
    </div>
  );
}

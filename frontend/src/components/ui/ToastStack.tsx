import { AnimatePresence, motion } from 'motion/react';
import { AlertCircle, CheckCircle2, Info, X } from 'lucide-react';

export interface ToastItem {
  id: number;
  kind: 'info' | 'ok' | 'err';
  text: string;
}

interface ToastStackProps {
  toasts: ToastItem[];
  onDismiss: (id: number) => void;
}

export function ToastStack({ toasts, onDismiss }: ToastStackProps) {
  return (
    <div className="fixed bottom-12 right-5 z-50 flex flex-col gap-2 pointer-events-none max-w-sm">
      <AnimatePresence initial={false}>
        {toasts.map((t) => (
          <motion.div
            key={t.id}
            layout
            initial={{ opacity: 0, y: 14, scale: 0.96 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, x: 24, scale: 0.96 }}
            transition={{ type: 'spring', stiffness: 460, damping: 32 }}
            className={`pointer-events-auto hud-pill rounded-xl px-3.5 py-2.5 text-xs flex items-start gap-2.5 shadow-glass ${
              t.kind === 'err'
                ? 'border-crimson/50 text-[#ffd5d5]'
                : t.kind === 'ok'
                ? 'border-emerald/45 text-[#d1fae5]'
                : 'border-hairlineStrong text-ink'
            }`}
          >
            {t.kind === 'err' ? (
              <AlertCircle className="w-4 h-4 text-crimson shrink-0 mt-0.5" />
            ) : t.kind === 'ok' ? (
              <CheckCircle2 className="w-4 h-4 text-emerald shrink-0 mt-0.5" />
            ) : (
              <Info className="w-4 h-4 text-indigo shrink-0 mt-0.5" />
            )}
            <span className="leading-snug flex-1">{t.text}</span>
            <button
              type="button"
              onClick={() => onDismiss(t.id)}
              className="text-mute hover:text-ink transition-colors shrink-0"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </motion.div>
        ))}
      </AnimatePresence>
    </div>
  );
}

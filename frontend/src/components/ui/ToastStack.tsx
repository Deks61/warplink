import { AnimatePresence, motion } from 'motion/react';
import { AlertCircle, CheckCircle2, Info, X } from 'lucide-react';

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
        {toasts.map((t) => (
          <motion.div
            key={t.id}
            layout
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, x: 16 }}
            transition={{ duration: 0.15 }}
            className={`pointer-events-auto rounded-xl px-4 py-3 text-[13.5px] flex items-start gap-2.5 shadow-2xl border bg-[#20242E] ${
              t.kind === 'err'
                ? 'border-[#E5484D]/50 text-[#FFD5D7]'
                : t.kind === 'ok'
                ? 'border-[#3BA55D]/45 text-[#DCFCE7]'
                : 'border-white/10 text-ink'
            }`}
          >
            {t.kind === 'err' ? (
              <AlertCircle className="w-4 h-4 text-[#E5484D] shrink-0 mt-0.5" />
            ) : t.kind === 'ok' ? (
              <CheckCircle2 className="w-4 h-4 text-[#46C46E] shrink-0 mt-0.5" />
            ) : (
              <Info className="w-4 h-4 text-[#4C82FB] shrink-0 mt-0.5" />
            )}
            <span className="leading-snug flex-1">{t.text}</span>
            <button
              type="button"
              onClick={() => onDismiss(t.id)}
              className="text-mute hover:text-white transition-colors shrink-0"
            >
              <X className="w-4 h-4" />
            </button>
          </motion.div>
        ))}
      </AnimatePresence>
    </div>
  );
}

import { useEffect } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { ClipboardPaste, X } from 'lucide-react';
import { SPRING_MODAL } from '../components/fx';

interface JoinCodeModalProps {
  open: boolean;
  value: string;
  onChange: (v: string) => void;
  busy: boolean;
  onPaste: () => void;
  onSubmit: () => void;
  onClose: () => void;
}

export function JoinCodeModal({
  open,
  value,
  onChange,
  busy,
  onPaste,
  onSubmit,
  onClose,
}: JoinCodeModalProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          onClick={onClose}
          className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex items-center justify-center p-4"
        >
          <motion.div
            initial={{ opacity: 0, scale: 0.94, y: 12 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: 8 }}
            transition={SPRING_MODAL}
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-md rounded-2xl p-6 bg-[#181B22] border border-white/10 shadow-2xl space-y-4"
          >
            <div className="flex items-center justify-between">
              <h2 className="text-[18px] font-semibold text-white">Войти по коду комнаты</h2>
              <button type="button" onClick={onClose} className="text-mute hover:text-white">
                <X className="w-5 h-5" />
              </button>
            </div>
            <p className="text-[14px] text-mute">
              Вставь код или ссылку приглашения, которую прислал друг.
            </p>
            <div className="flex gap-2">
              <input
                autoFocus
                value={value}
                onChange={(e) => onChange(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && value.trim()) onSubmit();
                }}
                placeholder="Вставь код комнаты..."
                className="flex-1 h-11 px-3.5 rounded-xl input-field text-[15px] placeholder:text-ash"
              />
              <button
                type="button"
                onClick={onPaste}
                className="btn-secondary h-11 px-3.5 rounded-xl text-[13px] font-medium flex items-center gap-1.5"
              >
                <ClipboardPaste className="w-4 h-4" />
                Вставить
              </button>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={onClose}
                className="btn-secondary h-10 px-4 rounded-xl text-[14px] font-medium"
              >
                Отмена
              </button>
              <button
                type="button"
                disabled={!value.trim() || busy}
                onClick={onSubmit}
                className="btn-primary h-10 px-5 rounded-xl text-[14px] font-semibold"
              >
                {busy ? 'Подключение...' : 'Подключиться'}
              </button>
            </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

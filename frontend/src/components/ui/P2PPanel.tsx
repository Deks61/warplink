import { useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { Clipboard, Download, FileArchive, Send, Upload, X } from 'lucide-react';
import type { FileOffer, TransferProgress } from '../../types';
import { SPRING_GENTLE, SPRING_MODAL, SPRING_TACTILE } from '../fx';
import { ToggleSwitch } from './ToggleSwitch';

interface P2PPanelProps {
  active: boolean;
  autoClipboard: boolean;
  incomingOffer: FileOffer | null;
  transfer: TransferProgress | null;
  busy: string | null;
  onToggleAutoClipboard: (v: boolean) => void;
  onSendClipboard: () => void;
  onOfferFile: (filePath: string) => void;
  onAcceptOffer: (id: string) => void;
  onRejectOffer: (id: string) => void;
}

export function P2PPanel({
  active,
  autoClipboard,
  incomingOffer,
  transfer,
  busy,
  onToggleAutoClipboard,
  onSendClipboard,
  onOfferFile,
  onAcceptOffer,
  onRejectOffer,
}: P2PPanelProps) {
  const [filePath, setFilePath] = useState('');
  const [dragging, setDragging] = useState(false);

  const handleSend = () => {
    const p = filePath.trim().replace(/^"(.*)"$/, '$1');
    if (!p) return;
    onOfferFile(p);
    setFilePath('');
  };

  const visible = active || Boolean(incomingOffer) || Boolean(transfer);

  return (
    <AnimatePresence initial={false}>
      {visible && (
        <motion.div
          key="p2p-panel"
          initial={{ opacity: 0, y: -10, scale: 0.985 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          exit={{ opacity: 0, y: -8, scale: 0.985 }}
          transition={SPRING_MODAL}
          className="panel-card rounded-2xl p-5 space-y-3.5"
        >
      <div className="flex items-center justify-between gap-3 flex-wrap">
        <div className="flex items-center gap-2.5">
          <FileArchive className="w-4 h-4 text-[#4C82FB]" />
          <span className="text-[15px] font-semibold text-ink">Обмен файлами и буфером</span>
        </div>
        <div className="flex items-center gap-4">
          <label className="flex items-center gap-2 text-[13px] text-mute cursor-pointer">
            <ToggleSwitch checked={autoClipboard} onChange={onToggleAutoClipboard} />
            <span>Авто-буфер</span>
          </label>
          <button
            type="button"
            disabled={!active || busy === 'clip'}
            onClick={onSendClipboard}
            className="btn-secondary h-9 px-3.5 rounded-lg text-[13px] font-medium flex items-center gap-1.5"
          >
            <Clipboard className="w-3.5 h-3.5" />
            Отправить буфер
          </button>
        </div>
      </div>

      {active && (
        <motion.div
          animate={{ scale: dragging ? 1.01 : 1 }}
          transition={SPRING_TACTILE}
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault();
            setDragging(false);
            const f = e.dataTransfer.files?.[0] as (File & { path?: string }) | undefined;
            if (f?.path) setFilePath(f.path);
            else if (f?.name) setFilePath(f.name);
          }}
          className={`rounded-xl border border-dashed p-3 flex items-center gap-2.5 transition-colors ${
            dragging ? 'border-[#4C82FB] bg-[#4C82FB]/10' : 'border-white/10 bg-[#0E1014]'
          }`}
        >
          <Upload className="w-4 h-4 text-ash shrink-0" />
          <input
            value={filePath}
            onChange={(e) => setFilePath(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') handleSend();
            }}
            placeholder="Перетащи файл или вставь путь (например, C:\mods\pack.zip)..."
            className="flex-1 bg-transparent text-[13.5px] text-ink placeholder:text-ash outline-none"
          />
          <button
            type="button"
            disabled={!filePath.trim() || busy === 'file-send'}
            onClick={handleSend}
            className="btn-primary h-9 px-3.5 rounded-lg text-[13px] font-semibold flex items-center gap-1.5"
          >
            <Send className="w-3.5 h-3.5" />
            Отправить
          </button>
        </motion.div>
      )}

      <AnimatePresence>
        {incomingOffer && (
          <motion.div
            initial={{ opacity: 0, y: -4 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            className="rounded-xl bg-[#3BA55D]/12 border border-[#3BA55D]/35 p-3.5 flex items-center justify-between gap-3 flex-wrap"
          >
            <div className="min-w-0">
              <div className="text-[14px] font-semibold text-white truncate">
                {incomingOffer.sender_name} отправляет файл: <span className="text-[#46C46E]">{incomingOffer.name}</span>
              </div>
              <div className="text-[12.5px] text-mute mt-0.5">
                {(incomingOffer.size / (1024 * 1024)).toFixed(2)} МБ
              </div>
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => onAcceptOffer(incomingOffer.id)}
                className="btn-primary h-9 px-3.5 rounded-lg text-[13px] font-semibold flex items-center gap-1.5"
              >
                <Download className="w-3.5 h-3.5" />
                Принять
              </button>
              <button
                type="button"
                onClick={() => onRejectOffer(incomingOffer.id)}
                className="p-2 rounded-lg text-mute hover:text-[#E5484D] hover:bg-white/[0.06]"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
          </motion.div>
        )}
      </AnimatePresence>

      <AnimatePresence>
        {transfer && (
          <motion.div
            initial={{ opacity: 0, y: -4 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            className="rounded-xl bg-[#0E1014] border border-white/[0.07] px-3.5 py-2.5 space-y-2"
          >
            <div className="flex items-center justify-between text-[13px]">
              <span className="text-body truncate">
                {transfer.direction === 'send' ? 'Отправка' : 'Приём'}: {transfer.name}
              </span>
              <span className={transfer.status === 'error' ? 'text-[#E5484D]' : 'text-[#46C46E]'}>
                {Math.round(transfer.percent)}%
              </span>
            </div>
            <div className="h-1.5 rounded-full bg-white/[0.08] overflow-hidden">
              <motion.div
                className={`h-full w-full rounded-full origin-left ${
                  transfer.status === 'error'
                    ? 'bg-[#E5484D]'
                    : transfer.status === 'done'
                    ? 'bg-[#46C46E]'
                    : 'bg-[#4C82FB] wl-shimmer-bar'
                }`}
                initial={{ scaleX: 0 }}
                animate={{ scaleX: Math.max(0.03, Math.min(1, transfer.percent / 100)) }}
                transition={SPRING_GENTLE}
              />
            </div>
          </motion.div>
        )}
      </AnimatePresence>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

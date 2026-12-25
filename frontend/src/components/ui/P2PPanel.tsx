import { useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { Clipboard, Download, FileArchive, Send, Upload, X } from 'lucide-react';
import type { FileOffer, TransferProgress } from '../../types';
import { GlareCard, MagneticButton, SlidingNumber } from '../fx';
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

  if (!active && !incomingOffer && !transfer) {
    return null;
  }

  return (
    <GlareCard tilt={false} glareColor="rgba(99, 102, 241, 0.08)" className="p-4 space-y-3">
      <div className="flex items-center justify-between gap-3 flex-wrap">
        <div className="flex items-center gap-2">
          <FileArchive className="w-4 h-4 text-indigo" />
          <span className="text-xs font-semibold text-ink">P2P Буфер обмена и файлы</span>
          <span className="text-[10px] font-mono px-1.5 py-0.5 rounded bg-indigo/15 text-[#c7d2fe]">
            :8081 • X-Token
          </span>
        </div>
        <div className="flex items-center gap-3">
          <label className="flex items-center gap-2 text-[11px] text-mute cursor-pointer">
            <ToggleSwitch checked={autoClipboard} onChange={onToggleAutoClipboard} accent="indigo" />
            <span>Авто-буфер</span>
          </label>
          <MagneticButton
            variant="ghost"
            disabled={!active || busy === 'clip'}
            onClick={onSendClipboard}
            className="px-3 py-1.5 text-[11px]"
          >
            <Clipboard className="w-3 h-3" />
            Отправить буфер
          </MagneticButton>
        </div>
      </div>

      {active && (
        <div
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault();
            setDragging(false);
            const f = e.dataTransfer.files?.[0] as (File & { path?: string }) | undefined;
            if (f?.path) {
              setFilePath(f.path);
            } else if (f?.name) {
              setFilePath(f.name);
            }
          }}
          className={`rounded-xl border border-dashed p-3 flex items-center gap-2 transition-colors ${
            dragging ? 'border-indigo bg-indigo/10' : 'border-hairline bg-void/55'
          }`}
        >
          <Upload className="w-4 h-4 text-ash shrink-0" />
          <input
            value={filePath}
            onChange={(e) => setFilePath(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') handleSend();
            }}
            placeholder="Перетащи файл или вставь путь (C:\mods\pack.zip)..."
            className="flex-1 bg-transparent text-xs font-mono text-ink placeholder:text-ash outline-none"
          />
          <MagneticButton
            variant="indigo"
            disabled={!filePath.trim() || busy === 'file-send'}
            onClick={handleSend}
            className="px-3 py-1.5 text-[11px]"
          >
            <Send className="w-3 h-3" />
            Отправить
          </MagneticButton>
        </div>
      )}

      <AnimatePresence>
        {incomingOffer && (
          <motion.div
            initial={{ opacity: 0, y: -6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            className="rounded-xl bg-emerald/10 border border-emerald/35 p-3 flex items-center justify-between gap-3 flex-wrap"
          >
            <div className="min-w-0">
              <div className="text-xs font-semibold text-ink truncate">
                {incomingOffer.sender_name} отправляет файл: <span className="font-mono text-emerald">{incomingOffer.name}</span>
              </div>
              <div className="text-[10.5px] font-mono text-mute mt-0.5">
                {(incomingOffer.size / (1024 * 1024)).toFixed(2)} МБ • SHA-256: {incomingOffer.sha256.slice(0, 12)}...
              </div>
            </div>
            <div className="flex items-center gap-1.5">
              <MagneticButton variant="emerald" onClick={() => onAcceptOffer(incomingOffer.id)} className="px-3 py-1.5 text-[11px]">
                <Download className="w-3 h-3" />
                Принять
              </MagneticButton>
              <button
                type="button"
                onClick={() => onRejectOffer(incomingOffer.id)}
                className="p-1.5 rounded-lg text-mute hover:text-crimson hover:bg-crimson/15"
              >
                <X className="w-3.5 h-3.5" />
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
            className="rounded-lg bg-void/70 border border-hairline px-3 py-2 space-y-1.5"
          >
            <div className="flex items-center justify-between text-[11px] font-mono">
              <span className="text-body truncate">
                {transfer.direction === 'send' ? 'Отправка' : 'Приём'}: {transfer.name}
              </span>
              <SlidingNumber value={Math.round(transfer.percent)} suffix="%" className={transfer.status === 'error' ? 'text-crimson' : 'text-emerald'} />
            </div>
            <div className="h-1 rounded-full bg-card overflow-hidden">
              <motion.div
                className={`h-full rounded-full ${transfer.status === 'error' ? 'bg-crimson' : 'bg-emerald'}`}
                animate={{ width: `${Math.max(3, Math.min(100, transfer.percent))}%` }}
              />
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </GlareCard>
  );
}

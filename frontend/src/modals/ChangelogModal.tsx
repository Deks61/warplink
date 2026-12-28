import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { ArrowUpCircle, ExternalLink, RefreshCw, WifiOff, X } from 'lucide-react';
import { AppAPI } from '../api';
import type { ChangelogResponse, UpdateInfo } from '../types';
import { SPRING_GENTLE, SPRING_MODAL } from '../components/fx';

interface ChangelogModalProps {
  open: boolean;
  onClose: () => void;
  updateInfo: UpdateInfo | null;
  updating: boolean;
  onApplyUpdate: () => void;
}

function renderNotes(notes: string) {
  const lines = (notes || '')
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);
  if (lines.length === 0) {
    return <p className="text-[13.5px] text-mute">Описание изменений не указано.</p>;
  }
  return (
    <ul className="space-y-1.5">
      {lines.map((line, i) => {
        const isHeading = /^#{1,4}\s+/.test(line);
        if (isHeading) {
          return (
            <li key={i} className="text-[13px] font-semibold text-white pt-2">
              {line.replace(/^#{1,4}\s+/, '')}
            </li>
          );
        }
        return (
          <li key={i} className="text-[13.5px] text-body flex items-start gap-2.5 leading-relaxed">
            <span className="mt-2 w-1.5 h-1.5 rounded-full bg-[#4C82FB] shrink-0" />
            <span>{line.replace(/^[-*•]\s*/, '')}</span>
          </li>
        );
      })}
    </ul>
  );
}

export function ChangelogModal({
  open,
  onClose,
  updateInfo,
  updating,
  onApplyUpdate,
}: ChangelogModalProps) {
  const [data, setData] = useState<ChangelogResponse | null>(null);
  const [loading, setLoading] = useState(false);

  const load = async () => {
    setLoading(true);
    try {
      setData(await AppAPI.getChangelog());
    } catch (e) {
      setData({
        current_version: updateInfo?.current_version || 'v0.9.0',
        source: 'embedded',
        releases: [],
        error: String(e),
      });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (open) void load();
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          onClick={onClose}
          className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex items-center justify-center p-5"
        >
          <motion.div
            initial={{ opacity: 0, scale: 0.94, y: 12 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: 8 }}
            transition={SPRING_MODAL}
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl max-h-[82vh] rounded-2xl bg-[#181B22] border border-white/10 shadow-2xl flex flex-col overflow-hidden"
          >
            <div className="px-6 py-4 border-b border-white/[0.07] flex items-center justify-between gap-3">
              <div>
                <div className="text-[17px] font-semibold text-white flex items-center gap-2">
                  <span>Список изменений</span>
                  {data?.source === 'embedded' && (
                    <span className="inline-flex items-center gap-1 text-[11px] px-2 py-0.5 rounded bg-[#E5A00D]/15 text-[#E5A00D]">
                      <WifiOff className="w-3 h-3" />
                      оффлайн
                    </span>
                  )}
                </div>
                <div className="text-[13px] text-mute">
                  WarpLink {data?.current_version || updateInfo?.current_version || 'v0.9.0'}
                </div>
              </div>

              <div className="flex items-center gap-2">
                {updateInfo?.available && (
                  <button
                    type="button"
                    onClick={onApplyUpdate}
                    disabled={updating}
                    className="btn-primary h-9 px-3.5 rounded-lg text-[13px] font-semibold flex items-center gap-1.5"
                  >
                    <ArrowUpCircle className="w-4 h-4" />
                    {updating ? 'Обновление...' : `Обновить до ${updateInfo.latest_version}`}
                  </button>
                )}
                <button
                  type="button"
                  onClick={load}
                  disabled={loading}
                  className="p-2 rounded-lg text-mute hover:text-white hover:bg-white/[0.06]"
                >
                  <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
                </button>
                <button
                  type="button"
                  onClick={onClose}
                  className="p-2 rounded-lg text-mute hover:text-white hover:bg-white/[0.06]"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-4">
              {data?.releases.map((rel, idx) => (
                <motion.div
                  key={rel.version}
                  initial={{ opacity: 0, y: 10 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ ...SPRING_GENTLE, delay: Math.min(idx * 0.04, 0.2) }}
                  className={`rounded-xl p-4 border ${
                    rel.is_current
                      ? 'bg-[#4C82FB]/[0.08] border-[#4C82FB]/35'
                      : 'bg-[#13151B] border-white/[0.07]'
                  }`}
                >
                  <div className="flex items-start justify-between gap-3 mb-2">
                    <div>
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="font-mono text-[13px] font-semibold text-white">{rel.version}</span>
                        {rel.is_current && (
                          <span className="text-[11px] font-medium px-2 py-0.5 rounded-full bg-[#4C82FB]/20 text-[#8AB4FF]">
                            Текущая
                          </span>
                        )}
                        {rel.published_at && (
                          <span className="text-[12px] text-ash">{rel.published_at}</span>
                        )}
                      </div>
                      <h3 className="text-[15px] font-semibold text-white mt-1">{rel.title}</h3>
                    </div>
                    {rel.release_url && (
                      <a
                        href={rel.release_url}
                        target="_blank"
                        rel="noreferrer"
                        className="p-1.5 rounded-lg text-mute hover:text-white hover:bg-white/[0.06]"
                      >
                        <ExternalLink className="w-4 h-4" />
                      </a>
                    )}
                  </div>
                  {renderNotes(rel.notes)}
                </motion.div>
              ))}
            </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

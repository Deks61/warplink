import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { ArrowUpCircle, ExternalLink, RefreshCw, Sparkles, WifiOff, X } from 'lucide-react';
import { AppAPI } from '../api';
import type { ChangelogResponse, UpdateInfo } from '../types';
import { MagneticButton } from '../components/fx';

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
    return <p className="text-xs text-mute">Описание изменений не указано.</p>;
  }
  return (
    <ul className="space-y-1.5">
      {lines.map((line, i) => {
        const clean = line.replace(/^[-*•]\s*/, '');
        const isHeading = /^#{1,4}\s+/.test(line);
        if (isHeading) {
          return (
            <li key={i} className="text-[11px] font-semibold uppercase tracking-wider text-emerald/90 pt-1.5">
              {line.replace(/^#{1,4}\s+/, '')}
            </li>
          );
        }
        return (
          <li key={i} className="text-xs text-body flex items-start gap-2 leading-relaxed">
            <span className="mt-1.5 w-1.5 h-1.5 rounded-full bg-emerald/60 shrink-0" />
            <span>{clean}</span>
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
      const res = await AppAPI.getChangelog();
      setData(res);
    } catch (e) {
      setData({
        current_version: updateInfo?.current_version || 'v0.4.0',
        source: 'embedded',
        releases: [],
        error: String(e),
      });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (open) {
      void load();
    }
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
          className="fixed inset-0 z-50 bg-black/70 backdrop-blur-md flex items-center justify-center p-5"
        >
          <motion.div
            initial={{ opacity: 0, scale: 0.94, y: 12 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.95, y: 8 }}
            transition={{ type: 'spring', stiffness: 420, damping: 30 }}
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl max-h-[82vh] rounded-2xl bg-surface/95 border border-hairlineStrong shadow-glass flex flex-col overflow-hidden"
          >
            <div className="px-5 py-4 border-b border-hairline flex items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-9 h-9 rounded-xl bg-emerald/15 border border-emerald/35 flex items-center justify-center text-emerald shrink-0">
                  <Sparkles className="w-4 h-4" />
                </div>
                <div className="min-w-0">
                  <div className="text-sm font-semibold text-ink flex items-center gap-2">
                    <span>Список изменений</span>
                    {data?.source === 'embedded' && (
                      <span className="inline-flex items-center gap-1 text-[10px] font-mono px-1.5 py-0.5 rounded bg-amber/15 text-amber border border-amber/30">
                        <WifiOff className="w-2.5 h-2.5" />
                        оффлайн
                      </span>
                    )}
                  </div>
                  <div className="text-[11px] text-mute font-mono">
                    WarpLink {data?.current_version || updateInfo?.current_version || 'v0.4.0'} • Deks61/warplink
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-2">
                {updateInfo?.available && (
                  <MagneticButton
                    variant="emerald"
                    onClick={onApplyUpdate}
                    disabled={updating}
                    className="px-3 py-1.5 text-xs"
                  >
                    <ArrowUpCircle className="w-3.5 h-3.5" />
                    {updating ? 'Обновляю...' : `Обновить до ${updateInfo.latest_version}`}
                  </MagneticButton>
                )}
                <button
                  type="button"
                  onClick={load}
                  disabled={loading}
                  title="Обновить список"
                  className="p-2 rounded-lg text-mute hover:text-ink hover:bg-white/[0.06] transition-colors"
                >
                  <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
                </button>
                <button
                  type="button"
                  onClick={onClose}
                  className="p-2 rounded-lg text-mute hover:text-ink hover:bg-white/[0.06] transition-colors"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-5 space-y-4">
              {loading && !data && (
                <div className="py-12 text-center text-xs text-mute font-mono">
                  Загрузка релизов с GitHub...
                </div>
              )}

              {data?.error && data.source === 'embedded' && (
                <div className="text-[11px] text-amber bg-amber/10 border border-amber/25 rounded-lg px-3 py-2">
                  Не удалось загрузить с GitHub ({data.error}). Показана встроенная история.
                </div>
              )}

              {data?.releases.map((rel, idx) => {
                const isLatestNew = updateInfo?.available && rel.version === updateInfo.latest_version;
                return (
                  <motion.div
                    key={rel.version}
                    initial={{ opacity: 0, y: 10 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={{ delay: Math.min(idx * 0.04, 0.25) }}
                    className={`rounded-xl p-4 border ${
                      rel.is_current
                        ? 'bg-emerald/[0.05] border-emerald/35'
                        : isLatestNew
                        ? 'bg-indigo/[0.07] border-indigo/40'
                        : 'bg-card/80 border-hairline'
                    }`}
                  >
                    <div className="flex items-start justify-between gap-3 mb-2.5">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="font-mono text-xs font-semibold text-ink px-2 py-0.5 rounded-md bg-white/[0.06] border border-white/[0.08]">
                            {rel.version}
                          </span>
                          {rel.is_current && (
                            <span className="text-[10px] font-mono px-2 py-0.5 rounded-full bg-emerald/20 text-emerald border border-emerald/35">
                              Текущая
                            </span>
                          )}
                          {isLatestNew && (
                            <span className="text-[10px] font-mono px-2 py-0.5 rounded-full bg-indigo/25 text-[#c7d2fe] border border-indigo/40">
                              Новая
                            </span>
                          )}
                          {rel.published_at && (
                            <span className="text-[11px] font-mono text-ash">{rel.published_at}</span>
                          )}
                        </div>
                        <h3 className="text-sm font-semibold text-ink mt-1.5">{rel.title}</h3>
                      </div>

                      {rel.release_url && (
                        <a
                          href={rel.release_url}
                          target="_blank"
                          rel="noreferrer"
                          className="shrink-0 p-1.5 rounded-lg text-mute hover:text-ink hover:bg-white/[0.06] transition-colors"
                          title="Открыть на GitHub"
                        >
                          <ExternalLink className="w-3.5 h-3.5" />
                        </a>
                      )}
                    </div>
                    {renderNotes(rel.notes)}
                  </motion.div>
                );
              })}
            </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

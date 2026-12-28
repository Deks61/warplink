import { motion } from 'motion/react';
import { AlertTriangle, CheckCircle2, RefreshCw, ShieldCheck, Wrench, XCircle } from 'lucide-react';
import type { DoctorReport } from '../types';
import { SlidingNumber, SPRING_GENTLE, SPRING_TACTILE, STAGGER_FAST } from '../components/fx';
import { SectionTitle } from '../components/ui';

interface DoctorViewProps {
  report: DoctorReport | null;
  busy: string | null;
  onRun: () => void;
  onFix: (id: string) => void;
  onFixAll: () => void;
}

export function DoctorView({ report, busy, onRun, onFix, onFixAll }: DoctorViewProps) {
  const fixable = report?.checks.filter((c) => c.status !== 'ok' && c.can_auto_fix).length || 0;

  return (
    <div className="max-w-[820px] mx-auto space-y-6">
      <SectionTitle
        title="Диагностика системы"
        desc="Проверка сети, брандмауэра, Zapret, драйверов и изоляции звука в один клик"
        right={
          <div className="flex items-center gap-2.5">
            {report && (
              <span className="inline-flex items-center gap-1 text-[13px] font-medium px-3 py-1.5 rounded-lg bg-[#181B22] border border-white/[0.08] text-body">
                <SlidingNumber value={report.ok_count} className="text-[#46C46E] font-semibold" />
                <span>/ {report.total_count} в порядке</span>
              </span>
            )}
            <motion.button
              type="button"
              whileTap={{ scale: 0.96 }}
              transition={SPRING_TACTILE}
              disabled={busy === 'doc-run'}
              onClick={onRun}
              className="btn-secondary h-10 px-4 rounded-xl text-[14px] font-medium flex items-center gap-2"
            >
              <RefreshCw className={`w-4 h-4 ${busy === 'doc-run' ? 'animate-spin' : ''}`} />
              Проверить
            </motion.button>
            {fixable > 0 && (
              <motion.button
                type="button"
                whileTap={{ scale: 0.96 }}
                transition={SPRING_TACTILE}
                disabled={busy === 'doc-all'}
                onClick={onFixAll}
                className="btn-primary h-10 px-4 rounded-xl text-[14px] font-semibold flex items-center gap-2"
              >
                <Wrench className="w-4 h-4" />
                Починить всё ({fixable})
              </motion.button>
            )}
          </div>
        }
      />

      {!report ? (
        <div className="panel-card rounded-2xl p-12 text-center space-y-3">
          <motion.div
            animate={{ scale: [1, 1.07, 1] }}
            transition={{ duration: 3.2, repeat: Infinity, ease: 'easeInOut' }}
            className="w-14 h-14 mx-auto rounded-2xl bg-[#4C82FB]/12 border border-[#4C82FB]/25 flex items-center justify-center"
          >
            <ShieldCheck className="w-8 h-8 text-[#4C82FB]" />
          </motion.div>
          <div className="text-[16px] font-semibold text-white">Проверка готова к запуску</div>
          <p className="text-[14px] text-mute max-w-md mx-auto">
            Диагностика полностью безопасна и не меняет систему. Права администратора запрашиваются только при автофиксе брандмауэра.
          </p>
          <div className="pt-2">
            <motion.button
              type="button"
              whileTap={{ scale: 0.96 }}
              transition={SPRING_TACTILE}
              onClick={onRun}
              className="btn-primary h-10 px-5 rounded-xl text-[14px] font-semibold"
            >
              Запустить проверку
            </motion.button>
          </div>
        </div>
      ) : (
        <div className="panel-card rounded-2xl divide-y divide-white/[0.06] overflow-hidden">
          {report.checks.map((c, idx) => (
            <motion.div
              key={c.id}
              initial={{ opacity: 0, y: 8 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ ...SPRING_GENTLE, delay: idx * STAGGER_FAST }}
              className="p-4 flex items-center justify-between gap-4"
            >
              <div className="flex items-start gap-3 min-w-0">
                <motion.span
                  initial={{ scale: 0.5, opacity: 0 }}
                  animate={{ scale: 1, opacity: 1 }}
                  transition={{ ...SPRING_TACTILE, delay: idx * STAGGER_FAST + 0.05 }}
                  className="shrink-0 mt-0.5 inline-flex"
                >
                  {c.status === 'ok' ? (
                    <CheckCircle2 className="w-5 h-5 text-[#46C46E]" />
                  ) : c.status === 'error' ? (
                    <XCircle className="w-5 h-5 text-[#E5484D]" />
                  ) : (
                    <AlertTriangle className="w-5 h-5 text-[#E5A00D]" />
                  )}
                </motion.span>
                <div className="min-w-0">
                  <div className="text-[15px] font-medium text-white flex items-center gap-2 flex-wrap">
                    <span>{c.title}</span>
                    {c.needs_admin && c.status !== 'ok' && (
                      <span className="text-[11px] font-medium px-2 py-0.5 rounded bg-[#E5A00D]/15 text-[#E5A00D]">
                        Нужен UAC
                      </span>
                    )}
                  </div>
                  <p className="text-[13px] text-mute mt-0.5 leading-relaxed">{c.detail}</p>
                </div>
              </div>

              <div className="shrink-0">
                {c.status === 'ok' ? (
                  <span className="text-[13px] font-medium text-[#46C46E]">В порядке</span>
                ) : c.can_auto_fix ? (
                  <motion.button
                    type="button"
                    whileTap={{ scale: 0.96 }}
                    transition={SPRING_TACTILE}
                    disabled={busy === `doc-${c.id}`}
                    onClick={() => onFix(c.id)}
                    className="btn-primary h-9 px-3.5 rounded-lg text-[13px] font-semibold flex items-center gap-1.5"
                  >
                    <Wrench className="w-3.5 h-3.5" />
                    {c.fix_label || 'Починить'}
                  </motion.button>
                ) : (
                  <span className="text-[13px] text-[#E5A00D]">Требует внимания</span>
                )}
              </div>
            </motion.div>
          ))}
        </div>
      )}
    </div>
  );
}

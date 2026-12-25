import { AlertTriangle, CheckCircle2, RefreshCw, ShieldAlert, Stethoscope, Wrench, XCircle } from 'lucide-react';
import type { DoctorReport } from '../types';
import { GlareCard, MagneticButton, SlidingNumber } from '../components/fx';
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
    <div className="space-y-5">
      <SectionTitle
        eyebrow="System Diagnostics"
        title="Диагност (Doctor)"
        desc="Проверяет Radmin VPN, Firewall, Zapret, порты Apollo, Moonlight.ini, драйверы и звук."
        right={
          <div className="flex items-center gap-2">
            {report && (
              <div className="px-3 py-1.5 rounded-lg bg-card border border-hairline text-xs font-mono flex items-center gap-1.5">
                <SlidingNumber value={report.ok_count} className="text-emerald font-semibold" />
                <span className="text-ash">/ {report.total_count} OK</span>
              </div>
            )}
            <MagneticButton variant="ghost" disabled={busy === 'doc-run'} onClick={onRun} className="px-3 py-1.5 text-xs">
              <RefreshCw className={`w-3.5 h-3.5 ${busy === 'doc-run' ? 'animate-spin' : ''}`} />
              Проверить
            </MagneticButton>
            {fixable > 0 && (
              <MagneticButton variant="emerald" disabled={busy === 'doc-all'} onClick={onFixAll} className="px-3.5 py-1.5 text-xs">
                <Wrench className="w-3.5 h-3.5" />
                Починить всё ({fixable})
              </MagneticButton>
            )}
          </div>
        }
      />

      {!report ? (
        <div className="hud-card rounded-xl p-10 text-center">
          <Stethoscope className="w-8 h-8 text-emerald mx-auto mb-2.5" />
          <div className="text-sm font-medium text-ink">Готов продиагностировать систему</div>
          <p className="text-xs text-mute mt-1 mb-4">Проверка полностью безопасна и не требует прав администратора.</p>
          <MagneticButton variant="emerald" onClick={onRun} className="px-5 py-2 text-xs">
            Запустить проверку
          </MagneticButton>
        </div>
      ) : (
        <div className="space-y-2.5">
          {report.checks.map((c) => (
            <GlareCard key={c.id} tilt={false} className="p-4 flex items-center justify-between gap-4">
              <div className="flex items-start gap-3 min-w-0">
                {c.status === 'ok' ? (
                  <CheckCircle2 className="w-4 h-4 text-emerald shrink-0 mt-0.5" />
                ) : c.status === 'error' ? (
                  <XCircle className="w-4 h-4 text-crimson shrink-0 mt-0.5" />
                ) : (
                  <AlertTriangle className="w-4 h-4 text-amber shrink-0 mt-0.5" />
                )}
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-sm font-semibold text-ink">{c.title}</span>
                    {c.needs_admin && c.status !== 'ok' && (
                      <span className="inline-flex items-center gap-1 text-[9.5px] font-mono px-1.5 py-0.5 rounded bg-amber/15 text-amber border border-amber/30">
                        <ShieldAlert className="w-2.5 h-2.5" />
                        UAC
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-mute mt-0.5 leading-relaxed">{c.detail}</p>
                </div>
              </div>

              {c.status !== 'ok' && c.can_auto_fix && (
                <MagneticButton
                  variant={c.needs_admin ? 'crimson' : 'emerald'}
                  disabled={busy === `doc-${c.id}`}
                  onClick={() => onFix(c.id)}
                  className="px-3.5 py-2 text-xs shrink-0"
                >
                  <Wrench className="w-3.5 h-3.5" />
                  {c.fix_label || 'Починить'}
                </MagneticButton>
              )}
            </GlareCard>
          ))}
        </div>
      )}
    </div>
  );
}

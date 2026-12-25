import { CheckCircle2, Download, HardDrive, RefreshCw, XCircle } from 'lucide-react';
import type { AppSnapshot } from '../types';
import { GlareCard, MagneticButton } from '../components/fx';
import { SectionTitle } from '../components/ui';

interface RuntimeViewProps {
  snap: AppSnapshot;
  busy: string | null;
  onRefresh: () => void;
  onInstallMoonlight: () => void;
  onInstallApollo: () => void;
  onInstallSunshine: () => void;
}

function EngineRow({
  name,
  desc,
  installed,
  path,
  active,
  busy,
  onInstall,
}: {
  name: string;
  desc: string;
  installed: boolean;
  path: string;
  active?: boolean;
  busy: boolean;
  onInstall: () => void;
}) {
  return (
    <GlareCard tilt={false} className="p-4 flex items-center justify-between gap-4">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          {installed ? (
            <CheckCircle2 className="w-4 h-4 text-emerald shrink-0" />
          ) : (
            <XCircle className="w-4 h-4 text-ash shrink-0" />
          )}
          <span className="text-sm font-semibold text-ink">{name}</span>
          {active && (
            <span className="text-[10px] font-mono px-2 py-0.5 rounded-full bg-crimson/15 text-crimson border border-crimson/35">
              активный хост
            </span>
          )}
        </div>
        <p className="text-[11px] text-mute mt-1">{desc}</p>
        {path && <div className="text-[10px] font-mono text-ash truncate mt-1">{path}</div>}
      </div>

      <MagneticButton
        variant={installed ? 'ghost' : 'emerald'}
        disabled={busy}
        onClick={onInstall}
        className="px-3.5 py-2 text-xs shrink-0"
      >
        <Download className="w-3.5 h-3.5" />
        {busy ? 'Установка...' : installed ? 'Переустановить' : 'Установить'}
      </MagneticButton>
    </GlareCard>
  );
}

function DriverBadge({ name, installed, desc }: { name: string; installed: boolean; desc: string }) {
  return (
    <div className={`rounded-xl border p-3.5 flex items-center gap-3 ${
      installed
        ? 'bg-emerald/[0.06] border-emerald/35'
        : 'bg-card/70 border-hairline'
    }`}>
      {installed ? (
        <CheckCircle2 className="w-4 h-4 text-emerald shrink-0" />
      ) : (
        <XCircle className="w-4 h-4 text-amber shrink-0" />
      )}
      <div className="min-w-0">
        <div className="text-xs font-semibold text-ink font-mono">{name}</div>
        <div className="text-[10.5px] text-mute mt-0.5">{desc}</div>
      </div>
    </div>
  );
}

export function RuntimeView({
  snap,
  busy,
  onRefresh,
  onInstallMoonlight,
  onInstallApollo,
  onInstallSunshine,
}: RuntimeViewProps) {
  const rt = snap.runtime;
  return (
    <div className="space-y-5">
      <SectionTitle
        eyebrow="Engine Stack"
        title="Компоненты и драйверы"
        desc="Изолированный рантайм Moonlight, Apollo и Sunshine без мусора в системе."
        right={
          <MagneticButton variant="ghost" onClick={onRefresh} disabled={busy === 'refresh'} className="px-3 py-1.5 text-xs">
            <RefreshCw className={`w-3.5 h-3.5 ${busy === 'refresh' ? 'animate-spin' : ''}`} />
            Обновить
          </MagneticButton>
        }
      />

      <div className="space-y-3">
        <EngineRow
          name="Moonlight-qt Portable"
          desc="Клиент стриминга с минимальной задержкой и изолированным portable.dat"
          installed={rt.moonlight_installed}
          path={rt.moonlight_path}
          busy={busy === 'moonlight'}
          onInstall={onInstallMoonlight}
        />
        <EngineRow
          name="Apollo Host"
          desc="Основной хост-движок с живыми правами доступа и поддержкой SudoVDA"
          installed={rt.apollo_installed}
          path={rt.apollo_path}
          active={rt.active_host_engine === 'apollo'}
          busy={busy === 'apollo'}
          onInstall={onInstallApollo}
        />
        <EngineRow
          name="Sunshine Portable"
          desc="Запасной хост-движок без UAC для запуска на любом ПК"
          installed={rt.sunshine_installed}
          path={rt.sunshine_path}
          active={rt.active_host_engine === 'sunshine'}
          busy={busy === 'sunshine'}
          onInstall={onInstallSunshine}
        />
      </div>

      <div className="space-y-2.5">
        <div className="text-[10.5px] font-mono uppercase tracking-[0.14em] text-ash flex items-center gap-1.5">
          <HardDrive className="w-3.5 h-3.5" />
          Системные драйверы
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <DriverBadge
            name="ViGEmBus"
            installed={rt.vigembus_installed}
            desc={rt.vigembus_installed ? 'Установлен — виртуальные геймпады работают' : 'Не найден — нужен для коопа на геймпадах'}
          />
          <DriverBadge
            name="SudoVDA"
            installed={rt.sudovda_installed}
            desc={rt.sudovda_installed ? 'Установлен — доступен виртуальный дисплей' : 'Не найден — нужен для Privacy Mode / SudoVDA'}
          />
        </div>
      </div>
    </div>
  );
}

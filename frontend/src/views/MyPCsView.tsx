import { Copy, Cpu, Monitor, Power, RefreshCw, ShieldAlert } from 'lucide-react';
import type { AppSnapshot } from '../types';
import { DecryptedText, GlareCard, MagneticButton } from '../components/fx';
import { SectionTitle } from '../components/ui';

interface MyPCsViewProps {
  snap: AppSnapshot;
  busy: string | null;
  onToggleHosting: () => void;
  onCopyOwnerToken: () => void;
  onRegenerateOwnerToken: () => void;
  onConnectHost: (deviceId: string) => void;
}

export function MyPCsView({
  snap,
  busy,
  onToggleHosting,
  onCopyOwnerToken,
  onRegenerateOwnerToken,
  onConnectHost,
}: MyPCsViewProps) {
  return (
    <div className="space-y-5">
      <SectionTitle
        eyebrow="Personal Fleet"
        title="Мои ПК"
        desc="Прямой доступ к своим машинам по единому токену владельца без инвайт-кодов."
      />

      <GlareCard glareColor="rgba(99, 102, 241, 0.09)" className="p-5">
        <div className="flex items-start justify-between gap-4 flex-wrap">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className={`w-2 h-2 rounded-full ${snap.hosting ? 'bg-crimson shadow-glowCrimson' : 'bg-ash'}`} />
              <span className="text-sm font-semibold text-ink">{snap.settings.device_name}</span>
              <span className="text-[10px] font-mono px-2 py-0.5 rounded bg-white/[0.05] text-mute">
                этот ПК
              </span>
            </div>
            <div className="text-xs text-mute mt-1 font-mono">
              Порт хоста: <span className="text-body">{snap.settings.host_base_port}</span> • Движок:{' '}
              <span className="text-body">{snap.host_engine || snap.runtime.active_host_engine || 'не запущен'}</span>
            </div>
            {snap.host_error && (
              <div className="mt-2 text-[11px] text-crimson flex items-center gap-1.5">
                <ShieldAlert className="w-3.5 h-3.5 shrink-0" />
                {snap.host_error}
              </div>
            )}
          </div>

          <MagneticButton
            variant={snap.hosting ? 'crimson' : 'emerald'}
            disabled={busy === 'host'}
            onClick={onToggleHosting}
            className="px-4 py-2 text-xs"
          >
            <Power className="w-3.5 h-3.5" />
            {snap.hosting ? 'Выключить хостинг' : 'Включить хостинг'}
          </MagneticButton>
        </div>

        <div className="mt-4 pt-4 border-t border-hairline flex items-center justify-between gap-3 flex-wrap">
          <div className="min-w-0">
            <div className="text-[10px] font-mono uppercase tracking-[0.14em] text-ash">
              Токен владельца (одинаковый на всех своих ПК)
            </div>
            <div className="font-mono text-xs text-body mt-1 truncate">
              <DecryptedText text={snap.settings.owner_token} speedMs={16} />
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onCopyOwnerToken}
              className="px-3 py-1.5 rounded-lg text-xs bg-elevated hover:bg-white/10 text-body hover:text-ink border border-hairline flex items-center gap-1.5 transition-colors"
            >
              <Copy className="w-3.5 h-3.5" />
              Копировать
            </button>
            <button
              type="button"
              disabled={busy === 'regen'}
              onClick={onRegenerateOwnerToken}
              title="Сгенерировать новый токен владельца"
              className="px-3 py-1.5 rounded-lg text-xs bg-void hover:bg-crimson/15 text-mute hover:text-crimson border border-hairline hover:border-crimson/35 flex items-center gap-1.5 transition-colors disabled:opacity-45"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${busy === 'regen' ? 'animate-spin' : ''}`} />
              Сбросить
            </button>
          </div>
        </div>
      </GlareCard>

      {snap.my_hosts.length === 0 ? (
        <div className="hud-card rounded-xl p-10 text-center">
          <Monitor className="w-8 h-8 text-ash mx-auto mb-2.5" />
          <div className="text-sm font-medium text-body">Другие свои ПК пока не в сети</div>
          <p className="text-xs text-ash mt-1 max-w-md mx-auto">
            Установи WarpLink на второй ПК, вставь этот же токен владельца и укажи общий адрес сервера сигналинга.
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
          {snap.my_hosts.map((h) => (
            <GlareCard key={h.device_id} className="p-4 flex flex-col justify-between gap-4">
              <div>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-semibold text-ink truncate">{h.device_name}</span>
                  <span
                    className={`text-[10px] font-mono px-2 py-0.5 rounded-full ${
                      h.online && h.host_ready
                        ? 'bg-emerald/15 text-emerald border border-emerald/35'
                        : 'bg-white/[0.05] text-ash border border-hairline'
                    }`}
                  >
                    {h.online ? (h.host_ready ? 'готов' : 'онлайн') : 'оффлайн'}
                  </span>
                </div>
                <div className="text-[11px] font-mono text-mute mt-1.5 flex items-center gap-1.5">
                  <Cpu className="w-3 h-3 text-ash" />
                  {h.gpu || h.engine_name || 'Apollo / Sunshine'}
                </div>
              </div>
              <MagneticButton
                variant="indigo"
                disabled={!h.online || !h.host_ready || busy === h.device_id}
                onClick={() => onConnectHost(h.device_id)}
                className="w-full py-2 text-xs"
              >
                Подключиться
              </MagneticButton>
            </GlareCard>
          ))}
        </div>
      )}
    </div>
  );
}

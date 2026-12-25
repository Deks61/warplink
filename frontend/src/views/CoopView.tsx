import { motion } from 'motion/react';
import {
  ClipboardPaste,
  Copy,
  Eye,
  Gamepad2,
  Keyboard,
  Monitor,
  MousePointer2,
  Radio,
  Server,
  Shield,
  Volume2,
  X,
} from 'lucide-react';
import type {
  AppSnapshot,
  GuestInfo,
  GuestPermissions,
  PermissionPreset,
} from '../types';
import {
  BorderTrail,
  DecryptedText,
  ElectricBorder,
  GlareCard,
  MagneticButton,
  SlidingNumber,
} from '../components/fx';
import { SectionTitle, ToggleSwitch } from '../components/ui';

const PRESETS: { id: PermissionPreset; label: string; desc: string; icon: typeof Eye }[] = [
  { id: 'view_only', label: 'Просмотр', desc: 'Экран + звук', icon: Eye },
  { id: 'coop_gamepad', label: 'Кооп', desc: 'Экран + геймпад', icon: Gamepad2 },
  { id: 'full_control', label: 'Полный', desc: 'Мышь + клава + пад', icon: Shield },
];

export function GuestLiveRow({
  guest,
  onUpdatePerms,
  onKick,
}: {
  guest: GuestInfo;
  onUpdatePerms: (sessionId: number, perms: GuestPermissions) => void;
  onKick: (sessionId: number) => void;
}) {
  const perms = guest.perms || {
    gamepad: guest.preset !== 'view_only',
    keyboard: guest.preset === 'full_control',
    mouse: guest.preset === 'full_control',
  };

  const toggle = (key: keyof GuestPermissions) => {
    onUpdatePerms(guest.session_id, { ...perms, [key]: !perms[key] });
  };

  const items: { key: keyof GuestPermissions; label: string; icon: typeof Gamepad2 }[] = [
    { key: 'gamepad', label: 'Пад', icon: Gamepad2 },
    { key: 'keyboard', label: 'Клава', icon: Keyboard },
    { key: 'mouse', label: 'Мышь', icon: MousePointer2 },
  ];

  return (
    <motion.div
      layout
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, scale: 0.96 }}
      className="flex items-center justify-between gap-3 rounded-xl bg-void/75 border border-hairline px-3.5 py-2.5 flex-wrap"
    >
      <div className="flex items-center gap-2.5 min-w-0">
        <span className="w-2 h-2 rounded-full bg-emerald shrink-0" />
        <span className="text-xs font-semibold text-ink truncate">{guest.client_name}</span>
        {guest.rtt_ms > 0 && (
          <SlidingNumber value={Math.round(guest.rtt_ms)} suffix="ms" className="text-[10.5px] text-emerald" />
        )}
        <span className="text-[10px] font-mono text-ash uppercase px-1.5 py-0.5 rounded bg-white/[0.04]">
          {guest.route_mode.replace('_', ' ')}
        </span>
      </div>

      <div className="flex items-center gap-1.5 flex-wrap">
        {items.map(({ key, label, icon: Icon }) => {
          const active = perms[key];
          return (
            <button
              key={key}
              type="button"
              disabled={!guest.can_edit_perms}
              onClick={() => toggle(key)}
              className={`px-2.5 py-1 rounded-lg text-[11px] font-medium flex items-center gap-1.5 border transition-all disabled:opacity-45 ${
                active
                  ? 'bg-emerald/15 border-emerald/45 text-emerald'
                  : 'bg-card border-hairline text-mute hover:text-body hover:border-hairlineStrong'
              }`}
            >
              <Icon className="w-3 h-3" />
              {label}
            </button>
          );
        })}
        <button
          type="button"
          onClick={() => onKick(guest.session_id)}
          title="Отключить гостя"
          className="ml-1 p-1.5 rounded-lg text-mute hover:text-crimson hover:bg-crimson/15 border border-transparent hover:border-crimson/35 transition-colors"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>
    </motion.div>
  );
}

interface CoopViewProps {
  snap: AppSnapshot;
  busy: string | null;
  joinInput: string;
  setJoinInput: (v: string) => void;
  selectedPreset: PermissionPreset;
  setSelectedPreset: (p: PermissionPreset) => void;
  onJoinRoom: () => void;
  onPasteInvite: () => void;
  onCreateRoom: () => void;
  onCloseRoom: () => void;
  onSetRoomPreset: (p: PermissionPreset) => void;
  onCopyInvite: () => void;
  onStartLocalServer: () => void;
  onStopLocalServer: () => void;
  onSetEchoCancel: (enabled: boolean) => void;
  onUpdateGuestPerms: (sessionId: number, perms: GuestPermissions) => void;
  onKickGuest: (sessionId: number) => void;
}

export function CoopView({
  snap,
  busy,
  joinInput,
  setJoinInput,
  selectedPreset,
  setSelectedPreset,
  onJoinRoom,
  onPasteInvite,
  onCreateRoom,
  onCloseRoom,
  onSetRoomPreset,
  onCopyInvite,
  onStartLocalServer,
  onStopLocalServer,
  onSetEchoCancel,
  onUpdateGuestPerms,
  onKickGuest,
}: CoopViewProps) {
  const isLocalActive = snap.local_server.running;

  return (
    <div className="space-y-5">
      <SectionTitle
        eyebrow="Spatial Session Hub"
        title="Кооп и шеринг экрана"
        desc="Прямое P2P-подключение через Radmin VPN или твой VPS без ограничений."
        right={
          <button
            type="button"
            disabled={busy === 'local'}
            onClick={isLocalActive ? onStopLocalServer : onStartLocalServer}
            className={`px-3 py-1.5 rounded-lg text-xs font-mono flex items-center gap-2 border transition-all ${
              isLocalActive
                ? 'bg-emerald/12 border-emerald/40 text-emerald hover:bg-emerald/20'
                : 'bg-card border-hairline text-body hover:border-hairlineStrong hover:text-ink'
            }`}
          >
            <Server className="w-3.5 h-3.5" />
            {isLocalActive
              ? `${snap.local_server.is_radmin ? 'Radmin' : 'LAN'}: ${snap.local_server.public_ip}`
              : 'Поднять Radmin-узел'}
          </button>
        }
      />

      {/* Join Card */}
      <GlareCard glareColor="rgba(62, 207, 142, 0.09)" tilt={false} className="p-5">
        {snap.client.active && snap.client.stage === 'connecting_tunnel' && (
          <BorderTrail color="#3ecf8e" duration={3.4} />
        )}
        <div className="flex items-start justify-between gap-3 mb-3">
          <div>
            <div className="text-sm font-semibold text-ink flex items-center gap-2">
              <Monitor className="w-4 h-4 text-emerald" />
              Подключиться к другу
            </div>
            <p className="text-[11px] text-mute mt-0.5">
              Вставь инвайт вида <span className="font-mono text-body">26.x.x.x#749-281</span> или просто 6 цифр кода.
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <div className="relative flex-1">
            <input
              value={joinInput}
              onChange={(e) => setJoinInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && joinInput.trim()) onJoinRoom();
              }}
              placeholder="26.39.96.24#046-116"
              className="w-full input-field rounded-xl pl-4 pr-24 py-3 font-mono text-sm text-center tracking-wider placeholder:text-ash"
            />
            <button
              type="button"
              onClick={onPasteInvite}
              className="absolute right-2 top-1/2 -translate-y-1/2 px-2.5 py-1.5 rounded-lg text-[11px] font-medium bg-elevated hover:bg-white/10 text-body hover:text-ink border border-hairline flex items-center gap-1 transition-colors"
            >
              <ClipboardPaste className="w-3 h-3" />
              Вставить
            </button>
          </div>
          <MagneticButton
            variant="emerald"
            disabled={!joinInput.trim() || busy === 'join'}
            onClick={onJoinRoom}
            className="px-6 py-3 rounded-xl shrink-0"
          >
            {busy === 'join' ? 'Вход...' : 'Войти'}
          </MagneticButton>
        </div>
      </GlareCard>

      {/* Invite / Host Card */}
      <ElectricBorder active={snap.room.active} color="crimson">
        <GlareCard glareColor="rgba(255, 99, 99, 0.08)" tilt={false} className="p-5 space-y-4">
          <div className="flex items-center justify-between gap-3 flex-wrap">
            <div>
              <div className="text-sm font-semibold text-ink flex items-center gap-2">
                <Radio className={`w-4 h-4 ${snap.room.active ? 'text-crimson' : 'text-mute'}`} />
                Пригласить друга на этот ПК
              </div>
              <p className="text-[11px] text-mute mt-0.5">
                Права доступа применяются на лету в Apollo без перезапуска стрима.
              </p>
            </div>
            {snap.room.active && (
              <span className="inline-flex items-center gap-1.5 text-[10.5px] font-mono px-2.5 py-1 rounded-full bg-crimson/15 border border-crimson/35 text-crimson">
                <span className="w-1.5 h-1.5 rounded-full bg-crimson animate-pulse" />
                Комната активна
              </span>
            )}
          </div>

          <div className="grid grid-cols-3 gap-2.5">
            {PRESETS.map((p) => {
              const Icon = p.icon;
              const currentPreset = snap.room.active ? snap.room.preset : selectedPreset;
              const isSel = currentPreset === p.id;
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => {
                    setSelectedPreset(p.id);
                    if (snap.room.active) onSetRoomPreset(p.id);
                  }}
                  className={`p-3 rounded-xl border text-left transition-all ${
                    isSel
                      ? 'bg-crimson/12 border-crimson/45 text-ink shadow-glowCrimson'
                      : 'bg-void/60 border-hairline text-mute hover:text-body hover:border-hairlineStrong'
                  }`}
                >
                  <div className="flex items-center gap-2">
                    <Icon className={`w-4 h-4 ${isSel ? 'text-crimson' : 'text-mute'}`} />
                    <span className="text-xs font-semibold">{p.label}</span>
                  </div>
                  <div className="text-[10.5px] text-ash mt-1">{p.desc}</div>
                </button>
              );
            })}
          </div>

          {!snap.room.active ? (
            <MagneticButton
              variant="crimson"
              disabled={busy === 'room'}
              onClick={onCreateRoom}
              className="w-full py-3 rounded-xl"
            >
              <Radio className="w-4 h-4" />
              {busy === 'room' ? 'Создаю комнату...' : 'Создать код комнаты'}
            </MagneticButton>
          ) : (
            <div className="rounded-xl bg-void/85 border border-crimson/35 p-4 flex items-center justify-between gap-4 flex-wrap">
              <div className="min-w-0">
                <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-crimson/90">
                  Инвайт для друга
                </div>
                <div className="text-xl font-mono font-semibold text-ink tracking-wider mt-1 select-all">
                  <DecryptedText text={snap.room.invite_string || snap.room.room_code} speedMs={22} />
                </div>
              </div>
              <div className="flex items-center gap-2">
                <MagneticButton variant="emerald" onClick={onCopyInvite} className="px-4 py-2 text-xs">
                  <Copy className="w-3.5 h-3.5" />
                  Копировать
                </MagneticButton>
                <MagneticButton variant="ghost" onClick={onCloseRoom} className="px-3.5 py-2 text-xs text-crimson">
                  Закрыть
                </MagneticButton>
              </div>
            </div>
          )}

          {/* Discord Echo Cancelling */}
          <div className="flex items-center justify-between gap-3 rounded-xl bg-void/55 border border-hairline px-3.5 py-2.5">
            <div className="flex items-center gap-2.5 min-w-0">
              <div className={`w-8 h-8 rounded-lg flex items-center justify-center shrink-0 ${
                snap.echo_cancel.active
                  ? 'bg-emerald/15 text-emerald'
                  : 'bg-elevated text-mute'
              }`}>
                <Volume2 className="w-4 h-4" />
              </div>
              <div className="min-w-0">
                <div className="text-xs font-medium text-ink">
                  Не передавать Discord / Telegram в стрим
                </div>
                <div className="text-[10.5px] text-ash truncate">
                  {snap.echo_cancel.active
                    ? `Изолировано: ${snap.echo_cancel.real_device_name || 'Динамики'}`
                    : snap.echo_cancel.available
                    ? 'Включится автоматически при стриме'
                    : snap.echo_cancel.error || 'WASAPI мост в режиме ожидания'}
                </div>
              </div>
            </div>
            <ToggleSwitch
              checked={snap.echo_cancel.enabled}
              onChange={onSetEchoCancel}
              accent="emerald"
            />
          </div>

          {/* Guests */}
          <div className="space-y-2">
            <div className="text-[10.5px] font-mono uppercase tracking-[0.14em] text-ash">
              Подключённые гости ({snap.room.guests.length})
            </div>
            {snap.room.guests.length === 0 ? (
              <div className="rounded-xl bg-void/45 border border-dashed border-hairline py-4 text-center text-xs text-ash">
                Пока никто не подключился — скинь код другу.
              </div>
            ) : (
              <div className="space-y-2">
                {snap.room.guests.map((g) => (
                  <GuestLiveRow
                    key={g.session_id}
                    guest={g}
                    onUpdatePerms={onUpdateGuestPerms}
                    onKick={onKickGuest}
                  />
                ))}
              </div>
            )}
          </div>
        </GlareCard>
      </ElectricBorder>
    </div>
  );
}

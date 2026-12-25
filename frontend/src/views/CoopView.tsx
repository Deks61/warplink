import { motion } from 'motion/react';
import {
  ArrowRight,
  BellRing,
  ClipboardPaste,
  Copy,
  Eye,
  Gamepad2,
  Keyboard,
  Monitor,
  MousePointer2,
  Radio,
  Send,
  Server,
  Shield,
  Stethoscope,
  UserPlus,
  Users,
  Volume2,
  Wifi,
  X,
} from 'lucide-react';
import type {
  AppSnapshot,
  FriendLiveStatus,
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
      className="flex items-center justify-between gap-3 rounded-xl bg-void/70 border border-white/[0.08] px-3.5 py-2.5 flex-wrap"
    >
      <div className="flex items-center gap-2.5 min-w-0">
        <span className="w-2 h-2 rounded-full bg-emerald shrink-0" />
        <span className="text-xs font-semibold text-ink truncate">{guest.client_name}</span>
        {guest.rtt_ms > 0 && (
          <SlidingNumber value={Math.round(guest.rtt_ms)} suffix="ms" className="text-[10.5px] text-emerald" />
        )}
        <span className="text-[10px] font-mono text-ash uppercase px-1.5 py-0.5 rounded bg-white/[0.05]">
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
  friends: FriendLiveStatus[];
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
  onInviteFriend: (id: string) => void;
  onKnockFriend: (id: string) => void;
  onOpenFriendsTab: () => void;
  onOpenDoctorTab: () => void;
}

export function CoopView({
  snap,
  friends,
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
  onInviteFriend,
  onKnockFriend,
  onOpenFriendsTab,
  onOpenDoctorTab,
}: CoopViewProps) {
  const isLocalActive = snap.local_server.running;
  const topFriends = [...friends]
    .sort((a, b) => Number(b.online) - Number(a.online))
    .slice(0, 5);
  const onlineCount = friends.filter((f) => f.online).length;

  return (
    <div className="space-y-5">
      <SectionTitle
        eyebrow="Bento Control Hub"
        title="Кооп и шеринг экрана"
        desc="Прямое P2P-подключение через Radmin VPN или твой VPS без задержек и ограничений."
        right={
          <button
            type="button"
            disabled={busy === 'local'}
            onClick={isLocalActive ? onStopLocalServer : onStartLocalServer}
            className={`px-3 py-1.5 rounded-xl text-xs font-mono flex items-center gap-2 border transition-all backdrop-blur-md ${
              isLocalActive
                ? 'bg-emerald/12 border-emerald/40 text-emerald hover:bg-emerald/20'
                : 'bg-white/[0.04] border-white/[0.09] text-body hover:border-white/[0.18] hover:text-ink'
            }`}
          >
            <Server className="w-3.5 h-3.5" />
            {isLocalActive
              ? `${snap.local_server.is_radmin ? 'Radmin' : 'LAN'}: ${snap.local_server.public_ip}`
              : 'Поднять Radmin-узел'}
          </button>
        }
      />

      {/* Asymmetric Bento Dashboard: 60% Left / 40% Right */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
        {/* LEFT COLUMN (7/12 ≈ 60%) */}
        <div className="lg:col-span-7 space-y-4">
          {/* Hero Card: Host / Invite Friend */}
          <ElectricBorder active={snap.room.active} color="crimson" className="rounded-2xl">
            <GlareCard delay={0.02} glareColor="rgba(255, 99, 99, 0.09)" tilt={false} className="p-5 space-y-4">
              <div className="flex items-center justify-between gap-3 flex-wrap">
                <div>
                  <div className="text-sm font-semibold text-ink flex items-center gap-2">
                    <Radio className={`w-4 h-4 ${snap.room.active ? 'text-crimson' : 'text-mute'}`} />
                    Пригласить друга на этот ПК
                  </div>
                  <p className="text-[11px] text-mute mt-0.5">
                    Права доступа переключаются на лету в Apollo без перезапуска стрима.
                  </p>
                </div>
                {snap.room.active && (
                  <span className="inline-flex items-center gap-1.5 text-[10.5px] font-mono px-2.5 py-1 rounded-full bg-crimson/15 border border-crimson/35 text-crimson">
                    <span className="w-1.5 h-1.5 rounded-full bg-crimson animate-pulse" />
                    В эфире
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
                          ? 'bg-crimson/14 border-crimson/50 text-ink shadow-glowCrimson'
                          : 'bg-void/55 border-white/[0.07] text-mute hover:text-body hover:border-white/[0.14]'
                      }`}
                    >
                      <div className="flex items-center gap-1.5">
                        <Icon className={`w-4 h-4 shrink-0 ${isSel ? 'text-crimson' : 'text-mute'}`} />
                        <span className="text-xs font-semibold truncate">{p.label}</span>
                      </div>
                      <div className="text-[10.5px] text-ash mt-1 truncate">{p.desc}</div>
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
                <div className="rounded-xl bg-void/80 border border-crimson/35 p-4 flex items-center justify-between gap-4 flex-wrap">
                  <div className="min-w-0">
                    <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-crimson/90">
                      Инвайт для друга
                    </div>
                    <div className="text-lg font-mono font-semibold text-ink tracking-wider mt-1 select-all">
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

              {/* Guests */}
              <div className="space-y-2 pt-1">
                <div className="text-[10.5px] font-mono uppercase tracking-[0.14em] text-ash">
                  Подключённые гости ({snap.room.guests.length})
                </div>
                {snap.room.guests.length === 0 ? (
                  <div className="rounded-xl bg-void/40 border border-dashed border-white/[0.08] py-3.5 text-center text-xs text-ash">
                    Пока никого — создай комнату или позови друга справа.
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

          {/* Join by Code Card */}
          <GlareCard delay={0.07} glareColor="rgba(62, 207, 142, 0.1)" tilt={false} className="p-5 space-y-3">
            {snap.client.active && snap.client.stage === 'connecting_tunnel' && (
              <BorderTrail color="#3ecf8e" duration={3.4} />
            )}
            <div>
              <div className="text-sm font-semibold text-ink flex items-center gap-2">
                <Monitor className="w-4 h-4 text-emerald" />
                Подключиться к другу
              </div>
              <p className="text-[11px] text-mute mt-0.5">
                Вставь инвайт <span className="font-mono text-body">26.x.x.x#749-281</span> или 6 цифр кода.
              </p>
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
                  className="w-full input-field rounded-xl pl-4 pr-24 py-2.5 font-mono text-sm text-center tracking-wider placeholder:text-ash"
                />
                <button
                  type="button"
                  onClick={onPasteInvite}
                  className="absolute right-2 top-1/2 -translate-y-1/2 px-2.5 py-1 rounded-lg text-[11px] font-medium bg-elevated hover:bg-white/10 text-body hover:text-ink border border-hairline flex items-center gap-1 transition-colors"
                >
                  <ClipboardPaste className="w-3 h-3" />
                  Вставить
                </button>
              </div>
              <MagneticButton
                variant="emerald"
                disabled={!joinInput.trim() || busy === 'join'}
                onClick={onJoinRoom}
                className="px-5 py-2.5 rounded-xl shrink-0"
              >
                {busy === 'join' ? 'Вход...' : 'Войти'}
              </MagneticButton>
            </div>
          </GlareCard>
        </div>

        {/* RIGHT COLUMN (5/12 ≈ 40%) */}
        <div className="lg:col-span-5 space-y-4">
          {/* Bento Tile: Friends Online */}
          <GlareCard delay={0.1} glareColor="rgba(99, 102, 241, 0.1)" tilt={false} className="p-4 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Users className="w-4 h-4 text-emerald" />
                <span className="text-sm font-semibold text-ink">Друзья онлайн</span>
                <span className="text-[10px] font-mono px-1.5 py-0.5 rounded-full bg-emerald/15 text-emerald border border-emerald/30">
                  {onlineCount}
                </span>
              </div>
              <button
                type="button"
                onClick={onOpenFriendsTab}
                className="text-[11px] text-mute hover:text-ink flex items-center gap-1 transition-colors"
              >
                Все
                <ArrowRight className="w-3 h-3" />
              </button>
            </div>

            {topFriends.length === 0 ? (
              <div className="rounded-xl bg-void/45 border border-dashed border-white/[0.08] p-5 text-center space-y-2.5">
                <div className="text-xs text-mute">Добавь друзей по Radmin IP — и зови в 1 клик без кодов.</div>
                <MagneticButton variant="ghost" onClick={onOpenFriendsTab} className="px-3.5 py-1.5 text-[11px]">
                  <UserPlus className="w-3.5 h-3.5 text-emerald" />
                  Добавить друга
                </MagneticButton>
              </div>
            ) : (
              <div className="space-y-2">
                {topFriends.map((f) => (
                  <div
                    key={f.id}
                    className="rounded-xl bg-void/60 border border-white/[0.07] hover:border-white/[0.14] px-3 py-2 flex items-center justify-between gap-2 transition-colors"
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="relative flex w-2 h-2 shrink-0">
                          {f.online && <span className="animate-pulse-ring absolute inset-0 rounded-full bg-emerald" />}
                          <span className={`relative w-2 h-2 rounded-full ${f.online ? 'bg-emerald' : 'bg-ash'}`} />
                        </span>
                        <span className="text-xs font-semibold text-ink truncate">{f.name}</span>
                      </div>
                      <div className="text-[10px] font-mono text-ash mt-0.5 flex items-center gap-2">
                        <span className="truncate">{f.radmin_ip}</span>
                        {f.online && (
                          <SlidingNumber value={Math.round(f.rtt_ms)} suffix="ms" className="text-emerald shrink-0" />
                        )}
                      </div>
                    </div>

                    <div className="flex items-center gap-1 shrink-0">
                      <button
                        type="button"
                        disabled={!f.online || busy === `inv-${f.id}`}
                        onClick={() => onInviteFriend(f.id)}
                        title="Позвать в комнату"
                        className="p-1.5 rounded-lg bg-emerald/15 hover:bg-emerald/25 border border-emerald/35 text-emerald disabled:opacity-35 transition-colors"
                      >
                        <Send className="w-3 h-3" />
                      </button>
                      <button
                        type="button"
                        disabled={!f.online || busy === `kn-${f.id}`}
                        onClick={() => onKnockFriend(f.id)}
                        title="Постучаться"
                        className="p-1.5 rounded-lg bg-indigo/15 hover:bg-indigo/25 border border-indigo/35 text-[#c7d2fe] disabled:opacity-35 transition-colors"
                      >
                        <BellRing className="w-3 h-3" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </GlareCard>

          {/* Bento Tile: System Health & Discord Echo Cancel */}
          <GlareCard delay={0.14} glareColor="rgba(62, 207, 142, 0.08)" tilt={false} className="p-4 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Stethoscope className="w-4 h-4 text-indigo" />
                <span className="text-sm font-semibold text-ink">Здоровье системы</span>
              </div>
              <button
                type="button"
                onClick={onOpenDoctorTab}
                className="text-[11px] text-mute hover:text-ink flex items-center gap-1 transition-colors"
              >
                Doctor
                <ArrowRight className="w-3 h-3" />
              </button>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between rounded-xl bg-void/55 border border-white/[0.06] px-3 py-2 text-xs">
                <span className="flex items-center gap-2 text-body">
                  <Wifi className={`w-3.5 h-3.5 ${isLocalActive || snap.server.connected ? 'text-emerald' : 'text-crimson'}`} />
                  Сеть
                </span>
                <span className={`font-mono text-[11px] ${isLocalActive || snap.server.connected ? 'text-emerald' : 'text-crimson'}`}>
                  {isLocalActive ? snap.local_server.public_ip : snap.server.connected ? 'VPS OK' : 'Оффлайн'}
                </span>
              </div>

              <div className="flex items-center justify-between rounded-xl bg-void/55 border border-white/[0.06] px-3 py-2 text-xs">
                <span className="flex items-center gap-2 text-body">
                  <Server className={`w-3.5 h-3.5 ${snap.hosting ? 'text-crimson' : 'text-ash'}`} />
                  Хост-движок
                </span>
                <span className={`font-mono text-[11px] ${snap.hosting ? 'text-crimson' : 'text-mute'}`}>
                  {snap.hosting ? `${snap.host_engine || 'active'} :${snap.settings.host_base_port}` : snap.runtime.active_host_engine || 'выкл.'}
                </span>
              </div>

              <div className="flex items-center justify-between gap-2 rounded-xl bg-void/55 border border-white/[0.06] px-3 py-2">
                <div className="flex items-center gap-2 min-w-0">
                  <Volume2 className={`w-3.5 h-3.5 shrink-0 ${snap.echo_cancel.active ? 'text-emerald' : 'text-mute'}`} />
                  <div className="min-w-0">
                    <div className="text-xs font-medium text-ink truncate">Не стримить Discord</div>
                    <div className="text-[10px] text-ash truncate">
                      {snap.echo_cancel.active
                        ? `Изолировано: ${snap.echo_cancel.real_device_name || 'Динамики'}`
                        : 'Эхоподавление Telegram/Discord'}
                    </div>
                  </div>
                </div>
                <ToggleSwitch
                  checked={snap.echo_cancel.enabled}
                  onChange={onSetEchoCancel}
                  accent="emerald"
                />
              </div>
            </div>
          </GlareCard>
        </div>
      </div>
    </div>
  );
}

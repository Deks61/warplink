import { useEffect, useMemo, useRef, useState } from 'react';
import { AnimatePresence, motion, MotionConfig } from 'motion/react';
import {
  ArrowUpCircle,
  Bot,
  Download,
  MessageSquare,
  Minus,
  Monitor,
  ScrollText,
  Send,
  Server,
  Settings,
  Square,
  Stethoscope,
  Terminal,
  Trash2,
  UserCheck,
  Users,
  Wifi,
  WifiOff,
  X,
} from 'lucide-react';
import { AppAPI, hasWailsRuntime, onEvent, onSetupProgress, WindowControls } from './api';
import type {
  AppSnapshot,
  ChatMessage,
  DoctorReport,
  FileOffer,
  Friend,
  FriendInvitePayload,
  FriendKnockPayload,
  FriendLiveStatus,
  GuestPermissions,
  JoinRequest,
  LogEntry,
  PermissionPreset,
  RouteMode,
  SettingsDTO,
  SetupProgressEvent,
  TransferProgress,
  UpdateInfo,
} from './types';
import {
  AuroraWebGL,
  BorderTrail,
  DynamicIsland,
  GlassDock,
  MagneticButton,
  SlidingNumber,
  SplashScreen,
  WarpLinkLogo,
  type DockItem,
  type IslandMode,
} from './components/fx';
import { ToastStack, type ToastItem } from './components/ui';
import { P2PPanel } from './components/ui/P2PPanel';
import { ApprovalModal } from './modals/ApprovalModal';
import { ChangelogModal } from './modals/ChangelogModal';
import { CoopView, GuestLiveRow } from './views/CoopView';
import { DoctorView } from './views/DoctorView';
import { FriendsView } from './views/FriendsView';
import { MyPCsView } from './views/MyPCsView';
import { RuntimeView } from './views/RuntimeView';
import { SettingsView } from './views/SettingsView';

type Tab = 'coop' | 'friends' | 'pcs' | 'doctor' | 'runtime' | 'settings';

const ROUTE_LABEL: Record<RouteMode, string> = {
  connecting: 'Поиск...',
  p2p_direct: 'P2P Direct',
  udp_relay: 'UDP Relay',
  wss_relay: 'WSS Relay',
  offline: 'Не активен',
};

const PREVIEW_SNAPSHOT: AppSnapshot = {
  server: { connected: true, server_url: 'ws://127.0.0.1:8080/ws', ping_ms: 8 },
  local_server: { running: true, public_ip: '26.148.178.180', is_radmin: true, share_url: 'ws://26.148.178.180:8080/ws' },
  hosting: false,
  host_engine: 'apollo',
  my_hosts: [],
  room: { active: false, room_code: '', invite_string: '', preset: 'coop_gamepad', expires_at: 0, guests: [] },
  client: { active: false, session_id: 0, stage: 'idle', host_name: '', local_proxy_ip: '', route_mode: 'offline', rtt_ms: 0, tx_mbps: 0, rx_mbps: 0 },
  echo_cancel: { enabled: true, active: false, available: true, real_device_name: 'Динамики (Realtek(R) Audio)' },
  runtime: {
    moonlight_installed: true,
    moonlight_path: 'C:\\WarpLink\\moonlight\\Moonlight.exe',
    apollo_installed: true,
    apollo_path: 'C:\\Program Files\\Apollo\\sunshine.exe',
    sunshine_installed: false,
    sunshine_path: '',
    active_host_engine: 'apollo',
    active_host_path: 'C:\\Program Files\\Apollo\\sunshine.exe',
    vigembus_installed: true,
    sudovda_installed: true,
    runtime_dir: 'C:\\WarpLink',
  },
  settings: {
    device_id: 'preview-id',
    device_name: 'DESKTOP-PREVIEW',
    owner_token: 'wl-preview-token-0000',
    server_url: 'ws://127.0.0.1:8080/ws',
    host_base_port: 48200,
    host_engine_mode: 'auto',
    host_app_name: 'Desktop',
    prefer_relay: false,
    echo_cancel_discord: true,
    stream: {
      resolution: '1920x1080',
      fps: 60,
      bitrate_kbps: 25000,
      video_codec: 'auto',
      display_mode: 'borderless',
      audio_config: 'stereo',
      multi_controller: true,
      performance_overlay: false,
      absolute_mouse: false,
      hdr: false,
    },
  },
};

export default function App() {
  const [snap, setSnap] = useState<AppSnapshot | null>(hasWailsRuntime() ? null : PREVIEW_SNAPSHOT);
  const [draft, setDraft] = useState<SettingsDTO | null>(hasWailsRuntime() ? null : PREVIEW_SNAPSHOT.settings);
  const [tab, setTab] = useState<Tab>('coop');
  const [busy, setBusy] = useState<string | null>(null);
  const [joinInput, setJoinInput] = useState('');
  const [selectedPreset, setSelectedPreset] = useState<PermissionPreset>('coop_gamepad');
  const [progress, setProgress] = useState<SetupProgressEvent | null>(null);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [showLogs, setShowLogs] = useState(false);

  const [chatOpen, setChatOpen] = useState(false);
  const [chatMessages, setChatMessages] = useState<ChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');
  const [unreadChat, setUnreadChat] = useState(0);
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [updating, setUpdating] = useState(false);
  const [changelogOpen, setChangelogOpen] = useState(false);
  const [hasNewVersionBadge, setHasNewVersionBadge] = useState(false);

  const [friends, setFriends] = useState<FriendLiveStatus[]>([]);
  const [doctorReport, setDoctorReport] = useState<DoctorReport | null>(null);
  const [joinReq, setJoinReq] = useState<JoinRequest | null>(null);
  const [friendInvite, setFriendInvite] = useState<FriendInvitePayload | null>(null);
  const [friendKnock, setFriendKnock] = useState<FriendKnockPayload | null>(null);
  const [autoClipboard, setAutoClipboard] = useState(false);
  const [incomingOffer, setIncomingOffer] = useState<FileOffer | null>(null);
  const [transfer, setTransfer] = useState<TransferProgress | null>(null);

  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const toastSeq = useRef(0);
  const [showSplash, setShowSplash] = useState(() => {
    try {
      return window.localStorage.getItem('warplink_skip_splash') !== '1';
    } catch {
      return true;
    }
  });

  const notify = (text: string, kind: 'info' | 'ok' | 'err' = 'info') => {
    const id = ++toastSeq.current;
    setToasts((prev) => [...prev.slice(-3), { id, kind, text }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, kind === 'err' ? 5500 : 3800);
  };

  useEffect(() => {
    if (!hasWailsRuntime()) return;

    AppAPI.getSnapshot()
      .then((s) => {
        setSnap(s);
        setDraft(s.settings);
        setSelectedPreset(s.room.preset || 'coop_gamepad');
      })
      .catch((e) => notify(`Ошибка загрузки состояния: ${e}`, 'err'));

    AppAPI.getChatMessages()
      .then((msgs) => setChatMessages(Array.isArray(msgs) ? msgs : []))
      .catch(() => {});

    AppAPI.listFriends()
      .then((list) => setFriends(Array.isArray(list) ? list : []))
      .catch(() => {});

    AppAPI.checkUpdate()
      .then((info) => {
        setUpdateInfo(info);
        try {
          const seen = window.localStorage.getItem('warplink_last_seen_version');
          if (info.current_version && seen !== info.current_version) {
            setHasNewVersionBadge(true);
          }
        } catch {
          /* ignore */
        }
      })
      .catch(() => {});

    const offs = [
      onEvent<AppSnapshot>('app:snapshot', (s) => {
        if (!s) return;
        setSnap(s);
        setDraft((cur) => cur ?? s.settings);
      }),
      onSetupProgress((ev) => {
        if (!ev) return;
        setProgress(ev.percent >= 100 ? null : ev);
      }),
      onEvent<LogEntry>('app:log', (entry) => {
        if (!entry) return;
        setLogs((prev) => [...prev.slice(-149), entry]);
      }),
      onEvent<ChatMessage>('app:chat', (msg) => {
        if (!msg) return;
        setChatMessages((prev) => {
          if (prev.some((m) => m.id === msg.id)) return prev;
          return [...prev.slice(-199), msg];
        });
        setUnreadChat((u) => u + 1);
      }),
      onEvent<boolean>('app:chat_clear', () => {
        setChatMessages([]);
        setUnreadChat(0);
      }),
      onEvent<FriendLiveStatus[]>('app:friends', (list) => {
        if (Array.isArray(list)) setFriends(list);
      }),
      onEvent<JoinRequest>('app:join_request', (jr) => {
        if (jr) setJoinReq(jr);
      }),
      onEvent<FriendInvitePayload>('app:friend_invite', (inv) => {
        if (inv) setFriendInvite(inv);
      }),
      onEvent<FriendKnockPayload>('app:friend_knock', (kn) => {
        if (kn) setFriendKnock(kn);
      }),
      onEvent<{ level: string; count: number }>('app:panic', (ev) => {
        if (!ev) return;
        notify(
          ev.level === 'kicked'
            ? `ПАНИКА (x2): отключено гостей — ${ev.count}`
            : `ПАНИКА: мышь и клава отобраны (${ev.count}). Нажми Ctrl+Alt+Z ещё раз для кика!`,
          'err'
        );
      }),
      onEvent<FileOffer>('app:file_offer', (offer) => {
        if (offer) setIncomingOffer(offer);
      }),
      onEvent<TransferProgress>('app:transfer', (p) => {
        if (!p) return;
        setTransfer(p);
        if (p.status === 'done') {
          notify(p.direction === 'recv' ? `Файл сохранён: ${p.name}` : `Файл отправлен: ${p.name}`, 'ok');
          window.setTimeout(() => setTransfer((cur) => (cur?.id === p.id ? null : cur)), 3500);
        }
      }),
    ];

    return () => offs.forEach((off) => off());
  }, []);

  useEffect(() => {
    if (chatOpen) {
      setUnreadChat(0);
      chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [chatOpen, chatMessages.length]);

  const dockItems: DockItem<Tab>[] = useMemo(
    () => [
      { id: 'coop', label: 'Кооп', icon: Users, badge: snap?.room.guests.length || undefined },
      { id: 'friends', label: 'Друзья', icon: UserCheck, badge: friends.filter((f) => f.online).length || undefined },
      { id: 'pcs', label: 'Мои ПК', icon: Monitor },
      { id: 'doctor', label: 'Doctor', icon: Stethoscope },
      { id: 'runtime', label: 'Рантайм', icon: Download },
      { id: 'settings', label: 'Опции', icon: Settings },
    ],
    [snap?.room.guests.length, friends]
  );

  const islandProps = useMemo<{
    mode: IslandMode;
    online: boolean;
    label: string;
    pingMs: number;
    invite?: string;
    guestsCount?: number;
    routeLabel?: string;
  }>(() => {
    if (!snap) {
      return { mode: 'idle', online: false, label: 'Загрузка...', pingMs: 0 };
    }
    if (joinReq) {
      return { mode: 'alert', online: true, label: `${joinReq.client_name} просится в комнату!`, pingMs: 0 };
    }
    if (friendInvite) {
      return { mode: 'alert', online: true, label: `${friendInvite.from_name} зовёт в комнату`, pingMs: 0 };
    }
    if (friendKnock) {
      return { mode: 'alert', online: true, label: `${friendKnock.from_name} стучится!`, pingMs: 0 };
    }
    if (snap.client.active) {
      return {
        mode: 'streaming',
        online: true,
        label: snap.client.host_name || 'Стрим',
        pingMs: snap.client.rtt_ms,
        routeLabel: ROUTE_LABEL[snap.client.route_mode],
      };
    }
    if (snap.room.active) {
      return {
        mode: 'hosting',
        online: true,
        label: snap.room.room_code,
        pingMs: snap.server.ping_ms,
        invite: snap.room.invite_string || snap.room.room_code,
        guestsCount: snap.room.guests.length,
      };
    }
    if (updateInfo?.available) {
      return {
        mode: 'update',
        online: true,
        label: `Доступен ${updateInfo.latest_version} — обновить`,
        pingMs: snap.server.ping_ms,
      };
    }
    if (snap.local_server.running) {
      return {
        mode: 'idle',
        online: true,
        label: `${snap.local_server.is_radmin ? 'Radmin' : 'LAN'} ${snap.local_server.public_ip}`,
        pingMs: snap.server.ping_ms,
      };
    }
    return {
      mode: 'idle',
      online: snap.server.connected,
      label: snap.server.connected ? 'Сервер на связи' : 'Оффлайн',
      pingMs: snap.server.ping_ms,
    };
  }, [snap, updateInfo, joinReq, friendInvite, friendKnock]);

  const runAction = async (key: string, fn: () => Promise<void>, okMsg?: string) => {
    setBusy(key);
    try {
      await fn();
      if (okMsg) notify(okMsg, 'ok');
    } catch (e) {
      notify(String(e), 'err');
    } finally {
      setBusy(null);
    }
  };

  const copyText = (text: string, label: string) => {
    navigator.clipboard?.writeText(text).then(
      () => notify(`${label} скопирован`, 'ok'),
      () => notify('Не удалось скопировать', 'err')
    );
  };

  const handleOpenChangelog = () => {
    setChangelogOpen(true);
    setHasNewVersionBadge(false);
    try {
      window.localStorage.setItem(
        'warplink_last_seen_version',
        updateInfo?.current_version || 'v0.4.0'
      );
    } catch {
      /* ignore */
    }
  };

  const handleApplyUpdate = async () => {
    setUpdating(true);
    try {
      await AppAPI.applyUpdate();
    } catch (e) {
      notify(`Ошибка обновления: ${e}`, 'err');
      setUpdating(false);
    }
  };

  const handleSendChat = async () => {
    const txt = chatInput.trim();
    if (!txt) return;
    setChatInput('');
    try {
      await AppAPI.sendChatMessage(txt);
    } catch (e) {
      notify(`Чат: ${e}`, 'err');
    }
  };

  const handleToggleHosting = () => {
    if (!snap) return;
    void runAction(
      'host',
      () => (snap.hosting ? AppAPI.stopHosting() : AppAPI.startHosting()),
      snap.hosting ? 'Хостинг выключен' : 'Хостинг запущен'
    );
  };

  const currentVersion = updateInfo?.current_version || 'v0.4.0';

  return (
    <MotionConfig reducedMotion="user">
      <div className="relative h-screen w-screen bg-void text-ink flex flex-col overflow-hidden select-none">
        <AuroraWebGL
          paused={Boolean(snap?.client.active && snap.client.stage === 'streaming')}
          intensity={snap?.room.active ? 'hosting' : snap?.client.active ? 'streaming' : 'idle'}
        />

        {/* Titlebar with Dynamic Island */}
        <header className="wails-drag relative z-20 h-12 shrink-0 px-3 border-b border-hairline/90 bg-surface/70 backdrop-blur-xl flex items-center justify-between gap-3">
          <div className="flex items-center gap-2.5 min-w-0">
            <motion.div layoutId="warplink-brand-logo" className="shrink-0">
              <WarpLinkLogo size={28} />
            </motion.div>
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold tracking-tight text-ink">WarpLink</span>
              <button
                type="button"
                onClick={handleOpenChangelog}
                title="Открыть список изменений"
                className="wails-no-drag relative px-2 py-0.5 rounded-full text-[10.5px] font-mono bg-white/[0.06] hover:bg-white/[0.12] border border-hairline hover:border-hairlineStrong text-body hover:text-ink transition-colors flex items-center gap-1"
              >
                <ScrollText className="w-2.5 h-2.5 text-emerald" />
                {currentVersion}
                {hasNewVersionBadge && (
                  <span className="ml-0.5 w-1.5 h-1.5 rounded-full bg-emerald animate-pulse" />
                )}
              </button>
            </div>
          </div>

          <div className="hidden sm:flex flex-1 justify-center min-w-0">
            <DynamicIsland
              {...islandProps}
              onCopyInvite={() => copyText(islandProps.invite || '', 'Инвайт')}
              onDisconnect={() => void runAction('disc', () => AppAPI.disconnectClient(), 'Отключено')}
              onUpdate={() => void handleApplyUpdate()}
            />
          </div>

          <div className="wails-no-drag flex items-center gap-1 shrink-0">
            <button
              type="button"
              onClick={handleOpenChangelog}
              title="Список изменений"
              className="px-2.5 h-7 rounded-lg text-[11px] font-medium text-mute hover:text-ink hover:bg-white/[0.06] border border-transparent hover:border-hairline flex items-center gap-1.5 transition-colors"
            >
              <ScrollText className="w-3.5 h-3.5" />
              <span className="hidden md:inline">Изменения</span>
            </button>

            {updateInfo?.available && (
              <button
                type="button"
                disabled={updating}
                onClick={() => void handleApplyUpdate()}
                className="px-2.5 h-7 rounded-lg text-[11px] font-semibold bg-emerald/15 border border-emerald/40 text-emerald hover:bg-emerald/25 flex items-center gap-1.5 transition-colors"
              >
                <ArrowUpCircle className="w-3.5 h-3.5" />
                {updating ? '...' : updateInfo.latest_version}
              </button>
            )}

            <button
              type="button"
              onClick={() => setChatOpen((v) => !v)}
              title="Чат комнаты"
              className={`relative px-2.5 h-7 rounded-lg text-[11px] font-medium flex items-center gap-1.5 border transition-colors ${
                chatOpen
                  ? 'bg-indigo/20 border-indigo/45 text-ink'
                  : 'border-transparent text-mute hover:text-ink hover:bg-white/[0.06]'
              }`}
            >
              <MessageSquare className="w-3.5 h-3.5" />
              <span className="hidden md:inline">Чат</span>
              {unreadChat > 0 && !chatOpen && (
                <span className="absolute -top-1 -right-1 min-w-[16px] h-4 px-1 rounded-full bg-crimson text-[#1b0505] text-[9px] font-mono font-bold flex items-center justify-center">
                  {unreadChat > 9 ? '9+' : unreadChat}
                </span>
              )}
            </button>

            <button
              type="button"
              onClick={() => setShowLogs((v) => !v)}
              title="Журнал событий"
              className={`w-7 h-7 rounded-lg flex items-center justify-center transition-colors ${
                showLogs ? 'bg-white/10 text-ink' : 'text-mute hover:text-ink hover:bg-white/[0.06]'
              }`}
            >
              <Terminal className="w-3.5 h-3.5" />
            </button>

            <div className="w-px h-4 bg-hairline mx-1" />

            <button
              type="button"
              onClick={WindowControls.minimize}
              className="w-8 h-7 rounded-lg flex items-center justify-center text-mute hover:text-ink hover:bg-white/[0.08] transition-colors"
            >
              <Minus className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={WindowControls.toggleMaximize}
              className="w-8 h-7 rounded-lg flex items-center justify-center text-mute hover:text-ink hover:bg-white/[0.08] transition-colors"
            >
              <Square className="w-3 h-3" />
            </button>
            <button
              type="button"
              onClick={WindowControls.close}
              className="w-8 h-7 rounded-lg flex items-center justify-center text-mute hover:text-white hover:bg-crimson/85 transition-colors"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        </header>

        {/* Body */}
        <div className="relative z-10 flex-1 flex min-h-0 overflow-hidden">
          <GlassDock
            items={dockItems}
            active={tab}
            onSelect={setTab}
            hosting={Boolean(snap?.hosting)}
            onToggleHosting={handleToggleHosting}
          />

          <main className="flex-1 min-w-0 overflow-y-auto px-5 py-5">
            <div className="max-w-6xl mx-auto space-y-4">
              {/* Active client session banner */}
              <AnimatePresence>
                {snap?.client.active && (
                  <motion.div
                    initial={{ opacity: 0, y: -10 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -10 }}
                    className="relative hud-card rounded-xl p-4 flex items-center justify-between gap-4 overflow-hidden"
                  >
                    <BorderTrail color={snap.client.stage === 'error' ? '#ff6363' : '#3ecf8e'} duration={3.6} />
                    <div className="min-w-0">
                      <div className="flex items-center gap-2.5 flex-wrap">
                        <span className="text-sm font-semibold text-ink">{snap.client.host_name}</span>
                        <span className="text-[10.5px] font-mono px-2 py-0.5 rounded-full bg-emerald/15 text-emerald border border-emerald/35">
                          {ROUTE_LABEL[snap.client.route_mode]}
                        </span>
                        {snap.client.rtt_ms > 0 && (
                          <SlidingNumber value={Math.round(snap.client.rtt_ms)} suffix="ms" className="text-xs text-emerald" />
                        )}
                      </div>
                      <div className={`text-xs mt-1 font-mono ${snap.client.stage === 'error' ? 'text-crimson' : 'text-mute'}`}>
                        {snap.client.stage === 'error'
                          ? snap.client.error
                          : snap.client.stage === 'waiting_approval'
                          ? 'Ждём одобрения от хоста...'
                          : snap.client.stage === 'connecting_tunnel'
                          ? 'Поднимаем шифрованный туннель...'
                          : snap.client.stage === 'pairing'
                          ? 'Автоматическое спаривание...'
                          : `Стрим активен • ${snap.client.local_proxy_ip}`}
                      </div>
                    </div>
                    <MagneticButton
                      variant="crimson"
                      onClick={() => void runAction('disc', () => AppAPI.disconnectClient(), 'Отключено')}
                      className="px-4 py-2 text-xs shrink-0"
                    >
                      Отключиться
                    </MagneticButton>
                  </motion.div>
                )}
              </AnimatePresence>

              {/* Global live guests bar when outside Coop tab */}
              <AnimatePresence>
                {snap && tab !== 'coop' && snap.room.guests.length > 0 && (
                  <motion.div
                    initial={{ opacity: 0, y: -8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -8 }}
                    className="hud-card rounded-xl p-3 space-y-2 border-crimson/35"
                  >
                    <div className="text-[10.5px] font-mono uppercase tracking-[0.14em] text-crimson">
                      В эфире • {snap.room.guests.length} гост.
                    </div>
                    {snap.room.guests.map((g) => (
                      <GuestLiveRow
                        key={g.session_id}
                        guest={g}
                        onUpdatePerms={(sid, perms: GuestPermissions) =>
                          void runAction(`perm-${sid}`, () => AppAPI.updateGuestPermissions(sid, perms))
                        }
                        onKick={(sid) => void runAction(`kick-${sid}`, () => AppAPI.kickGuest(sid))}
                      />
                    ))}
                  </motion.div>
                )}
              </AnimatePresence>

              {/* Progress bar for installs / updates */}
              <AnimatePresence>
                {progress && (
                  <motion.div
                    initial={{ opacity: 0, y: -8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -8 }}
                    className="hud-card rounded-xl px-4 py-3 space-y-2 border-indigo/40"
                  >
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-ink font-medium">{progress.message}</span>
                      <SlidingNumber value={Math.round(progress.percent)} suffix="%" className="text-indigo text-xs" />
                    </div>
                    <div className="h-1.5 rounded-full bg-void overflow-hidden">
                      <motion.div
                        className="h-full rounded-full bg-gradient-to-r from-indigo to-emerald"
                        animate={{ width: `${Math.max(4, Math.min(100, progress.percent))}%` }}
                        transition={{ duration: 0.25 }}
                      />
                    </div>
                  </motion.div>
                )}
              </AnimatePresence>

              {/* P2P Clipboard & File Dropzone */}
              {snap && (
                <P2PPanel
                  active={snap.client.active || snap.room.guests.length > 0}
                  autoClipboard={autoClipboard}
                  incomingOffer={incomingOffer}
                  transfer={transfer}
                  busy={busy}
                  onToggleAutoClipboard={(v) => {
                    setAutoClipboard(v);
                    void AppAPI.setAutoClipboard(v);
                  }}
                  onSendClipboard={() =>
                    void runAction('clip', () => AppAPI.sendClipboard(), 'Буфер обмена отправлен!')
                  }
                  onOfferFile={(fp) =>
                    void runAction('file-send', async () => {
                      await AppAPI.offerFile(fp);
                    }, 'Предложение файла отправлено')
                  }
                  onAcceptOffer={(id) => {
                    setIncomingOffer(null);
                    void runAction('file-acc', async () => {
                      await AppAPI.acceptFileOffer(id);
                    });
                  }}
                  onRejectOffer={(id) => {
                    setIncomingOffer(null);
                    void AppAPI.rejectFileOffer(id);
                  }}
                />
              )}

              {/* Routed Tab Views */}
              {snap && (
                <AnimatePresence mode="wait">
                  <motion.div
                    key={tab}
                    initial={{ opacity: 0, y: 10 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -8 }}
                    transition={{ duration: 0.18, ease: [0.16, 1, 0.3, 1] }}
                  >
                    {tab === 'coop' && (
                      <CoopView
                        snap={snap}
                        friends={friends}
                        busy={busy}
                        joinInput={joinInput}
                        setJoinInput={setJoinInput}
                        selectedPreset={selectedPreset}
                        setSelectedPreset={setSelectedPreset}
                        onJoinRoom={() =>
                          void runAction('join', () => AppAPI.joinRoom(joinInput.trim()))
                        }
                        onPasteInvite={() =>
                          navigator.clipboard
                            ?.readText()
                            .then((t) => setJoinInput(t.trim()))
                            .catch(() => notify('Буфер пуст или недоступен', 'err'))
                        }
                        onCreateRoom={() =>
                          void runAction('room', async () => {
                            await AppAPI.createRoom(selectedPreset, snap.settings.host_app_name || 'Desktop');
                          }, 'Комната создана')
                        }
                        onCloseRoom={() => void runAction('room', () => AppAPI.closeRoom(), 'Комната закрыта')}
                        onSetRoomPreset={(p) =>
                          void runAction('preset', () => AppAPI.setRoomPreset(p), 'Права обновлены')
                        }
                        onCopyInvite={() => copyText(snap.room.invite_string || snap.room.room_code, 'Инвайт')}
                        onStartLocalServer={() =>
                          void runAction('local', async () => {
                            await AppAPI.startLocalServer();
                          }, 'Radmin-сервер запущен')
                        }
                        onStopLocalServer={() =>
                          void runAction('local', () => AppAPI.stopLocalServer(), 'Radmin-сервер остановлен')
                        }
                        onSetEchoCancel={(en) =>
                          void runAction('echo', () => AppAPI.setEchoCancelDiscord(en))
                        }
                        onUpdateGuestPerms={(sid, perms) =>
                          void runAction(`perm-${sid}`, () => AppAPI.updateGuestPermissions(sid, perms))
                        }
                        onKickGuest={(sid) => void runAction(`kick-${sid}`, () => AppAPI.kickGuest(sid))}
                        onInviteFriend={(id) =>
                          void runAction(`inv-${id}`, () => AppAPI.inviteFriend(id), 'Инвайт отправлен')
                        }
                        onKnockFriend={(id) =>
                          void runAction(`kn-${id}`, () => AppAPI.knockFriend(id), 'Постучался к другу')
                        }
                        onOpenFriendsTab={() => setTab('friends')}
                        onOpenDoctorTab={() => setTab('doctor')}
                      />
                    )}

                    {tab === 'friends' && (
                      <FriendsView
                        friends={friends}
                        busy={busy}
                        onSaveFriend={async (f: Partial<Friend>) => {
                          await runAction('friend-add', async () => {
                            await AppAPI.addOrUpdateFriend(f);
                            const next = await AppAPI.listFriends();
                            setFriends(next);
                          }, 'Список друзей обновлён');
                        }}
                        onDeleteFriend={(id) =>
                          void runAction(`del-${id}`, async () => {
                            await AppAPI.deleteFriend(id);
                            setFriends(await AppAPI.listFriends());
                          }, 'Друг удалён')
                        }
                        onInvite={(id) =>
                          void runAction(`inv-${id}`, () => AppAPI.inviteFriend(id), 'Инвайт отправлен')
                        }
                        onKnock={(id) =>
                          void runAction(`kn-${id}`, () => AppAPI.knockFriend(id), 'Постучался к другу')
                        }
                      />
                    )}

                    {tab === 'doctor' && (
                      <DoctorView
                        report={doctorReport}
                        busy={busy}
                        onRun={() =>
                          void runAction('doc-run', async () => {
                            setDoctorReport(await AppAPI.runDoctor());
                          })
                        }
                        onFix={(id) =>
                          void runAction(`doc-${id}`, async () => {
                            const rep = await AppAPI.fixDoctorItem(id);
                            setDoctorReport(rep);
                            if (rep.message) notify(rep.message, 'ok');
                          })
                        }
                        onFixAll={() =>
                          void runAction('doc-all', async () => {
                            const rep = await AppAPI.fixAllDoctor();
                            setDoctorReport(rep);
                            if (rep.message) notify(rep.message, 'ok');
                          })
                        }
                      />
                    )}

                    {tab === 'pcs' && (
                      <MyPCsView
                        snap={snap}
                        busy={busy}
                        onToggleHosting={handleToggleHosting}
                        onCopyOwnerToken={() => copyText(snap.settings.owner_token, 'Токен владельца')}
                        onRegenerateOwnerToken={() =>
                          void runAction(
                            'regen',
                            async () => {
                              const tok = await AppAPI.regenerateOwnerToken();
                              setDraft((cur) => (cur ? { ...cur, owner_token: tok } : cur));
                            },
                            'Новый токен сгенерирован'
                          )
                        }
                        onConnectHost={(id) => void runAction(id, () => AppAPI.connectPersonalHost(id))}
                      />
                    )}

                    {tab === 'runtime' && (
                      <RuntimeView
                        snap={snap}
                        busy={busy}
                        onRefresh={() =>
                          void runAction('refresh', async () => {
                            await AppAPI.refreshRuntime();
                          })
                        }
                        onInstallMoonlight={() =>
                          void runAction('moonlight', async () => {
                            await AppAPI.installMoonlight();
                          }, 'Moonlight установлен')
                        }
                        onInstallApollo={() =>
                          void runAction('apollo', async () => {
                            await AppAPI.installApollo();
                          }, 'Apollo установлен')
                        }
                        onInstallSunshine={() =>
                          void runAction('sunshine', async () => {
                            await AppAPI.installSunshinePortable();
                          }, 'Sunshine установлен')
                        }
                      />
                    )}

                    {tab === 'settings' && draft && (
                      <SettingsView
                        draft={draft}
                        setDraft={setDraft}
                        busy={busy}
                        onSave={() =>
                          void runAction(
                            'save',
                            async () => {
                              const saved = await AppAPI.saveSettings(draft);
                              setDraft(saved);
                            },
                            'Настройки сохранены'
                          )
                        }
                        onTestPing={() =>
                          void runAction('ping', async () => {
                            const ms = await AppAPI.testServerPing(draft.server_url);
                            notify(`Пинг сервера: ${ms} мс`, 'ok');
                          })
                        }
                        onCopyToken={() => copyText(draft.owner_token, 'Токен')}
                      />
                    )}
                  </motion.div>
                </AnimatePresence>
              )}
            </div>
          </main>

          {/* Chat Drawer */}
          <AnimatePresence>
            {chatOpen && (
              <motion.aside
                initial={{ width: 0, opacity: 0 }}
                animate={{ width: 320, opacity: 1 }}
                exit={{ width: 0, opacity: 0 }}
                transition={{ type: 'spring', stiffness: 420, damping: 34 }}
                className="shrink-0 bg-surface/90 backdrop-blur-xl border-l border-hairline flex flex-col overflow-hidden"
              >
                <div className="px-4 py-3 border-b border-hairline flex items-center justify-between">
                  <div className="flex items-center gap-2 text-xs font-semibold text-ink">
                    <MessageSquare className="w-3.5 h-3.5 text-indigo" />
                    Чат комнаты
                  </div>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      onClick={() => void AppAPI.clearChat()}
                      title="Очистить чат"
                      className="p-1.5 rounded-lg text-mute hover:text-crimson hover:bg-white/[0.06]"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => setChatOpen(false)}
                      className="p-1.5 rounded-lg text-mute hover:text-ink hover:bg-white/[0.06]"
                    >
                      <X className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>

                <div className="flex-1 overflow-y-auto p-3 space-y-2.5 select-text">
                  {chatMessages.length === 0 ? (
                    <div className="py-12 text-center text-xs text-ash">
                      Сообщений пока нет — напиши другу или подключи ИИ.
                    </div>
                  ) : (
                    chatMessages.map((m) => (
                      <div
                        key={m.id}
                        className={`rounded-xl px-3 py-2 border text-xs ${
                          m.is_ai
                            ? 'bg-indigo/10 border-indigo/35'
                            : 'bg-card/85 border-hairline'
                        }`}
                      >
                        <div className="flex items-center gap-1.5 mb-1">
                          {m.is_ai && <Bot className="w-3 h-3 text-indigo" />}
                          <span className={`font-semibold text-[11px] ${m.is_ai ? 'text-[#c7d2fe]' : 'text-emerald'}`}>
                            {m.sender_name}
                          </span>
                          {m.is_ai && (
                            <span className="text-[9px] font-mono px-1 rounded bg-indigo/25 text-[#c7d2fe]">AI</span>
                          )}
                        </div>
                        <div className="text-body whitespace-pre-wrap break-words leading-relaxed">
                          {m.text}
                        </div>
                      </div>
                    ))
                  )}
                  <div ref={chatEndRef} />
                </div>

                <div className="p-3 border-t border-hairline flex gap-2">
                  <input
                    value={chatInput}
                    onChange={(e) => setChatInput(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.shiftKey) {
                        e.preventDefault();
                        void handleSendChat();
                      }
                    }}
                    placeholder="Написать сообщение..."
                    className="flex-1 input-field rounded-lg px-3 py-2 text-xs"
                  />
                  <MagneticButton
                    variant="indigo"
                    onClick={() => void handleSendChat()}
                    className="px-3 py-2 rounded-lg"
                  >
                    <Send className="w-3.5 h-3.5" />
                  </MagneticButton>
                </div>
              </motion.aside>
            )}
          </AnimatePresence>
        </div>

        {/* Log Drawer */}
        <AnimatePresence>
          {showLogs && (
            <motion.div
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 148, opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ duration: 0.2 }}
              className="relative z-20 shrink-0 border-t border-hairline bg-void/95 font-mono text-[10.5px] overflow-y-auto px-4 py-2 space-y-0.5 select-text"
            >
              {logs.length === 0 ? (
                <div className="text-ash py-2">Лог событий пуст.</div>
              ) : (
                logs.map((l, i) => (
                  <div
                    key={i}
                    className={
                      l.level === 'error'
                        ? 'text-crimson'
                        : l.level === 'warn'
                        ? 'text-amber'
                        : 'text-mute'
                    }
                  >
                    <span className="text-ash mr-2">{l.ts}</span>
                    {l.message}
                  </div>
                ))
              )}
            </motion.div>
          )}
        </AnimatePresence>

        {/* Status Bar */}
        <footer className="relative z-20 h-7 shrink-0 px-4 border-t border-hairline bg-surface/85 backdrop-blur-xl flex items-center justify-between text-[10.5px] font-mono text-mute">
          <div className="flex items-center gap-4 min-w-0">
            <span className="flex items-center gap-1.5 truncate">
              {snap?.local_server.running ? (
                <>
                  <Wifi className="w-3 h-3 text-emerald" />
                  <span className="text-emerald">
                    {snap.local_server.is_radmin ? 'Radmin' : 'LAN'} {snap.local_server.public_ip}
                  </span>
                </>
              ) : snap?.server.connected ? (
                <>
                  <Wifi className="w-3 h-3 text-emerald" />
                  <span className="text-emerald">VPS онлайн</span>
                </>
              ) : (
                <>
                  <WifiOff className="w-3 h-3 text-crimson" />
                  <span className="text-crimson">Оффлайн</span>
                </>
              )}
            </span>

            <span className="flex items-center gap-1.5">
              <Server className="w-3 h-3 text-ash" />
              {snap?.hosting ? (
                <span className="text-crimson">Хост: {snap.host_engine || 'активен'}</span>
              ) : (
                <span>Хост выкл.</span>
              )}
            </span>
          </div>

          <div className="flex items-center gap-3 shrink-0">
            {snap?.client.active ? (
              <>
                <span className="px-1.5 py-0.5 rounded bg-emerald/15 text-emerald">
                  {ROUTE_LABEL[snap.client.route_mode]}
                </span>
                <SlidingNumber value={Math.round(snap.client.rtt_ms)} suffix="ms" className="text-body" />
                <span>{(snap.client.rx_mbps + snap.client.tx_mbps).toFixed(1)} Mbps</span>
              </>
            ) : (
              <span className="text-ash">Не активен</span>
            )}
          </div>
        </footer>

        <ToastStack
          toasts={toasts}
          onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
        />

        <ChangelogModal
          open={changelogOpen}
          onClose={() => setChangelogOpen(false)}
          updateInfo={updateInfo}
          updating={updating}
          onApplyUpdate={() => void handleApplyUpdate()}
        />

        <ApprovalModal
          joinReq={joinReq}
          friendInvite={friendInvite}
          friendKnock={friendKnock}
          onRespondJoin={(pendingId, approved, preset, trust) => {
            setJoinReq(null);
            void runAction('join-dec', () => AppAPI.respondJoinRequest(pendingId, approved, preset, trust));
          }}
          onAcceptInvite={(inviteStr) => {
            setFriendInvite(null);
            void runAction('inv-acc', () => AppAPI.acceptFriendInvite(inviteStr));
          }}
          onDismissInvite={() => setFriendInvite(null)}
          onAcceptKnock={(knockId, preset) => {
            setFriendKnock(null);
            void runAction('kn-acc', () => AppAPI.acceptFriendKnock(knockId, preset), 'Комната создана, инвайт отправлен!');
          }}
          onDismissKnock={() => setFriendKnock(null)}
        />

        {showSplash && (
          <SplashScreen
            ready={snap !== null}
            onComplete={() => setShowSplash(false)}
          />
        )}
      </div>
    </MotionConfig>
  );
}

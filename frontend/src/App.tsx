import { useEffect, useState, useCallback, useRef } from 'react';
import { AnimatePresence, MotionConfig, motion } from 'motion/react';
import {
  AuroraBackground,
  BorderBeam,
  ShimmerButton,
  SpotlightCard,
} from './components/MotionPrimitives';
import {
  Monitor,
  Users,
  Download,
  Settings,
  Power,
  Copy,
  Check,
  Shield,
  Gamepad2,
  Keyboard,
  MousePointer2,
  VolumeX,
  Volume2,
  Eye,
  Wifi,
  WifiOff,
  Server,
  RefreshCw,
  UserX,
  Minus,
  Square,
  X,
  Play,
  Square as StopIcon,
  Terminal,
  Zap,
  KeyRound,
  AlertTriangle,
  MessageSquare,
  Send,
  Bot,
  Trash2,
  ClipboardPaste,
} from 'lucide-react';
import { AppAPI, WindowControls, hasWailsRuntime, onEvent, onSetupProgress } from './api';
import type {
  AppSnapshot,
  ChatMessage,
  GuestInfo,
  GuestPermissions,
  LogEntry,
  PermissionPreset,
  RouteMode,
  SettingsDTO,
  SetupProgressEvent,
  UpdateInfo,
} from './types';

type Tab = 'pcs' | 'coop' | 'runtime' | 'settings';

const ROUTE_META: Record<RouteMode, { label: string; color: string; bg: string; dot: string }> = {
  p2p_direct: { label: 'P2P Direct', color: 'text-okGlow', bg: 'bg-ok/15 border-ok/35', dot: 'bg-okGlow' },
  udp_relay: { label: 'UDP Relay', color: 'text-warn', bg: 'bg-warn/15 border-warn/35', dot: 'bg-warn' },
  wss_relay: { label: 'WSS Relay', color: 'text-warn', bg: 'bg-warn/15 border-warn/35', dot: 'bg-warn' },
  connecting: { label: 'Подключение…', color: 'text-textMuted', bg: 'bg-white/[0.04] border-white/10', dot: 'bg-textMuted' },
  offline: { label: 'Не активен', color: 'text-textMuted', bg: 'bg-white/[0.04] border-white/10', dot: 'bg-borderStrong' },
};

const PRESET_META: Record<PermissionPreset, { label: string; desc: string; icon: typeof Eye }> = {
  view_only: {
    label: 'Только просмотр',
    desc: 'Экран + звук, без управления',
    icon: Eye,
  },
  coop_gamepad: {
    label: 'Кооп (геймпад)',
    desc: 'Экран + геймпад, без мыши и клавы',
    icon: Gamepad2,
  },
  full_control: {
    label: 'Полный контроль',
    desc: 'Мышь, клавиатура, геймпад и запуск',
    icon: Shield,
  },
};

function createDemoSnapshot(): AppSnapshot {
  return {
    server: { connected: false, server_url: 'ws://127.0.0.1:8080/ws', ping_ms: 0 },
    local_server: { running: false, public_ip: '127.0.0.1', is_radmin: false, share_url: '' },
    hosting: false,
    host_engine: '',
    my_hosts: [],
    room: {
      active: false,
      room_code: '',
      invite_string: '',
      preset: 'coop_gamepad',
      expires_at: 0,
      guests: [],
    },
    client: {
      active: false,
      session_id: 0,
      stage: 'idle',
      host_name: '',
      local_proxy_ip: '',
      route_mode: 'offline',
      rtt_ms: 0,
      tx_mbps: 0,
      rx_mbps: 0,
    },
    echo_cancel: {
      enabled: true,
      active: false,
      available: false,
    },
    runtime: {
      moonlight_installed: false,
      moonlight_path: '',
      apollo_installed: false,
      apollo_path: '',
      sunshine_installed: false,
      sunshine_path: '',
      active_host_engine: '',
      active_host_path: '',
      vigembus_installed: false,
      sudovda_installed: false,
      runtime_dir: '',
    },
    settings: {
      device_id: 'preview-local',
      device_name: 'WarpLink-PC',
      owner_token: 'wl-preview',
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
}

export default function App() {
  const [tab, setTab] = useState<Tab>('coop');
  const [snap, setSnap] = useState<AppSnapshot>(createDemoSnapshot);
  const [draftSettings, setDraftSettings] = useState<SettingsDTO | null>(null);
  const [joinCode, setJoinCode] = useState('');
  const [roomPreset, setRoomPreset] = useState<PermissionPreset>('coop_gamepad');
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [toast, setToast] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);
  const [progress, setProgress] = useState<SetupProgressEvent | null>(null);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [showLogs, setShowLogs] = useState(false);
  const [showChat, setShowChat] = useState(false);
  const [chatMsgs, setChatMsgs] = useState<ChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');
  const [unreadChat, setUnreadChat] = useState(0);
  const showChatRef = useRef(false);
  const chatBottomRef = useRef<HTMLDivElement | null>(null);
  const [pingTest, setPingTest] = useState<string | null>(null);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);

  useEffect(() => {
    showChatRef.current = showChat;
    if (showChat) {
      setUnreadChat(0);
      chatBottomRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [showChat, chatMsgs.length]);

  const notify = useCallback((kind: 'ok' | 'err', text: string) => {
    setToast({ kind, text });
    window.setTimeout(() => setToast((cur) => (cur?.text === text ? null : cur)), 4000);
  }, []);

  const copyText = useCallback((key: string, text: string) => {
    navigator.clipboard?.writeText(text).catch(() => {});
    setCopiedKey(key);
    window.setTimeout(() => setCopiedKey((c) => (c === key ? null : c)), 1500);
  }, []);

  useEffect(() => {
    if (!hasWailsRuntime()) return;

    AppAPI.getSnapshot()
      .then((s) => {
        setSnap(s);
        setDraftSettings(s.settings);
      })
      .catch((e) => notify('err', String(e)));

    AppAPI.checkUpdate()
      .then((u) => setUpdateInfo(u))
      .catch(() => {});

    AppAPI.getChatMessages()
      .then((list) => {
        if (Array.isArray(list)) setChatMsgs(list);
      })
      .catch(() => {});

    const offSnap = onEvent<AppSnapshot>('app:snapshot', (s) => {
      if (!s) return;
      setSnap(s);
      setDraftSettings((prev) => prev ?? s.settings);
    });
    const offProg = onSetupProgress((ev) => {
      setProgress(ev);
      if (ev.percent >= 100) {
        window.setTimeout(() => setProgress(null), 2000);
      }
    });
    const offLog = onEvent<LogEntry>('app:log', (entry) => {
      if (!entry) return;
      setLogs((prev) => [entry, ...prev].slice(0, 60));
    });
    const offChat = onEvent<ChatMessage>('app:chat', (msg) => {
      if (!msg || !msg.text) return;
      setChatMsgs((prev) => {
        if (prev.some((m) => m.id === msg.id)) return prev;
        return [...prev, msg].slice(-200);
      });
      if (!showChatRef.current) {
        setUnreadChat((n) => n + 1);
      }
    });
    const offChatClear = onEvent<boolean>('app:chat_clear', () => {
      setChatMsgs([]);
      setUnreadChat(0);
    });

    return () => {
      offSnap();
      offProg();
      offLog();
      offChat();
      offChatClear();
    };
  }, [notify]);

  const runAction = async (key: string, fn: () => Promise<unknown>, okMsg?: string) => {
    setBusy(key);
    try {
      await fn();
      if (okMsg) notify('ok', okMsg);
    } catch (e) {
      notify('err', e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(null);
    }
  };

  const formatCodeInput = (val: string) => {
    if (val.includes('#') || val.includes('.') || val.includes(':')) {
      return val.trim();
    }
    const digits = val.replace(/\D/g, '').slice(0, 6);
    if (digits.length > 3) return `${digits.slice(0, 3)}-${digits.slice(3)}`;
    return digits;
  };

  const isValidJoinInput = (val: string) => {
    const trimmed = val.trim();
    const codePart = trimmed.includes('#') ? trimmed.split('#').slice(1).join('#') : trimmed;
    return codePart.replace(/\D/g, '').length === 6;
  };

  const activeRoute: RouteMode = snap.client.active
    ? snap.client.route_mode
    : snap.room.guests.length > 0
      ? snap.room.guests[0].route_mode
      : 'offline';
  const activeRTT = snap.client.active
    ? snap.client.rtt_ms
    : snap.room.guests.length > 0
      ? snap.room.guests[0].rtt_ms
      : 0;
  const activeMbps = snap.client.active
    ? snap.client.rx_mbps
    : snap.room.guests.length > 0
      ? snap.room.guests[0].tx_mbps
      : 0;
  const routeBadge = ROUTE_META[activeRoute] ?? ROUTE_META.offline;

  const settings = draftSettings ?? snap.settings;

  const navItems: { id: Tab; icon: typeof Monitor; label: string }[] = [
    { id: 'coop', icon: Users, label: 'Кооп' },
    { id: 'pcs', icon: Monitor, label: 'Мои ПК' },
    { id: 'runtime', icon: Download, label: 'Рантайм' },
    { id: 'settings', icon: Settings, label: 'Опции' },
  ];

  return (
    <MotionConfig reducedMotion="user">
    <div className="flex flex-col h-screen bg-canvas text-textMain border border-white/[0.06] overflow-hidden">
      {/* Custom Frameless Titlebar */}
      <header className="h-10 bg-rail/95 backdrop-blur-md flex items-center justify-between pl-3 pr-1 border-b border-white/[0.06] wails-drag shrink-0">
        <div className="flex items-center gap-2.5">
          <div className="w-5 h-5 rounded-md bg-gradient-to-br from-brand to-[#828fff] flex items-center justify-center shadow-glowBrand">
            <Zap className="w-3.5 h-3.5 text-white" />
          </div>
          <span className="text-[13px] font-semibold tracking-tight text-textMain">WarpLink</span>
          <span className="text-[10px] px-1.5 py-0.5 rounded-md bg-white/[0.05] border border-white/[0.07] text-textMuted font-mono tabular-nums">
            {updateInfo?.current_version || 'v0.3.2'}
          </span>
        </div>

        <div className="flex items-center gap-1 wails-no-drag">
          {updateInfo?.available ? (
            <button
              disabled={busy === 'update'}
              onClick={() => runAction('update', () => AppAPI.applyUpdate())}
              className="mr-1 px-2.5 h-6 rounded-md bg-ok hover:bg-ok/90 disabled:opacity-50 text-white text-[11px] font-semibold flex items-center gap-1 shadow-glowOk transition-all"
              title={`Обновить до ${updateInfo.latest_version}`}
            >
              <Download className="w-3 h-3" />
              {busy === 'update' ? 'Обновляем…' : `Обновить до ${updateInfo.latest_version}`}
            </button>
          ) : (
            <button
              disabled={busy === 'check-upd'}
              onClick={() =>
                runAction('check-upd', async () => {
                  const u = await AppAPI.checkUpdate();
                  setUpdateInfo(u);
                  if (u.available) {
                    notify('ok', `Доступна новая версия ${u.latest_version}!`);
                  } else {
                    notify('ok', `Установлена последняя версия (${u.current_version})`);
                  }
                })
              }
              title="Проверить обновления"
              className="px-2.5 h-7 flex items-center gap-1.5 rounded-md text-[11px] text-textMuted hover:bg-white/[0.06] hover:text-textMain border border-transparent hover:border-white/[0.07] transition-all"
            >
              <RefreshCw className={`w-3 h-3 ${busy === 'check-upd' ? 'animate-spin' : ''}`} />
              <span>Обновить</span>
            </button>
          )}
          <button
            onClick={() => setShowChat((v) => !v)}
            title="Чат комнаты (реалтайм с другом и ИИ)"
            className={`relative px-2.5 h-7 flex items-center gap-1.5 rounded-md text-[11px] border transition-all ${
              showChat
                ? 'bg-brand/20 text-brand border-brand/40 shadow-glowBrand'
                : 'text-textMuted border-transparent hover:bg-white/[0.06] hover:text-textMain hover:border-white/[0.07]'
            }`}
          >
            <MessageSquare className="w-3.5 h-3.5" />
            <span>Чат</span>
            {unreadChat > 0 && (
              <span className="min-w-[16px] h-4 px-1 rounded-full bg-danger text-white text-[10px] font-bold flex items-center justify-center tabular-nums">
                {unreadChat > 99 ? '99+' : unreadChat}
              </span>
            )}
          </button>
          <button
            onClick={() => setShowLogs((v) => !v)}
            title="Журнал событий"
            className={`w-7 h-7 flex items-center justify-center rounded-md border transition-all ${
              showLogs
                ? 'bg-brand/20 text-brand border-brand/40'
                : 'text-textMuted border-transparent hover:bg-white/[0.06] hover:text-textMain'
            }`}
          >
            <Terminal className="w-3.5 h-3.5" />
          </button>

          <div className="w-px h-4 bg-white/[0.08] mx-1" />

          <button
            onClick={WindowControls.minimize}
            className="w-8 h-7 flex items-center justify-center text-textMuted hover:bg-white/[0.07] hover:text-textMain rounded-md transition-colors"
          >
            <Minus className="w-3.5 h-3.5" />
          </button>
          <button
            onClick={WindowControls.toggleMaximize}
            className="w-8 h-7 flex items-center justify-center text-textMuted hover:bg-white/[0.07] hover:text-textMain rounded-md transition-colors"
          >
            <Square className="w-3 h-3" />
          </button>
          <button
            onClick={WindowControls.close}
            className="w-8 h-7 flex items-center justify-center text-textMuted hover:bg-danger hover:text-white rounded-md transition-colors"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      </header>

      {/* Main Layout */}
      <div className="flex flex-1 min-h-0">
        {/* Left Navigation Rail */}
        <aside className="w-[70px] bg-rail border-r border-white/[0.06] flex flex-col items-center py-3 gap-1.5 shrink-0">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <motion.button
                key={item.id}
                onClick={() => setTab(item.id)}
                title={item.label}
                whileHover={{ scale: 1.03 }}
                whileTap={{ scale: 0.94 }}
                transition={{ type: 'spring', stiffness: 520, damping: 32 }}
                className={`group relative w-14 py-2 rounded-xl flex flex-col items-center justify-center gap-1 transition-colors ${
                  active ? 'text-textMain' : 'text-textMuted hover:text-textSub'
                }`}
              >
                {active && (
                  <>
                    <motion.div
                      layoutId="nav-active-pill"
                      transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                      className="absolute inset-0 rounded-xl bg-brand/15 border border-brand/35 shadow-glowBrand"
                    />
                    <motion.span
                      layoutId="nav-active-bar"
                      transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                      className="absolute -left-[7px] top-1/2 -translate-y-1/2 w-[3px] h-6 bg-brand rounded-r-full shadow-glowBrand"
                    />
                  </>
                )}
                <Icon className={`relative z-10 w-[18px] h-[18px] ${active ? 'text-[#828fff]' : ''}`} />
                <span className="relative z-10 text-[10px] font-medium leading-none tracking-tight">
                  {item.label}
                </span>
              </motion.button>
            );
          })}

          <div className="flex-1" />

          {/* Quick Host Toggle */}
          <motion.button
            whileHover={{ scale: 1.06 }}
            whileTap={{ scale: 0.92 }}
            transition={{ type: 'spring', stiffness: 500, damping: 28 }}
            onClick={() =>
              runAction(
                'toggle-host',
                () => (snap.hosting ? AppAPI.stopHosting() : AppAPI.startHosting()),
                snap.hosting ? 'Хостинг остановлен' : 'Хостинг запущен'
              )
            }
            disabled={busy === 'toggle-host'}
            title={snap.hosting ? 'Остановить хостинг' : 'Запустить хостинг'}
            className={`relative w-11 h-11 rounded-xl flex items-center justify-center border transition-colors ${
              snap.hosting
                ? 'bg-ok/15 border-ok/45 text-okGlow shadow-glowOk hover:bg-ok/25'
                : 'bg-panel border-white/[0.07] text-textMuted hover:text-textMain hover:border-brand/50'
            }`}
          >
            <Power className="w-[18px] h-[18px]" />
          </motion.button>
        </aside>

        {/* Content Pane */}
        <main className="flex-1 overflow-y-auto p-6 relative ambient-bg">
          <AuroraBackground />
          <div className="relative z-10 space-y-5">
          {/* Global Live Connected Guests Bar (Parsec-style) */}
          <AnimatePresence>
          {snap.room.guests.length > 0 && (
            <motion.div
              initial={{ opacity: 0, y: -10, scale: 0.98 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: -8, scale: 0.98 }}
              transition={{ duration: 0.2, ease: 'easeOut' }}
              className="relative overflow-hidden rounded-xl p-4 space-y-3 bg-gradient-to-br from-ok/[0.09] via-[#10141a] to-[#0e1015] border border-ok/35 shadow-glowOk"
            >
              <BorderBeam colorFrom="#34d399" colorTo="#5e6ad2" duration={5} />
              <div className="flex items-center justify-between gap-2">
                <div className="text-xs font-semibold text-okGlow flex items-center gap-2">
                  <span className="w-2 h-2 rounded-full bg-okGlow animate-pulse" />
                  В эфире ({snap.room.guests.length}) — права меняются мгновенно
                </div>
                <button
                  onClick={() =>
                    runAction('echo-toggle', () =>
                      AppAPI.setEchoCancelDiscord(!snap.settings.echo_cancel_discord)
                    )
                  }
                  className={`flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[11px] font-medium border transition-all ${
                    snap.echo_cancel?.active
                      ? 'bg-ok/15 border-ok/40 text-okGlow'
                      : 'bg-panel border-white/[0.08] text-textMuted hover:text-textMain'
                  }`}
                  title="Подавление эха Discord (как в Parsec)"
                >
                  {snap.echo_cancel?.active ? (
                    <VolumeX className="w-3.5 h-3.5" />
                  ) : (
                    <Volume2 className="w-3.5 h-3.5" />
                  )}
                  {snap.echo_cancel?.active ? 'Discord заглушён' : 'Эхо-подавление выкл.'}
                </button>
              </div>
              <div className="space-y-2">
                {snap.room.guests.map((g) => (
                  <GuestLiveRow
                    key={`top-${g.session_id}`}
                    guest={g}
                    busy={busy}
                    onToggle={(perms) =>
                      runAction(`perm-${g.session_id}`, () =>
                        AppAPI.updateGuestPermissions(g.session_id, perms)
                      )
                    }
                    onKick={() =>
                      runAction(`kick-${g.session_id}`, () => AppAPI.kickGuest(g.session_id))
                    }
                  />
                ))}
              </div>
            </motion.div>
          )}
          </AnimatePresence>

          {/* Active Client Session Banner */}
          <AnimatePresence>
          {snap.client.active && (
            <motion.div
              initial={{ opacity: 0, y: -10, scale: 0.98 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: -8, scale: 0.98 }}
              transition={{ duration: 0.2, ease: 'easeOut' }}
              className="relative overflow-hidden rounded-xl p-4 flex items-center justify-between gap-3 bg-gradient-to-br from-brand/[0.12] via-[#11131b] to-[#0e1015] border border-brand/40 shadow-glowBrand"
            >
              <BorderBeam colorFrom="#828fff" colorTo="#a855f7" duration={5} />
              <div className="flex items-center gap-3.5 min-w-0">
                <div className="w-10 h-10 rounded-lg bg-brand/20 border border-brand/30 flex items-center justify-center shrink-0">
                  <Monitor className="w-5 h-5 text-[#828fff]" />
                </div>
                <div className="min-w-0">
                  <div className="text-sm font-semibold flex items-center gap-2">
                    <span className="truncate">{snap.client.host_name || 'Удалённый ПК'}</span>
                    <span
                      className={`text-[10px] px-2 py-0.5 rounded-full border flex items-center gap-1.5 shrink-0 ${routeBadge.bg} ${routeBadge.color}`}
                    >
                      <span className={`w-1.5 h-1.5 rounded-full ${routeBadge.dot}`} />
                      {routeBadge.label}
                    </span>
                  </div>
                  <div className="text-xs text-textMuted font-mono tabular-nums mt-0.5 truncate">
                    {snap.client.stage === 'connecting_tunnel' && 'Поднимаем AmneziaWG туннель…'}
                    {snap.client.stage === 'pairing' && 'Авто-спаривание Moonlight (Zero-Touch)…'}
                    {snap.client.stage === 'streaming' &&
                      `Стрим активен • ${snap.client.local_proxy_ip} • RTT ${snap.client.rtt_ms.toFixed(1)} мс`}
                    {snap.client.stage === 'error' && (
                      <span className="text-danger">{snap.client.error}</span>
                    )}
                  </div>
                </div>
              </div>
              <button
                onClick={() => runAction('disconnect', () => AppAPI.disconnectClient())}
                className="shrink-0 px-3.5 py-2 rounded-lg bg-danger/15 border border-danger/35 text-danger hover:bg-danger hover:text-white text-xs font-semibold transition-all"
              >
                Отключиться
              </button>
            </motion.div>
          )}
          </AnimatePresence>

          {/* Setup Progress Bar */}
          {progress && (
            <div className="surface-card rounded-xl p-4 space-y-2 border-brand/40">
              <div className="flex justify-between text-xs">
                <span className="font-semibold text-textMain capitalize">{progress.component}</span>
                <span className="font-mono text-[#828fff] tabular-nums">{progress.percent}%</span>
              </div>
              <div className="h-1.5 rounded-full bg-rail overflow-hidden border border-white/[0.05]">
                <div
                  className="h-full bg-gradient-to-r from-brand to-[#828fff] transition-all duration-200"
                  style={{ width: `${progress.percent}%` }}
                />
              </div>
              <div className="text-[11px] text-textMuted">{progress.message}</div>
            </div>
          )}

          {/* TAB CONTENT WITH FLUID TRANSITIONS */}
          <AnimatePresence mode="wait">
          <motion.div
            key={tab}
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            transition={{ duration: 0.16, ease: 'easeOut' }}
          >
          {/* TAB: COOP / SHARE */}
          {tab === 'coop' && (
            <div className="space-y-5 max-w-4xl">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h1 className="text-2xl font-semibold tracking-tight text-textMain">Кооп и шеринг экрана</h1>
                  <p className="text-xs text-textMuted mt-1">
                    P2P-туннель поверх Radmin VPN без VPS и проброса портов
                  </p>
                </div>
                <button
                  disabled={busy === 'local-srv'}
                  onClick={() =>
                    runAction(
                      'local-srv',
                      () =>
                        snap.local_server?.running
                          ? AppAPI.stopLocalServer()
                          : AppAPI.startLocalServer(),
                      snap.local_server?.running
                        ? 'Встроенный сервер остановлен'
                        : 'Встроенный сервер запущен'
                    )
                  }
                  className={`flex items-center gap-2 px-3.5 py-2 rounded-lg text-xs font-medium border transition-all shrink-0 ${
                    snap.local_server?.running
                      ? 'bg-ok/15 border-ok/40 text-okGlow shadow-glowOk hover:bg-ok/25'
                      : 'surface-card text-textSub hover:border-brand/50 hover:text-textMain'
                  }`}
                >
                  <span
                    className={`w-2 h-2 rounded-full ${
                      snap.local_server?.running ? 'bg-okGlow animate-pulse' : 'bg-textMuted'
                    }`}
                  />
                  <span className="font-mono tabular-nums">
                    {snap.local_server?.running
                      ? `${snap.local_server.is_radmin ? 'Radmin' : 'LAN'} ${snap.local_server.public_ip}`
                      : `Сервер (${snap.local_server?.is_radmin ? snap.local_server.public_ip : 'Radmin / LAN'})`}
                  </span>
                </button>
              </div>

              {/* Join Friend's Room */}
              <SpotlightCard className="rounded-2xl p-5">
              <div className="space-y-3.5">
                <div>
                  <div className="text-sm font-semibold tracking-tight">Подключиться к другу</div>
                  <div className="text-xs text-textMuted mt-0.5">
                    Вставь инвайт вида <span className="font-mono text-textSub">26.x.x.x#749-281</span> или 6 цифр
                  </div>
                </div>
                <div className="flex gap-2">
                  <input
                    value={joinCode}
                    onChange={(e) => setJoinCode(formatCodeInput(e.target.value))}
                    placeholder="26.142.15.88#749-281"
                    className="flex-1 input-field rounded-xl px-4 py-3 font-mono text-base tracking-wide text-center text-textMain placeholder:text-textMuted/35 tabular-nums"
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && isValidJoinInput(joinCode)) {
                        runAction('join', () => AppAPI.joinRoom(joinCode));
                      }
                    }}
                  />
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        const txt = await navigator.clipboard.readText();
                        if (txt) setJoinCode(formatCodeInput(txt));
                      } catch {
                        notify('err', 'Не удалось прочитать буфер обмена');
                      }
                    }}
                    title="Вставить из буфера"
                    className="px-3.5 rounded-xl bg-elevated border border-white/[0.08] hover:border-brand/50 text-textSub hover:text-textMain flex items-center gap-1.5 text-xs font-medium transition-all"
                  >
                    <ClipboardPaste className="w-4 h-4" />
                    <span className="hidden sm:inline">Вставить</span>
                  </button>
                  <ShimmerButton
                    variant="brand"
                    disabled={busy === 'join' || !isValidJoinInput(joinCode)}
                    onClick={() => runAction('join', () => AppAPI.joinRoom(joinCode))}
                    className="px-7 rounded-xl text-sm"
                  >
                    Войти
                  </ShimmerButton>
                </div>
              </div>
              </SpotlightCard>

              {/* Host Invite Room */}
              <SpotlightCard spotlightColor="rgba(52, 211, 153, 0.11)" className="rounded-2xl p-5">
              <div className="space-y-4">
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <div className="text-sm font-semibold tracking-tight">Пригласить друга на этот ПК</div>
                    <div className="text-xs text-textMuted mt-0.5">
                      Права можно переключать прямо во время стрима
                    </div>
                  </div>
                  {snap.room.active && (
                    <button
                      onClick={() => runAction('close-room', () => AppAPI.closeRoom(), 'Комната закрыта')}
                      className="text-xs text-danger/90 hover:text-danger hover:underline transition-colors"
                    >
                      Закрыть комнату
                    </button>
                  )}
                </div>

                {/* Preset selector */}
                <div className="grid grid-cols-1 md:grid-cols-3 gap-2.5">
                  {(Object.keys(PRESET_META) as PermissionPreset[]).map((key) => {
                    const meta = PRESET_META[key];
                    const Icon = meta.icon;
                    const active = roomPreset === key;
                    return (
                      <motion.button
                        key={key}
                        whileHover={{ y: -2 }}
                        whileTap={{ scale: 0.97 }}
                        transition={{ type: 'spring', stiffness: 520, damping: 30 }}
                        onClick={() => {
                          setRoomPreset(key);
                          if (snap.room.active) {
                            runAction(
                              'room-preset',
                              () => AppAPI.setRoomPreset(key),
                              `Пресет для новых гостей: ${meta.label}`
                            );
                          }
                        }}
                        className={`text-left p-3.5 rounded-xl border transition-colors ${
                          active
                            ? 'bg-brand/[0.13] border-brand/55 text-textMain shadow-glowBrand'
                            : 'bg-[#0d0e12] border-white/[0.06] text-textSub hover:border-white/15 hover:bg-elevated'
                        }`}
                      >
                        <div className="flex items-center gap-2.5 text-xs font-semibold">
                          <div
                            className={`w-7 h-7 rounded-lg flex items-center justify-center border ${
                              active
                                ? 'bg-brand/25 border-brand/40 text-[#9aa5ff]'
                                : 'bg-white/[0.03] border-white/[0.07] text-textMuted'
                            }`}
                          >
                            <Icon className="w-3.5 h-3.5" />
                          </div>
                          {meta.label}
                        </div>
                        <div className="text-[11px] text-textMuted mt-2 leading-snug">{meta.desc}</div>
                      </motion.button>
                    );
                  })}
                </div>

                {!snap.room.active ? (
                  <ShimmerButton
                    variant="ok"
                    disabled={busy === 'create-room'}
                    onClick={() =>
                      runAction(
                        'create-room',
                        () => AppAPI.createRoom(roomPreset, snap.settings.host_app_name),
                        'Код комнаты создан'
                      )
                    }
                    className="w-full py-3 rounded-xl text-sm"
                  >
                    {busy === 'create-room' ? 'Запускаем сервер и хост…' : 'Создать код комнаты'}
                  </ShimmerButton>
                ) : (
                  <motion.div
                    initial={{ opacity: 0, scale: 0.97 }}
                    animate={{ opacity: 1, scale: 1 }}
                    transition={{ type: 'spring', stiffness: 460, damping: 30 }}
                    className="relative overflow-hidden rounded-xl p-4 flex items-center justify-between gap-3 bg-gradient-to-br from-ok/[0.11] via-[#0d1014] to-[#0a0c10] border border-ok/35"
                  >
                    <BorderBeam colorFrom="#34d399" colorTo="#5e6ad2" duration={4.5} />
                    <div className="min-w-0 relative z-10">
                      <div className="text-[10px] font-semibold text-okGlow/90 uppercase tracking-widest">
                        Инвайт для друга • {PRESET_META[snap.room.preset]?.label}
                      </div>
                      <div className="text-2xl font-mono font-bold tracking-wider text-textMain mt-1 truncate tabular-nums">
                        {snap.room.invite_string || snap.room.room_code}
                      </div>
                    </div>
                    <motion.button
                      whileHover={{ scale: 1.03 }}
                      whileTap={{ scale: 0.95 }}
                      onClick={() => copyText('room', snap.room.invite_string || snap.room.room_code)}
                      className="relative z-10 shrink-0 flex items-center gap-1.5 px-4 py-2.5 rounded-xl bg-brand hover:bg-brandHover text-white text-xs font-semibold shadow-glowBrand transition-colors"
                    >
                      {copiedKey === 'room' ? (
                        <>
                          <Check className="w-4 h-4" /> Скопировано
                        </>
                      ) : (
                        <>
                          <Copy className="w-4 h-4" /> Копировать
                        </>
                      )}
                    </motion.button>
                  </motion.div>
                )}

                {/* Echo Cancelling Toggle */}
                <div className="bg-[#0d0e12] border border-white/[0.06] rounded-xl p-3.5 flex items-center justify-between gap-3">
                  <div className="flex items-center gap-3 min-w-0">
                    <div
                      className={`w-9 h-9 rounded-lg flex items-center justify-center border shrink-0 ${
                        snap.echo_cancel?.active
                          ? 'bg-ok/15 border-ok/40 text-okGlow'
                          : snap.settings.echo_cancel_discord && snap.echo_cancel?.available
                            ? 'bg-brand/15 border-brand/35 text-[#9aa5ff]'
                            : 'bg-panel border-white/[0.07] text-textMuted'
                      }`}
                    >
                      {snap.echo_cancel?.active || snap.settings.echo_cancel_discord ? (
                        <VolumeX className="w-4 h-4" />
                      ) : (
                        <Volume2 className="w-4 h-4" />
                      )}
                    </div>
                    <div className="min-w-0">
                      <div className="text-xs font-semibold text-textMain">
                        Не передавать Discord другу (Echo Cancelling)
                      </div>
                      <div className="text-[11px] text-textMuted truncate mt-0.5">
                        {snap.echo_cancel?.active
                          ? `Активно • ${snap.echo_cancel.virtual_device_name} → ${snap.echo_cancel.real_device_name}`
                          : !snap.settings.echo_cancel_discord
                            ? 'Выключено — передаётся весь системный звук'
                            : snap.echo_cancel?.available
                              ? `Готово (${snap.echo_cancel.virtual_device_name} → ${snap.echo_cancel.real_device_name})`
                              : snap.echo_cancel?.error || 'Не найден Steam Streaming Speakers или VB-Cable'}
                      </div>
                    </div>
                  </div>
                  <ToggleSwitch
                    checked={snap.settings.echo_cancel_discord}
                    disabled={busy === 'echo-toggle'}
                    onChange={(next) =>
                      runAction(
                        'echo-toggle',
                        () => AppAPI.setEchoCancelDiscord(next),
                        next ? 'Подавление эха Discord включено' : 'Подавление эха Discord выключено'
                      )
                    }
                  />
                </div>

                {/* Active Guests List */}
                <div className="space-y-2 pt-1">
                  <div className="text-[10px] font-semibold text-textMuted uppercase tracking-widest">
                    Подключённые гости ({snap.room.guests.length})
                  </div>
                  {snap.room.guests.length === 0 ? (
                    <div className="text-xs text-textMuted bg-[#0d0e12] border border-dashed border-white/[0.08] rounded-xl p-4 text-center">
                      Пока никто не подключился — скинь инвайт другу
                    </div>
                  ) : (
                    snap.room.guests.map((g) => (
                      <GuestLiveRow
                        key={g.session_id}
                        guest={g}
                        busy={busy}
                        onToggle={(perms) =>
                          runAction(`perm-${g.session_id}`, () =>
                            AppAPI.updateGuestPermissions(g.session_id, perms)
                          )
                        }
                        onKick={() =>
                          runAction(`kick-${g.session_id}`, () => AppAPI.kickGuest(g.session_id))
                        }
                      />
                    ))
                  )}
                </div>
              </div>
              </SpotlightCard>
            </div>
          )}

          {/* TAB: MY PCs */}
          {tab === 'pcs' && (
            <div className="space-y-5 max-w-4xl">
              <div className="flex items-center justify-between">
                <div>
                  <h1 className="text-2xl font-semibold tracking-tight">Мои компьютеры</h1>
                  <p className="text-xs text-textMuted mt-1">
                    Подключайся к своим ПК в 1 клик поверх зашифрованного туннеля
                  </p>
                </div>
                <button
                  onClick={() => runAction('refresh-srv', () => AppAPI.reconnectServer())}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg surface-card text-xs text-textSub hover:border-brand/50 transition-colors"
                >
                  <RefreshCw className="w-3.5 h-3.5" />
                  Обновить
                </button>
              </div>

              {/* This PC Host Card */}
              <div className="surface-card rounded-2xl p-5 flex flex-wrap items-center justify-between gap-4">
                <div className="flex items-center gap-4">
                  <div
                    className={`w-12 h-12 rounded-xl flex items-center justify-center border ${
                      snap.hosting
                        ? 'bg-ok/15 border-ok/40 text-okGlow shadow-glowOk'
                        : 'bg-[#0d0e12] border-white/[0.08] text-textMuted'
                    }`}
                  >
                    <Monitor className="w-6 h-6" />
                  </div>
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-sm">{snap.settings.device_name}</span>
                      <span className="text-[10px] px-1.5 py-0.5 rounded-md bg-brand/15 border border-brand/30 text-[#9aa5ff] font-medium">
                        Этот ПК
                      </span>
                    </div>
                    <div className="text-xs text-textMuted mt-0.5 font-mono tabular-nums">
                      {snap.hosting
                        ? `Хостинг включён • ${snap.host_engine || 'host'} • порт ${snap.settings.host_base_port}`
                        : snap.runtime.active_host_engine
                          ? `Готов (${snap.runtime.active_host_engine}) • нажми «Включить хостинг»`
                          : 'Хост-движок не установлен — перейди во вкладку «Рантайм»'}
                    </div>
                    {snap.host_error && (
                      <div className="text-xs text-danger mt-1">{snap.host_error}</div>
                    )}
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    onClick={() => copyText('owner', snap.settings.owner_token)}
                    title="Скопировать токен владельца для привязки второго ПК"
                    className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#0d0e12] border border-white/[0.08] text-xs text-textSub hover:border-brand/50 transition-colors"
                  >
                    {copiedKey === 'owner' ? (
                      <Check className="w-3.5 h-3.5 text-okGlow" />
                    ) : (
                      <KeyRound className="w-3.5 h-3.5" />
                    )}
                    Код привязки
                  </button>
                  <button
                    disabled={busy === 'toggle-host'}
                    onClick={() =>
                      runAction(
                        'toggle-host',
                        () => (snap.hosting ? AppAPI.stopHosting() : AppAPI.startHosting()),
                        snap.hosting ? 'Хостинг остановлен' : 'Хостинг запущен'
                      )
                    }
                    className={`flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold transition-all ${
                      snap.hosting
                        ? 'bg-elevated border border-white/[0.1] text-textSub hover:bg-danger/15 hover:text-danger hover:border-danger/40'
                        : 'bg-brand hover:bg-brandHover text-white shadow-glowBrand'
                    }`}
                  >
                    {snap.hosting ? (
                      <>
                        <StopIcon className="w-3.5 h-3.5" />
                        Остановить
                      </>
                    ) : (
                      <>
                        <Play className="w-3.5 h-3.5" />
                        Включить хостинг
                      </>
                    )}
                  </button>
                </div>
              </div>

              {/* Remote Personal Hosts Grid */}
              {snap.my_hosts.length > 0 ? (
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
                  {snap.my_hosts.map((h) => (
                    <div
                      key={h.device_id}
                      className="surface-card rounded-2xl p-4 flex flex-col justify-between gap-4 hover:border-brand/45 transition-all"
                    >
                      <div className="flex items-start justify-between">
                        <div className="flex items-center gap-3">
                          <div className="relative w-10 h-10 rounded-lg bg-[#0d0e12] border border-white/[0.07] flex items-center justify-center">
                            <Monitor className="w-5 h-5 text-textSub" />
                            <span
                              className={`absolute -bottom-0.5 -right-0.5 w-3 h-3 rounded-full border-2 border-panel ${
                                h.host_ready ? 'bg-okGlow' : 'bg-warn'
                              }`}
                            />
                          </div>
                          <div>
                            <div className="text-sm font-semibold">{h.device_name}</div>
                            <div className="text-[11px] text-textMuted font-mono">
                              {h.gpu || h.engine_name || `ID ${h.device_id.slice(0, 8)}`}
                            </div>
                          </div>
                        </div>
                        <span
                          className={`text-[10px] px-2 py-0.5 rounded-full font-medium border ${
                            h.host_ready
                              ? 'bg-ok/15 border-ok/35 text-okGlow'
                              : 'bg-warn/15 border-warn/35 text-warn'
                          }`}
                        >
                          {h.host_ready ? 'Онлайн' : 'Ожидание'}
                        </span>
                      </div>

                      <button
                        disabled={busy === `conn-${h.device_id}`}
                        onClick={() =>
                          runAction(`conn-${h.device_id}`, () =>
                            AppAPI.connectPersonalHost(h.device_id)
                          )
                        }
                        className="w-full py-2.5 rounded-xl bg-brand hover:bg-brandHover disabled:opacity-50 text-white text-xs font-semibold shadow-glowBrand transition-all"
                      >
                        Подключиться
                      </button>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="rounded-2xl p-10 text-center bg-[#0d0e12] border border-dashed border-white/[0.08]">
                  <Monitor className="w-8 h-8 text-textMuted mx-auto mb-3 opacity-50" />
                  <div className="text-sm font-semibold text-textSub">Других ваших ПК пока не видно</div>
                  <p className="text-xs text-textMuted max-w-md mx-auto mt-1.5 leading-relaxed">
                    Скопируй «Код привязки» выше и вставь его в «Опции → Токен владельца» на своём
                    втором ПК — он появится здесь автоматически.
                  </p>
                </div>
              )}
            </div>
          )}

          {/* TAB: RUNTIME */}
          {tab === 'runtime' && (
            <div className="space-y-5 max-w-4xl">
              <div className="flex items-center justify-between">
                <div>
                  <h1 className="text-2xl font-semibold tracking-tight">Рантайм и драйверы</h1>
                  <p className="text-xs text-textMuted mt-1 font-mono">
                    %LOCALAPPDATA%\WarpLink\runtime
                  </p>
                </div>
                <button
                  onClick={() => runAction('ref-rt', () => AppAPI.refreshRuntime())}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg surface-card text-xs text-textSub hover:border-brand/50"
                >
                  <RefreshCw className="w-3.5 h-3.5" />
                  Пересканировать
                </button>
              </div>

              <div className="grid grid-cols-1 gap-3">
                <RuntimeRow
                  title="Moonlight-qt Portable (клиент)"
                  desc="Видеодекодер с нулевой задержкой и portable.dat (не мусорит в реестр Windows)."
                  ok={snap.runtime.moonlight_installed}
                  path={snap.runtime.moonlight_path}
                  actionLabel={snap.runtime.moonlight_installed ? 'Обновить' : 'Скачать'}
                  busy={busy === 'inst-ml'}
                  onAction={() =>
                    runAction('inst-ml', () => AppAPI.installMoonlight(), 'Moonlight установлен')
                  }
                />
                <RuntimeRow
                  title="Apollo (рекомендуемый хост)"
                  desc="Даёт живые права по клиенту (Геймпад / Клава / Мышь) и виртуальный монитор SudoVDA."
                  ok={snap.runtime.apollo_installed}
                  path={snap.runtime.apollo_path}
                  actionLabel={snap.runtime.apollo_installed ? 'Переустановить' : 'Скачать и установить'}
                  busy={busy === 'inst-apollo'}
                  onAction={() => runAction('inst-apollo', () => AppAPI.installApollo())}
                />
                <RuntimeRow
                  title="Sunshine Portable (fallback без UAC)"
                  desc="Работает без прав администратора, но без гранулярных прав Apollo и виртуального дисплея."
                  ok={snap.runtime.sunshine_installed}
                  path={snap.runtime.sunshine_path}
                  actionLabel={snap.runtime.sunshine_installed ? 'Обновить' : 'Скачать ZIP'}
                  busy={busy === 'inst-sunshine'}
                  onAction={() =>
                    runAction(
                      'inst-sunshine',
                      () => AppAPI.installSunshinePortable(),
                      'Sunshine Portable установлен'
                    )
                  }
                />
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
                  <DriverPill
                    name="ViGEmBus (геймпады)"
                    installed={snap.runtime.vigembus_installed}
                    hint="Ставится вместе с инсталлятором Apollo"
                  />
                  <DriverPill
                    name="SudoVDA (вирт. дисплей)"
                    installed={snap.runtime.sudovda_installed}
                    hint="Входит в состав Apollo"
                  />
                </div>
              </div>
            </div>
          )}

          {/* TAB: SETTINGS */}
          {tab === 'settings' && (
            <div className="space-y-5 max-w-2xl">
              <div>
                <h1 className="text-2xl font-semibold tracking-tight">Настройки</h1>
                <p className="text-xs text-textMuted mt-1">
                  Сеть, качество стрима, управление мышью и подавление эха
                </p>
              </div>

              <div className="surface-card rounded-2xl p-5 space-y-4">
                <div className="text-sm font-semibold tracking-tight">Сеть и сервер сигналинга</div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  <Field label="Имя этого ПК">
                    <input
                      value={settings.device_name}
                      onChange={(e) =>
                        setDraftSettings({ ...settings, device_name: e.target.value })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs text-textMain"
                    />
                  </Field>
                  <Field label="Базовый порт хоста (Apollo/Sunshine)">
                    <input
                      type="number"
                      value={settings.host_base_port}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          host_base_port: Number(e.target.value) || 48200,
                        })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs font-mono tabular-nums text-textMain"
                    />
                  </Field>
                </div>

                <Field label="Адрес сервера сигналинга (WSS / WS)">
                  <div className="flex gap-2">
                    <input
                      value={settings.server_url}
                      onChange={(e) => setDraftSettings({ ...settings, server_url: e.target.value })}
                      placeholder="wss://warplink.example.com/ws"
                      className="flex-1 input-field rounded-lg px-3 py-2 text-xs font-mono text-textMain"
                    />
                    <button
                      onClick={async () => {
                        setPingTest('…');
                        try {
                          const ms = await AppAPI.testServerPing(settings.server_url);
                          setPingTest(`${ms} мс`);
                        } catch (e) {
                          setPingTest('ошибка');
                          notify('err', String(e));
                        }
                      }}
                      className="px-3.5 py-2 rounded-lg bg-elevated border border-white/[0.08] text-xs hover:border-brand/50 whitespace-nowrap tabular-nums transition-colors"
                    >
                      Пинг {pingTest ? `(${pingTest})` : ''}
                    </button>
                  </div>
                </Field>

                <Field label="Токен владельца (одинаковый на всех своих ПК)">
                  <div className="flex gap-2">
                    <input
                      value={settings.owner_token}
                      onChange={(e) => setDraftSettings({ ...settings, owner_token: e.target.value })}
                      className="flex-1 input-field rounded-lg px-3 py-2 text-xs font-mono text-textMain"
                    />
                    <button
                      onClick={() => copyText('tok', settings.owner_token)}
                      className="px-3 py-2 rounded-lg bg-elevated border border-white/[0.08] text-xs hover:border-brand/50 transition-colors"
                    >
                      {copiedKey === 'tok' ? (
                        <Check className="w-3.5 h-3.5 text-okGlow" />
                      ) : (
                        <Copy className="w-3.5 h-3.5" />
                      )}
                    </button>
                  </div>
                </Field>

                <div className="pt-2 border-t border-white/[0.06] space-y-3">
                  <ToggleRow
                    title="Подавление эха Discord (как в Parsec)"
                    desc="Вырезает Discord/Telegram из стрима другу через виртуальный WASAPI-мост"
                    checked={settings.echo_cancel_discord}
                    onChange={(v) => setDraftSettings({ ...settings, echo_cancel_discord: v })}
                  />
                  <ToggleRow
                    title="Принудительный релей (обход жёсткого NAT/DPI)"
                    desc="Отключает P2P hole-punching и пускает трафик сразу через релей"
                    checked={settings.prefer_relay}
                    onChange={(v) => setDraftSettings({ ...settings, prefer_relay: v })}
                  />
                </div>
              </div>

              <div className="surface-card rounded-2xl p-5 space-y-4">
                <div className="text-sm font-semibold tracking-tight">Качество стрима (Moonlight)</div>
                <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
                  <Field label="Разрешение">
                    <select
                      value={settings.stream.resolution}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, resolution: e.target.value },
                        })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs text-textMain"
                    >
                      <option value="1280x720">1280×720 (HD)</option>
                      <option value="1920x1080">1920×1080 (FHD)</option>
                      <option value="2560x1440">2560×1440 (2K)</option>
                      <option value="3840x2160">3840×2160 (4K)</option>
                    </select>
                  </Field>
                  <Field label="FPS">
                    <select
                      value={settings.stream.fps}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, fps: Number(e.target.value) },
                        })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs text-textMain tabular-nums"
                    >
                      <option value={30}>30 FPS</option>
                      <option value={60}>60 FPS</option>
                      <option value={120}>120 FPS</option>
                      <option value={144}>144 FPS</option>
                    </select>
                  </Field>
                  <Field label="Битрейт (Kbps)">
                    <input
                      type="number"
                      step={1000}
                      min={1000}
                      max={150000}
                      value={settings.stream.bitrate_kbps}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, bitrate_kbps: Number(e.target.value) || 25000 },
                        })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs font-mono tabular-nums text-textMain"
                    />
                  </Field>
                  <Field label="Видеокодек">
                    <select
                      value={settings.stream.video_codec}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, video_codec: e.target.value },
                        })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs text-textMain"
                    >
                      <option value="auto">Авто</option>
                      <option value="H.264">H.264</option>
                      <option value="HEVC">HEVC (H.265)</option>
                      <option value="AV1">AV1</option>
                    </select>
                  </Field>
                  <Field label="Режим окна">
                    <select
                      value={settings.stream.display_mode}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, display_mode: e.target.value },
                        })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs text-textMain"
                    >
                      <option value="borderless">Без рамки</option>
                      <option value="fullscreen">Полный экран</option>
                      <option value="windowed">В окне</option>
                    </select>
                  </Field>
                  <Field label="Движок хоста">
                    <select
                      value={settings.host_engine_mode}
                      onChange={(e) =>
                        setDraftSettings({ ...settings, host_engine_mode: e.target.value })
                      }
                      className="w-full input-field rounded-lg px-3 py-2 text-xs text-textMain"
                    >
                      <option value="auto">Авто (Apollo → Sunshine)</option>
                      <option value="apollo">Только Apollo</option>
                      <option value="sunshine">Только Sunshine</option>
                    </select>
                  </Field>
                </div>

                <div className="pt-2 border-t border-white/[0.06] grid grid-cols-1 sm:grid-cols-2 gap-3.5">
                  <ToggleRow
                    title="Мульти-геймпад"
                    desc="Несколько контроллеров в коопе"
                    checked={settings.stream.multi_controller}
                    onChange={(v) =>
                      setDraftSettings({
                        ...settings,
                        stream: { ...settings.stream, multi_controller: v },
                      })
                    }
                  />
                  <ToggleRow
                    title="Оверлей FPS / задержки"
                    desc="Статистика поверх видео"
                    checked={settings.stream.performance_overlay}
                    onChange={(v) =>
                      setDraftSettings({
                        ...settings,
                        stream: { ...settings.stream, performance_overlay: v },
                      })
                    }
                  />
                  <ToggleRow
                    title="HDR"
                    desc="Если поддерживается монитором"
                    checked={settings.stream.hdr}
                    onChange={(v) =>
                      setDraftSettings({
                        ...settings,
                        stream: { ...settings.stream, hdr: v },
                      })
                    }
                  />
                  <ToggleRow
                    title="Абсолютная мышь (рабочий стол / ИИ)"
                    desc="Точные 1:1 клики без Raw Input"
                    checked={settings.stream.absolute_mouse}
                    onChange={(v) =>
                      setDraftSettings({
                        ...settings,
                        stream: { ...settings.stream, absolute_mouse: v },
                      })
                    }
                  />
                </div>
              </div>

              <ShimmerButton
                variant="brand"
                disabled={busy === 'save'}
                onClick={() =>
                  runAction(
                    'save',
                    async () => {
                      const saved = await AppAPI.saveSettings(settings);
                      setDraftSettings(saved);
                    },
                    'Настройки сохранены'
                  )
                }
                className="px-6 py-2.5 rounded-xl text-sm"
              >
                Сохранить настройки
              </ShimmerButton>
            </div>
          )}
          </motion.div>
          </AnimatePresence>

          {/* Toast */}
          <AnimatePresence>
          {toast && (
            <motion.div
              initial={{ opacity: 0, y: 14, scale: 0.95 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 10, scale: 0.95 }}
              transition={{ type: 'spring', stiffness: 480, damping: 32 }}
              className={`fixed bottom-12 right-5 z-50 px-4 py-2.5 rounded-xl border text-xs font-medium shadow-2xl backdrop-blur-md flex items-center gap-2 ${
                toast.kind === 'ok'
                  ? 'bg-[#101614]/95 border-ok/45 text-okGlow'
                  : 'bg-[#191113]/95 border-danger/45 text-danger'
              }`}
            >
              {toast.kind === 'err' && <AlertTriangle className="w-3.5 h-3.5 shrink-0" />}
              {toast.text}
            </motion.div>
          )}
          </AnimatePresence>
          </div>
        </main>

        {/* Real-time Room Chat Drawer */}
        <AnimatePresence>
        {showChat && (
          <motion.aside
            initial={{ width: 0, opacity: 0 }}
            animate={{ width: 320, opacity: 1 }}
            exit={{ width: 0, opacity: 0 }}
            transition={{ duration: 0.2, ease: 'easeOut' }}
            className="bg-rail/95 backdrop-blur-md border-l border-white/[0.06] flex flex-col shrink-0 overflow-hidden"
          >
            <div className="h-11 px-3.5 border-b border-white/[0.06] flex items-center justify-between shrink-0">
              <div className="flex items-center gap-2 text-xs font-semibold tracking-tight">
                <MessageSquare className="w-4 h-4 text-[#828fff]" />
                <span>Чат комнаты</span>
              </div>
              <div className="flex items-center gap-1">
                {chatMsgs.length > 0 && (
                  <button
                    onClick={() => AppAPI.clearChat()}
                    title="Очистить чат"
                    className="w-7 h-7 flex items-center justify-center rounded-md text-textMuted hover:bg-white/[0.07] hover:text-danger transition-colors"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                )}
                <button
                  onClick={() => setShowChat(false)}
                  title="Скрыть чат"
                  className="w-7 h-7 flex items-center justify-center rounded-md text-textMuted hover:bg-white/[0.07] hover:text-textMain transition-colors"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-3 space-y-2.5">
              {chatMsgs.length === 0 ? (
                <div className="text-center text-xs text-textMuted py-10 px-3 space-y-2">
                  <MessageSquare className="w-6 h-6 mx-auto opacity-35" />
                  <div className="font-medium text-textSub">Чат пока пуст</div>
                  <div className="text-[11px] opacity-75 leading-relaxed">
                    Пиши прямо сюда на русском — работает поверх туннеля с пингом ~7 мс (и с ИИ без скриншотов!)
                  </div>
                </div>
              ) : (
                chatMsgs.map((m) => {
                  const isMine = m.sender_id === snap.settings.device_id && !m.is_ai;
                  const timeStr = new Date(m.ts || Date.now()).toLocaleTimeString([], {
                    hour: '2-digit',
                    minute: '2-digit',
                  });
                  return (
                    <motion.div
                      key={m.id}
                      initial={{ opacity: 0, y: 8, scale: 0.96 }}
                      animate={{ opacity: 1, y: 0, scale: 1 }}
                      transition={{ duration: 0.18, ease: 'easeOut' }}
                      className={`rounded-xl px-3 py-2 text-xs border ${
                        m.is_ai
                          ? 'bg-gradient-to-br from-brand/20 to-[#11131d] border-brand/40 text-textMain'
                          : isMine
                            ? 'bg-elevated border-white/[0.08] text-textMain ml-4'
                            : 'bg-panel border-white/[0.06] text-textMain mr-4'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2 mb-1">
                        <span className="font-semibold text-[11px] flex items-center gap-1 truncate">
                          {m.is_ai && <Bot className="w-3.5 h-3.5 text-[#828fff] shrink-0" />}
                          <span className={m.is_ai ? 'text-[#9aa5ff]' : isMine ? 'text-okGlow' : 'text-textSub'}>
                            {m.sender_name || 'Гость'}
                          </span>
                        </span>
                        <span className="text-[10px] text-textMuted font-mono tabular-nums shrink-0">
                          {timeStr}
                        </span>
                      </div>
                      <div className="whitespace-pre-wrap break-words leading-relaxed">{m.text}</div>
                    </motion.div>
                  );
                })
              )}
              <div ref={chatBottomRef} />
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                const txt = chatInput.trim();
                if (!txt) return;
                setChatInput('');
                AppAPI.sendChatMessage(txt).catch((err) =>
                  notify('err', err instanceof Error ? err.message : String(err))
                );
              }}
              className="p-2.5 border-t border-white/[0.06] flex gap-2 shrink-0"
            >
              <input
                value={chatInput}
                onChange={(e) => setChatInput(e.target.value)}
                placeholder="Написать в чат…"
                className="flex-1 input-field rounded-lg px-3 py-2 text-xs text-textMain placeholder:text-textMuted/50"
              />
              <button
                type="submit"
                disabled={!chatInput.trim()}
                className="px-3 py-2 rounded-lg bg-brand hover:bg-brandHover disabled:opacity-35 text-white transition-colors"
                title="Отправить (Enter)"
              >
                <Send className="w-3.5 h-3.5" />
              </button>
            </form>
          </motion.aside>
        )}
        </AnimatePresence>
      </div>

      {/* Collapsible Log Drawer */}
      <AnimatePresence>
      {showLogs && (
        <motion.div
          initial={{ height: 0, opacity: 0 }}
          animate={{ height: 144, opacity: 1 }}
          exit={{ height: 0, opacity: 0 }}
          transition={{ duration: 0.18, ease: 'easeOut' }}
          className="bg-rail border-t border-white/[0.06] overflow-y-auto px-3.5 py-2 font-mono text-[11px] space-y-1 shrink-0"
        >
          {logs.length === 0 ? (
            <div className="text-textMuted">Логи появятся при подключении или запуске хоста…</div>
          ) : (
            logs.map((l, i) => (
              <div key={i} className="flex gap-2">
                <span className="text-textMuted shrink-0 tabular-nums">[{l.ts}]</span>
                <span
                  className={
                    l.level === 'error'
                      ? 'text-danger'
                      : l.level === 'warn'
                        ? 'text-warn'
                        : 'text-textSub'
                  }
                >
                  {l.message}
                </span>
              </div>
            ))
          )}
        </motion.div>
      )}
      </AnimatePresence>

      {/* Bottom Live Status Bar */}
      <footer className="h-8 bg-rail border-t border-white/[0.06] px-3.5 flex items-center justify-between text-[11px] font-mono shrink-0">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1.5">
            {snap.server.connected ? (
              <Wifi className="w-3.5 h-3.5 text-okGlow" />
            ) : (
              <WifiOff className="w-3.5 h-3.5 text-danger" />
            )}
            <span className={snap.server.connected ? 'text-textSub tabular-nums' : 'text-danger'}>
              {snap.local_server?.running
                ? `${snap.local_server.is_radmin ? 'Radmin' : 'Лок. сервер'} ${snap.local_server.public_ip}`
                : snap.server.connected
                  ? `Сервер ${snap.server.ping_ms} мс`
                  : 'Сервер выкл.'}
            </span>
          </div>

          <span className="text-white/15">•</span>

          <div className="flex items-center gap-1.5">
            <Server className={`w-3.5 h-3.5 ${snap.hosting ? 'text-okGlow' : 'text-textMuted'}`} />
            <span className={snap.hosting ? 'text-textSub' : 'text-textMuted'}>
              {snap.hosting ? `Хост: ${snap.host_engine}` : 'Хост выкл.'}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2.5 tabular-nums">
          <span
            className={`px-2 py-0.5 rounded-full border text-[10px] flex items-center gap-1.5 ${routeBadge.bg} ${routeBadge.color}`}
          >
            <span className={`w-1.5 h-1.5 rounded-full ${routeBadge.dot}`} />
            {routeBadge.label}
          </span>
          {activeRoute !== 'offline' && (
            <span className="text-textMuted">
              {activeRTT.toFixed(1)} мс • {activeMbps.toFixed(1)} Mbps
            </span>
          )}
        </div>
      </footer>
    </div>
    </MotionConfig>
  );
}

function ToggleSwitch({
  checked,
  onChange,
  disabled,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border p-0.5 transition-colors disabled:opacity-40 ${
        checked
          ? 'justify-end bg-brand border-brand/80 shadow-glowBrand'
          : 'justify-start bg-[#090a0d] border-white/15 hover:border-white/25'
      }`}
    >
      <motion.span
        layout
        transition={{ type: 'spring', stiffness: 600, damping: 32 }}
        className={`inline-block h-3.5 w-3.5 rounded-full shadow ${
          checked ? 'bg-white' : 'bg-textMuted'
        }`}
      />
    </button>
  );
}

function ToggleRow({
  title,
  desc,
  checked,
  onChange,
}: {
  title: string;
  desc: string;
  checked: boolean;
  onChange: (next: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      <div className="min-w-0">
        <div className="text-xs font-medium text-textMain">{title}</div>
        <div className="text-[11px] text-textMuted leading-snug">{desc}</div>
      </div>
      <ToggleSwitch checked={checked} onChange={onChange} />
    </div>
  );
}

function RuntimeRow({
  title,
  desc,
  ok,
  path,
  actionLabel,
  busy,
  onAction,
}: {
  title: string;
  desc: string;
  ok: boolean;
  path: string;
  actionLabel: string;
  busy: boolean;
  onAction: () => void;
}) {
  return (
    <div className="surface-card rounded-2xl p-4 flex items-center justify-between gap-4 hover:border-white/15 transition-colors">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <span
            className={`w-2 h-2 rounded-full ${ok ? 'bg-okGlow shadow-glowOk' : 'bg-warn'}`}
          />
          <span className="text-sm font-semibold tracking-tight">{title}</span>
        </div>
        <div className="text-xs text-textMuted mt-0.5">{desc}</div>
        {path && (
          <div className="text-[10px] font-mono text-textMuted/65 truncate mt-1">{path}</div>
        )}
      </div>
      <button
        disabled={busy}
        onClick={onAction}
        className="shrink-0 px-4 py-2 rounded-xl bg-brand hover:bg-brandHover disabled:opacity-50 text-white text-xs font-semibold shadow-glowBrand transition-all"
      >
        {busy ? 'Загрузка…' : actionLabel}
      </button>
    </div>
  );
}

function DriverPill({ name, installed, hint }: { name: string; installed: boolean; hint: string }) {
  return (
    <div className="surface-card rounded-xl p-3.5 flex items-center justify-between">
      <div>
        <div className="text-xs font-semibold flex items-center gap-2">
          <span
            className={`w-2 h-2 rounded-full ${installed ? 'bg-okGlow' : 'bg-borderStrong'}`}
          />
          {name}
        </div>
        <div className="text-[10px] text-textMuted mt-0.5">{hint}</div>
      </div>
      <span
        className={`text-[10px] px-2 py-0.5 rounded-md font-mono border ${
          installed
            ? 'bg-ok/15 border-ok/35 text-okGlow'
            : 'bg-white/[0.03] border-white/[0.08] text-textMuted'
        }`}
      >
        {installed ? 'OK' : 'Нет'}
      </span>
    </div>
  );
}

function GuestLiveRow({
  guest,
  busy,
  onToggle,
  onKick,
}: {
  guest: GuestInfo;
  busy: string | null;
  onToggle: (perms: GuestPermissions) => void;
  onKick: () => void;
}) {
  const rm = ROUTE_META[guest.route_mode] ?? ROUTE_META.connecting;
  const perms: GuestPermissions = guest.perms ?? { gamepad: true, keyboard: false, mouse: false };
  const isBusy = busy === `perm-${guest.session_id}`;
  const permItems: { key: keyof GuestPermissions; label: string; icon: typeof Gamepad2 }[] = [
    { key: 'gamepad', label: 'Геймпад', icon: Gamepad2 },
    { key: 'keyboard', label: 'Клава', icon: Keyboard },
    { key: 'mouse', label: 'Мышь', icon: MousePointer2 },
  ];

  return (
    <div className="bg-[#0d0e12] border border-white/[0.07] rounded-xl p-3 flex flex-wrap items-center justify-between gap-2.5">
      <div className="min-w-0">
        <div className="text-sm font-semibold flex items-center gap-2">
          <span className="truncate">{guest.client_name}</span>
          <span
            className={`text-[10px] px-2 py-0.5 rounded-full border flex items-center gap-1 ${rm.bg} ${rm.color}`}
          >
            <span className={`w-1.5 h-1.5 rounded-full ${rm.dot}`} />
            {rm.label}
          </span>
        </div>
        <div className="text-[11px] text-textMuted font-mono tabular-nums mt-0.5">
          RTT {guest.rtt_ms.toFixed(1)} мс • ↑{guest.tx_mbps.toFixed(1)} Mbps •{' '}
          {guest.paired ? 'спарен' : 'синхронизация…'}
        </div>
      </div>

      <div className="flex items-center gap-1.5">
        {permItems.map((it) => {
          const Icon = it.icon;
          const active = perms[it.key];
          return (
            <motion.button
              key={it.key}
              whileHover={{ y: -1 }}
              whileTap={{ scale: 0.94 }}
              transition={{ type: 'spring', stiffness: 520, damping: 28 }}
              disabled={!guest.can_edit_perms || isBusy}
              onClick={() => onToggle({ ...perms, [it.key]: !active })}
              title={
                guest.can_edit_perms
                  ? `${active ? 'Забрать' : 'Выдать'} доступ: ${it.label}`
                  : 'Живое изменение прав доступно только на Apollo'
              }
              className={`flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-[11px] font-semibold border transition-colors disabled:opacity-35 ${
                active
                  ? 'bg-brand text-white border-brand/80 shadow-glowBrand'
                  : 'bg-panel border-white/[0.08] text-textMuted hover:border-brand/45 hover:text-textMain'
              }`}
            >
              <Icon className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">{it.label}</span>
            </motion.button>
          );
        })}

        <button
          onClick={onKick}
          className="ml-1 flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-danger/15 border border-danger/35 text-danger hover:bg-danger hover:text-white text-[11px] font-semibold transition-all"
        >
          <UserX className="w-3.5 h-3.5" />
          Кикнуть
        </button>
      </div>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block space-y-1.5">
      <span className="text-[11px] font-medium text-textMuted">{label}</span>
      {children}
    </label>
  );
}

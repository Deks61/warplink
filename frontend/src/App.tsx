import { useEffect, useState, useCallback, useRef } from 'react';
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

const ROUTE_META: Record<RouteMode, { label: string; color: string; bg: string }> = {
  p2p_direct: { label: 'P2P Direct', color: 'text-ok', bg: 'bg-ok/15 border-ok/40' },
  udp_relay: { label: 'UDP Relay', color: 'text-warn', bg: 'bg-warn/15 border-warn/40' },
  wss_relay: { label: 'WSS Relay', color: 'text-warn', bg: 'bg-warn/15 border-warn/40' },
  connecting: { label: 'Подключение…', color: 'text-textMuted', bg: 'bg-white/5 border-borderSubtle' },
  offline: { label: 'Не активен', color: 'text-textMuted', bg: 'bg-white/5 border-borderSubtle' },
};

const PRESET_META: Record<PermissionPreset, { label: string; desc: string; icon: typeof Eye }> = {
  view_only: {
    label: 'Только просмотр',
    desc: 'Экран + звук, без управления',
    icon: Eye,
  },
  coop_gamepad: {
    label: 'Кооп (геймпад)',
    desc: 'Экран + геймпад (Apollo), без мыши/клавы',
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
  const [tab, setTab] = useState<Tab>('pcs');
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
    // Allow full Radmin/LAN invite strings like "26.142.15.88#749-281" untouched.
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
    { id: 'pcs', icon: Monitor, label: 'Мои ПК' },
    { id: 'coop', icon: Users, label: 'Кооп' },
    { id: 'runtime', icon: Download, label: 'Рантайм' },
    { id: 'settings', icon: Settings, label: 'Настройки' },
  ];

  return (
    <div className="flex flex-col h-screen bg-canvas text-textMain border border-black/40">
      {/* Custom Frameless Titlebar */}
      <header className="h-9 bg-rail flex items-center justify-between pl-3 pr-1 border-b border-black/30 wails-drag shrink-0">
        <div className="flex items-center gap-2">
          <div className="w-5 h-5 rounded-md bg-brand flex items-center justify-center shadow-sm">
            <Zap className="w-3.5 h-3.5 text-white" />
          </div>
          <span className="text-xs font-semibold tracking-wide text-textMain">WarpLink</span>
          <span className="text-[10px] px-1.5 py-0.5 rounded bg-white/5 text-textMuted font-mono">
            {updateInfo?.current_version || 'v0.3.0'}
          </span>
        </div>

        <div className="flex items-center gap-0.5 wails-no-drag">
          {updateInfo?.available ? (
            <button
              disabled={busy === 'update'}
              onClick={() => runAction('update', () => AppAPI.applyUpdate())}
              className="mr-1.5 px-2.5 h-6 rounded-md bg-ok hover:bg-ok/90 disabled:opacity-50 text-white text-[11px] font-semibold flex items-center gap-1 transition-colors"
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
              className="mr-1 px-2 h-7 flex items-center gap-1 rounded text-[11px] text-textMuted hover:bg-white/10 hover:text-textMain transition-colors"
            >
              <RefreshCw className={`w-3 h-3 ${busy === 'check-upd' ? 'animate-spin' : ''}`} />
              <span>Обновить</span>
            </button>
          )}
          <button
            onClick={() => setShowChat((v) => !v)}
            title="Чат комнаты (реалтайм с другом и ИИ)"
            className={`relative px-2 h-7 flex items-center gap-1 rounded text-[11px] transition-colors ${
              showChat ? 'bg-brand/25 text-brand' : 'text-textMuted hover:bg-white/10 hover:text-textMain'
            }`}
          >
            <MessageSquare className="w-3.5 h-3.5" />
            <span>Чат</span>
            {unreadChat > 0 && (
              <span className="min-w-[16px] h-4 px-1 rounded-full bg-danger text-white text-[10px] font-bold flex items-center justify-center">
                {unreadChat > 99 ? '99+' : unreadChat}
              </span>
            )}
          </button>
          <button
            onClick={() => setShowLogs((v) => !v)}
            title="Журнал событий"
            className={`w-8 h-7 flex items-center justify-center rounded transition-colors ${
              showLogs ? 'bg-brand/25 text-brand' : 'text-textMuted hover:bg-white/10 hover:text-textMain'
            }`}
          >
            <Terminal className="w-3.5 h-3.5" />
          </button>
          <button
            onClick={WindowControls.minimize}
            className="w-9 h-7 flex items-center justify-center text-textMuted hover:bg-white/10 hover:text-textMain rounded transition-colors"
          >
            <Minus className="w-3.5 h-3.5" />
          </button>
          <button
            onClick={WindowControls.toggleMaximize}
            className="w-9 h-7 flex items-center justify-center text-textMuted hover:bg-white/10 hover:text-textMain rounded transition-colors"
          >
            <Square className="w-3 h-3" />
          </button>
          <button
            onClick={WindowControls.close}
            className="w-9 h-7 flex items-center justify-center text-textMuted hover:bg-danger hover:text-white rounded transition-colors"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      </header>

      {/* Main Layout */}
      <div className="flex flex-1 min-h-0">
        {/* Left Navigation Rail */}
        <aside className="w-16 bg-rail border-r border-black/30 flex flex-col items-center py-3 gap-2 shrink-0">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                onClick={() => setTab(item.id)}
                title={item.label}
                className={`group relative w-11 h-11 rounded-2xl flex flex-col items-center justify-center transition-all ${
                  active
                    ? 'bg-brand text-white rounded-xl shadow-md shadow-brand/30'
                    : 'bg-panel text-textMuted hover:bg-brand/20 hover:text-textMain hover:rounded-xl'
                }`}
              >
                {active && (
                  <span className="absolute -left-2.5 w-1 h-6 bg-white rounded-r-full" />
                )}
                <Icon className="w-5 h-5" />
              </button>
            );
          })}

          <div className="flex-1" />

          {/* Quick Host Toggle */}
          <button
            onClick={() =>
              runAction(
                'toggle-host',
                () => (snap.hosting ? AppAPI.stopHosting() : AppAPI.startHosting()),
                snap.hosting ? 'Хостинг остановлен' : 'Хостинг запущен'
              )
            }
            disabled={busy === 'toggle-host'}
            title={snap.hosting ? 'Остановить хостинг' : 'Запустить хостинг'}
            className={`w-11 h-11 rounded-xl flex items-center justify-center border transition-all ${
              snap.hosting
                ? 'bg-ok/20 border-ok/50 text-ok hover:bg-ok/30'
                : 'bg-panel border-borderSubtle text-textMuted hover:text-textMain hover:border-brand/50'
            }`}
          >
            <Power className="w-5 h-5" />
          </button>
        </aside>

        {/* Content Pane */}
        <main className="flex-1 overflow-y-auto p-5 space-y-5 relative">
          {/* Global Live Connected Guests Bar (Parsec-style: visible on every tab while hosting) */}
          {snap.room.guests.length > 0 && (
            <div className="bg-elevated border border-ok/40 rounded-xl p-3.5 space-y-2.5 shadow-lg">
              <div className="flex items-center justify-between">
                <div className="text-xs font-semibold text-ok flex items-center gap-2">
                  <span className="w-2 h-2 rounded-full bg-ok animate-pulse" />
                  В эфире ({snap.room.guests.length}) — права меняются на лету
                </div>
                <button
                  onClick={() => runAction('echo-toggle', () => AppAPI.setEchoCancelDiscord(!snap.settings.echo_cancel_discord))}
                  className={`flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[11px] font-medium border transition-colors ${
                    snap.echo_cancel?.active
                      ? 'bg-ok/15 border-ok/40 text-ok'
                      : 'bg-panel border-borderSubtle text-textMuted hover:text-textMain'
                  }`}
                  title="Подавление эха Discord (как в Parsec)"
                >
                  {snap.echo_cancel?.active ? <VolumeX className="w-3.5 h-3.5" /> : <Volume2 className="w-3.5 h-3.5" />}
                  {snap.echo_cancel?.active ? 'Discord заглушён для друга' : 'Эхо-подавление выкл.'}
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
            </div>
          )}

          {/* Active Client Session Banner */}
          {snap.client.active && (
            <div className="bg-elevated border border-brand/40 rounded-xl p-4 flex items-center justify-between shadow-lg">
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-lg bg-brand/20 flex items-center justify-center">
                  <Monitor className="w-5 h-5 text-brand" />
                </div>
                <div>
                  <div className="text-sm font-semibold flex items-center gap-2">
                    <span>{snap.client.host_name || 'Удалённый ПК'}</span>
                    <span className={`text-[11px] px-2 py-0.5 rounded-full border ${routeBadge.bg} ${routeBadge.color}`}>
                      {routeBadge.label}
                    </span>
                  </div>
                  <div className="text-xs text-textMuted font-mono mt-0.5">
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
                className="px-3.5 py-2 rounded-lg bg-danger/20 border border-danger/40 text-danger hover:bg-danger hover:text-white text-xs font-semibold transition-colors"
              >
                Отключиться
              </button>
            </div>
          )}

          {/* Setup Progress Bar */}
          {progress && (
            <div className="bg-panel border border-brand/40 rounded-xl p-3.5 space-y-2">
              <div className="flex justify-between text-xs">
                <span className="font-semibold text-textMain capitalize">{progress.component}</span>
                <span className="font-mono text-brand">{progress.percent}%</span>
              </div>
              <div className="h-2 rounded-full bg-rail overflow-hidden">
                <div
                  className="h-full bg-brand transition-all duration-200"
                  style={{ width: `${progress.percent}%` }}
                />
              </div>
              <div className="text-[11px] text-textMuted">{progress.message}</div>
            </div>
          )}

          {/* TAB: MY PCs */}
          {tab === 'pcs' && (
            <div className="space-y-5">
              <div className="flex items-center justify-between">
                <div>
                  <h1 className="text-xl font-bold tracking-tight">Мои компьютеры</h1>
                  <p className="text-xs text-textMuted mt-0.5">
                    Подключайся к своим ПК в 1 клик поверх зашифрованного userspace-туннеля
                  </p>
                </div>
                <button
                  onClick={() => runAction('refresh-srv', () => AppAPI.reconnectServer())}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-panel border border-borderSubtle text-xs text-textSub hover:border-brand/50 transition-colors"
                >
                  <RefreshCw className="w-3.5 h-3.5" />
                  Обновить
                </button>
              </div>

              {/* This PC Host Card */}
              <div className="bg-panel border border-borderSubtle rounded-xl p-4 flex items-center justify-between gap-4">
                <div className="flex items-center gap-3.5">
                  <div
                    className={`w-12 h-12 rounded-xl flex items-center justify-center border ${
                      snap.hosting
                        ? 'bg-ok/15 border-ok/40 text-ok'
                        : 'bg-elevated border-borderSubtle text-textMuted'
                    }`}
                  >
                    <Monitor className="w-6 h-6" />
                  </div>
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-sm">{snap.settings.device_name}</span>
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-brand/20 text-brand font-medium">
                        Этот ПК
                      </span>
                    </div>
                    <div className="text-xs text-textMuted mt-0.5 font-mono">
                      {snap.hosting
                        ? `Хостинг включён • ${snap.host_engine || 'host'} • порт ${snap.settings.host_base_port}`
                        : snap.runtime.active_host_engine
                          ? `Готов (${snap.runtime.active_host_engine}) • нажмите «Включить хостинг»`
                          : 'Хост-движок не установлен — перейдите во вкладку «Рантайм»'}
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
                    className="flex items-center gap-1.5 px-3 py-2 rounded-lg bg-elevated border border-borderSubtle text-xs text-textSub hover:border-brand/60 transition-colors"
                  >
                    {copiedKey === 'owner' ? (
                      <Check className="w-3.5 h-3.5 text-ok" />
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
                    className={`flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold transition-colors ${
                      snap.hosting
                        ? 'bg-elevated border border-borderSubtle text-textSub hover:bg-danger/20 hover:text-danger hover:border-danger/40'
                        : 'bg-brand hover:bg-brandHover text-white'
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
                      className="bg-panel border border-borderSubtle rounded-xl p-4 flex flex-col justify-between gap-4 hover:border-brand/50 transition-colors"
                    >
                      <div className="flex items-start justify-between">
                        <div className="flex items-center gap-3">
                          <div className="relative w-10 h-10 rounded-lg bg-elevated flex items-center justify-center">
                            <Monitor className="w-5 h-5 text-textSub" />
                            <span
                              className={`absolute -bottom-0.5 -right-0.5 w-3 h-3 rounded-full border-2 border-panel ${
                                h.host_ready ? 'bg-ok' : 'bg-warn'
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
                          className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${
                            h.host_ready ? 'bg-ok/15 text-ok' : 'bg-warn/15 text-warn'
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
                        className="w-full py-2 rounded-lg bg-brand hover:bg-brandHover disabled:opacity-50 text-white text-xs font-semibold transition-colors"
                      >
                        Подключиться
                      </button>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="bg-elevated border border-dashed border-borderSubtle rounded-xl p-8 text-center">
                  <Monitor className="w-8 h-8 text-textMuted mx-auto mb-2.5 opacity-60" />
                  <div className="text-sm font-semibold text-textSub">Других ваших ПК пока не видно</div>
                  <p className="text-xs text-textMuted max-w-md mx-auto mt-1">
                    Скопируйте «Код привязки» выше и вставьте его в «Настройки → Токен владельца»
                    на своём втором ПК — он появится здесь автоматически.
                  </p>
                </div>
              )}
            </div>
          )}

          {/* TAB: COOP / SHARE */}
          {tab === 'coop' && (
            <div className="space-y-5">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <h1 className="text-xl font-bold tracking-tight">Кооп и шеринг экрана</h1>
                  <p className="text-xs text-textMuted mt-0.5">
                    Работает с Radmin VPN без всякого VPS — просто создай код и скинь другу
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
                  className={`flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-xs font-semibold border transition-colors shrink-0 ${
                    snap.local_server?.running
                      ? 'bg-ok/15 border-ok/40 text-ok hover:bg-ok/25'
                      : 'bg-panel border-borderSubtle text-textSub hover:border-brand/60'
                  }`}
                >
                  <Server className="w-3.5 h-3.5" />
                  {snap.local_server?.running
                    ? `${snap.local_server.is_radmin ? 'Radmin' : 'LAN'}: ${snap.local_server.public_ip}`
                    : `Включить сервер (${snap.local_server?.is_radmin ? 'Radmin ' + snap.local_server.public_ip : 'Radmin / LAN'})`}
                </button>
              </div>

              {/* Join Friend's Room */}
              <div className="bg-panel border border-borderSubtle rounded-xl p-4 space-y-3">
                <div>
                  <div className="text-sm font-semibold">Подключиться к другу</div>
                  <div className="text-xs text-textMuted">
                    Вставь инвайт от друга (например <span className="font-mono text-textSub">26.x.x.x#749-281</span> или просто 6 цифр)
                  </div>
                </div>
                <div className="flex gap-2.5">
                  <input
                    value={joinCode}
                    onChange={(e) => setJoinCode(formatCodeInput(e.target.value))}
                    placeholder="26.142.15.88#749-281"
                    className="flex-1 bg-rail border border-borderSubtle focus:border-brand outline-none rounded-lg px-4 py-2.5 font-mono text-base tracking-wide text-center text-textMain placeholder:text-textMuted/40"
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && isValidJoinInput(joinCode)) {
                        runAction('join', () => AppAPI.joinRoom(joinCode));
                      }
                    }}
                  />
                  <button
                    disabled={busy === 'join' || !isValidJoinInput(joinCode)}
                    onClick={() => runAction('join', () => AppAPI.joinRoom(joinCode))}
                    className="px-6 rounded-lg bg-brand hover:bg-brandHover disabled:opacity-40 text-white text-sm font-semibold transition-colors"
                  >
                    Войти
                  </button>
                </div>
              </div>

              {/* Host Invite Room */}
              <div className="bg-panel border border-borderSubtle rounded-xl p-4 space-y-4">
                <div className="flex items-center justify-between">
                  <div>
                    <div className="text-sm font-semibold">Пригласить друга на этот ПК</div>
                    <div className="text-xs text-textMuted">
                      Выбери права доступа — для Apollo они применяются автоматически
                    </div>
                  </div>
                  {snap.room.active && (
                    <button
                      onClick={() => runAction('close-room', () => AppAPI.closeRoom(), 'Комната закрыта')}
                      className="text-xs text-danger hover:underline"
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
                      <button
                        key={key}
                        onClick={() => {
                          setRoomPreset(key);
                          if (snap.room.active) {
                            runAction('room-preset', () => AppAPI.setRoomPreset(key), `Пресет для новых гостей: ${meta.label}`);
                          }
                        }}
                        className={`text-left p-3 rounded-xl border transition-all ${
                          active
                            ? 'bg-brand/15 border-brand text-textMain'
                            : 'bg-elevated border-borderSubtle text-textSub hover:border-brand/40'
                        }`}
                      >
                        <div className="flex items-center gap-2 text-xs font-semibold">
                          <Icon className={`w-4 h-4 ${active ? 'text-brand' : 'text-textMuted'}`} />
                          {meta.label}
                        </div>
                        <div className="text-[11px] text-textMuted mt-1">{meta.desc}</div>
                      </button>
                    );
                  })}
                </div>

                {!snap.room.active ? (
                  <button
                    disabled={busy === 'create-room'}
                    onClick={() =>
                      runAction(
                        'create-room',
                        () => AppAPI.createRoom(roomPreset, snap.settings.host_app_name),
                        'Код комнаты создан'
                      )
                    }
                    className="w-full py-2.5 rounded-lg bg-ok hover:bg-ok/90 text-white text-sm font-semibold transition-colors"
                  >
                    Создать код комнаты
                  </button>
                ) : (
                  <div className="bg-rail border border-ok/40 rounded-xl p-4 flex items-center justify-between gap-3">
                    <div className="min-w-0">
                      <div className="text-[11px] text-textMuted uppercase tracking-wider">
                        Скинь эту строчку другу ({PRESET_META[snap.room.preset]?.label})
                      </div>
                      <div className="text-2xl font-mono font-bold tracking-wider text-ok mt-0.5 truncate">
                        {snap.room.invite_string || snap.room.room_code}
                      </div>
                    </div>
                    <button
                      onClick={() => copyText('room', snap.room.invite_string || snap.room.room_code)}
                      className="shrink-0 flex items-center gap-1.5 px-4 py-2 rounded-lg bg-brand hover:bg-brandHover text-white text-xs font-semibold transition-colors"
                    >
                      {copiedKey === 'room' ? (
                        <>
                          <Check className="w-4 h-4" /> Скопировано
                        </>
                      ) : (
                        <>
                          <Copy className="w-4 h-4" /> Копировать для друга
                        </>
                      )}
                    </button>
                  </div>
                )}

                {/* Parsec-style Discord Echo Cancelling Card */}
                <div className="bg-elevated border border-borderSubtle rounded-xl p-3.5 flex items-center justify-between gap-3">
                  <div className="flex items-center gap-3 min-w-0">
                    <div
                      className={`w-9 h-9 rounded-lg flex items-center justify-center border shrink-0 ${
                        snap.echo_cancel?.active
                          ? 'bg-ok/15 border-ok/40 text-ok'
                          : snap.settings.echo_cancel_discord && snap.echo_cancel?.available
                            ? 'bg-brand/15 border-brand/40 text-brand'
                            : 'bg-panel border-borderSubtle text-textMuted'
                      }`}
                    >
                      {snap.echo_cancel?.active || snap.settings.echo_cancel_discord ? (
                        <VolumeX className="w-4 h-4" />
                      ) : (
                        <Volume2 className="w-4 h-4" />
                      )}
                    </div>
                    <div className="min-w-0">
                      <div className="text-xs font-semibold">Не передавать Discord другу (Echo Cancelling)</div>
                      <div className="text-[11px] text-textMuted truncate">
                        {snap.echo_cancel?.active
                          ? `Активно • ${snap.echo_cancel.virtual_device_name} → ${snap.echo_cancel.real_device_name} (ты слышишь всё, друг — без Discord)`
                          : !snap.settings.echo_cancel_discord
                            ? 'Выключено — передаётся весь системный звук'
                            : snap.echo_cancel?.available
                              ? `Готово (${snap.echo_cancel.virtual_device_name} → ${snap.echo_cancel.real_device_name}) — включится само при заходе друга`
                              : snap.echo_cancel?.error || 'Не найден Steam Streaming Speakers или VB-Cable'}
                      </div>
                    </div>
                  </div>
                  <button
                    disabled={busy === 'echo-toggle'}
                    onClick={() =>
                      runAction(
                        'echo-toggle',
                        () => AppAPI.setEchoCancelDiscord(!snap.settings.echo_cancel_discord),
                        !snap.settings.echo_cancel_discord
                          ? 'Подавление эха Discord включено'
                          : 'Подавление эха Discord выключено'
                      )
                    }
                    className={`shrink-0 px-3.5 py-1.5 rounded-lg text-xs font-semibold border transition-colors ${
                      snap.settings.echo_cancel_discord
                        ? 'bg-ok/20 border-ok/50 text-ok hover:bg-ok/30'
                        : 'bg-panel border-borderSubtle text-textMuted hover:border-brand/50 hover:text-textMain'
                    }`}
                  >
                    {snap.settings.echo_cancel_discord ? 'Вкл' : 'Выкл'}
                  </button>
                </div>

                {/* Active Guests List */}
                <div className="space-y-2">
                  <div className="text-xs font-semibold text-textMuted uppercase tracking-wider">
                    Подключённые гости ({snap.room.guests.length})
                  </div>
                  {snap.room.guests.length === 0 ? (
                    <div className="text-xs text-textMuted bg-elevated rounded-lg p-3 text-center">
                      Пока никто не подключился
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
            </div>
          )}

          {/* TAB: RUNTIME */}
          {tab === 'runtime' && (
            <div className="space-y-5">
              <div className="flex items-center justify-between">
                <div>
                  <h1 className="text-xl font-bold tracking-tight">Рантайм и драйверы</h1>
                  <p className="text-xs text-textMuted mt-0.5">
                    Всё качается с официальных GitHub Releases в %LOCALAPPDATA%\WarpLink\runtime
                  </p>
                </div>
                <button
                  onClick={() => runAction('ref-rt', () => AppAPI.refreshRuntime())}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-panel border border-borderSubtle text-xs text-textSub hover:border-brand/50"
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
                  desc="Даёт права по клиенту (другу только геймпад) и встроенный виртуальный монитор SudoVDA. Нужен разовый UAC."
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
                <div className="grid grid-cols-2 gap-3">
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
                <h1 className="text-xl font-bold tracking-tight">Настройки</h1>
                <p className="text-xs text-textMuted mt-0.5">
                  Сервер сигналинга VPS, параметры обфускации и качество стрима
                </p>
              </div>

              <div className="bg-panel border border-borderSubtle rounded-xl p-4 space-y-4">
                <div className="text-sm font-semibold">Сеть и VPS-сервер</div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  <Field label="Имя этого ПК">
                    <input
                      value={settings.device_name}
                      onChange={(e) =>
                        setDraftSettings({ ...settings, device_name: e.target.value })
                      }
                      className="w-full bg-rail border border-borderSubtle focus:border-brand outline-none rounded-lg px-3 py-2 text-xs"
                    />
                  </Field>
                  <Field label="Базовый порт хоста (Apollo/Sunshine)">
                    <input
                      type="number"
                      value={settings.host_base_port}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          host_base_port: Number(e.target.value) || 47989,
                        })
                      }
                      className="w-full bg-rail border border-borderSubtle focus:border-brand outline-none rounded-lg px-3 py-2 text-xs font-mono"
                    />
                  </Field>
                </div>

                <Field label="Адрес сервера сигналинга (WSS / WS)">
                  <div className="flex gap-2">
                    <input
                      value={settings.server_url}
                      onChange={(e) => setDraftSettings({ ...settings, server_url: e.target.value })}
                      placeholder="wss://warplink.example.com/ws"
                      className="flex-1 bg-rail border border-borderSubtle focus:border-brand outline-none rounded-lg px-3 py-2 text-xs font-mono"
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
                      className="px-3 py-2 rounded-lg bg-elevated border border-borderSubtle text-xs hover:border-brand/50 whitespace-nowrap"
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
                      className="flex-1 bg-rail border border-borderSubtle focus:border-brand outline-none rounded-lg px-3 py-2 text-xs font-mono"
                    />
                    <button
                      onClick={() => copyText('tok', settings.owner_token)}
                      className="px-3 py-2 rounded-lg bg-elevated border border-borderSubtle text-xs hover:border-brand/50"
                    >
                      {copiedKey === 'tok' ? <Check className="w-3.5 h-3.5 text-ok" /> : <Copy className="w-3.5 h-3.5" />}
                    </button>
                  </div>
                </Field>

                <div className="flex items-center justify-between pt-1">
                  <div>
                    <div className="text-xs font-medium">Подавление эха Discord (как в Parsec)</div>
                    <div className="text-[11px] text-textMuted">
                      Вырезает Discord/Telegram из стрима другу через виртуальный WASAPI-мост
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    checked={settings.echo_cancel_discord}
                    onChange={(e) => setDraftSettings({ ...settings, echo_cancel_discord: e.target.checked })}
                    className="w-4 h-4 accent-brand cursor-pointer"
                  />
                </div>

                <div className="flex items-center justify-between pt-1">
                  <div>
                    <div className="text-xs font-medium">Принудительный релей (обход жёсткого NAT/DPI)</div>
                    <div className="text-[11px] text-textMuted">
                      Отключает P2P hole-punching и пускает трафик сразу через VPS-релей
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    checked={settings.prefer_relay}
                    onChange={(e) => setDraftSettings({ ...settings, prefer_relay: e.target.checked })}
                    className="w-4 h-4 accent-brand cursor-pointer"
                  />
                </div>
              </div>

              <div className="bg-panel border border-borderSubtle rounded-xl p-4 space-y-4">
                <div className="text-sm font-semibold">Качество стрима (Moonlight)</div>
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
                      className="w-full bg-rail border border-borderSubtle rounded-lg px-3 py-2 text-xs"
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
                      className="w-full bg-rail border border-borderSubtle rounded-lg px-3 py-2 text-xs"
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
                      className="w-full bg-rail border border-borderSubtle rounded-lg px-3 py-2 text-xs font-mono"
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
                      className="w-full bg-rail border border-borderSubtle rounded-lg px-3 py-2 text-xs"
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
                      className="w-full bg-rail border border-borderSubtle rounded-lg px-3 py-2 text-xs"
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
                      className="w-full bg-rail border border-borderSubtle rounded-lg px-3 py-2 text-xs"
                    >
                      <option value="auto">Авто (Apollo → Sunshine)</option>
                      <option value="apollo">Только Apollo</option>
                      <option value="sunshine">Только Sunshine</option>
                    </select>
                  </Field>
                </div>

                <div className="flex flex-wrap gap-5 pt-1 text-xs">
                  <label className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={settings.stream.multi_controller}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, multi_controller: e.target.checked },
                        })
                      }
                      className="accent-brand"
                    />
                    Мульти-геймпад
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={settings.stream.performance_overlay}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, performance_overlay: e.target.checked },
                        })
                      }
                      className="accent-brand"
                    />
                    Оверлей FPS/задержки
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={settings.stream.hdr}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, hdr: e.target.checked },
                        })
                      }
                      className="accent-brand"
                    />
                    HDR
                  </label>
                  <label
                    className="flex items-center gap-2 cursor-pointer"
                    title="Включает --absolute-mouse в Moonlight: точные клики для рабочего стола и автоматизации ИИ (для 3D-шутеров лучше выключать)"
                  >
                    <input
                      type="checkbox"
                      checked={settings.stream.absolute_mouse}
                      onChange={(e) =>
                        setDraftSettings({
                          ...settings,
                          stream: { ...settings.stream, absolute_mouse: e.target.checked },
                        })
                      }
                      className="accent-brand"
                    />
                    Абсолютная мышь (рабочий стол / ИИ)
                  </label>
                </div>
              </div>

              <button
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
                className="px-6 py-2.5 rounded-lg bg-brand hover:bg-brandHover text-white text-sm font-semibold transition-colors"
              >
                Сохранить настройки
              </button>
            </div>
          )}

          {/* Toast */}
          {toast && (
            <div
              className={`fixed bottom-11 right-5 z-50 px-4 py-2.5 rounded-xl border text-xs font-medium shadow-xl flex items-center gap-2 ${
                toast.kind === 'ok'
                  ? 'bg-elevated border-ok/50 text-ok'
                  : 'bg-elevated border-danger/50 text-danger'
              }`}
            >
              {toast.kind === 'err' && <AlertTriangle className="w-3.5 h-3.5" />}
              {toast.text}
            </div>
          )}
        </main>

        {/* Real-time Room Chat Drawer (Discord-style) */}
        {showChat && (
          <aside className="w-80 bg-panel border-l border-black/40 flex flex-col shrink-0">
            <div className="h-11 px-3.5 border-b border-black/30 flex items-center justify-between shrink-0">
              <div className="flex items-center gap-2 text-xs font-semibold">
                <MessageSquare className="w-4 h-4 text-brand" />
                <span>Чат комнаты</span>
              </div>
              <div className="flex items-center gap-1">
                {chatMsgs.length > 0 && (
                  <button
                    onClick={() => AppAPI.clearChat()}
                    title="Очистить чат"
                    className="w-7 h-7 flex items-center justify-center rounded text-textMuted hover:bg-white/10 hover:text-danger transition-colors"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                )}
                <button
                  onClick={() => setShowChat(false)}
                  title="Скрыть чат"
                  className="w-7 h-7 flex items-center justify-center rounded text-textMuted hover:bg-white/10 hover:text-textMain transition-colors"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-3 space-y-2.5">
              {chatMsgs.length === 0 ? (
                <div className="text-center text-xs text-textMuted py-8 px-2 space-y-1.5">
                  <MessageSquare className="w-6 h-6 mx-auto opacity-40" />
                  <div>Чат пока пуст</div>
                  <div className="text-[11px] opacity-75">
                    Пиши здесь на русском в реальном времени — работает поверх туннеля с пингом ~7 мс (и с ИИ без скриншотов!)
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
                    <div
                      key={m.id}
                      className={`rounded-xl px-3 py-2 text-xs border ${
                        m.is_ai
                          ? 'bg-brand/15 border-brand/40 text-textMain'
                          : isMine
                            ? 'bg-elevated border-borderSubtle text-textMain ml-4'
                            : 'bg-rail border-borderSubtle text-textMain mr-4'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2 mb-1">
                        <span className="font-semibold text-[11px] flex items-center gap-1 truncate">
                          {m.is_ai && <Bot className="w-3.5 h-3.5 text-brand shrink-0" />}
                          <span className={m.is_ai ? 'text-brand' : isMine ? 'text-ok' : 'text-textSub'}>
                            {m.sender_name || 'Гость'}
                          </span>
                        </span>
                        <span className="text-[10px] text-textMuted font-mono shrink-0">{timeStr}</span>
                      </div>
                      <div className="whitespace-pre-wrap break-words leading-relaxed">{m.text}</div>
                    </div>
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
              className="p-2.5 border-t border-black/30 flex gap-2 shrink-0"
            >
              <input
                value={chatInput}
                onChange={(e) => setChatInput(e.target.value)}
                placeholder="Написать в чат…"
                className="flex-1 bg-rail border border-borderSubtle focus:border-brand outline-none rounded-lg px-3 py-2 text-xs text-textMain placeholder:text-textMuted/50"
              />
              <button
                type="submit"
                disabled={!chatInput.trim()}
                className="px-3 py-2 rounded-lg bg-brand hover:bg-brandHover disabled:opacity-40 text-white transition-colors"
                title="Отправить (Enter)"
              >
                <Send className="w-3.5 h-3.5" />
              </button>
            </form>
          </aside>
        )}
      </div>

      {/* Collapsible Log Drawer */}
      {showLogs && (
        <div className="h-36 bg-rail border-t border-black/40 overflow-y-auto px-3 py-2 font-mono text-[11px] space-y-1 shrink-0">
          {logs.length === 0 ? (
            <div className="text-textMuted">Логи появятся при подключении или запуске хоста…</div>
          ) : (
            logs.map((l, i) => (
              <div key={i} className="flex gap-2">
                <span className="text-textMuted shrink-0">[{l.ts}]</span>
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
        </div>
      )}

      {/* Bottom Live Status Bar */}
      <footer className="h-8 bg-rail border-t border-black/30 px-3 flex items-center justify-between text-[11px] font-mono shrink-0">
        <div className="flex items-center gap-4">
          <div className="flex items-center gap-1.5">
            {snap.server.connected ? (
              <Wifi className="w-3.5 h-3.5 text-ok" />
            ) : (
              <WifiOff className="w-3.5 h-3.5 text-danger" />
            )}
            <span className={snap.server.connected ? 'text-textSub' : 'text-danger'}>
              {snap.local_server?.running
                ? `${snap.local_server.is_radmin ? 'Radmin' : 'Лок. сервер'} ${snap.local_server.public_ip}`
                : snap.server.connected
                  ? `Сервер ${snap.server.ping_ms} мс`
                  : 'Сервер выкл.'}
            </span>
          </div>

          <div className="flex items-center gap-1.5">
            <Server className={`w-3.5 h-3.5 ${snap.hosting ? 'text-ok' : 'text-textMuted'}`} />
            <span className="text-textMuted">
              {snap.hosting ? `Хост: ${snap.host_engine}` : 'Хост выкл.'}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <span className={`px-2 py-0.5 rounded border text-[10px] ${routeBadge.bg} ${routeBadge.color}`}>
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
    <div className="bg-panel border border-borderSubtle rounded-xl p-4 flex items-center justify-between gap-4">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <span className={`w-2 h-2 rounded-full ${ok ? 'bg-ok' : 'bg-warn'}`} />
          <span className="text-sm font-semibold">{title}</span>
        </div>
        <div className="text-xs text-textMuted mt-0.5">{desc}</div>
        {path && <div className="text-[10px] font-mono text-textMuted/70 truncate mt-1">{path}</div>}
      </div>
      <button
        disabled={busy}
        onClick={onAction}
        className="shrink-0 px-4 py-2 rounded-lg bg-brand hover:bg-brandHover disabled:opacity-50 text-white text-xs font-semibold transition-colors"
      >
        {busy ? 'Загрузка…' : actionLabel}
      </button>
    </div>
  );
}

function DriverPill({ name, installed, hint }: { name: string; installed: boolean; hint: string }) {
  return (
    <div className="bg-elevated border border-borderSubtle rounded-xl p-3 flex items-center justify-between">
      <div>
        <div className="text-xs font-semibold flex items-center gap-2">
          <span className={`w-2 h-2 rounded-full ${installed ? 'bg-ok' : 'bg-textMuted'}`} />
          {name}
        </div>
        <div className="text-[10px] text-textMuted mt-0.5">{hint}</div>
      </div>
      <span
        className={`text-[10px] px-2 py-0.5 rounded font-mono ${
          installed ? 'bg-ok/15 text-ok' : 'bg-white/5 text-textMuted'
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
    <div className="bg-panel border border-borderSubtle rounded-lg p-3 flex flex-wrap items-center justify-between gap-2.5">
      <div className="min-w-0">
        <div className="text-sm font-semibold flex items-center gap-2">
          <span className="truncate">{guest.client_name}</span>
          <span className={`text-[10px] px-2 py-0.5 rounded-full border ${rm.bg} ${rm.color}`}>
            {rm.label}
          </span>
        </div>
        <div className="text-[11px] text-textMuted font-mono mt-0.5">
          RTT {guest.rtt_ms.toFixed(1)} мс • ↑{guest.tx_mbps.toFixed(1)} Mbps •{' '}
          {guest.paired ? 'спарен' : 'синхронизация…'}
        </div>
      </div>

      <div className="flex items-center gap-1.5">
        {permItems.map((it) => {
          const Icon = it.icon;
          const active = perms[it.key];
          return (
            <button
              key={it.key}
              disabled={!guest.can_edit_perms || isBusy}
              onClick={() => onToggle({ ...perms, [it.key]: !active })}
              title={
                guest.can_edit_perms
                  ? `${active ? 'Забрать' : 'Выдать'} доступ: ${it.label}`
                  : 'Живое изменение прав доступно только на Apollo'
              }
              className={`flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-[11px] font-semibold border transition-all disabled:opacity-40 ${
                active
                  ? 'bg-brand text-white border-brand shadow-sm shadow-brand/30'
                  : 'bg-elevated border-borderSubtle text-textMuted hover:border-brand/50 hover:text-textMain'
              }`}
            >
              <Icon className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">{it.label}</span>
            </button>
          );
        })}

        <button
          onClick={onKick}
          className="ml-1 flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-danger/15 border border-danger/40 text-danger hover:bg-danger hover:text-white text-[11px] font-semibold transition-colors"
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
    <label className="block space-y-1">
      <span className="text-[11px] font-medium text-textMuted">{label}</span>
      {children}
    </label>
  );
}

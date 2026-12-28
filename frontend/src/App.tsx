import { useEffect, useRef, useState } from 'react';
import { AnimatePresence, LayoutGroup, motion, MotionConfig } from 'motion/react';
import {
  ArrowUpCircle,
  Bot,
  MessageSquare,
  Minus,
  RefreshCw,
  Send,
  Square,
  Trash2,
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
  JoinRequest,
  LogEntry,
  PermissionPreset,
  SettingsDTO,
  SetupProgressEvent,
  TransferProgress,
  UpdateInfo,
} from './types';
import {
  SPRING_GENTLE,
  SPRING_MODAL,
  SPRING_SNAPPY,
  SPRING_TACTILE,
  SplashScreen,
  WarpLinkLogo,
} from './components/fx';
import { Sidebar, type NavTab } from './components/layout/Sidebar';
import { Avatar, P2PPanel, ToastStack, type ToastItem } from './components/ui';
import { ApprovalModal } from './modals/ApprovalModal';
import { ChangelogModal } from './modals/ChangelogModal';
import { JoinCodeModal } from './modals/JoinCodeModal';
import { CoopView } from './views/CoopView';
import { DoctorView } from './views/DoctorView';
import { FriendsView } from './views/FriendsView';
import { SettingsView } from './views/SettingsView';

const PREVIEW_SNAPSHOT: AppSnapshot = {
  server: { connected: true, server_url: 'ws://127.0.0.1:8080/ws', ping_ms: 8 },
  local_server: { running: true, public_ip: '26.148.178.180', is_radmin: true, share_url: 'ws://26.148.178.180:8080/ws' },
  hosting: false,
  host_engine: 'apollo',
  my_hosts: [],
  room: { active: false, room_code: '', invite_string: '', preset: 'coop_gamepad', expires_at: 0, guests: [] },
  client: { active: false, session_id: 0, stage: 'idle', host_name: '', local_proxy_ip: '', route_mode: 'offline', rtt_ms: 0, tx_mbps: 0, rx_mbps: 0 },
  echo_cancel: { enabled: true, active: false, available: true, real_device_name: 'Динамики (Realtek Audio)' },
  runtime: {
    moonlight_installed: true,
    moonlight_path: '',
    apollo_installed: true,
    apollo_path: '',
    sunshine_installed: false,
    sunshine_path: '',
    active_host_engine: 'apollo',
    active_host_path: '',
    vigembus_installed: true,
    sudovda_installed: true,
    runtime_dir: '',
  },
  settings: {
    device_id: 'preview-id',
    device_name: 'DESKTOP-DLIVGKC',
    owner_token: 'wl-preview-token',
    server_url: 'ws://127.0.0.1:8080/ws',
    host_base_port: 48200,
    host_engine_mode: 'auto',
    host_app_name: 'Desktop',
    prefer_relay: false,
    echo_cancel_discord: true,
    share_preview: true,
    minimize_to_tray: false,
    overlay_hotkey: 'ctrl+shift+o',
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
  self_gpu: 'RTX 4070',
  self_resolution: '2560x1440 120Hz',
  guest_can_switch_display: true,
  remote_guest_can_switch: false,
};

const TAB_ORDER: NavTab[] = ['computers', 'friends', 'doctor', 'settings'];

export default function App() {
  const [snap, setSnap] = useState<AppSnapshot | null>(hasWailsRuntime() ? null : PREVIEW_SNAPSHOT);
  const [draft, setDraft] = useState<SettingsDTO | null>(hasWailsRuntime() ? null : PREVIEW_SNAPSHOT.settings);
  const [tab, setTab] = useState<NavTab>('computers');
  const prevTabRef = useRef<NavTab>('computers');
  const [tabDir, setTabDir] = useState(1);
  const [busy, setBusy] = useState<string | null>(null);

  const selectTab = (next: NavTab) => {
    const prevIdx = TAB_ORDER.indexOf(prevTabRef.current);
    const nextIdx = TAB_ORDER.indexOf(next);
    if (prevIdx !== nextIdx) {
      setTabDir(nextIdx > prevIdx ? 1 : -1);
      prevTabRef.current = next;
    }
    setTab(next);
  };

  const [joinModalOpen, setJoinModalOpen] = useState(false);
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
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [updating, setUpdating] = useState(false);
  const [changelogOpen, setChangelogOpen] = useState(false);

  const [friends, setFriends] = useState<FriendLiveStatus[]>([]);
  const friendsHydratedRef = useRef(false);
  const onlineFriendsRef = useRef<Set<string>>(new Set());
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
    }, kind === 'err' ? 5500 : 3500);
  };

  const applyFriendsList = (raw: unknown) => {
    const list = Array.isArray(raw)
      ? (raw as FriendLiveStatus[])
      : raw && typeof raw === 'object' && Array.isArray((raw as { friends?: unknown }).friends)
      ? ((raw as { friends: FriendLiveStatus[] }).friends)
      : null;
    if (!list) return;

    const nextOnline = new Set<string>();
    for (const f of list) {
      if (f.online) {
        nextOnline.add(f.id);
        if (friendsHydratedRef.current && !onlineFriendsRef.current.has(f.id)) {
          notify(`${f.name} в сети`, 'ok');
        }
      }
    }
    friendsHydratedRef.current = true;
    onlineFriendsRef.current = nextOnline;
    setFriends(list);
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
      .then((list) => applyFriendsList(list))
      .catch(() => {});

    AppAPI.checkUpdate()
      .then((info) => setUpdateInfo(info))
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
      onEvent<FriendLiveStatus[] | { friends: FriendLiveStatus[] }>('app:friends', (payload) => {
        applyFriendsList(payload);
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
            ? `Паника (×2): отключено гостей — ${ev.count}`
            : `Паника: мышь и клавиатура отобраны (${ev.count}). Нажми Ctrl+Alt+Z ещё раз для кика.`,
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
    if (tab === 'friends' && hasWailsRuntime()) {
      AppAPI.refreshFriends().then((list) => applyFriendsList(list)).catch(() => {});
    }
  }, [tab]);

  useEffect(() => {
    if (chatOpen) {
      setUnreadChat(0);
      chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [chatOpen, chatMessages.length]);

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

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    try {
      const info = await AppAPI.checkUpdate();
      setUpdateInfo(info);
      if (info.available) {
        notify(`Доступна новая версия ${info.latest_version}!`, 'ok');
      } else {
        notify(`У тебя уже последняя версия (${info.current_version})`, 'info');
      }
    } catch (e) {
      notify(`Ошибка проверки обновлений: ${e}`, 'err');
    } finally {
      setCheckingUpdate(false);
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

  const currentVersion = updateInfo?.current_version || 'v0.12.4';

  return (
    <MotionConfig reducedMotion="user">
      <LayoutGroup>
        <div className="h-screen w-screen bg-[#0E1014] text-ink flex flex-col overflow-hidden select-none">
          {/* Minimal Native Titlebar (40px) */}
          <header className="wails-drag h-10 shrink-0 px-4 border-b border-white/[0.06] bg-[#0E1014] flex items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 min-w-0">
              {showSplash ? (
                <div className="w-[22px] h-[22px] shrink-0" aria-hidden />
              ) : (
                <motion.div
                  layoutId="warplink-brand-logo"
                  transition={{ type: 'spring', stiffness: 360, damping: 26, mass: 0.8 }}
                  className="shrink-0"
                >
                  <WarpLinkLogo size={22} />
                </motion.div>
              )}
              <span className="text-[14px] font-semibold tracking-tight text-ink">WarpLink</span>
              <button
                type="button"
                onClick={() => setChangelogOpen(true)}
                title="Список изменений"
                className="wails-no-drag text-[12px] text-[#7D8596] hover:text-ink px-1.5 py-0.5 rounded hover:bg-white/[0.06] transition-colors"
              >
                {currentVersion}
              </button>
            </div>

            <div className="wails-no-drag flex items-center gap-1.5 shrink-0">
              {updateInfo?.available ? (
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.96 }}
                  transition={SPRING_TACTILE}
                  disabled={updating}
                  onClick={() => void handleApplyUpdate()}
                  className="btn-primary wl-sheen h-7 px-2.5 rounded-md text-[12px] font-semibold flex items-center gap-1.5"
                >
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                  {updating ? 'Обновляю...' : `Обновить до ${updateInfo.latest_version}`}
                </motion.button>
              ) : (
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.95 }}
                  transition={SPRING_TACTILE}
                  disabled={checkingUpdate}
                  onClick={() => void handleCheckUpdate()}
                  title="Проверить обновления на GitHub"
                  className="h-7 px-2.5 rounded-md text-[12.5px] text-mute hover:text-white hover:bg-white/[0.07] flex items-center gap-1.5 transition-colors disabled:opacity-60"
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${checkingUpdate ? 'animate-spin' : ''}`} />
                  <span>{checkingUpdate ? 'Проверяю...' : 'Обновить'}</span>
                </motion.button>
              )}

              <motion.button
                type="button"
                whileTap={{ scale: 0.95 }}
                transition={SPRING_TACTILE}
                onClick={() => setChatOpen((v) => !v)}
                className={`h-7 px-2.5 rounded-md text-[13px] flex items-center gap-1.5 transition-colors relative ${
                  chatOpen
                    ? 'bg-white/[0.1] text-white'
                    : 'text-mute hover:text-white hover:bg-white/[0.07]'
                }`}
              >
                <MessageSquare className="w-4 h-4" />
                <span>Чат</span>
                <AnimatePresence>
                  {unreadChat > 0 && !chatOpen && (
                    <motion.span
                      key="unread-dot"
                      initial={{ scale: 0, opacity: 0 }}
                      animate={{ scale: 1, opacity: 1 }}
                      exit={{ scale: 0, opacity: 0 }}
                      transition={SPRING_TACTILE}
                      className="w-2 h-2 rounded-full bg-[#4C82FB] wl-pulse-ring"
                    />
                  )}
                </AnimatePresence>
              </motion.button>

              <div className="w-px h-4 bg-white/[0.08] mx-1" />

              <motion.button
                type="button"
                whileTap={{ scale: 0.9 }}
                transition={SPRING_TACTILE}
                onClick={WindowControls.minimize}
                className="w-8 h-7 rounded-md flex items-center justify-center text-[#8B92A3] hover:text-white hover:bg-white/[0.07] transition-colors"
              >
                <Minus className="w-3.5 h-3.5" />
              </motion.button>
              <motion.button
                type="button"
                whileTap={{ scale: 0.9 }}
                transition={SPRING_TACTILE}
                onClick={WindowControls.toggleMaximize}
                className="w-8 h-7 rounded-md flex items-center justify-center text-[#8B92A3] hover:text-white hover:bg-white/[0.07] transition-colors"
              >
                <Square className="w-3 h-3" />
              </motion.button>
              <motion.button
                type="button"
                whileTap={{ scale: 0.9 }}
                transition={SPRING_TACTILE}
                onClick={WindowControls.close}
                className="w-8 h-7 rounded-md flex items-center justify-center text-[#8B92A3] hover:text-white hover:bg-[#E5484D] transition-colors"
              >
                <X className="w-3.5 h-3.5" />
              </motion.button>
            </div>
          </header>

        {/* Main Split-Pane Body */}
        <div className="flex-1 flex min-h-0 overflow-hidden">
          {snap && (
            <Sidebar
              tab={tab}
              onSelect={selectTab}
              snap={snap}
              friends={friends}
              onInviteFriend={(id) =>
                void runAction(`inv-${id}`, () => AppAPI.inviteFriend(id), 'Приглашение отправлено')
              }
              onUpdateGuestPerms={(sid, perms) =>
                void runAction(`perm-${sid}`, () => AppAPI.updateGuestPermissions(sid, perms))
              }
              onKickGuest={(sid) => void runAction(`kick-${sid}`, () => AppAPI.kickGuest(sid), 'Гость отключён')}
            />
          )}

          {/* Main Workspace */}
          <main className="flex-1 min-w-0 overflow-y-auto p-6 md:p-7 bg-[#13151B]">
            <div className="space-y-5">
              {/* Install / Update Progress */}
              {progress && (
                <div className="max-w-[980px] mx-auto panel-card rounded-2xl px-5 py-3.5 space-y-2">
                  <div className="flex items-center justify-between text-[13.5px]">
                    <span className="text-white font-medium">{progress.message}</span>
                    <span className="text-[#4C82FB] font-mono">{Math.round(progress.percent)}%</span>
                  </div>
                  <div className="h-1.5 rounded-full bg-white/[0.08] overflow-hidden">
                    <div
                      className="h-full rounded-full bg-[#4C82FB] transition-all duration-200"
                      style={{ width: `${Math.max(4, Math.min(100, progress.percent))}%` }}
                    />
                  </div>
                </div>
              )}

              {/* P2P Transfer Panel (only visible during active session / file offer) */}
              {snap && (
                <div className="max-w-[980px] mx-auto">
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
                      void runAction('clip', () => AppAPI.sendClipboard(), 'Буфер обмена отправлен')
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
                </div>
              )}

              {/* Routed Views */}
              {snap && (
                <AnimatePresence mode="wait" initial={false}>
                  <motion.div
                    key={tab}
                    initial={{ opacity: 0, y: tabDir * 14, scale: 0.992 }}
                    animate={{ opacity: 1, y: 0, scale: 1 }}
                    exit={{ opacity: 0, y: -tabDir * 10, scale: 0.995 }}
                    transition={SPRING_SNAPPY}
                  >
                    {tab === 'computers' && (
                      <CoopView
                        snap={snap}
                        friends={friends}
                        busy={busy}
                        selectedPreset={selectedPreset}
                        setSelectedPreset={setSelectedPreset}
                        onOpenJoinModal={() => setJoinModalOpen(true)}
                        onCreateRoom={() =>
                          void runAction('room', async () => {
                            const code = await AppAPI.createRoom(
                              selectedPreset,
                              snap.settings.host_app_name || 'Desktop'
                            );
                            const fresh = await AppAPI.getSnapshot();
                            const inv = fresh.room.invite_string || code;
                            if (inv) {
                              navigator.clipboard?.writeText(inv).catch(() => {});
                            }
                          }, 'Доступ открыт — ссылка скопирована в буфер!')
                        }
                        onCloseRoom={() => void runAction('room', () => AppAPI.closeRoom(), 'Доступ закрыт')}
                        onSetRoomPreset={(p) =>
                          void runAction('preset', () => AppAPI.setRoomPreset(p), 'Права по умолчанию обновлены')
                        }
                        onCopyInvite={() => copyText(snap.room.invite_string || snap.room.room_code, 'Ссылка')}
                        onConnectPersonalHost={(id) => void runAction(id, () => AppAPI.connectPersonalHost(id))}
                        onDisconnectClient={() =>
                          void runAction('disc', () => AppAPI.disconnectClient(), 'Стрим завершён')
                        }
                        onSendClipboard={() =>
                          void runAction('clip', () => AppAPI.sendClipboard(), 'Буфер обмена отправлен')
                        }
                        onInviteFriend={(id) =>
                          void runAction(`inv-${id}`, () => AppAPI.inviteFriend(id), 'Приглашение отправлено')
                        }
                        onKnockFriend={(id) =>
                          void runAction(`kn-${id}`, () => AppAPI.knockFriend(id), 'Запрос отправлен другу')
                        }
                      />
                    )}

                    {tab === 'friends' && (
                      <FriendsView
                        friends={friends}
                        busy={busy}
                        onSaveFriend={async (f: Partial<Friend>) => {
                          await runAction('friend-add', async () => {
                            await AppAPI.addOrUpdateFriend(f);
                            applyFriendsList(await AppAPI.listFriends());
                          }, 'Список друзей обновлён');
                        }}
                        onDeleteFriend={(id) =>
                          void runAction(`del-${id}`, async () => {
                            await AppAPI.deleteFriend(id);
                            applyFriendsList(await AppAPI.listFriends());
                          }, 'Друг удалён')
                        }
                        onRefreshFriends={() =>
                          void runAction('friend-refresh', async () => {
                            applyFriendsList(await AppAPI.refreshFriends());
                          }, 'Статус друзей обновлён')
                        }
                        onInvite={(id) =>
                          void runAction(`inv-${id}`, () => AppAPI.inviteFriend(id), 'Приглашение отправлено')
                        }
                        onKnock={(id) =>
                          void runAction(`kn-${id}`, () => AppAPI.knockFriend(id), 'Запрос отправлен')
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

                    {tab === 'settings' && draft && (
                      <SettingsView
                        snap={snap}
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
                        onRegenerateToken={() =>
                          void runAction(
                            'regen',
                            async () => {
                              const tok = await AppAPI.regenerateOwnerToken();
                              setDraft((cur) => (cur ? { ...cur, owner_token: tok } : cur));
                            },
                            'Токен обновлён'
                          )
                        }
                        onToggleLogs={() => setShowLogs((v) => !v)}
                        onReplaySplash={() => setShowSplash(true)}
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
                  </motion.div>
                </AnimatePresence>
              )}
            </div>
          </main>

          {/* Right Chat Drawer (Discord-style) */}
          <AnimatePresence>
            {chatOpen && (
              <motion.aside
                initial={{ width: 0, opacity: 0 }}
                animate={{ width: 300, opacity: 1 }}
                exit={{ width: 0, opacity: 0 }}
                transition={SPRING_MODAL}
                className="shrink-0 bg-[#101217] border-l border-white/[0.06] flex flex-col overflow-hidden"
              >
                <div className="h-12 px-4 border-b border-white/[0.06] flex items-center justify-between">
                  <span className="text-[14px] font-semibold text-white">Чат комнаты</span>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      onClick={() => void AppAPI.clearChat()}
                      title="Очистить чат"
                      className="p-1.5 rounded-lg text-mute hover:text-[#E5484D] hover:bg-white/[0.06]"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                    <button
                      type="button"
                      onClick={() => setChatOpen(false)}
                      className="p-1.5 rounded-lg text-mute hover:text-white hover:bg-white/[0.06]"
                    >
                      <X className="w-4 h-4" />
                    </button>
                  </div>
                </div>

                <div className="flex-1 overflow-y-auto p-4 space-y-3.5 select-text">
                  {chatMessages.length === 0 ? (
                    <div className="py-12 text-center text-[13px] text-ash">
                      Сообщений пока нет
                    </div>
                  ) : (
                    chatMessages.map((m) => (
                      <motion.div
                        key={m.id}
                        initial={{ opacity: 0, y: 8, scale: 0.96 }}
                        animate={{ opacity: 1, y: 0, scale: 1 }}
                        transition={SPRING_TACTILE}
                        className="flex gap-2.5"
                      >
                        {m.is_ai ? (
                          <div className="w-8 h-8 rounded-full bg-[#4C82FB]/20 text-[#8AB4FF] flex items-center justify-center shrink-0">
                            <Bot className="w-4 h-4" />
                          </div>
                        ) : (
                          <Avatar name={m.sender_name} size={32} ringColor="#101217" />
                        )}
                        <div className="min-w-0">
                          <div className="text-[13px] font-semibold text-[#EAECEF] flex items-center gap-1.5">
                            <span className="truncate">{m.sender_name}</span>
                            {m.is_ai && (
                              <span className="text-[10px] px-1.5 py-0.5 rounded bg-[#4C82FB]/20 text-[#8AB4FF]">
                                AI
                              </span>
                            )}
                          </div>
                          <div className="text-[13.5px] text-body whitespace-pre-wrap break-words mt-0.5 leading-snug">
                            {m.text}
                          </div>
                        </div>
                      </motion.div>
                    ))
                  )}
                  <div ref={chatEndRef} />
                </div>

                <div className="p-3 border-t border-white/[0.06] flex gap-2">
                  <input
                    value={chatInput}
                    onChange={(e) => setChatInput(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.shiftKey) {
                        e.preventDefault();
                        void handleSendChat();
                      }
                    }}
                    placeholder="Написать..."
                    className="flex-1 h-9 px-3 rounded-lg input-field text-[13.5px]"
                  />
                  <button
                    type="button"
                    onClick={() => void handleSendChat()}
                    className="btn-primary h-9 px-3 rounded-lg flex items-center justify-center"
                  >
                    <Send className="w-4 h-4" />
                  </button>
                </div>
              </motion.aside>
            )}
          </AnimatePresence>
        </div>

        {/* Collapsible Debug Logs Drawer (opened from Settings -> Advanced) */}
        <AnimatePresence>
          {showLogs && (
            <motion.div
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 150, opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={{ duration: 0.16 }}
              className="shrink-0 border-t border-white/[0.07] bg-[#0B0D11] font-mono text-[12px] overflow-y-auto px-4 py-2.5 space-y-1 select-text"
            >
              <div className="flex items-center justify-between text-ash pb-1">
                <span>Журнал событий</span>
                <button type="button" onClick={() => setShowLogs(false)} className="hover:text-white">
                  Скрыть
                </button>
              </div>
              {logs.length === 0 ? (
                <div className="text-ash">Лог пуст.</div>
              ) : (
                logs.map((l, i) => (
                  <div
                    key={i}
                    className={
                      l.level === 'error'
                        ? 'text-[#FF8A8E]'
                        : l.level === 'warn'
                        ? 'text-[#E5A00D]'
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

        <ToastStack
          toasts={toasts}
          onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
        />

        <JoinCodeModal
          open={joinModalOpen}
          value={joinInput}
          onChange={setJoinInput}
          busy={busy === 'join'}
          onPaste={() =>
            navigator.clipboard
              ?.readText()
              .then((t) => setJoinInput(t.trim()))
              .catch(() => notify('Буфер пуст', 'err'))
          }
          onSubmit={() => {
            setJoinModalOpen(false);
            void runAction('join', () => AppAPI.joinRoom(joinInput.trim()));
          }}
          onClose={() => setJoinModalOpen(false)}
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
            void runAction('kn-acc', () => AppAPI.acceptFriendKnock(knockId, preset), 'Комната создана, приглашение отправлено!');
          }}
          onDismissKnock={() => setFriendKnock(null)}
        />

        <AnimatePresence>
          {showSplash && (
            <SplashScreen
              key="warplink-splash"
              ready={snap !== null}
              version={currentVersion}
              onDismiss={() => setShowSplash(false)}
            />
          )}
        </AnimatePresence>
      </div>
      </LayoutGroup>
    </MotionConfig>
  );
}

import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { BellRing, Eye, Gamepad2, Link2, Monitor, Mouse, MousePointer2, Share2, Shield, Square } from 'lucide-react';
import { AppAPI, hasWailsRuntime } from '../api';
import type {
  AppSnapshot,
  FriendLiveStatus,
  PermissionPreset,
} from '../types';
import {
  CopyMorphIcon,
  SlidingNumber,
  SPRING_MODAL,
  SPRING_SNAPPY,
  SPRING_TACTILE,
} from '../components/fx';
import { Avatar, ComputerCard, SectionTitle } from '../components/ui';

const PRESETS: { id: PermissionPreset; label: string; icon: typeof Eye }[] = [
  { id: 'view_only', label: 'Просмотр', icon: Eye },
  { id: 'coop_gamepad', label: 'Кооп', icon: Gamepad2 },
  { id: 'full_control', label: 'Полный', icon: Shield },
];

interface CoopViewProps {
  snap: AppSnapshot;
  friends: FriendLiveStatus[];
  busy: string | null;
  selectedPreset: PermissionPreset;
  setSelectedPreset: (p: PermissionPreset) => void;
  onOpenJoinModal: () => void;
  onCreateRoom: () => void;
  onCloseRoom: () => void;
  onSetRoomPreset: (p: PermissionPreset) => void;
  onCopyInvite: () => void;
  onConnectPersonalHost: (deviceId: string) => void;
  onDisconnectClient: () => void;
  onSendClipboard: () => void;
  onInviteFriend: (id: string) => void;
  onKnockFriend: (id: string) => void;
}

export function CoopView({
  snap,
  friends,
  busy,
  selectedPreset,
  setSelectedPreset,
  onOpenJoinModal,
  onCreateRoom,
  onCloseRoom,
  onSetRoomPreset,
  onCopyInvite,
  onConnectPersonalHost,
  onDisconnectClient,
  onSendClipboard,
  onInviteFriend,
  onKnockFriend,
}: CoopViewProps) {
  const [selfPreview, setSelfPreview] = useState('');
  const [friendPreviews, setFriendPreviews] = useState<Record<string, string>>({});
  const [multiSelectMode, setMultiSelectMode] = useState(false);
  const [copiedInvite, setCopiedInvite] = useState(false);

  const handleCopyInviteClick = () => {
    onCopyInvite();
    setCopiedInvite(true);
    window.setTimeout(() => setCopiedInvite(false), 1600);
  };

  const allDisplays = snap.all_displays || [];
  const selectedIds = snap.selected_display_ids || (allDisplays[0] ? [allDisplays[0].id] : []);
  const remoteDisplays = snap.remote_displays || [];
  const remoteActiveIds = snap.remote_active_display_ids || [];

  const handleHostDisplayClick = async (id: string) => {
    try {
      if (multiSelectMode) {
        const exists = selectedIds.includes(id);
        const next = exists
          ? selectedIds.length > 1
            ? selectedIds.filter((x) => x !== id)
            : selectedIds
          : [...selectedIds, id];
        await AppAPI.setSelectedHostDisplays(next);
      } else {
        await AppAPI.switchActiveDisplay(id);
      }
    } catch {
      /* errors surface via app:log toast */
    }
  };

  // Periodically refresh local 16:9 thumbnail and online friend thumbnails while on Computers tab
  useEffect(() => {
    if (!hasWailsRuntime()) return;
    let alive = true;

    const refresh = async () => {
      if (snap.settings.share_preview) {
        const selfImg = await AppAPI.getSelfPreview().catch(() => '');
        if (alive && selfImg) setSelfPreview(selfImg);
      } else if (alive) {
        setSelfPreview('');
      }

      const onlineWithPreview = friends.filter((f) => f.online && f.has_preview !== false);
      for (const f of onlineWithPreview) {
        const img = await AppAPI.getFriendPreview(f.id).catch(() => '');
        if (alive) {
          setFriendPreviews((prev) => ({ ...prev, [f.id]: img }));
        }
      }
    };

    void refresh();
    const id = window.setInterval(() => void refresh(), 20000);
    return () => {
      alive = false;
      window.clearInterval(id);
    };
  }, [snap.settings.share_preview, friends.map((f) => `${f.id}:${f.online}`).join(',')]);

  const selfHardware = [snap.self_gpu, snap.self_resolution].filter(Boolean).join(' · ') || undefined;
  const currentPreset = snap.room.active ? snap.room.preset : selectedPreset;
  const sortedFriends = [...friends].sort((a, b) => Number(b.online) - Number(a.online));

  return (
    <div className="max-w-[980px] mx-auto space-y-7">
      <SectionTitle
        title="Компьютеры"
        desc="Подключайся к друзьям в один клик или поделись своим экраном"
        right={
          <button
            type="button"
            onClick={onOpenJoinModal}
            className="btn-secondary h-10 px-4 rounded-xl text-[14px] font-medium flex items-center gap-2"
          >
            <Link2 className="w-4 h-4" />
            Войти по коду
          </button>
        }
      />

      {/* Active client stream banner */}
      <AnimatePresence initial={false}>
        {snap.client.active && (
          <motion.div
            key="client-stream-banner"
            initial={{ opacity: 0, y: -10, scale: 0.985 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: -8, scale: 0.985 }}
            transition={SPRING_MODAL}
            className="rounded-2xl p-4 border border-[#4C82FB]/35 bg-[#192030] flex flex-wrap items-center justify-between gap-4"
          >
            <div className="flex items-center gap-3.5 min-w-0">
              <Avatar name={snap.client.host_name} size={40} online ringColor="#192030" />
              <div className="min-w-0">
                <div className="text-[15px] font-semibold text-white flex items-center gap-2 flex-wrap">
                  <span className="truncate">{snap.client.host_name}</span>
                  <span
                    className={`inline-flex items-center gap-1 text-[12px] font-medium px-2.5 py-0.5 rounded-full ${
                      snap.client.stage === 'error'
                        ? 'bg-[#E5484D]/20 text-[#FF8A8E]'
                        : snap.client.stage === 'streaming' && snap.client.via_radmin && snap.client.rtt_ms > 60
                        ? 'bg-[#E5A93B]/20 text-[#F5C563]'
                        : 'bg-[#3BA55D]/20 text-[#46C46E]'
                    }`}
                    title={
                      snap.client.stage === 'streaming' && snap.client.via_radmin && snap.client.rtt_ms > 60
                        ? 'Radmin идёт через релей — перезапусти Radmin VPN или обновите WarpLink у обоих до v0.12.0'
                        : undefined
                    }
                  >
                    {snap.client.stage === 'error' ? (
                      'Ошибка'
                    ) : snap.client.stage === 'waiting_approval' ? (
                      'Ждём одобрения...'
                    ) : snap.client.stage === 'connecting_tunnel' ? (
                      'Подключение...'
                    ) : snap.client.stage === 'pairing' ? (
                      'Спаривание...'
                    ) : (
                      <>
                        <span>
                          В стриме ·{' '}
                          {snap.client.route_mode === 'p2p_direct'
                            ? snap.client.via_radmin
                              ? 'Radmin'
                              : 'Direct UDP'
                            : 'Relay'}
                        </span>
                        {snap.client.rtt_ms > 0 && (
                          <>
                            <span>·</span>
                            <SlidingNumber value={Math.round(snap.client.rtt_ms)} suffix=" мс" />
                          </>
                        )}
                      </>
                    )}
                  </span>
                </div>
                <div className="text-[13px] text-[#9AA6BE] mt-0.5 truncate">
                  {snap.client.stage === 'error'
                    ? snap.client.error
                    : `${snap.settings.stream.resolution} · ${snap.settings.stream.fps} FPS · Общий буфер и файлы доступны`}
                </div>
                {snap.client.stage === 'streaming' && (
                  <div className="flex flex-wrap items-center gap-2 mt-2">
                    {snap.client_cursor_mode === 'virtual' && (
                      <span
                        className="inline-flex items-center gap-1.5 text-[12px] px-2.5 py-0.5 rounded-full border border-white/[0.08] bg-white/[0.04]"
                        style={{ color: snap.client_cursor_color || '#8AB4FF' }}
                      >
                        <MousePointer2 className="w-3.5 h-3.5" />
                        Виртуальный курсор · ЛКМ: клик, зажать: рисовать
                      </span>
                    )}
                    {snap.client_cursor_mode === 'real' && (
                      <span className="inline-flex items-center gap-1.5 text-[12px] px-2.5 py-0.5 rounded-full bg-[#3BA55D]/15 text-[#46C46E]">
                        <Mouse className="w-3.5 h-3.5" />
                        Реальная мышь активна
                      </span>
                    )}
                    {remoteDisplays.length > 1 && snap.remote_guest_can_switch && (
                      <div className="inline-flex items-center gap-1">
                        {remoteDisplays.map((d, idx) => {
                          const active = remoteActiveIds.includes(d.id);
                          return (
                            <motion.button
                              key={d.id}
                              type="button"
                              whileTap={{ scale: 0.96 }}
                              transition={SPRING_TACTILE}
                              onClick={() => void AppAPI.requestHostDisplaySwitch(d.id)}
                              className={`h-6 px-2 rounded-md text-[11.5px] font-medium border transition-colors ${
                                active
                                  ? 'bg-[#4C82FB]/25 border-[#4C82FB]/60 text-white'
                                  : 'bg-white/[0.03] border-white/[0.08] text-mute hover:text-white'
                              }`}
                            >
                              Монитор {idx + 1}
                            </motion.button>
                          );
                        })}
                        <motion.button
                          type="button"
                          whileTap={{ scale: 0.96 }}
                          transition={SPRING_TACTILE}
                          onClick={() => void AppAPI.requestHostMultiDisplay(remoteDisplays.map((d) => d.id))}
                          className="h-6 px-2 rounded-md text-[11.5px] font-medium border bg-white/[0.03] border-white/[0.08] text-mute hover:text-white transition-colors"
                        >
                          Все окна
                        </motion.button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>

            <div className="flex items-center gap-2 shrink-0">
              {snap.client.stage === 'streaming' && (
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.96 }}
                  transition={SPRING_TACTILE}
                  onClick={onSendClipboard}
                  className="btn-secondary h-9 px-3.5 rounded-lg text-[13px] font-medium"
                >
                  Отправить буфер
                </motion.button>
              )}
              <motion.button
                type="button"
                whileTap={{ scale: 0.96 }}
                transition={SPRING_TACTILE}
                onClick={onDisconnectClient}
                className="btn-live h-9 px-4 rounded-lg text-[13px] font-semibold"
              >
                Отключиться
              </motion.button>
            </div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* 16:9 Computer Cards Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* CARD 1: THIS PC */}
        <ComputerCard
          index={0}
          title={snap.settings.device_name}
          subtitle={
            snap.echo_cancel.active && snap.echo_cancel.leak_apps && snap.echo_cancel.leak_apps.length > 0
              ? `⚠ ${snap.echo_cancel.leak_apps.join(', ')} просочился в стрим — выбери вывод «${snap.echo_cancel.real_device_name || 'Динамики'}»`
              : snap.room.active
              ? 'Комната открыта · Скинь ссылку другу'
              : snap.echo_cancel.enabled
              ? 'Discord не попадёт в стрим'
              : 'Готов принять друга'
          }
          avatarName={snap.settings.device_name}
          avatarAccent
          online
          live={snap.room.active}
          statusLabel={snap.room.active ? 'В эфире · Доступ открыт' : 'Этот ПК · Свободен'}
          hardwareLabel={selfHardware}
          previewUrl={selfPreview}
          previewVariant="self"
          privacyHidden={!snap.settings.share_preview}
          action={
            !snap.room.active ? (
              <button
                type="button"
                disabled={busy === 'room'}
                onClick={onCreateRoom}
                className="btn-primary h-10 px-4 rounded-xl text-[14px] font-semibold flex items-center gap-2"
              >
                <Share2 className="w-4 h-4" />
                {busy === 'room' ? 'Запуск...' : 'Поделиться'}
              </button>
            ) : (
              <>
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.96 }}
                  transition={SPRING_TACTILE}
                  onClick={handleCopyInviteClick}
                  className="btn-secondary h-10 px-3.5 rounded-xl text-[13.5px] font-medium flex items-center gap-1.5"
                >
                  <CopyMorphIcon copied={copiedInvite} />
                  <span>{copiedInvite ? 'Скопировано' : 'Ссылка'}</span>
                </motion.button>
                <motion.button
                  type="button"
                  whileTap={{ scale: 0.96 }}
                  transition={SPRING_TACTILE}
                  onClick={onCloseRoom}
                  title="Закрыть доступ"
                  className="btn-live h-10 px-3.5 rounded-xl text-[13.5px] font-semibold flex items-center gap-1.5"
                >
                  <Square className="w-3.5 h-3.5 fill-current" />
                  Стоп
                </motion.button>
              </>
            )
          }
          footerExtra={
            <div className="space-y-2.5">
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <span className="text-[12.5px] text-mute">Права по умолчанию</span>
                <div className="flex items-center gap-1.5">
                  {PRESETS.map((p) => {
                    const Icon = p.icon;
                    const active = currentPreset === p.id;
                    return (
                      <motion.button
                        key={p.id}
                        type="button"
                        whileTap={{ scale: 0.96 }}
                        transition={SPRING_TACTILE}
                        onClick={() => {
                          setSelectedPreset(p.id);
                          if (snap.room.active) onSetRoomPreset(p.id);
                        }}
                        className={`relative h-8 px-2.5 rounded-lg text-[12.5px] font-medium flex items-center gap-1.5 border transition-colors ${
                          active
                            ? 'border-transparent text-white'
                            : 'bg-white/[0.03] border-white/[0.07] text-mute hover:text-ink hover:bg-white/[0.07]'
                        }`}
                      >
                        {active && (
                          <motion.div
                            layoutId="coop-preset-pill"
                            transition={SPRING_SNAPPY}
                            className="absolute inset-0 rounded-lg bg-[#4C82FB]/18 border border-[#4C82FB]/45"
                          />
                        )}
                        <span className="relative z-10 inline-flex items-center gap-1.5">
                          <Icon className="w-3.5 h-3.5" />
                          {p.label}
                        </span>
                      </motion.button>
                    );
                  })}
                </div>
              </div>

              {allDisplays.length > 0 && (
                <div className="pt-2 border-t border-white/[0.06] space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[12.5px] text-mute flex items-center gap-1.5">
                      <Monitor className="w-3.5 h-3.5" />
                      Мониторы ({selectedIds.length}/{allDisplays.length})
                    </span>
                    {allDisplays.length > 1 ? (
                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => setMultiSelectMode((v) => !v)}
                          className={`text-[11.5px] px-2 py-0.5 rounded-md border transition-colors ${
                            multiSelectMode
                              ? 'bg-[#4C82FB]/20 border-[#4C82FB]/45 text-white'
                              : 'bg-white/[0.03] border-white/[0.08] text-mute hover:text-white'
                          }`}
                        >
                          {multiSelectMode ? 'Несколько окон' : '1 окно'}
                        </button>
                        <label className="inline-flex items-center gap-1.5 text-[11.5px] text-mute cursor-pointer">
                          <input
                            type="checkbox"
                            checked={snap.guest_can_switch_display}
                            onChange={(e) => void AppAPI.setGuestCanSwitchDisplay(e.target.checked)}
                            className="accent-[#4C82FB] rounded"
                          />
                          Гость переключает
                        </label>
                      </div>
                    ) : snap.runtime.sudovda_installed ? (
                      <button
                        type="button"
                        onClick={() => void AppAPI.setVirtualDisplayMode(true, false)}
                        className="text-[11.5px] text-[#8AB4FF] hover:text-white transition-colors"
                      >
                        + Виртуальный экран (SudoVDA)
                      </button>
                    ) : (
                      <span className="text-[11.5px] text-ash">1 экран</span>
                    )}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {allDisplays.map((d, idx) => {
                      const active = selectedIds.includes(d.id);
                      const resText = d.width && d.height ? `${d.width}×${d.height}` : d.resolution;
                      return (
                        <motion.button
                          key={d.id}
                          type="button"
                          whileTap={{ scale: 0.96 }}
                          transition={SPRING_TACTILE}
                          onClick={() => void handleHostDisplayClick(d.id)}
                          className={`h-7 px-2.5 rounded-lg text-[12px] font-medium border flex items-center gap-1.5 transition-colors ${
                            active
                              ? 'bg-[#4C82FB]/20 border-[#4C82FB]/50 text-white'
                              : 'bg-white/[0.03] border-white/[0.07] text-mute hover:text-ink hover:bg-white/[0.07]'
                          }`}
                        >
                          <span>{d.name || `Монитор ${idx + 1}`}</span>
                          <span className="text-[11px] opacity-70">{resText}</span>
                        </motion.button>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>
          }
        />

        {/* FRIENDS CARDS (16:9 with live screen previews) */}
        {sortedFriends.map((f, idx) => {
          const hw = [f.gpu, f.resolution].filter(Boolean).join(' · ') || (f.online ? 'Готов к подключению' : undefined);
          return (
            <ComputerCard
              key={f.id}
              index={1 + idx}
              title={f.name}
              subtitle={
                f.online
                  ? f.room_active
                    ? 'Друг · Комната открыта'
                    : 'Друг · Можно позвать или постучаться'
                  : 'Друг · Не в сети'
              }
              avatarName={f.name}
              online={f.online}
              statusLabel={
                f.online ? `В сети · ${Math.max(1, Math.round(f.rtt_ms))} мс` : 'Не в сети'
              }
              hardwareLabel={hw}
              previewUrl={friendPreviews[f.id]}
              previewVariant={idx % 2 === 0 ? 'friend' : 'alt'}
              privacyHidden={f.online && f.has_preview === false}
              offlineHint="Друг сейчас оффлайн"
              action={
                f.online ? (
                  <>
                    <button
                      type="button"
                      disabled={busy === `kn-${f.id}`}
                      onClick={() => onKnockFriend(f.id)}
                      className="btn-primary h-10 px-4 rounded-xl text-[14px] font-semibold flex items-center gap-1.5"
                    >
                      <BellRing className="w-4 h-4" />
                      Постучаться
                    </button>
                    <button
                      type="button"
                      disabled={busy === `inv-${f.id}`}
                      onClick={() => onInviteFriend(f.id)}
                      className="btn-secondary h-10 px-3.5 rounded-xl text-[13.5px] font-medium"
                    >
                      Позвать
                    </button>
                  </>
                ) : (
                  <button
                    type="button"
                    disabled
                    className="h-10 px-4 rounded-xl text-[14px] font-medium bg-white/[0.04] text-ash cursor-not-allowed"
                  >
                    Оффлайн
                  </button>
                )
              }
            />
          );
        })}

        {/* PERSONAL FLEET HOSTS */}
        {snap.my_hosts.map((h, hIdx) => (
          <ComputerCard
            key={h.device_id}
            index={1 + sortedFriends.length + hIdx}
            title={h.device_name}
            subtitle="Твой личный компьютер"
            avatarName={h.device_name}
            online={h.online}
            statusLabel={h.online ? (h.host_ready ? 'Личный ПК · Готов' : 'Личный ПК · В сети') : 'Не в сети'}
            hardwareLabel={h.gpu || 'Личный ПК'}
            previewVariant="alt"
            action={
              <button
                type="button"
                disabled={!h.online || !h.host_ready || busy === h.device_id}
                onClick={() => onConnectPersonalHost(h.device_id)}
                className="btn-primary h-10 px-4 rounded-xl text-[14px] font-semibold"
              >
                Подключиться
              </button>
            }
          />
        ))}
      </div>
    </div>
  );
}

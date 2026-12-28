import { AnimatePresence, motion } from 'motion/react';
import { Gamepad2, Keyboard, Monitor, Mouse, MousePointer2, Settings, ShieldCheck, Users, X } from 'lucide-react';
import type { AppSnapshot, FriendLiveStatus, GuestPermissions } from '../../types';
import { SlidingNumber, SPRING_MODAL, SPRING_SNAPPY, SPRING_TACTILE } from '../fx';
import { Avatar } from '../ui/Avatar';

export type NavTab = 'computers' | 'friends' | 'doctor' | 'settings';

interface SidebarProps {
  tab: NavTab;
  onSelect: (t: NavTab) => void;
  snap: AppSnapshot;
  friends: FriendLiveStatus[];
  onInviteFriend: (id: string) => void;
  onUpdateGuestPerms: (sessionId: number, perms: GuestPermissions) => void;
  onKickGuest: (sessionId: number) => void;
}

/**
 * 248px Discord + Parsec desktop sidebar:
 * - Clean primary navigation (14px)
 * - Live online friends with circular avatars & hover "Позвать"
 * - Parsec-style live guests block at bottom with 3 visual icon buttons (Gamepad / KB / Mouse)
 * - Clean user profile footer (no raw IPs or ports)
 */
export function Sidebar({
  tab,
  onSelect,
  snap,
  friends,
  onInviteFriend,
  onUpdateGuestPerms,
  onKickGuest,
}: SidebarProps) {
  const onlineFriends = friends.filter((f) => f.online);
  const sortedFriends = [...friends].sort((a, b) => Number(b.online) - Number(a.online));
  const guests = snap.room.guests || [];

  const navItems: { id: NavTab; label: string; icon: typeof Monitor; badge?: number }[] = [
    { id: 'computers', label: 'Компьютеры', icon: Monitor },
    { id: 'friends', label: 'Друзья', icon: Users, badge: onlineFriends.length || undefined },
    { id: 'doctor', label: 'Диагностика', icon: ShieldCheck },
    { id: 'settings', label: 'Настройки', icon: Settings },
  ];

  const selfStatus = snap.room.active
    ? 'В эфире'
    : snap.client.active
    ? 'В стриме'
    : snap.local_server.running || snap.server.connected
    ? 'В сети · готов'
    : 'Не в сети';

  const selfOnline = snap.local_server.running || snap.server.connected;

  return (
    <aside className="w-[248px] shrink-0 flex flex-col border-r border-white/[0.06] bg-[#0E1014] select-none">
      {/* Primary Navigation */}
      <nav className="p-3 space-y-1">
        {navItems.map((item) => {
          const Icon = item.icon;
          const active = tab === item.id;
          return (
            <motion.button
              key={item.id}
              type="button"
              whileTap={{ scale: 0.98 }}
              transition={SPRING_TACTILE}
              onClick={() => onSelect(item.id)}
              className={`relative w-full h-10 px-3 rounded-lg flex items-center justify-between text-[14px] font-medium transition-colors ${
                active
                  ? 'text-ink'
                  : 'text-mute hover:text-ink hover:bg-white/[0.05]'
              }`}
            >
              {active && (
                <motion.div
                  layoutId="sidebar-active-pill"
                  transition={SPRING_SNAPPY}
                  className="absolute inset-0 rounded-lg bg-white/[0.09] border border-white/[0.06]"
                />
              )}
              {active && (
                <motion.span
                  layoutId="sidebar-active-rail"
                  transition={SPRING_SNAPPY}
                  className="absolute left-0 top-2 bottom-2 w-[3px] rounded-r-full bg-[#4C82FB]"
                />
              )}
              <span className="relative z-10 flex items-center gap-3">
                <motion.span
                  animate={active ? { y: -0.5, scale: 1.06 } : { y: 0, scale: 1 }}
                  transition={SPRING_TACTILE}
                  className="inline-flex"
                >
                  <Icon className="w-[18px] h-[18px]" />
                </motion.span>
                <span>{item.label}</span>
              </span>
              {item.badge !== undefined && (
                <span className="relative z-10 text-[12px] font-semibold px-2 py-0.5 rounded-full bg-[#3BA55D]/15 text-[#46C46E]">
                  <SlidingNumber value={item.badge} />
                </span>
              )}
            </motion.button>
          );
        })}
      </nav>

      {/* Friends in Sidebar */}
      <div className="px-3 pt-3 flex-1 overflow-y-auto min-h-0">
        <div className="px-2 pb-2 flex items-center justify-between">
          <span className="text-[12px] font-semibold uppercase tracking-wider text-ash">
            Друзья в сети
          </span>
          <span className="text-[12px] text-ash">{onlineFriends.length}</span>
        </div>

        {sortedFriends.length === 0 ? (
          <button
            type="button"
            onClick={() => onSelect('friends')}
            className="w-full px-3 py-3 rounded-xl border border-dashed border-white/[0.08] text-left text-[13px] text-ash hover:text-body hover:border-white/[0.15] transition-colors"
          >
            + Добавить друга
          </button>
        ) : (
          <div className="space-y-1">
            {sortedFriends.slice(0, 8).map((f) => (
              <motion.div
                layout
                key={f.id}
                transition={SPRING_SNAPPY}
                className={`group px-2 py-2 rounded-lg flex items-center justify-between gap-2 transition-colors ${
                  f.online ? 'hover:bg-white/[0.05]' : 'opacity-50'
                }`}
              >
                <div className="flex items-center gap-2.5 min-w-0">
                  <Avatar name={f.name} size={36} online={f.online} muted={!f.online} ringColor="#0E1014" />
                  <div className="min-w-0">
                    <div className="text-[14px] font-medium text-[#EAECEF] truncate leading-tight">
                      {f.name}
                    </div>
                    <div className="text-[12px] text-[#7F8799] truncate">
                      {f.online ? `В сети · ${Math.max(1, Math.round(f.rtt_ms))} мс` : 'Не в сети'}
                    </div>
                  </div>
                </div>
                {f.online && (
                  <button
                    type="button"
                    onClick={() => onInviteFriend(f.id)}
                    className="translate-x-1.5 opacity-0 group-hover:translate-x-0 group-hover:opacity-100 px-2 py-1 rounded-md bg-white/[0.09] hover:bg-[#4C82FB] text-[12px] font-medium text-white transition-all duration-150 ease-out"
                  >
                    Позвать
                  </button>
                )}
              </motion.div>
            ))}
          </div>
        )}
      </div>

      {/* PARSEC-STYLE LIVE GUESTS PANEL AT BOTTOM OF SIDEBAR */}
      <AnimatePresence initial={false}>
        {guests.length > 0 && (
          <motion.div
            key="guests-panel"
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: 'auto' }}
            exit={{ opacity: 0, height: 0 }}
            transition={SPRING_MODAL}
            className="mx-3 mb-3 space-y-2 max-h-56 overflow-y-auto overflow-x-hidden"
          >
            <AnimatePresence initial={false}>
              {guests.map((g) => {
                const perms: GuestPermissions = g.perms || {
                  gamepad: g.preset !== 'view_only',
                  keyboard: g.preset === 'full_control',
                  mouse: false,
                  virtual_cursor: true,
                  virtual_cursor_click: g.preset === 'full_control',
                };
                const toggle = (k: keyof GuestPermissions) => {
                  const next: GuestPermissions = { ...perms, [k]: !perms[k] };
                  // Mutual exclusion: direct FPS mouse capture disables dual virtual cursor and vice versa.
                  if (k === 'mouse' && next.mouse) {
                    next.virtual_cursor = false;
                    next.virtual_cursor_click = false;
                  }
                  if (k === 'virtual_cursor_click') {
                    if (next.virtual_cursor_click) {
                      next.virtual_cursor = true;
                      next.mouse = false;
                    }
                  }
                  if (k === 'virtual_cursor') {
                    if (next.virtual_cursor) {
                      next.mouse = false;
                    } else {
                      next.virtual_cursor_click = false;
                    }
                  }
                  onUpdateGuestPerms(g.session_id, next);
                };
                const cursorHex = g.cursor_color || '#4C82FB';
                const dualCursorActive = perms.virtual_cursor && perms.virtual_cursor_click && !perms.mouse;
                return (
                  <motion.div
                    layout
                    key={g.session_id}
                    initial={{ opacity: 0, y: 12, scale: 0.95 }}
                    animate={{ opacity: 1, y: 0, scale: 1 }}
                    exit={{ opacity: 0, y: 8, scale: 0.95 }}
                    transition={SPRING_MODAL}
                    className="p-3 rounded-xl border border-white/[0.08] bg-[#161922]"
                  >
                    <div className="flex items-center justify-between gap-2 mb-2">
                      <div className="flex items-center gap-2 min-w-0">
                        <span className="w-2 h-2 rounded-full bg-[#E5484D] shrink-0 wl-pulse-ring" />
                        <span className="text-[12px] font-semibold text-[#D5DAE5] truncate">
                          Гость на твоём ПК
                        </span>
                      </div>
                      <motion.button
                        type="button"
                        whileTap={{ scale: 0.85 }}
                        transition={SPRING_TACTILE}
                        onClick={() => onKickGuest(g.session_id)}
                        title="Отключить гостя (или Ctrl+Alt+Z ×2)"
                        className="text-mute hover:text-[#E5484D] transition-colors"
                      >
                        <X className="w-4 h-4" />
                      </motion.button>
                    </div>

                    <div className="flex items-center gap-2.5">
                      <Avatar name={g.client_name} size={32} ringColor="#161922" />
                      <div className="min-w-0">
                        <div className="text-[13.5px] font-semibold text-white truncate">
                          {g.client_name}
                        </div>
                        <div
                          className={`text-[12px] ${
                            g.route_mode === 'p2p_direct' && g.via_radmin && g.rtt_ms > 60
                              ? 'text-[#F5C563]'
                              : 'text-[#46C46E]'
                          }`}
                        >
                          {g.route_mode === 'p2p_direct'
                            ? g.via_radmin
                              ? 'Radmin'
                              : 'Direct UDP'
                            : 'Relay'}
                          {g.rtt_ms > 0 ? ` · ${Math.round(g.rtt_ms)} мс` : ''}
                        </div>
                      </div>
                    </div>

                    <div className="mt-2.5 pt-2.5 border-t border-white/[0.06] flex items-center justify-between gap-2">
                      <span className="text-[12px] text-mute">Доступ</span>
                      <div className="flex items-center gap-1.5">
                        <motion.button
                          type="button"
                          whileHover={{ scale: 1.09 }}
                          whileTap={{ scale: 0.86 }}
                          transition={SPRING_TACTILE}
                          onClick={() => toggle('virtual_cursor_click')}
                          title={`2-й рабочий курсор (клики, скролл и перетаскивание — твой курсор свободен): ${dualCursorActive ? 'вкл' : perms.virtual_cursor ? 'только указка' : 'выкл'}`}
                          style={
                            dualCursorActive
                              ? { borderColor: cursorHex, color: cursorHex, backgroundColor: `${cursorHex}26` }
                              : perms.virtual_cursor
                              ? { borderColor: `${cursorHex}66`, color: `${cursorHex}AA`, backgroundColor: 'transparent' }
                              : undefined
                          }
                          className={`perm-icon-btn ${perms.virtual_cursor ? '' : 'off'}`}
                        >
                          <MousePointer2 className="w-4 h-4" />
                        </motion.button>
                        <motion.button
                          type="button"
                          whileHover={{ scale: 1.09 }}
                          whileTap={{ scale: 0.86 }}
                          transition={SPRING_TACTILE}
                          disabled={!g.can_edit_perms}
                          onClick={() => toggle('gamepad')}
                          title={`Геймпад: ${perms.gamepad ? 'разрешён' : 'выключен'}`}
                          className={`perm-icon-btn ${perms.gamepad ? 'on' : 'off'}`}
                        >
                          <Gamepad2 className="w-4 h-4" />
                        </motion.button>
                        <motion.button
                          type="button"
                          whileHover={{ scale: 1.09 }}
                          whileTap={{ scale: 0.86 }}
                          transition={SPRING_TACTILE}
                          disabled={!g.can_edit_perms}
                          onClick={() => toggle('keyboard')}
                          title={`Клавиатура: ${perms.keyboard ? 'разрешена' : 'выключена'}`}
                          className={`perm-icon-btn ${perms.keyboard ? 'on' : 'off'}`}
                        >
                          <Keyboard className="w-4 h-4" />
                        </motion.button>
                        <motion.button
                          type="button"
                          whileHover={{ scale: 1.09 }}
                          whileTap={{ scale: 0.86 }}
                          transition={SPRING_TACTILE}
                          disabled={!g.can_edit_perms}
                          onClick={() => toggle('mouse')}
                          title={`Прямой захват мыши (для 3D-игр / FPS, двигает твой курсор): ${perms.mouse ? 'вкл' : 'выкл'}`}
                          className={`perm-icon-btn ${perms.mouse ? 'on' : 'off'}`}
                        >
                          <Mouse className="w-4 h-4" />
                        </motion.button>
                      </div>
                    </div>
                  </motion.div>
                );
              })}
            </AnimatePresence>
          </motion.div>
        )}
      </AnimatePresence>

      {/* User Profile Footer (clean — no raw IP/ports!) */}
      <div className="p-3 border-t border-white/[0.06] bg-[#0B0D11] flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 min-w-0">
          <Avatar
            name={snap.settings.device_name}
            size={36}
            online={selfOnline}
            accent
            ringColor="#0B0D11"
          />
          <div className="min-w-0">
            <div className="text-[14px] font-semibold text-ink truncate leading-tight">
              {snap.settings.device_name}
            </div>
            <div className={`text-[12px] truncate ${selfOnline ? 'text-[#46C46E]' : 'text-ash'}`}>
              {selfStatus}
            </div>
          </div>
        </div>
        <button
          type="button"
          onClick={() => onSelect('settings')}
          title="Настройки"
          className="group w-8 h-8 rounded-lg flex items-center justify-center text-mute hover:text-white hover:bg-white/[0.07] transition-colors shrink-0"
        >
          <Settings className="w-4 h-4 transition-transform duration-200 group-hover:rotate-45" />
        </button>
      </div>
    </aside>
  );
}

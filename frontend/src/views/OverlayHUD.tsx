import { useEffect, useState } from 'react';
import { Gamepad2, Keyboard, Monitor, Mouse, MousePointer2, Send, X } from 'lucide-react';
import { AppAPI, onEvent } from '../api';
import type { AppSnapshot, ChatMessage, GuestPermissions } from '../types';

/**
 * Lightweight transparent click-through HUD rendered at /#/overlay.
 */
export default function OverlayHUD() {
  const [snap, setSnap] = useState<AppSnapshot | null>(null);
  const [interactive, setInteractive] = useState(false);
  const [recentChat, setRecentChat] = useState<ChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');

  useEffect(() => {
    document.documentElement.style.background = 'transparent';
    document.body.style.background = 'transparent';
    const root = document.getElementById('root');
    if (root) root.style.background = 'transparent';

    AppAPI.getSnapshot().then(setSnap).catch(() => {});

    const offs = [
      onEvent<AppSnapshot>('app:snapshot', (s) => s && setSnap(s)),
      onEvent<boolean>('app:overlay_interactive', (val) => setInteractive(Boolean(val))),
      onEvent<ChatMessage>('app:chat', (msg) => {
        if (!msg) return;
        setRecentChat((prev) => [...prev.slice(-3), msg]);
        window.setTimeout(() => {
          setRecentChat((prev) => prev.filter((m) => m.id !== msg.id));
        }, 5000);
      }),
    ];

    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && interactive) {
        void AppAPI.setOverlayInteractive(false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      offs.forEach((off) => off());
      window.removeEventListener('keydown', onKey);
    };
  }, [interactive]);

  const sendMsg = async () => {
    const t = chatInput.trim();
    if (!t) return;
    setChatInput('');
    await AppAPI.sendChatMessage(t).catch(() => {});
  };

  const togglePerm = (sid: number, perms: GuestPermissions, key: keyof GuestPermissions) => {
    const next: GuestPermissions = { ...perms, [key]: !perms[key] };
    if (key === 'mouse' && next.mouse) {
      next.virtual_cursor = false;
      next.virtual_cursor_click = false;
    }
    if (key === 'virtual_cursor_click' && next.virtual_cursor_click) {
      next.virtual_cursor = true;
      next.mouse = false;
    }
    if (key === 'virtual_cursor') {
      if (next.virtual_cursor) {
        next.mouse = false;
      } else {
        next.virtual_cursor_click = false;
      }
    }
    void AppAPI.updateGuestPermissions(sid, next);
  };

  const ping = snap?.client.active ? Math.round(snap.client.rtt_ms) : snap?.server.ping_ms || 0;
  const guests = snap?.room.guests || [];
  const remoteDisplays = snap?.remote_displays || [];
  const remoteActiveIds = snap?.remote_active_display_ids || [];

  return (
    <div className="p-2 text-ink select-none font-sans">
      <div className="inline-flex items-center gap-2.5 rounded-full bg-[#0E1014]/88 border border-white/15 px-3 py-1.5 text-[12px] font-mono shadow-xl">
        <span className="w-2 h-2 rounded-full bg-[#3BA55D]" />
        <span className="font-semibold text-white">WarpLink</span>
        <span className="text-[#46C46E]">{ping}ms</span>
        {guests.length > 0 && <span className="text-[#E5484D]">{guests.length} гост.</span>}
        <span className="text-ash">{interactive ? 'Esc — скрыть' : 'Ctrl+Shift+O'}</span>
      </div>

      {recentChat.length > 0 && (
        <div className="mt-2 space-y-1 max-w-[320px]">
          {recentChat.map((m) => (
            <div
              key={m.id}
              className="rounded-lg bg-[#0E1014]/88 border border-white/10 px-2.5 py-1.5 text-[12px]"
            >
              <span className="font-semibold text-[#8AB4FF] mr-1.5">{m.sender_name}:</span>
              <span className="text-body">{m.text}</span>
            </div>
          ))}
        </div>
      )}

      {interactive && (
        <div className="mt-2 rounded-xl bg-[#181B22]/95 border border-white/15 p-3 space-y-3 shadow-2xl max-w-[330px]">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold text-white">Управление</span>
            <button
              type="button"
              onClick={() => void AppAPI.setOverlayInteractive(false)}
              className="p-1 rounded hover:bg-white/10 text-mute hover:text-white"
            >
              <X className="w-4 h-4" />
            </button>
          </div>

          {guests.length === 0 ? (
            <div className="text-[12px] text-ash">Гостей сейчас нет.</div>
          ) : (
            <div className="space-y-1.5">
              {guests.map((g) => (
                <div key={g.session_id} className="flex items-center justify-between gap-2 bg-[#0E1014] rounded-lg px-2.5 py-1.5 border border-white/[0.08]">
                  <span className="text-[12.5px] font-medium text-white truncate">{g.client_name}</span>
                  <div className="flex items-center gap-1">
                    {(['virtual_cursor_click', 'gamepad', 'keyboard', 'mouse'] as const).map((k) => {
                      const Icon =
                        k === 'virtual_cursor_click'
                          ? MousePointer2
                          : k === 'gamepad'
                          ? Gamepad2
                          : k === 'keyboard'
                          ? Keyboard
                          : Mouse;
                      const on =
                        k === 'virtual_cursor_click'
                          ? Boolean(g.perms.virtual_cursor && g.perms.virtual_cursor_click && !g.perms.mouse)
                          : Boolean(g.perms[k]);
                      return (
                        <button
                          key={k}
                          type="button"
                          onClick={() => togglePerm(g.session_id, g.perms, k)}
                          title={
                            k === 'virtual_cursor_click'
                              ? '2-й рабочий курсор (клики + скролл)'
                              : k === 'gamepad'
                              ? 'Геймпад'
                              : k === 'keyboard'
                              ? 'Клавиатура'
                              : 'Прямой захват мыши (3D-игры)'
                          }
                          style={
                            k === 'virtual_cursor_click' && on
                              ? { borderColor: g.cursor_color || '#4C82FB', color: g.cursor_color || '#4C82FB', backgroundColor: `${g.cursor_color || '#4C82FB'}22` }
                              : undefined
                          }
                          className={`perm-icon-btn !w-7 !h-7 ${on && k !== 'virtual_cursor_click' ? 'on' : on ? '' : 'off'}`}
                        >
                          <Icon className="w-3.5 h-3.5" />
                        </button>
                      );
                    })}
                    <button
                      type="button"
                      onClick={() => void AppAPI.kickGuest(g.session_id)}
                      className="p-1 rounded text-[#E5484D] hover:bg-[#E5484D]/20"
                    >
                      <X className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}

          {snap?.client.active && remoteDisplays.length > 1 && snap.remote_guest_can_switch && (
            <div className="pt-2 border-t border-white/[0.08] space-y-1.5">
              <div className="text-[11.5px] text-mute flex items-center gap-1.5">
                <Monitor className="w-3.5 h-3.5" />
                Мониторы хоста
              </div>
              <div className="flex flex-wrap gap-1">
                {remoteDisplays.map((d, idx) => {
                  const active = remoteActiveIds.includes(d.id);
                  return (
                    <button
                      key={d.id}
                      type="button"
                      onClick={() => void AppAPI.requestHostDisplaySwitch(d.id)}
                      className={`h-6 px-2 rounded-md text-[11px] font-medium border ${
                        active
                          ? 'bg-[#4C82FB]/25 border-[#4C82FB]/60 text-white'
                          : 'bg-[#0E1014] border-white/10 text-mute hover:text-white'
                      }`}
                    >
                      Монитор {idx + 1}
                    </button>
                  );
                })}
                <button
                  type="button"
                  onClick={() => void AppAPI.requestHostMultiDisplay(remoteDisplays.map((d) => d.id))}
                  className="h-6 px-2 rounded-md text-[11px] font-medium border bg-[#0E1014] border-white/10 text-mute hover:text-white"
                >
                  Все окна
                </button>
              </div>
            </div>
          )}

          <div className="flex gap-1.5">
            <input
              value={chatInput}
              onChange={(e) => setChatInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void sendMsg();
              }}
              placeholder="Быстрый чат..."
              className="flex-1 input-field rounded-lg px-2.5 py-1.5 text-[12.5px]"
            />
            <button
              type="button"
              onClick={() => void sendMsg()}
              className="btn-primary px-2.5 rounded-lg"
            >
              <Send className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

import { useEffect, useState } from 'react';
import { Gamepad2, Keyboard, MousePointer2, Send, X } from 'lucide-react';
import { AppAPI, onEvent } from '../api';
import type { AppSnapshot, ChatMessage, GuestPermissions } from '../types';

/**
 * Ultra-lightweight transparent click-through HUD rendered at /#/overlay.
 * Zero WebGL shaders, zero heavy backdrop blur while passive.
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
    void AppAPI.updateGuestPermissions(sid, { ...perms, [key]: !perms[key] });
  };

  const ping = snap?.client.active ? Math.round(snap.client.rtt_ms) : snap?.server.ping_ms || 0;
  const guests = snap?.room.guests || [];

  return (
    <div className="p-2 text-ink select-none font-sans">
      {/* Compact always-visible pill */}
      <div className="inline-flex items-center gap-2.5 rounded-full bg-[#07080a]/85 border border-white/15 px-3 py-1.5 text-[11px] font-mono shadow-glass">
        <span className="w-2 h-2 rounded-full bg-emerald" />
        <span className="font-semibold text-ink">WarpLink</span>
        <span className="text-emerald">{ping}ms</span>
        {guests.length > 0 && <span className="text-crimson">{guests.length} гост.</span>}
        <span className="text-ash">{interactive ? 'Esc — скрыть' : 'Ctrl+Shift+O'}</span>
      </div>

      {/* Chat toasts */}
      {recentChat.length > 0 && (
        <div className="mt-2 space-y-1 max-w-[320px]">
          {recentChat.map((m) => (
            <div
              key={m.id}
              className="rounded-lg bg-[#07080a]/85 border border-white/10 px-2.5 py-1.5 text-[11px]"
            >
              <span className="font-semibold text-emerald mr-1.5">{m.sender_name}:</span>
              <span className="text-body">{m.text}</span>
            </div>
          ))}
        </div>
      )}

      {/* Interactive control drawer */}
      {interactive && (
        <div className="mt-2 rounded-xl bg-[#0d0e11]/95 border border-white/15 p-3 space-y-3 shadow-glass max-w-[330px]">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-ink">Панель управления</span>
            <button
              type="button"
              onClick={() => void AppAPI.setOverlayInteractive(false)}
              className="p-1 rounded hover:bg-white/10 text-mute hover:text-ink"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>

          {guests.length === 0 ? (
            <div className="text-[11px] text-ash">Гостей сейчас нет.</div>
          ) : (
            <div className="space-y-1.5">
              {guests.map((g) => (
                <div key={g.session_id} className="flex items-center justify-between gap-2 bg-void/70 rounded-lg px-2 py-1.5 border border-hairline">
                  <span className="text-[11px] font-medium truncate">{g.client_name}</span>
                  <div className="flex items-center gap-1">
                    {(['gamepad', 'keyboard', 'mouse'] as const).map((k) => {
                      const Icon = k === 'gamepad' ? Gamepad2 : k === 'keyboard' ? Keyboard : MousePointer2;
                      const on = g.perms[k];
                      return (
                        <button
                          key={k}
                          type="button"
                          onClick={() => togglePerm(g.session_id, g.perms, k)}
                          className={`p-1 rounded border ${
                            on ? 'bg-emerald/20 border-emerald/45 text-emerald' : 'bg-card border-hairline text-ash'
                          }`}
                        >
                          <Icon className="w-3 h-3" />
                        </button>
                      );
                    })}
                    <button
                      type="button"
                      onClick={() => void AppAPI.kickGuest(g.session_id)}
                      className="p-1 rounded text-crimson hover:bg-crimson/20"
                    >
                      <X className="w-3 h-3" />
                    </button>
                  </div>
                </div>
              ))}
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
              className="flex-1 input-field rounded-lg px-2.5 py-1.5 text-[11px]"
            />
            <button
              type="button"
              onClick={() => void sendMsg()}
              className="px-2.5 rounded-lg bg-emerald text-[#04140d] hover:bg-[#52dba0]"
            >
              <Send className="w-3 h-3" />
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

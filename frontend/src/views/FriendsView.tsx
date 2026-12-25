import { useState } from 'react';
import { BellRing, Plus, Send, ShieldCheck, Trash2, UserPlus, Users } from 'lucide-react';
import type { Friend, FriendLiveStatus, PermissionPreset } from '../types';
import { GlareCard, MagneticButton, SlidingNumber } from '../components/fx';
import { CustomSelect, SectionTitle, ToggleSwitch } from '../components/ui';

interface FriendsViewProps {
  friends: FriendLiveStatus[];
  busy: string | null;
  onSaveFriend: (f: Partial<Friend>) => Promise<void>;
  onDeleteFriend: (id: string) => void;
  onInvite: (id: string) => void;
  onKnock: (id: string) => void;
}

export function FriendsView({
  friends,
  busy,
  onSaveFriend,
  onDeleteFriend,
  onInvite,
  onKnock,
}: FriendsViewProps) {
  const [name, setName] = useState('');
  const [ip, setIp] = useState('');
  const [trusted, setTrusted] = useState(true);
  const [preset, setPreset] = useState<PermissionPreset>('coop_gamepad');

  const handleAdd = async () => {
    if (!name.trim() || !ip.trim()) return;
    await onSaveFriend({ name: name.trim(), radmin_ip: ip.trim(), trusted, default_preset: preset });
    setName('');
    setIp('');
  };

  return (
    <div className="space-y-5">
      <SectionTitle
        eyebrow="Squad Roster"
        title="Друзья"
        desc="Автоматический онлайн-пинг по Radmin IP (:8080), инвайты и «Постучаться» в 1 клик без копирования кодов."
      />

      <GlareCard tilt={false} glareColor="rgba(62, 207, 142, 0.08)" className="p-5 space-y-3.5">
        <div className="text-sm font-semibold text-ink flex items-center gap-2">
          <UserPlus className="w-4 h-4 text-emerald" />
          Добавить друга
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Ник (например, MEGATRON3000)"
            className="input-field rounded-lg px-3 py-2 text-xs"
          />
          <input
            value={ip}
            onChange={(e) => setIp(e.target.value)}
            placeholder="Radmin IP (26.39.96.24)"
            className="input-field rounded-lg px-3 py-2 text-xs font-mono"
          />
          <CustomSelect
            value={preset}
            onChange={(v) => setPreset(v)}
            options={[
              { value: 'view_only', label: 'Просмотр' },
              { value: 'coop_gamepad', label: 'Кооп (геймпад)' },
              { value: 'full_control', label: 'Полный контроль' },
            ]}
          />
        </div>
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="flex items-center gap-2.5 text-xs text-body">
            <ToggleSwitch checked={trusted} onChange={setTrusted} />
            <span>Пускать без запроса Approve/Deny (доверенный)</span>
          </div>
          <MagneticButton
            variant="emerald"
            disabled={!name.trim() || !ip.trim() || busy === 'friend-add'}
            onClick={() => void handleAdd()}
            className="px-4 py-2 text-xs"
          >
            <Plus className="w-3.5 h-3.5" />
            Сохранить
          </MagneticButton>
        </div>
      </GlareCard>

      {friends.length === 0 ? (
        <div className="hud-card rounded-xl p-10 text-center">
          <Users className="w-8 h-8 text-ash mx-auto mb-2.5" />
          <div className="text-sm font-medium text-body">Список друзей пока пуст</div>
          <p className="text-xs text-ash mt-1">Добавь ник и Radmin IP друга выше — увидишь его онлайн-статус и пинг.</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
          {friends.map((f) => (
            <GlareCard key={f.id} className="p-4 flex flex-col justify-between gap-3.5">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="relative flex w-2.5 h-2.5 shrink-0">
                      {f.online && <span className="animate-pulse-ring absolute inset-0 rounded-full bg-emerald" />}
                      <span className={`relative w-2.5 h-2.5 rounded-full ${f.online ? 'bg-emerald' : 'bg-ash'}`} />
                    </span>
                    <span className="text-sm font-semibold text-ink truncate">{f.name}</span>
                    {f.trusted && (
                      <span title="Доверенный друг — авто-одобрение" className="text-emerald">
                        <ShieldCheck className="w-3.5 h-3.5" />
                      </span>
                    )}
                  </div>
                  <div className="text-[11px] font-mono text-mute mt-1 flex items-center gap-2">
                    <span>{f.radmin_ip}</span>
                    {f.online && f.rtt_ms >= 0 && (
                      <SlidingNumber value={Math.round(f.rtt_ms)} suffix="ms" className="text-emerald" />
                    )}
                    {f.version && <span className="text-ash">{f.version}</span>}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => onDeleteFriend(f.id)}
                  className="p-1.5 rounded-lg text-ash hover:text-crimson hover:bg-crimson/15 transition-colors"
                  title="Удалить"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>

              <div className="flex items-center justify-between gap-2 text-[11px] text-mute pt-2 border-t border-hairline">
                <div className="flex items-center gap-2">
                  <ToggleSwitch
                    checked={f.trusted}
                    onChange={(next) => void onSaveFriend({ ...f, trusted: next })}
                  />
                  <span>Доверенный</span>
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={!f.online || busy === `inv-${f.id}`}
                    onClick={() => onInvite(f.id)}
                    className="px-2.5 py-1.5 rounded-lg text-[11px] font-medium bg-emerald/15 border border-emerald/40 text-emerald hover:bg-emerald/25 disabled:opacity-40 flex items-center gap-1 transition-colors"
                  >
                    <Send className="w-3 h-3" />
                    Позвать
                  </button>
                  <button
                    type="button"
                    disabled={!f.online || busy === `kn-${f.id}`}
                    onClick={() => onKnock(f.id)}
                    className="px-2.5 py-1.5 rounded-lg text-[11px] font-medium bg-indigo/15 border border-indigo/40 text-[#c7d2fe] hover:bg-indigo/25 disabled:opacity-40 flex items-center gap-1 transition-colors"
                  >
                    <BellRing className="w-3 h-3" />
                    Постучаться
                  </button>
                </div>
              </div>
            </GlareCard>
          ))}
        </div>
      )}
    </div>
  );
}

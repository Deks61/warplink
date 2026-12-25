import { useState } from 'react';
import { BellRing, Plus, Send, Trash2, Users } from 'lucide-react';
import type { Friend, FriendLiveStatus, PermissionPreset } from '../types';
import { Avatar, CustomSelect, SectionTitle, ToggleSwitch } from '../components/ui';

interface FriendsViewProps {
  friends: FriendLiveStatus[];
  busy: string | null;
  onSaveFriend: (f: Partial<Friend>) => Promise<void>;
  onDeleteFriend: (id: string) => void;
  onInvite: (id: string) => void;
  onKnock: (id: string) => void;
}

const PRESET_LABELS: Record<PermissionPreset, string> = {
  view_only: 'Просмотр',
  coop_gamepad: 'Кооп (геймпад)',
  full_control: 'Полный доступ',
};

export function FriendsView({
  friends,
  busy,
  onSaveFriend,
  onDeleteFriend,
  onInvite,
  onKnock,
}: FriendsViewProps) {
  const [showAdd, setShowAdd] = useState(friends.length === 0);
  const [name, setName] = useState('');
  const [ip, setIp] = useState('');
  const [trusted, setTrusted] = useState(true);
  const [preset, setPreset] = useState<PermissionPreset>('coop_gamepad');

  const handleAdd = async () => {
    if (!name.trim() || !ip.trim()) return;
    await onSaveFriend({ name: name.trim(), radmin_ip: ip.trim(), trusted, default_preset: preset });
    setName('');
    setIp('');
    setShowAdd(false);
  };

  return (
    <div className="max-w-[820px] mx-auto space-y-6">
      <SectionTitle
        title="Друзья"
        desc="Доверенные друзья могут подключаться к тебе без окна подтверждения"
        right={
          <button
            type="button"
            onClick={() => setShowAdd((v) => !v)}
            className="btn-primary h-10 px-4 rounded-xl text-[14px] font-semibold flex items-center gap-1.5"
          >
            <Plus className="w-4 h-4" />
            Добавить друга
          </button>
        }
      />

      {showAdd && (
        <div className="panel-card rounded-2xl p-5 space-y-4">
          <div className="text-[15px] font-semibold text-white">Новый друг</div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Имя (например, MEGATRON3000)"
              className="input-field h-10 rounded-xl px-3.5 text-[14px]"
            />
            <input
              value={ip}
              onChange={(e) => setIp(e.target.value)}
              placeholder="Radmin IP (26.39.96.24)"
              className="input-field h-10 rounded-xl px-3.5 text-[14px] font-mono"
            />
            <CustomSelect
              value={preset}
              onChange={(v) => setPreset(v)}
              options={[
                { value: 'view_only', label: 'Просмотр' },
                { value: 'coop_gamepad', label: 'Кооп (геймпад)' },
                { value: 'full_control', label: 'Полный доступ' },
              ]}
            />
          </div>
          <div className="flex items-center justify-between gap-3 flex-wrap pt-1">
            <label className="flex items-center gap-2.5 text-[13.5px] text-body cursor-pointer">
              <ToggleSwitch checked={trusted} onChange={setTrusted} />
              <span>Доверенный друг (пускать без запроса)</span>
            </label>
            <div className="flex gap-2">
              <button
                type="button"
                onClick={() => setShowAdd(false)}
                className="btn-secondary h-9 px-3.5 rounded-lg text-[13px]"
              >
                Отмена
              </button>
              <button
                type="button"
                disabled={!name.trim() || !ip.trim() || busy === 'friend-add'}
                onClick={() => void handleAdd()}
                className="btn-primary h-9 px-4 rounded-lg text-[13px] font-semibold"
              >
                Сохранить
              </button>
            </div>
          </div>
        </div>
      )}

      {friends.length === 0 ? (
        <div className="panel-card rounded-2xl p-12 text-center space-y-2">
          <Users className="w-9 h-9 text-ash mx-auto" />
          <div className="text-[16px] font-medium text-ink">Пока никого нет</div>
          <p className="text-[14px] text-mute">Добавь друзей — они появятся на главном экране и в сайдбаре.</p>
        </div>
      ) : (
        <div className="panel-card rounded-2xl divide-y divide-white/[0.06] overflow-hidden">
          {friends.map((f) => (
            <div
              key={f.id}
              className="p-4 flex items-center justify-between gap-4 hover:bg-white/[0.025] transition-colors flex-wrap"
            >
              <div className="flex items-center gap-3.5 min-w-0">
                <Avatar name={f.name} size={44} online={f.online} muted={!f.online} ringColor="#181B22" />
                <div className="min-w-0">
                  <div className="text-[15px] font-semibold text-white flex items-center gap-2 flex-wrap">
                    <span className="truncate">{f.name}</span>
                    {f.trusted && (
                      <span className="text-[12px] font-medium px-2 py-0.5 rounded-full bg-[#3BA55D]/15 text-[#46C46E]">
                        Доверенный
                      </span>
                    )}
                  </div>
                  <div className="text-[13px] text-mute mt-0.5">
                    {f.online
                      ? `В сети · Пинг ${Math.max(1, Math.round(f.rtt_ms))} мс`
                      : 'Не в сети'}{' '}
                    · {PRESET_LABELS[f.default_preset] || 'Кооп'}
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-2 shrink-0">
                <label className="flex items-center gap-2 text-[12.5px] text-mute mr-2 cursor-pointer">
                  <ToggleSwitch
                    checked={f.trusted}
                    onChange={(next) => void onSaveFriend({ ...f, trusted: next })}
                  />
                  <span className="hidden sm:inline">Доверять</span>
                </label>
                <button
                  type="button"
                  disabled={!f.online || busy === `inv-${f.id}`}
                  onClick={() => onInvite(f.id)}
                  className="btn-primary h-9 px-3.5 rounded-lg text-[13px] font-semibold flex items-center gap-1.5"
                >
                  <Send className="w-3.5 h-3.5" />
                  Позвать
                </button>
                <button
                  type="button"
                  disabled={!f.online || busy === `kn-${f.id}`}
                  onClick={() => onKnock(f.id)}
                  className="btn-secondary h-9 px-3.5 rounded-lg text-[13px] font-medium flex items-center gap-1.5"
                >
                  <BellRing className="w-3.5 h-3.5" />
                  Постучаться
                </button>
                <button
                  type="button"
                  onClick={() => onDeleteFriend(f.id)}
                  title="Удалить"
                  className="p-2 rounded-lg text-ash hover:text-[#E5484D] hover:bg-white/[0.06] transition-colors"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

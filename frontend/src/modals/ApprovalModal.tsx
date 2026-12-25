import { useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { BellRing, Eye, Gamepad2, Send, Shield, ShieldCheck, X } from 'lucide-react';
import type { FriendInvitePayload, FriendKnockPayload, JoinRequest, PermissionPreset } from '../types';
import { MagneticButton } from '../components/fx';

interface ApprovalModalProps {
  joinReq: JoinRequest | null;
  friendInvite: FriendInvitePayload | null;
  friendKnock: FriendKnockPayload | null;
  onRespondJoin: (pendingId: string, approved: boolean, preset: PermissionPreset, trust: boolean) => void;
  onAcceptInvite: (inviteString: string) => void;
  onDismissInvite: () => void;
  onAcceptKnock: (knockId: string, preset: PermissionPreset) => void;
  onDismissKnock: () => void;
}

export function ApprovalModal({
  joinReq,
  friendInvite,
  friendKnock,
  onRespondJoin,
  onAcceptInvite,
  onDismissInvite,
  onAcceptKnock,
  onDismissKnock,
}: ApprovalModalProps) {
  const [trust, setTrust] = useState(true);
  const open = Boolean(joinReq || friendInvite || friendKnock);

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          className="fixed inset-0 z-50 bg-black/70 backdrop-blur-md flex items-center justify-center p-5"
        >
          <motion.div
            initial={{ opacity: 0, scale: 0.92, y: 14 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.94, y: 10 }}
            transition={{ type: 'spring', stiffness: 440, damping: 30 }}
            className="w-full max-w-md rounded-2xl bg-surface/95 border border-hairlineStrong shadow-glass p-5 space-y-4"
          >
            {joinReq && (
              <>
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <div className="w-10 h-10 rounded-xl bg-amber/15 border border-amber/35 flex items-center justify-center text-amber">
                      <Shield className="w-5 h-5" />
                    </div>
                    <div>
                      <div className="text-sm font-semibold text-ink">Запрос на подключение</div>
                      <div className="text-xs text-mute mt-0.5">
                        <span className="text-ink font-semibold">{joinReq.client_name}</span> просится в комнату{' '}
                        <span className="font-mono">{joinReq.room_code}</span>
                      </div>
                    </div>
                  </div>
                </div>

                <label className="flex items-center gap-2 text-xs text-body cursor-pointer">
                  <input
                    type="checkbox"
                    checked={trust}
                    onChange={(e) => setTrust(e.target.checked)}
                    className="rounded border-hairline accent-emerald"
                  />
                  <ShieldCheck className="w-3.5 h-3.5 text-emerald" />
                  Запомнить как доверенного друга (пускать без спроса)
                </label>

                <div className="grid grid-cols-3 gap-2">
                  <MagneticButton
                    variant="ghost"
                    onClick={() => onRespondJoin(joinReq.pending_id, true, 'view_only', trust)}
                    className="py-2 text-xs"
                  >
                    <Eye className="w-3.5 h-3.5" />
                    Просмотр
                  </MagneticButton>
                  <MagneticButton
                    variant="emerald"
                    onClick={() => onRespondJoin(joinReq.pending_id, true, 'coop_gamepad', trust)}
                    className="py-2 text-xs"
                  >
                    <Gamepad2 className="w-3.5 h-3.5" />
                    Кооп
                  </MagneticButton>
                  <MagneticButton
                    variant="indigo"
                    onClick={() => onRespondJoin(joinReq.pending_id, true, 'full_control', trust)}
                    className="py-2 text-xs"
                  >
                    <Shield className="w-3.5 h-3.5" />
                    Полный
                  </MagneticButton>
                </div>

                <button
                  type="button"
                  onClick={() => onRespondJoin(joinReq.pending_id, false, joinReq.preset, false)}
                  className="w-full py-2 rounded-lg text-xs text-crimson bg-crimson/10 hover:bg-crimson/20 border border-crimson/35 transition-colors"
                >
                  Отклонить
                </button>
              </>
            )}

            {!joinReq && friendInvite && (
              <>
                <div className="flex items-center gap-3">
                  <div className="w-10 h-10 rounded-xl bg-emerald/15 border border-emerald/35 flex items-center justify-center text-emerald">
                    <Send className="w-5 h-5" />
                  </div>
                  <div>
                    <div className="text-sm font-semibold text-ink">Инвайт от друга</div>
                    <div className="text-xs text-mute mt-0.5">
                      <span className="text-ink font-semibold">{friendInvite.from_name}</span> зовёт в комнату{' '}
                      <span className="font-mono text-emerald">{friendInvite.invite_string}</span>
                    </div>
                  </div>
                </div>
                <div className="flex gap-2">
                  <MagneticButton
                    variant="emerald"
                    onClick={() => onAcceptInvite(friendInvite.invite_string)}
                    className="flex-1 py-2.5 text-xs"
                  >
                    Войти в 1 клик
                  </MagneticButton>
                  <MagneticButton variant="ghost" onClick={onDismissInvite} className="px-4 py-2.5 text-xs">
                    <X className="w-3.5 h-3.5" />
                  </MagneticButton>
                </div>
              </>
            )}

            {!joinReq && !friendInvite && friendKnock && (
              <>
                <div className="flex items-center gap-3">
                  <div className="w-10 h-10 rounded-xl bg-indigo/15 border border-indigo/35 flex items-center justify-center text-[#c7d2fe]">
                    <BellRing className="w-5 h-5" />
                  </div>
                  <div>
                    <div className="text-sm font-semibold text-ink">Друг стучится!</div>
                    <div className="text-xs text-mute mt-0.5">
                      <span className="text-ink font-semibold">{friendKnock.from_name}</span> ({friendKnock.from_ip}) хочет подключиться.
                    </div>
                  </div>
                </div>
                <div className="grid grid-cols-2 gap-2">
                  <MagneticButton
                    variant="emerald"
                    onClick={() => onAcceptKnock(friendKnock.id, 'coop_gamepad')}
                    className="py-2 text-xs"
                  >
                    Создать (Кооп)
                  </MagneticButton>
                  <MagneticButton
                    variant="indigo"
                    onClick={() => onAcceptKnock(friendKnock.id, 'full_control')}
                    className="py-2 text-xs"
                  >
                    Создать (Полный)
                  </MagneticButton>
                </div>
                <button
                  type="button"
                  onClick={onDismissKnock}
                  className="w-full py-2 rounded-lg text-xs text-mute hover:text-ink bg-card border border-hairline"
                >
                  Игнорировать
                </button>
              </>
            )}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

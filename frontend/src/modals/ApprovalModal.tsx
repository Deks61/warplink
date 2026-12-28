import { useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { BellRing, Eye, Gamepad2, Send, Shield, ShieldCheck, X } from 'lucide-react';
import type { FriendInvitePayload, FriendKnockPayload, JoinRequest, PermissionPreset } from '../types';
import { SPRING_MODAL } from '../components/fx';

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
          className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex items-center justify-center p-5"
        >
          <motion.div
            initial={{ opacity: 0, scale: 0.94, y: 12 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: 8 }}
            transition={SPRING_MODAL}
            className="w-full max-w-md rounded-2xl bg-[#181B22] border border-white/10 shadow-2xl p-6 space-y-5"
          >
            {joinReq && (
              <>
                <div className="flex items-center gap-3.5">
                  <motion.div
                    initial={{ rotate: 0 }}
                    animate={{ rotate: [0, -10, 10, -5, 5, 0] }}
                    transition={{ duration: 0.55, delay: 0.08 }}
                    className="w-11 h-11 rounded-xl bg-[#4C82FB]/15 text-[#4C82FB] flex items-center justify-center shrink-0"
                  >
                    <Shield className="w-5 h-5" />
                  </motion.div>
                  <div>
                    <div className="text-[16px] font-semibold text-white">Запрос на подключение</div>
                    <div className="text-[13.5px] text-mute mt-0.5">
                      <span className="text-white font-medium">{joinReq.client_name}</span> хочет зайти на твой ПК
                    </div>
                  </div>
                </div>

                <label className="flex items-center gap-2.5 text-[13.5px] text-body cursor-pointer">
                  <input
                    type="checkbox"
                    checked={trust}
                    onChange={(e) => setTrust(e.target.checked)}
                    className="w-4 h-4 accent-[#4C82FB]"
                  />
                  <ShieldCheck className="w-4 h-4 text-[#46C46E]" />
                  Запомнить как доверенного друга
                </label>

                <div className="grid grid-cols-3 gap-2">
                  <button
                    type="button"
                    onClick={() => onRespondJoin(joinReq.pending_id, true, 'view_only', trust)}
                    className="btn-secondary h-10 rounded-xl text-[13px] font-medium flex items-center justify-center gap-1.5"
                  >
                    <Eye className="w-4 h-4" />
                    Просмотр
                  </button>
                  <button
                    type="button"
                    onClick={() => onRespondJoin(joinReq.pending_id, true, 'coop_gamepad', trust)}
                    className="btn-primary h-10 rounded-xl text-[13px] font-semibold flex items-center justify-center gap-1.5"
                  >
                    <Gamepad2 className="w-4 h-4" />
                    Кооп
                  </button>
                  <button
                    type="button"
                    onClick={() => onRespondJoin(joinReq.pending_id, true, 'full_control', trust)}
                    className="btn-secondary h-10 rounded-xl text-[13px] font-medium flex items-center justify-center gap-1.5"
                  >
                    <Shield className="w-4 h-4" />
                    Полный
                  </button>
                </div>

                <button
                  type="button"
                  onClick={() => onRespondJoin(joinReq.pending_id, false, joinReq.preset, false)}
                  className="w-full h-10 rounded-xl text-[13.5px] font-medium text-[#FF8A8E] bg-[#E5484D]/12 hover:bg-[#E5484D]/22 border border-[#E5484D]/35 transition-colors"
                >
                  Отклонить
                </button>
              </>
            )}

            {!joinReq && friendInvite && (
              <>
                <div className="flex items-center gap-3.5">
                  <motion.div
                    initial={{ rotate: 0 }}
                    animate={{ rotate: [0, -10, 10, -5, 5, 0] }}
                    transition={{ duration: 0.55, delay: 0.08 }}
                    className="w-11 h-11 rounded-xl bg-[#3BA55D]/15 text-[#46C46E] flex items-center justify-center shrink-0"
                  >
                    <Send className="w-5 h-5" />
                  </motion.div>
                  <div>
                    <div className="text-[16px] font-semibold text-white">Приглашение от друга</div>
                    <div className="text-[13.5px] text-mute mt-0.5">
                      <span className="text-white font-medium">{friendInvite.from_name}</span> зовёт тебя в комнату
                    </div>
                  </div>
                </div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => onAcceptInvite(friendInvite.invite_string)}
                    className="btn-primary flex-1 h-10 rounded-xl text-[14px] font-semibold"
                  >
                    Подключиться
                  </button>
                  <button
                    type="button"
                    onClick={onDismissInvite}
                    className="btn-secondary h-10 px-4 rounded-xl"
                  >
                    <X className="w-4 h-4" />
                  </button>
                </div>
              </>
            )}

            {!joinReq && !friendInvite && friendKnock && (
              <>
                <div className="flex items-center gap-3.5">
                  <motion.div
                    initial={{ rotate: 0 }}
                    animate={{ rotate: [0, -10, 10, -5, 5, 0] }}
                    transition={{ duration: 0.55, delay: 0.08 }}
                    className="w-11 h-11 rounded-xl bg-[#4C82FB]/15 text-[#4C82FB] flex items-center justify-center shrink-0"
                  >
                    <BellRing className="w-5 h-5" />
                  </motion.div>
                  <div>
                    <div className="text-[16px] font-semibold text-white">Друг стучится</div>
                    <div className="text-[13.5px] text-mute mt-0.5">
                      <span className="text-white font-medium">{friendKnock.from_name}</span> хочет подключиться к твоему ПК
                    </div>
                  </div>
                </div>
                <div className="grid grid-cols-2 gap-2.5">
                  <button
                    type="button"
                    onClick={() => onAcceptKnock(friendKnock.id, 'coop_gamepad')}
                    className="btn-primary h-10 rounded-xl text-[13.5px] font-semibold"
                  >
                    Пустить (Кооп)
                  </button>
                  <button
                    type="button"
                    onClick={() => onAcceptKnock(friendKnock.id, 'full_control')}
                    className="btn-secondary h-10 rounded-xl text-[13.5px] font-medium"
                  >
                    Полный доступ
                  </button>
                </div>
                <button
                  type="button"
                  onClick={onDismissKnock}
                  className="w-full h-9 rounded-lg text-[13px] text-mute hover:text-white"
                >
                  Позже
                </button>
              </>
            )}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

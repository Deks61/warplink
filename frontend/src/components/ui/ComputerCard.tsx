import { type MouseEvent, type ReactNode } from 'react';
import { motion } from 'motion/react';
import { Monitor } from 'lucide-react';
import { SPRING_GENTLE } from '../fx';
import { Avatar } from './Avatar';

interface ComputerCardProps {
  title: string;
  subtitle: string;
  avatarName: string;
  avatarAccent?: boolean;
  online: boolean;
  live?: boolean;
  statusLabel: string;
  hardwareLabel?: string;
  previewUrl?: string;
  previewVariant?: 'self' | 'friend' | 'alt' | 'offline';
  privacyHidden?: boolean;
  offlineHint?: string;
  index?: number;
  action: ReactNode;
  footerExtra?: ReactNode;
}

/**
 * Parsec + NVIDIA App-grade 16:9 Computer Card:
 * - Real 16:9 desktop JPEG preview with subtle 1.03x hover zoom
 * - Zero-rerender Luma cursor spotlight driven by CSS variables (--mx / --my)
 * - Clean top status & GPU/resolution pills (no raw IPs or ports)
 * - Bottom soft vignette with circular avatar, PC name (16px) and primary CTA
 */
export function ComputerCard({
  title,
  subtitle,
  avatarName,
  avatarAccent = false,
  online,
  live = false,
  statusLabel,
  hardwareLabel,
  previewUrl,
  previewVariant = 'self',
  privacyHidden = false,
  offlineHint,
  index = 0,
  action,
  footerExtra,
}: ComputerCardProps) {
  const bgClass =
    !online || previewVariant === 'offline'
      ? 'preview-desktop-offline'
      : previewVariant === 'friend'
      ? 'preview-desktop-friend'
      : previewVariant === 'alt'
      ? 'preview-desktop-alt'
      : 'preview-desktop-self';

  const handleMouseMove = (e: MouseEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    e.currentTarget.style.setProperty('--mx', `${e.clientX - rect.left}px`);
    e.currentTarget.style.setProperty('--my', `${e.clientY - rect.top}px`);
  };

  return (
    <motion.div
      layout
      onMouseMove={handleMouseMove}
      initial={{ opacity: 0, y: 14, scale: 0.985 }}
      animate={{ opacity: 1, y: 0, scale: 1 }}
      transition={{ ...SPRING_GENTLE, delay: Math.min(index * 0.06, 0.24) }}
      className={`pc-card rounded-2xl overflow-hidden flex flex-col ${!online ? 'opacity-75' : ''}`}
    >
      <div className={`relative aspect-video w-full ${bgClass} overflow-hidden`}>
        {/* Live 16:9 screen JPEG preview */}
        {previewUrl && online && (
          <img
            src={previewUrl}
            alt={title}
            className="pc-card-img absolute inset-0 w-full h-full object-cover"
          />
        )}

        {/* Clean fallback artwork when preview is unavailable/private */}
        {(!previewUrl || !online) && (
          <div className="absolute inset-0 flex items-center justify-center p-6 pointer-events-none">
            {!online ? (
              <div className="flex flex-col items-center gap-1.5 text-white/25 -mt-4">
                <Monitor className="w-8 h-8" strokeWidth={1.5} />
                <span className="text-[12px]">{offlineHint || 'Не в сети'}</span>
              </div>
            ) : privacyHidden ? (
              <div className="flex flex-col items-center gap-1.5 text-white/35 -mt-4">
                <Monitor className="w-8 h-8" strokeWidth={1.5} />
                <span className="text-[12px]">Превью скрыто настройкой приватности</span>
              </div>
            ) : (
              <div className="w-[70%] h-[56%] -mt-4 rounded-xl border border-white/10 bg-[#0D111C]/70 shadow-2xl p-3 flex flex-col justify-between">
                <div className="flex items-center gap-1.5">
                  <span className="w-2 h-2 rounded-full bg-white/25" />
                  <span className="w-2 h-2 rounded-full bg-white/15" />
                  <span className="w-2 h-2 rounded-full bg-white/15" />
                  <span className="ml-2 h-2 w-24 rounded bg-white/10" />
                </div>
                <div className="grid grid-cols-3 gap-2 my-2 flex-1">
                  <div className="rounded-lg bg-white/[0.05] border border-white/[0.05]" />
                  <div className="col-span-2 rounded-lg bg-[#4C82FB]/15 border border-[#4C82FB]/25" />
                </div>
                <div className="h-1.5 w-1/3 rounded bg-white/15" />
              </div>
            )}
          </div>
        )}

        {/* Top chips */}
        <div className="relative z-10 p-4 flex items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[12px] font-medium bg-[#0E1014]/78 backdrop-blur-md border border-white/10 text-[#EAECEF]">
            <span
              className={`w-2 h-2 rounded-full shrink-0 ${live ? 'wl-pulse-ring' : ''}`}
              style={{
                backgroundColor: live ? '#E5484D' : online ? '#3BA55D' : '#5D6475',
              }}
            />
            <span>{statusLabel}</span>
          </span>
          {hardwareLabel && (
            <span className="px-2.5 py-1 rounded-full text-[12px] font-medium bg-[#0E1014]/72 backdrop-blur-md border border-white/10 text-[#C2C8D6] truncate max-w-[55%]">
              {hardwareLabel}
            </span>
          )}
        </div>

        {/* Bottom dark vignette + host overlay bar */}
        <div className="absolute inset-x-0 bottom-0 h-28 bg-gradient-to-t from-[#12141B] via-[#12141B]/88 to-transparent pointer-events-none" />
        <div className="absolute inset-x-0 bottom-0 z-10 p-4 flex items-end justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <Avatar
              name={avatarName}
              size={40}
              online={online}
              accent={avatarAccent}
              muted={!online}
              ringColor="#12141B"
            />
            <div className="min-w-0">
              <div className="text-[16px] font-semibold text-white truncate leading-snug">{title}</div>
              <div className="text-[13px] text-[#A2AAB9] truncate">{subtitle}</div>
            </div>
          </div>
          <div className="shrink-0 flex items-center gap-2">{action}</div>
        </div>
      </div>

      {footerExtra && (
        <div className="px-4 py-3 border-t border-white/[0.06] bg-[#151820]">
          {footerExtra}
        </div>
      )}
    </motion.div>
  );
}

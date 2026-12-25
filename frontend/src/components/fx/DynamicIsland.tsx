import { AnimatePresence, motion } from 'motion/react';
import { ArrowUpCircle, Copy, Radio, ShieldAlert, Square, Wifi, WifiOff } from 'lucide-react';
import { SlidingNumber } from './SlidingNumber';

export type IslandMode = 'idle' | 'hosting' | 'streaming' | 'update' | 'alert';

interface DynamicIslandProps {
  mode: IslandMode;
  online: boolean;
  label: string;
  pingMs?: number;
  invite?: string;
  guestsCount?: number;
  routeLabel?: string;
  onCopyInvite?: () => void;
  onDisconnect?: () => void;
  onUpdate?: () => void;
  onAlertClick?: () => void;
}

/**
 * Cult UI-inspired Dynamic Island pill embedded in the WarpLink titlebar.
 */
export function DynamicIsland({
  mode,
  online,
  label,
  pingMs = 0,
  invite,
  guestsCount = 0,
  routeLabel,
  onCopyInvite,
  onDisconnect,
  onUpdate,
  onAlertClick,
}: DynamicIslandProps) {
  return (
    <motion.div
      layout
      transition={{ type: 'spring', stiffness: 420, damping: 32 }}
      className={`wails-no-drag hud-pill rounded-full px-3 h-7 flex items-center gap-2 text-[11px] max-w-[390px] overflow-hidden ${
        mode === 'hosting'
          ? 'border-crimson/40 shadow-glowCrimson'
          : mode === 'streaming'
          ? 'border-emerald/40 shadow-glowEmerald'
          : mode === 'alert'
          ? 'border-amber/60'
          : mode === 'update'
          ? 'border-indigo/50'
          : ''
      }`}
    >
      <AnimatePresence mode="wait" initial={false}>
        {mode === 'alert' && (
          <motion.button
            key="alert"
            type="button"
            onClick={onAlertClick}
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            className="flex items-center gap-2 text-amber font-medium truncate"
          >
            <ShieldAlert className="w-3.5 h-3.5 shrink-0 animate-pulse" />
            <span className="truncate">{label}</span>
          </motion.button>
        )}

        {mode === 'streaming' && (
          <motion.div
            key="streaming"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            className="flex items-center gap-2 min-w-0"
          >
            <span className="relative flex w-2 h-2 shrink-0">
              <span className="animate-pulse-ring absolute inset-0 rounded-full bg-emerald" />
              <span className="relative w-2 h-2 rounded-full bg-emerald" />
            </span>
            <span className="text-ink font-medium truncate">{label}</span>
            {routeLabel && (
              <span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald/15 text-emerald font-mono shrink-0">
                {routeLabel}
              </span>
            )}
            {pingMs > 0 && (
              <SlidingNumber value={Math.round(pingMs)} suffix="ms" className="text-emerald text-[10px] shrink-0" />
            )}
            {onDisconnect && (
              <button
                type="button"
                onClick={onDisconnect}
                title="Отключиться"
                className="ml-0.5 p-0.5 rounded hover:bg-danger/20 text-crimson transition-colors shrink-0"
              >
                <Square className="w-2.5 h-2.5 fill-current" />
              </button>
            )}
          </motion.div>
        )}

        {mode === 'hosting' && (
          <motion.div
            key="hosting"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            className="flex items-center gap-2 min-w-0"
          >
            <span className="relative flex w-2 h-2 shrink-0">
              <span className="animate-pulse-ring absolute inset-0 rounded-full bg-crimson" />
              <span className="relative w-2 h-2 rounded-full bg-crimson" />
            </span>
            <Radio className="w-3 h-3 text-crimson shrink-0" />
            <span className="font-mono text-ink truncate">{invite || label}</span>
            <span className="text-[10px] px-1.5 py-0.5 rounded-full bg-crimson/15 text-crimson font-mono shrink-0">
              {guestsCount} гост.
            </span>
            {onCopyInvite && invite && (
              <button
                type="button"
                onClick={onCopyInvite}
                title="Копировать код"
                className="p-0.5 rounded hover:bg-white/10 text-body hover:text-ink transition-colors shrink-0"
              >
                <Copy className="w-3 h-3" />
              </button>
            )}
          </motion.div>
        )}

        {mode === 'update' && (
          <motion.button
            key="update"
            type="button"
            onClick={onUpdate}
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            className="flex items-center gap-1.5 text-indigo hover:text-ink transition-colors font-medium truncate"
          >
            <ArrowUpCircle className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate">{label}</span>
          </motion.button>
        )}

        {mode === 'idle' && (
          <motion.div
            key="idle"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -6 }}
            className="flex items-center gap-2 text-mute truncate"
          >
            {online ? (
              <Wifi className="w-3 h-3 text-emerald shrink-0" />
            ) : (
              <WifiOff className="w-3 h-3 text-crimson shrink-0" />
            )}
            <span className="truncate font-mono text-[10.5px] text-body">{label}</span>
            {online && pingMs > 0 && (
              <SlidingNumber value={Math.round(pingMs)} suffix="ms" className="text-emerald text-[10px] shrink-0" />
            )}
          </motion.div>
        )}
      </AnimatePresence>
    </motion.div>
  );
}

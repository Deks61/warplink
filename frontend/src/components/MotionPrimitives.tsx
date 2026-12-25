import React, { useCallback } from 'react';
import {
  motion,
  useMotionTemplate,
  useMotionValue,
  type HTMLMotionProps,
} from 'motion/react';

/**
 * Soft drifting aurora background inspired by modern Obsidian/Raycast launchers.
 * Pure GPU-composited transform animations with ultra-low opacity so text stays crisp.
 */
export function AuroraBackground() {
  return (
    <div
      aria-hidden="true"
      className="pointer-events-none absolute inset-0 overflow-hidden z-0"
    >
      <div
        className="animate-aurora-1 absolute -top-28 -left-24 w-[440px] h-[360px] rounded-full blur-[95px]"
        style={{ background: 'radial-gradient(circle, rgba(94,106,210,0.16) 0%, transparent 70%)' }}
      />
      <div
        className="animate-aurora-2 absolute top-16 -right-28 w-[420px] h-[340px] rounded-full blur-[100px]"
        style={{ background: 'radial-gradient(circle, rgba(39,166,68,0.10) 0%, transparent 70%)' }}
      />
      <div
        className="animate-aurora-1 absolute -bottom-36 left-1/3 w-[480px] h-[300px] rounded-full blur-[105px]"
        style={{
          background: 'radial-gradient(circle, rgba(139,92,246,0.10) 0%, transparent 70%)',
          animationDelay: '-9s',
        }}
      />
    </div>
  );
}

/**
 * Interactive card inspired by MagicUI's MagicCard: tracks mouse position and
 * paints a smooth radial spotlight sheen across the obsidian card surface.
 */
interface SpotlightCardProps extends React.HTMLAttributes<HTMLDivElement> {
  spotlightColor?: string;
  children: React.ReactNode;
}

export function SpotlightCard({
  spotlightColor = 'rgba(114, 125, 240, 0.14)',
  className = '',
  children,
  onMouseMove,
  ...props
}: SpotlightCardProps) {
  const mouseX = useMotionValue(-300);
  const mouseY = useMotionValue(-300);

  const handleMouseMove = useCallback(
    (e: React.MouseEvent<HTMLDivElement>) => {
      const rect = e.currentTarget.getBoundingClientRect();
      mouseX.set(e.clientX - rect.left);
      mouseY.set(e.clientY - rect.top);
      onMouseMove?.(e);
    },
    [mouseX, mouseY, onMouseMove]
  );

  const background = useMotionTemplate`radial-gradient(360px circle at ${mouseX}px ${mouseY}px, ${spotlightColor}, transparent 72%)`;

  return (
    <div
      onMouseMove={handleMouseMove}
      className={`group relative overflow-hidden surface-card ${className}`}
      {...props}
    >
      <motion.div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 rounded-[inherit] opacity-0 transition-opacity duration-300 group-hover:opacity-100"
        style={{ background }}
      />
      <div className="relative z-10">{children}</div>
    </div>
  );
}

/**
 * Rotating conic-gradient border light beam inspired by MagicUI's BorderBeam.
 * Uses CSS mask-composite exclusion so it renders identically across Chromium/WebView2.
 */
interface BorderBeamProps {
  colorFrom?: string;
  colorTo?: string;
  duration?: number;
  className?: string;
}

export function BorderBeam({
  colorFrom = '#34d399',
  colorTo = '#5e6ad2',
  duration = 5,
  className = '',
}: BorderBeamProps) {
  return (
    <div
      aria-hidden="true"
      className={`pointer-events-none absolute inset-0 rounded-[inherit] overflow-hidden ${className}`}
      style={{
        padding: '1.5px',
        WebkitMask: 'linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0)',
        WebkitMaskComposite: 'xor',
        maskComposite: 'exclude',
      }}
    >
      <div
        className="animate-border-beam absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[220%] aspect-square"
        style={
          {
            '--beam-duration': `${duration}s`,
            background: `conic-gradient(from 0deg, transparent 0deg, transparent 225deg, ${colorFrom} 285deg, ${colorTo} 330deg, transparent 360deg)`,
            transformOrigin: 'center center',
            marginLeft: '-110%',
            marginTop: '-110%',
            top: '50%',
            left: '50%',
          } as React.CSSProperties
        }
      />
    </div>
  );
}

/**
 * Primary CTA button inspired by MagicUI's ShimmerButton with spring press
 * feedback and a continuous diagonal light sheen sweep.
 */
interface ShimmerButtonProps extends Omit<HTMLMotionProps<'button'>, 'children'> {
  variant?: 'brand' | 'ok';
  children: React.ReactNode;
}

export function ShimmerButton({
  variant = 'brand',
  className = '',
  children,
  disabled,
  ...props
}: ShimmerButtonProps) {
  const palette =
    variant === 'ok'
      ? 'bg-gradient-to-b from-[#2eb850] to-ok hover:from-[#36c95b] hover:to-[#29ad47] shadow-glowOk border-white/15'
      : 'bg-gradient-to-b from-[#6c78e0] to-brand hover:from-[#7c87ea] hover:to-[#6571db] shadow-glowBrand border-white/15';

  return (
    <motion.button
      whileHover={disabled ? undefined : { y: -1 }}
      whileTap={disabled ? undefined : { scale: 0.97 }}
      transition={{ type: 'spring', stiffness: 520, damping: 28 }}
      disabled={disabled}
      className={`relative overflow-hidden border text-white font-semibold transition-opacity disabled:opacity-35 ${palette} ${className}`}
      {...props}
    >
      {!disabled && (
        <span
          aria-hidden="true"
          className="animate-shimmer-sweep pointer-events-none absolute inset-y-0 left-0 w-1/3 bg-gradient-to-r from-transparent via-white/25 to-transparent"
        />
      )}
      <span className="relative z-10 flex items-center justify-center gap-1.5">{children}</span>
    </motion.button>
  );
}

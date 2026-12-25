import { type ButtonHTMLAttributes, type MouseEvent, type ReactNode, useRef } from 'react';
import { motion, useMotionValue, useSpring } from 'motion/react';

interface MagneticButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  children: ReactNode;
  variant?: 'emerald' | 'crimson' | 'indigo' | 'ghost';
  shimmer?: boolean;
  strength?: number;
}

const VARIANT_CLASSES: Record<NonNullable<MagneticButtonProps['variant']>, string> = {
  emerald:
    'bg-emerald text-[#04140d] font-semibold hover:bg-[#52dba0] shadow-glowEmerald',
  crimson:
    'bg-crimson text-[#1b0505] font-semibold hover:bg-crimsonGlow shadow-glowCrimson',
  indigo:
    'bg-indigo text-white font-semibold hover:bg-[#7577f5] shadow-glowIndigo',
  ghost:
    'bg-elevated/90 text-ink border border-hairline hover:border-hairlineStrong hover:bg-[#1f2229]',
};

/**
 * Motion Primitives Magnetic CTA button with optional shimmer sweep.
 */
export function MagneticButton({
  children,
  variant = 'emerald',
  shimmer = true,
  strength = 0.14,
  className = '',
  disabled,
  onClick,
  type = 'button',
  title,
}: MagneticButtonProps) {
  const ref = useRef<HTMLButtonElement | null>(null);
  const xRaw = useMotionValue(0);
  const yRaw = useMotionValue(0);
  const x = useSpring(xRaw, { stiffness: 320, damping: 22 });
  const y = useSpring(yRaw, { stiffness: 320, damping: 22 });

  const isFullWidth = className.includes('w-full');

  function onMove(e: MouseEvent<HTMLButtonElement>) {
    if (disabled || isFullWidth || !ref.current) return;
    const rect = ref.current.getBoundingClientRect();
    const dx = (e.clientX - (rect.left + rect.width / 2)) * strength;
    const dy = (e.clientY - (rect.top + rect.height / 2)) * strength;
    xRaw.set(Math.max(-5, Math.min(5, dx)));
    yRaw.set(Math.max(-3, Math.min(3, dy)));
  }

  function onLeave() {
    xRaw.set(0);
    yRaw.set(0);
  }

  return (
    <motion.button
      ref={ref}
      type={type}
      title={title}
      disabled={disabled}
      onClick={onClick}
      onMouseMove={onMove}
      onMouseLeave={onLeave}
      style={{ x, y }}
      whileTap={disabled ? undefined : { scale: 0.965 }}
      className={`relative inline-flex items-center justify-center gap-2 rounded-lg text-sm overflow-hidden transition-colors select-none disabled:opacity-45 disabled:cursor-not-allowed ${VARIANT_CLASSES[variant]} ${className}`}
    >
      {shimmer && !disabled && variant !== 'ghost' && (
        <span
          aria-hidden
          className="animate-shimmer-sweep pointer-events-none absolute inset-y-0 left-0 w-1/3 bg-gradient-to-r from-transparent via-white/30 to-transparent"
        />
      )}
      <span className="relative z-10 inline-flex items-center gap-2">{children}</span>
    </motion.button>
  );
}

import { motion } from 'motion/react';

interface BorderTrailProps {
  color?: string;
  duration?: number;
  size?: number;
  className?: string;
}

/**
 * Motion Primitives-inspired BorderTrail using CSS offset-path
 * (no transform/translate conflict like the old BorderBeam).
 */
export function BorderTrail({
  color = '#3ecf8e',
  duration = 4.2,
  size = 90,
  className = '',
}: BorderTrailProps) {
  return (
    <div
      aria-hidden
      className={`pointer-events-none absolute inset-0 rounded-[inherit] border border-transparent overflow-hidden [mask-clip:padding-box,border-box] [mask-composite:intersect] [mask-image:linear-gradient(transparent,transparent),linear-gradient(#000,#000)] ${className}`}
    >
      <motion.div
        className="absolute aspect-square rounded-full"
        style={{
          width: size,
          offsetPath: `rect(0 auto auto 0 round 12px)`,
          background: `radial-gradient(circle, ${color} 0%, transparent 70%)`,
          filter: 'blur(2px)',
        }}
        animate={{ offsetDistance: ['0%', '100%'] }}
        transition={{
          repeat: Infinity,
          duration,
          ease: 'linear',
        }}
      />
    </div>
  );
}

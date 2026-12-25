import { useId } from 'react';
import { motion } from 'motion/react';

interface WarpLinkLogoProps {
  size?: number;
  animated?: boolean;
  className?: string;
}

/**
 * Official WarpLink "Warp-Link Monogram" vector badge.
 * Gradient Crimson (#FF6363) -> Indigo (#6366F1) -> Emerald (#3ECF8E) on obsidian squircle.
 */
export function WarpLinkLogo({ size = 28, animated = false, className = '' }: WarpLinkLogoProps) {
  const uid = useId().replace(/:/g, '');
  const bgId = `wl-bg-${uid}`;
  const gradId = `wl-grad-${uid}`;
  const glowId = `wl-glow-${uid}`;

  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 100 100"
      fill="none"
      className={className}
      aria-label="WarpLink"
    >
      <defs>
        <linearGradient id={bgId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#161926" />
          <stop offset="100%" stopColor="#07080c" />
        </linearGradient>
        <linearGradient id={gradId} x1="18" y1="50" x2="82" y2="50" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#ff6363" />
          <stop offset="50%" stopColor="#6366f1" />
          <stop offset="100%" stopColor="#3ecf8e" />
        </linearGradient>
        <filter id={glowId} x="-35%" y="-35%" width="170%" height="170%">
          <feGaussianBlur stdDeviation="4.5" result="blur" />
          <feMerge>
            <feMergeNode in="blur" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
      </defs>

      {/* Obsidian squircle badge */}
      {animated ? (
        <motion.rect
          x="4"
          y="4"
          width="92"
          height="92"
          rx="26"
          fill={`url(#${bgId})`}
          stroke="rgba(255,255,255,0.18)"
          strokeWidth="2"
          initial={{ scale: 0.82, opacity: 0 }}
          animate={{ scale: 1, opacity: 1 }}
          transition={{ duration: 0.45, ease: [0.16, 1, 0.3, 1] }}
        />
      ) : (
        <rect
          x="4"
          y="4"
          width="92"
          height="92"
          rx="26"
          fill={`url(#${bgId})`}
          stroke="rgba(255,255,255,0.18)"
          strokeWidth="2"
        />
      )}

      {/* Subtle orbital ring */}
      {animated ? (
        <motion.circle
          cx="50"
          cy="50"
          r="34.5"
          stroke="rgba(255,255,255,0.14)"
          strokeWidth="1.3"
          initial={{ pathLength: 0, opacity: 0 }}
          animate={{ pathLength: 1, opacity: 1 }}
          transition={{ pathLength: { duration: 1.0, delay: 0.15, ease: 'easeInOut' }, opacity: { duration: 0.2, delay: 0.15 } }}
        />
      ) : (
        <circle cx="50" cy="50" r="34.5" stroke="rgba(255,255,255,0.12)" strokeWidth="1.2" />
      )}

      {/* Main W monogram path */}
      {animated ? (
        <>
          <motion.path
            d="M20 30 L34 71 L50 44 L66 71 L80 30"
            stroke={`url(#${gradId})`}
            strokeWidth="11"
            strokeLinecap="butt"
            strokeLinejoin="round"
            filter={`url(#${glowId})`}
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.95, delay: 0.12, ease: [0.22, 1, 0.36, 1] },
              opacity: { duration: 0.18, delay: 0.12 },
            }}
          />
          {/* Rounded endcaps fade in cleanly right after draw-in completes */}
          <motion.path
            d="M20 30 L34 71 L50 44 L66 71 L80 30"
            stroke={`url(#${gradId})`}
            strokeWidth="11"
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.28, delay: 0.98 }}
          />
        </>
      ) : (
        <path
          d="M20 30 L34 71 L50 44 L66 71 L80 30"
          stroke={`url(#${gradId})`}
          strokeWidth="11"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}

      {/* Central link spark node */}
      {animated ? (
        <motion.circle
          cx="50"
          cy="30"
          r="3.8"
          fill="#ffffff"
          filter={`url(#${glowId})`}
          initial={{ scale: 0, opacity: 0 }}
          animate={{ scale: [0, 1.45, 1], opacity: 1 }}
          transition={{ duration: 0.55, delay: 0.95, ease: [0.16, 1, 0.3, 1] }}
        />
      ) : (
        <circle cx="50" cy="30" r="3.4" fill="#ffffff" />
      )}
    </svg>
  );
}

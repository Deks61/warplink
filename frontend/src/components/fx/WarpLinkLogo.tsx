import { useId } from 'react';
import { motion } from 'motion/react';
import { EASE_SMOOTH, SPRING_GENTLE, SPRING_TACTILE } from './motionTokens';

interface WarpLinkLogoProps {
  size?: number;
  animated?: boolean;
  className?: string;
}

/**
 * Clean flat vector WarpLink monogram (matches v0.9.0 desktop aesthetic).
 * When animated={true}, runs a 3-layer spark-traced monogram entrance with border trace & glass sheen.
 */
export function WarpLinkLogo({ size = 24, animated = false, className = '' }: WarpLinkLogoProps) {
  const uid = useId().replace(/:/g, '');
  const clipId = `wl-clip-${uid}`;
  const borderGradId = `wl-border-${uid}`;
  const wGradId = `wl-w-${uid}`;
  const fillGradId = `wl-fill-${uid}`;
  const wPath = 'M22 31 L35 70 L50 45 L65 70 L78 31';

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
        <clipPath id={clipId}>
          <rect x="4" y="4" width="92" height="92" rx="24" />
        </clipPath>
        <radialGradient id={fillGradId} cx="50%" cy="22%" r="78%">
          <stop offset="0%" stopColor="#222B3F" />
          <stop offset="100%" stopColor="#141822" />
        </radialGradient>
        <linearGradient id={borderGradId} x1="4" y1="4" x2="96" y2="96" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#6CA0FF" stopOpacity="0.65" />
          <stop offset="50%" stopColor="#4C82FB" stopOpacity="0.28" />
          <stop offset="100%" stopColor="#3366E6" stopOpacity="0.55" />
        </linearGradient>
        <linearGradient id={wGradId} x1="22" y1="30" x2="78" y2="72" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#6CA0FF" />
          <stop offset="52%" stopColor="#4C82FB" />
          <stop offset="100%" stopColor="#3366E6" />
        </linearGradient>
      </defs>

      {animated ? (
        <motion.g
          initial={{ scale: 0.76, rotate: -5, opacity: 0 }}
          animate={{ scale: 1, rotate: 0, opacity: 1 }}
          transition={SPRING_GENTLE}
          style={{ transformOrigin: '50px 50px' }}
        >
          {/* Ambient radial squircle body */}
          <rect
            x="4"
            y="4"
            width="92"
            height="92"
            rx="24"
            fill={`url(#${fillGradId})`}
            stroke="rgba(255,255,255,0.08)"
            strokeWidth="2"
          />

          {/* Traced hairline gradient border */}
          <motion.rect
            x="4"
            y="4"
            width="92"
            height="92"
            rx="24"
            fill="none"
            stroke={`url(#${borderGradId})`}
            strokeWidth="2.5"
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.65, ease: EASE_SMOOTH },
              opacity: { duration: 0.2 },
            }}
          />

          {/* Layer 1: soft under-glow stroke */}
          <motion.path
            d={wPath}
            stroke="#4C82FB"
            strokeOpacity={0.35}
            strokeWidth="17"
            strokeLinecap="round"
            strokeLinejoin="round"
            style={{ filter: 'blur(3.5px)' }}
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.85, delay: 0.16, ease: EASE_SMOOTH },
              opacity: { duration: 0.22, delay: 0.16 },
            }}
          />

          {/* Layer 2: primary crisp W vector */}
          <motion.path
            d={wPath}
            stroke={`url(#${wGradId})`}
            strokeWidth="11"
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.85, delay: 0.16, ease: EASE_SMOOTH },
              opacity: { duration: 0.14, delay: 0.16 },
            }}
          />

          {/* Layer 3: traveling specular energy spark along the W */}
          <motion.path
            d={wPath}
            stroke="#DCE9FF"
            strokeWidth="6"
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ pathLength: 0.22, pathOffset: 0, opacity: 0 }}
            animate={{ pathOffset: [0, 1], opacity: [0, 1, 1, 0] }}
            transition={{
              pathOffset: { duration: 0.9, delay: 0.18, ease: EASE_SMOOTH },
              opacity: { duration: 0.9, delay: 0.18, times: [0, 0.12, 0.78, 1] },
            }}
          />

          {/* Nexus dot with spring overshoot + soft outer halo */}
          <motion.circle
            cx="50"
            cy="30"
            r="7.5"
            fill="#4C82FB"
            initial={{ scale: 0, opacity: 0 }}
            animate={{ scale: [0, 1.5, 2], opacity: [0, 0.45, 0] }}
            transition={{ duration: 0.65, delay: 0.95, ease: EASE_SMOOTH }}
            style={{ transformOrigin: '50px 30px' }}
          />
          <motion.circle
            cx="50"
            cy="30"
            r="4.3"
            fill="#F2F4F8"
            initial={{ scale: 0, opacity: 0 }}
            animate={{ scale: [0, 1.45, 1], opacity: 1 }}
            transition={{
              scale: { delay: 0.95, ...SPRING_TACTILE },
              opacity: { duration: 0.15, delay: 0.95 },
            }}
            style={{ transformOrigin: '50px 30px' }}
          />

          {/* Single diagonal specular glass sheen sweep */}
          <g clipPath={`url(#${clipId})`}>
            <motion.rect
              x="0"
              y="-15"
              width="34"
              height="130"
              fill="rgba(255,255,255,0.16)"
              transform="skewX(-22)"
              initial={{ x: -110 }}
              animate={{ x: 140 }}
              transition={{ duration: 0.65, delay: 1.05, ease: EASE_SMOOTH }}
            />
          </g>
        </motion.g>
      ) : (
        <>
          <rect
            x="4"
            y="4"
            width="92"
            height="92"
            rx="24"
            fill="#181C26"
            stroke="rgba(255,255,255,0.14)"
            strokeWidth="2.5"
          />
          <path
            d={wPath}
            stroke="#4C82FB"
            strokeWidth="11"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          <circle cx="50" cy="30" r="4" fill="#F2F4F8" />
        </>
      )}
    </svg>
  );
}

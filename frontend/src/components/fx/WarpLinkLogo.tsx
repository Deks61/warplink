import { useId } from 'react';
import { motion } from 'motion/react';
import { EASE_OUT_EXPO, EASE_SMOOTH } from './motionTokens';

interface WarpLinkLogoProps {
  size?: number;
  animated?: boolean;
  className?: string;
}

/**
 * Clean flat vector WarpLink monogram (matches v0.9.0 desktop aesthetic).
 * When animated={true}, plays a fast, punchy ~0.75s entrance with hopping nexus dot & sheen.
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
          <stop offset="0%" stopColor="#6CA0FF" stopOpacity="0.72" />
          <stop offset="50%" stopColor="#4C82FB" stopOpacity="0.32" />
          <stop offset="100%" stopColor="#3366E6" stopOpacity="0.62" />
        </linearGradient>
        <linearGradient id={wGradId} x1="22" y1="30" x2="78" y2="72" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#6CA0FF" />
          <stop offset="52%" stopColor="#4C82FB" />
          <stop offset="100%" stopColor="#3366E6" />
        </linearGradient>
      </defs>

      {animated ? (
        <g>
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

          {/* Fast traced gradient border */}
          <motion.rect
            x="4"
            y="4"
            width="92"
            height="92"
            rx="24"
            fill="none"
            stroke={`url(#${borderGradId})`}
            strokeWidth="2.6"
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.38, ease: EASE_SMOOTH },
              opacity: { duration: 0.14 },
            }}
          />

          {/* Layer 1: punchy under-glow stroke */}
          <motion.path
            d={wPath}
            stroke="#4C82FB"
            strokeOpacity={0.42}
            strokeWidth="17"
            strokeLinecap="round"
            strokeLinejoin="round"
            style={{ filter: 'blur(3.5px)' }}
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.38, delay: 0.05, ease: EASE_OUT_EXPO },
              opacity: { duration: 0.12, delay: 0.05 },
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
              pathLength: { duration: 0.38, delay: 0.05, ease: EASE_OUT_EXPO },
              opacity: { duration: 0.1, delay: 0.05 },
            }}
          />

          {/* Layer 3: fast bright kinetic spark streak */}
          <motion.path
            d={wPath}
            stroke="#E8F1FF"
            strokeWidth="6.5"
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ pathLength: 0.28, pathOffset: 0, opacity: 0 }}
            animate={{ pathOffset: [0, 1], opacity: [0, 1, 1, 0] }}
            transition={{
              pathOffset: { duration: 0.42, delay: 0.06, ease: EASE_OUT_EXPO },
              opacity: { duration: 0.42, delay: 0.06, times: [0, 0.14, 0.72, 1] },
            }}
          />

          {/* Outer impact halo ring when nexus dot pops */}
          <motion.circle
            cx="50"
            cy="30"
            r="8"
            fill="none"
            stroke="#7EB0FF"
            strokeWidth="2.2"
            initial={{ scale: 0.4, opacity: 0 }}
            animate={{ scale: [0.4, 2.1], opacity: [0, 0.55, 0] }}
            transition={{ duration: 0.45, delay: 0.36, ease: EASE_OUT_EXPO }}
            style={{ transformOrigin: '50px 30px' }}
          />

          {/* Playful hopping nexus dot */}
          <motion.circle
            cx="50"
            cy="30"
            r="4.5"
            fill="#F2F4F8"
            initial={{ y: 16, scale: 0, opacity: 0 }}
            animate={{
              y: [16, -7, 1, 0],
              scale: [0, 1.55, 0.88, 1],
              opacity: 1,
            }}
            transition={{
              duration: 0.44,
              delay: 0.32,
              times: [0, 0.48, 0.78, 1],
              ease: EASE_OUT_EXPO,
            }}
            style={{ transformOrigin: '50px 30px' }}
          />

          {/* Fast diagonal specular glass sheen sweep */}
          <g clipPath={`url(#${clipId})`}>
            <motion.rect
              x="0"
              y="-15"
              width="34"
              height="130"
              fill="rgba(255,255,255,0.18)"
              transform="skewX(-22)"
              initial={{ x: -110 }}
              animate={{ x: 140 }}
              transition={{ duration: 0.44, delay: 0.42, ease: EASE_SMOOTH }}
            />
          </g>
        </g>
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

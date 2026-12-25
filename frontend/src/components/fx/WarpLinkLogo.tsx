import { motion } from 'motion/react';

interface WarpLinkLogoProps {
  size?: number;
  animated?: boolean;
  className?: string;
}

/**
 * Clean flat vector WarpLink monogram (matches v0.9.0 desktop aesthetic).
 */
export function WarpLinkLogo({ size = 24, animated = false, className = '' }: WarpLinkLogoProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 100 100"
      fill="none"
      className={className}
      aria-label="WarpLink"
    >
      {animated ? (
        <motion.rect
          x="4"
          y="4"
          width="92"
          height="92"
          rx="24"
          fill="#181C26"
          stroke="rgba(255,255,255,0.14)"
          strokeWidth="2.5"
          initial={{ scale: 0.88, opacity: 0 }}
          animate={{ scale: 1, opacity: 1 }}
          transition={{ duration: 0.4, ease: [0.25, 1, 0.5, 1] }}
        />
      ) : (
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
      )}

      {animated ? (
        <>
          <motion.path
            d="M22 31 L35 70 L50 45 L65 70 L78 31"
            stroke="#4C82FB"
            strokeWidth="11"
            strokeLinecap="butt"
            strokeLinejoin="round"
            initial={{ pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{
              pathLength: { duration: 0.9, delay: 0.12, ease: [0.22, 1, 0.36, 1] },
              opacity: { duration: 0.16, delay: 0.12 },
            }}
          />
          <motion.path
            d="M22 31 L35 70 L50 45 L65 70 L78 31"
            stroke="#4C82FB"
            strokeWidth="11"
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.25, delay: 0.95 }}
          />
        </>
      ) : (
        <path
          d="M22 31 L35 70 L50 45 L65 70 L78 31"
          stroke="#4C82FB"
          strokeWidth="11"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}

      {animated ? (
        <motion.circle
          cx="50"
          cy="30"
          r="4.2"
          fill="#F2F4F8"
          initial={{ scale: 0, opacity: 0 }}
          animate={{ scale: [0, 1.35, 1], opacity: 1 }}
          transition={{ duration: 0.45, delay: 0.9, ease: [0.16, 1, 0.3, 1] }}
        />
      ) : (
        <circle cx="50" cy="30" r="4" fill="#F2F4F8" />
      )}
    </svg>
  );
}

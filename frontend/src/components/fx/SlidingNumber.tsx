import { AnimatePresence, motion } from 'motion/react';

interface SlidingNumberProps {
  value: number | string;
  suffix?: string;
  className?: string;
}

/**
 * Motion Primitives-inspired vertical sliding numeric readout in Geist Mono.
 */
export function SlidingNumber({ value, suffix = '', className = '' }: SlidingNumberProps) {
  const str = String(value);
  return (
    <span className={`inline-flex items-baseline font-mono tabular-nums ${className}`}>
      {str.split('').map((ch, idx) => (
        <span key={`${idx}-${str.length}`} className="relative inline-block overflow-hidden h-[1.2em] leading-[1.2em]">
          <AnimatePresence mode="popLayout" initial={false}>
            <motion.span
              key={ch}
              initial={{ y: '75%', opacity: 0 }}
              animate={{ y: '0%', opacity: 1 }}
              exit={{ y: '-75%', opacity: 0 }}
              transition={{ type: 'spring', stiffness: 440, damping: 32 }}
              className="inline-block"
            >
              {ch}
            </motion.span>
          </AnimatePresence>
        </span>
      ))}
      {suffix && <span className="ml-0.5 text-[0.82em] opacity-70">{suffix}</span>}
    </span>
  );
}

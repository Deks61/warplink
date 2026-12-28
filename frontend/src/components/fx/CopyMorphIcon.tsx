import { type ReactNode } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { Check, Copy } from 'lucide-react';
import { SPRING_TACTILE } from './motionTokens';

interface CopyMorphIconProps {
  copied: boolean;
  idleIcon?: ReactNode;
  className?: string;
}

/**
 * Design Spells-style icon morph between idle Copy (or custom icon) and green Check.
 */
export function CopyMorphIcon({ copied, idleIcon, className = 'w-4 h-4' }: CopyMorphIconProps) {
  return (
    <span className="relative inline-flex items-center justify-center">
      <AnimatePresence mode="wait" initial={false}>
        {copied ? (
          <motion.span
            key="check"
            initial={{ scale: 0.5, opacity: 0, rotate: 18 }}
            animate={{ scale: 1, opacity: 1, rotate: 0 }}
            exit={{ scale: 0.5, opacity: 0, rotate: -18 }}
            transition={SPRING_TACTILE}
            className="inline-flex items-center justify-center text-[#46C46E]"
          >
            <Check className={className} />
          </motion.span>
        ) : (
          <motion.span
            key="idle"
            initial={{ scale: 0.6, opacity: 0, rotate: -18 }}
            animate={{ scale: 1, opacity: 1, rotate: 0 }}
            exit={{ scale: 0.6, opacity: 0, rotate: 18 }}
            transition={SPRING_TACTILE}
            className="inline-flex items-center justify-center"
          >
            {idleIcon ?? <Copy className={className} />}
          </motion.span>
        )}
      </AnimatePresence>
    </span>
  );
}

import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { WarpLinkLogo } from './WarpLinkLogo';

interface SplashScreenProps {
  ready: boolean;
  onComplete: () => void;
}

const SPLASH_DURATION_MS = 2500;
const STATUS_STEPS = [
  'Запуск WarpLink…',
  'Подключение к сети…',
  'Проверка устройств…',
  'Готово',
];

/**
 * Calm, refined 2.5s desktop launch screen (no rainbow halos or grids).
 */
export function SplashScreen({ ready, onComplete }: SplashScreenProps) {
  const [visible, setVisible] = useState(true);
  const [minElapsed, setMinElapsed] = useState(false);
  const [stepIdx, setStepIdx] = useState(0);

  useEffect(() => {
    const prefersReduced =
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if (prefersReduced) {
      const t = window.setTimeout(() => {
        setMinElapsed(true);
        setVisible(false);
      }, 220);
      return () => window.clearTimeout(t);
    }

    const s1 = window.setTimeout(() => setStepIdx(1), 650);
    const s2 = window.setTimeout(() => setStepIdx(2), 1350);
    const s3 = window.setTimeout(() => setStepIdx(3), 2050);
    const done = window.setTimeout(() => setMinElapsed(true), SPLASH_DURATION_MS);

    return () => {
      window.clearTimeout(s1);
      window.clearTimeout(s2);
      window.clearTimeout(s3);
      window.clearTimeout(done);
    };
  }, []);

  useEffect(() => {
    if (minElapsed && ready) {
      setVisible(false);
    } else if (minElapsed) {
      const fallback = window.setTimeout(() => setVisible(false), 500);
      return () => window.clearTimeout(fallback);
    }
  }, [minElapsed, ready]);

  useEffect(() => {
    if (!visible) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' || e.key === ' ' || e.key === 'Enter') {
        setVisible(false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [visible]);

  return (
    <AnimatePresence onExitComplete={onComplete}>
      {visible && (
        <motion.div
          key="warplink-splash"
          onClick={() => setVisible(false)}
          initial={{ opacity: 1 }}
          exit={{ opacity: 0, scale: 1.015 }}
          transition={{ duration: 0.3, ease: [0.25, 1, 0.5, 1] }}
          className="fixed inset-0 z-[100] bg-[#0E1014] flex flex-col items-center justify-center cursor-pointer select-none"
        >
          <div className="relative flex items-center justify-center">
            <motion.div
              aria-hidden
              className="absolute -inset-6 rounded-full bg-[#4C82FB]/20 blur-2xl"
              initial={{ opacity: 0, scale: 0.7 }}
              animate={{ opacity: [0, 0.7, 0.35], scale: [0.7, 1.1, 1] }}
              transition={{ duration: 1.6, ease: [0.22, 1, 0.36, 1] }}
            />
            <motion.div layoutId="warplink-brand-logo" className="relative z-10">
              <WarpLinkLogo size={96} animated />
            </motion.div>
          </div>

          <motion.div
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.45, delay: 0.55, ease: [0.25, 1, 0.5, 1] }}
            className="mt-6 text-[28px] font-semibold tracking-tight text-[#F2F4F8]"
          >
            WarpLink
          </motion.div>

          <div className="mt-8 w-56 space-y-2.5">
            <div className="h-[3px] w-full rounded-full bg-white/[0.08] overflow-hidden">
              <motion.div
                className="h-full rounded-full bg-[#4C82FB]"
                initial={{ width: '0%' }}
                animate={{ width: '100%' }}
                transition={{ duration: SPLASH_DURATION_MS / 1000 - 0.1, ease: [0.22, 1, 0.36, 1] }}
              />
            </div>
            <div className="flex items-center justify-between text-[12px] text-[#7D8596]">
              <AnimatePresence mode="wait">
                <motion.span
                  key={stepIdx}
                  initial={{ opacity: 0, y: 3 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, y: -3 }}
                  transition={{ duration: 0.14 }}
                >
                  {STATUS_STEPS[stepIdx]}
                </motion.span>
              </AnimatePresence>
              <span className="text-[#5A6173]">Esc</span>
            </div>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

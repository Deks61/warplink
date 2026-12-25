import { useEffect, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { WarpLinkLogo } from './WarpLinkLogo';

interface SplashScreenProps {
  /** Whether backend snapshot is loaded (still waits at least MIN_DURATION_MS). */
  ready: boolean;
  onComplete: () => void;
}

const SPLASH_DURATION_MS = 2500;
const BRAND = 'WarpLink';
const STATUS_STEPS = [
  'Инициализация ядра…',
  'Подготовка Radmin узла…',
  'Запуск туннеля и FX…',
  'Готово к подключению',
];

/**
 * 2.5-second cinematic splash screen combining:
 * - motion-primitives GlowEffect (rotating multi-accent halo)
 * - SVG pathLength draw-in via WarpLinkLogo
 * - react-bits BlurText (load-triggered letter reveal) + CSS ShinyText sheen
 * - layoutId="warplink-brand-logo" morph into the main titlebar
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
      }, 250);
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
      // Never block user longer than +600ms if backend is slow
      const fallback = window.setTimeout(() => setVisible(false), 600);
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
          exit={{ opacity: 0, scale: 1.03, filter: 'blur(10px)' }}
          transition={{ duration: 0.45, ease: [0.22, 1, 0.36, 1] }}
          className="fixed inset-0 z-[100] bg-void flex flex-col items-center justify-center cursor-pointer select-none overflow-hidden"
        >
          {/* Subtle architectural grid */}
          <div className="hud-grid-bg absolute inset-0 opacity-70" aria-hidden />

          {/* Ambient expanding rings */}
          <motion.div
            aria-hidden
            className="absolute w-52 h-52 rounded-full border border-white/10"
            initial={{ scale: 0.55, opacity: 0 }}
            animate={{ scale: 2.35, opacity: [0, 0.35, 0] }}
            transition={{ duration: 2.1, delay: 0.45, ease: [0.16, 1, 0.3, 1] }}
          />
          <motion.div
            aria-hidden
            className="absolute w-44 h-44 rounded-full border border-emerald/25"
            initial={{ scale: 0.5, opacity: 0 }}
            animate={{ scale: 2.0, opacity: [0, 0.5, 0] }}
            transition={{ duration: 1.9, delay: 0.9, ease: [0.16, 1, 0.3, 1] }}
          />

          {/* Centerpiece logo + motion-primitives GlowEffect */}
          <div className="relative flex items-center justify-center">
            <motion.div
              aria-hidden
              className="absolute -inset-8 rounded-full blur-2xl"
              style={{
                background:
                  'conic-gradient(from 0deg, #ff6363, #6366f1, #3ecf8e, #ff6363)',
              }}
              initial={{ opacity: 0, scale: 0.6, rotate: 0 }}
              animate={{ opacity: [0, 0.52, 0.32], scale: [0.6, 1.18, 1.02], rotate: 240 }}
              transition={{ duration: 2.4, ease: [0.22, 1, 0.36, 1] }}
            />
            <motion.div layoutId="warplink-brand-logo" className="relative z-10 drop-shadow-2xl">
              <WarpLinkLogo size={108} animated />
            </motion.div>
          </div>

          {/* react-bits BlurText brand reveal + ShinyText sheen */}
          <div className="mt-7 flex items-center justify-center gap-[1px]">
            {BRAND.split('').map((ch, idx) => (
              <motion.span
                key={idx}
                initial={{ opacity: 0, y: 12, filter: 'blur(8px)' }}
                animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
                transition={{
                  duration: 0.48,
                  delay: 0.55 + idx * 0.055,
                  ease: [0.16, 1, 0.3, 1],
                }}
                className="shiny-text text-[32px] font-bold tracking-tight"
              >
                {ch}
              </motion.span>
            ))}
          </div>

          <motion.div
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.45, delay: 1.05 }}
            className="mt-2 text-[11px] font-mono uppercase tracking-[0.22em] text-mute"
          >
            Low-Latency P2P • Co-op Streaming
          </motion.div>

          {/* Progress bar + live step status */}
          <div className="mt-9 w-64 space-y-2.5">
            <div className="h-[2px] w-full rounded-full bg-white/[0.08] overflow-hidden">
              <motion.div
                className="h-full rounded-full bg-gradient-to-r from-crimson via-indigo to-emerald"
                initial={{ width: '0%' }}
                animate={{ width: '100%' }}
                transition={{ duration: SPLASH_DURATION_MS / 1000 - 0.1, ease: [0.22, 1, 0.36, 1] }}
              />
            </div>
            <div className="flex items-center justify-between text-[10.5px] font-mono text-ash">
              <AnimatePresence mode="wait">
                <motion.span
                  key={stepIdx}
                  initial={{ opacity: 0, y: 4 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, y: -4 }}
                  transition={{ duration: 0.18 }}
                  className={stepIdx === STATUS_STEPS.length - 1 ? 'text-emerald' : 'text-mute'}
                >
                  {STATUS_STEPS[stepIdx]}
                </motion.span>
              </AnimatePresence>
              <span>Клик — пропустить</span>
            </div>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

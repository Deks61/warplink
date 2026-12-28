import { useEffect, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { CheckCircle2 } from 'lucide-react';
import { WarpLinkLogo } from './WarpLinkLogo';
import { SlidingNumber } from './SlidingNumber';
import { EASE_OUT_EXPO, EASE_SMOOTH, SPRING_GENTLE, SPRING_TACTILE } from './motionTokens';

interface SplashScreenProps {
  ready: boolean;
  version?: string;
  onDismiss: () => void;
}

const SPLASH_DURATION_MS = 2500;
const BRAND_LETTERS = 'WarpLink'.split('');
const STATUS_STEPS = [
  'Запуск ядра…',
  'Подключение к сети…',
  'Проверка устройств…',
  'Готово',
];

/**
 * Calm, refined 2.5s desktop launch screen (60fps.design + Ripplix choreography).
 * Note: Parent (App.tsx) owns <AnimatePresence> so layoutId="warplink-brand-logo"
 * FLIP-morphs cleanly into the titlebar on exit.
 */
export function SplashScreen({ ready, version, onDismiss }: SplashScreenProps) {
  const [minElapsed, setMinElapsed] = useState(false);
  const [stepIdx, setStepIdx] = useState(0);
  const dismissedRef = useRef(false);

  const dismiss = () => {
    if (dismissedRef.current) return;
    dismissedRef.current = true;
    onDismiss();
  };

  useEffect(() => {
    const prefersReduced =
      typeof window !== 'undefined' &&
      window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if (prefersReduced) {
      const t = window.setTimeout(() => {
        setMinElapsed(true);
        dismiss();
      }, 220);
      return () => window.clearTimeout(t);
    }

    const s1 = window.setTimeout(() => setStepIdx(1), 650);
    const s2 = window.setTimeout(() => setStepIdx(2), 1350);
    const s3 = window.setTimeout(() => setStepIdx(3), 2020);
    const done = window.setTimeout(() => setMinElapsed(true), SPLASH_DURATION_MS);

    return () => {
      window.clearTimeout(s1);
      window.clearTimeout(s2);
      window.clearTimeout(s3);
      window.clearTimeout(done);
    };
  }, []);

  useEffect(() => {
    if (!minElapsed) return;
    if (ready) {
      dismiss();
      return;
    }
    const fallback = window.setTimeout(dismiss, 500);
    return () => window.clearTimeout(fallback);
  }, [minElapsed, ready]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' || e.key === ' ' || e.key === 'Enter') {
        dismiss();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const isDone = stepIdx === STATUS_STEPS.length - 1;
  const tagText = version ? `${version} · LOW-LATENCY P2P` : 'LOW-LATENCY P2P CO-OP';

  return (
    <motion.div
      key="warplink-splash"
      onClick={dismiss}
      initial={{ opacity: 1 }}
      exit={{ opacity: 0, scale: 1.035, filter: 'blur(6px)' }}
      transition={{ duration: 0.34, ease: EASE_OUT_EXPO }}
      className="fixed inset-0 z-[100] bg-[#0E1014] flex flex-col items-center justify-center cursor-pointer select-none overflow-hidden"
    >
      {/* Calm breathing sapphire ambient depth */}
      <motion.div
        aria-hidden
        className="pointer-events-none absolute w-[520px] h-[520px] rounded-full bg-[#4C82FB]/[0.14] blur-[96px]"
        initial={{ opacity: 0, scale: 0.72 }}
        animate={{ opacity: [0, 0.9, 0.55], scale: [0.72, 1.08, 1] }}
        transition={{ duration: 1.9, ease: EASE_SMOOTH }}
      />

      {/* Emblem stage: optical aperture rings + sonar ignition + shared-element logo */}
      <div className="relative flex items-center justify-center w-[210px] h-[210px]">
        {/* Outer counter-rotating optical ring (192px) */}
        <motion.svg
          aria-hidden
          width={192}
          height={192}
          viewBox="0 0 192 192"
          fill="none"
          className="absolute pointer-events-none"
          initial={{ opacity: 0, scale: 0.82, rotate: -24 }}
          animate={{ opacity: [0, 0.9, 0.5], scale: 1, rotate: -110 }}
          transition={{
            opacity: { duration: 1.2, ease: EASE_SMOOTH },
            scale: { duration: 0.85, ease: EASE_OUT_EXPO },
            rotate: { duration: 6, ease: 'linear' },
          }}
        >
          <circle
            cx="96"
            cy="96"
            r="93"
            stroke="rgba(255,255,255,0.08)"
            strokeWidth="1"
            strokeDasharray="18 22 6 18"
          />
          <circle
            cx="96"
            cy="96"
            r="93"
            stroke="rgba(76,130,251,0.32)"
            strokeWidth="1"
            strokeDasharray="34 260"
            strokeLinecap="round"
          />
        </motion.svg>

        {/* Inner rotating optical ring (156px) */}
        <motion.svg
          aria-hidden
          width={156}
          height={156}
          viewBox="0 0 156 156"
          fill="none"
          className="absolute pointer-events-none"
          initial={{ opacity: 0, scale: 0.82, rotate: 18 }}
          animate={{ opacity: [0, 1, 0.55], scale: 1, rotate: 145 }}
          transition={{
            opacity: { duration: 1.1, delay: 0.08, ease: EASE_SMOOTH },
            scale: { duration: 0.8, delay: 0.08, ease: EASE_OUT_EXPO },
            rotate: { duration: 5.5, ease: 'linear' },
          }}
        >
          <circle
            cx="78"
            cy="78"
            r="75"
            stroke="rgba(255,255,255,0.1)"
            strokeWidth="1"
            strokeDasharray="8 16"
          />
          <circle
            cx="78"
            cy="78"
            r="75"
            stroke="rgba(108,160,255,0.45)"
            strokeWidth="1.2"
            strokeDasharray="48 240"
            strokeLinecap="round"
          />
        </motion.svg>

        {/* Sonar ignition ring fired right as the logo nexus dot pops */}
        <motion.div
          aria-hidden
          className="pointer-events-none absolute w-[108px] h-[108px] rounded-[28px] border border-[#4C82FB]/60"
          initial={{ opacity: 0, scale: 0.85 }}
          animate={{ opacity: [0, 0.55, 0], scale: [0.85, 1.9, 1.98] }}
          transition={{ duration: 0.78, delay: 0.95, ease: EASE_OUT_EXPO }}
        />

        {/* Shared-element logo FLIP target */}
        <motion.div
          layoutId="warplink-brand-logo"
          transition={SPRING_GENTLE}
          className="relative z-10"
        >
          <WarpLinkLogo size={104} animated />
        </motion.div>
      </div>

      {/* Staggered kinetic wordmark */}
      <div className="mt-2 flex items-center text-[30px] font-semibold tracking-tight text-[#F2F4F8]">
        {BRAND_LETTERS.map((ch, idx) => (
          <motion.span
            key={`${ch}-${idx}`}
            className="inline-block"
            initial={{ opacity: 0, y: 14, filter: 'blur(6px)' }}
            animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
            transition={{
              duration: 0.48,
              delay: 0.58 + idx * 0.032,
              ease: EASE_OUT_EXPO,
            }}
          >
            {ch}
          </motion.span>
        ))}
      </div>

      {/* Subtitle tag with subtle tracking contraction */}
      <motion.div
        initial={{ opacity: 0, letterSpacing: '0.26em' }}
        animate={{ opacity: 1, letterSpacing: '0.16em' }}
        transition={{ duration: 0.65, delay: 0.92, ease: EASE_OUT_EXPO }}
        className="mt-1.5 text-[11px] font-mono uppercase text-[#7D8596]"
      >
        {tagText}
      </motion.div>

      {/* GPU-composited progress track + live stepper */}
      <div className="mt-9 w-60 space-y-2.5">
        <div className="relative h-[3px] w-full rounded-full bg-white/[0.08] overflow-visible">
          <div className="absolute inset-0 rounded-full overflow-hidden">
            <motion.div
              className="h-full w-full rounded-full bg-[#4C82FB] origin-left wl-shimmer-bar"
              initial={{ scaleX: 0 }}
              animate={{ scaleX: 1 }}
              transition={{ duration: SPLASH_DURATION_MS / 1000 - 0.12, ease: EASE_SMOOTH }}
            />
          </div>
          <motion.span
            aria-hidden
            className="absolute top-1/2 -translate-y-1/2 -ml-1 w-2 h-2 rounded-full bg-[#9FC0FF] shadow-[0_0_10px_2px_rgba(76,130,251,0.7)]"
            initial={{ left: '0%', opacity: 0 }}
            animate={{ left: '100%', opacity: [0, 1, 1, 0.35] }}
            transition={{ duration: SPLASH_DURATION_MS / 1000 - 0.12, ease: EASE_SMOOTH }}
          />
        </div>

        <div className="flex items-center justify-between text-[12px] text-[#7D8596]">
          <div className="min-w-0 flex items-center gap-1.5">
            <AnimatePresence mode="wait">
              <motion.span
                key={stepIdx}
                initial={{ opacity: 0, y: 4, filter: 'blur(3px)' }}
                animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
                exit={{ opacity: 0, y: -4, filter: 'blur(3px)' }}
                transition={{ duration: 0.16, ease: EASE_OUT_EXPO }}
                className={isDone ? 'text-[#46C46E] font-medium' : undefined}
              >
                {STATUS_STEPS[stepIdx]}
              </motion.span>
            </AnimatePresence>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <AnimatePresence mode="wait" initial={false}>
              {isDone ? (
                <motion.span
                  key="done-icon"
                  initial={{ scale: 0.4, opacity: 0, rotate: -20 }}
                  animate={{ scale: 1, opacity: 1, rotate: 0 }}
                  exit={{ scale: 0.4, opacity: 0 }}
                  transition={SPRING_TACTILE}
                  className="text-[#46C46E]"
                >
                  <CheckCircle2 className="w-3.5 h-3.5" />
                </motion.span>
              ) : (
                <motion.span
                  key="step-num"
                  initial={{ opacity: 0 }}
                  animate={{ opacity: 1 }}
                  exit={{ opacity: 0 }}
                  className="font-mono text-[11px] text-[#6B7280] flex items-center"
                >
                  <SlidingNumber value={stepIdx + 1} />
                  <span>/{STATUS_STEPS.length}</span>
                </motion.span>
              )}
            </AnimatePresence>
            <span className="text-[11px] text-[#5A6173] px-1.5 py-0.5 rounded bg-white/[0.04] border border-white/[0.06]">
              Esc
            </span>
          </div>
        </div>
      </div>
    </motion.div>
  );
}

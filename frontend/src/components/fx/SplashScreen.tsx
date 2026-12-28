import { useEffect, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'motion/react';
import { WarpLinkLogo } from './WarpLinkLogo';
import { EASE_OUT_EXPO } from './motionTokens';

interface SplashScreenProps {
  ready: boolean;
  version?: string;
  onDismiss: () => void;
}

type SplashPhase = 'drop' | 'morph' | 'wordmark';

const MORPH_AT_MS = 240;
const WORDMARK_AT_MS = 760;
const SPLASH_DURATION_MS = 1650;

const WARP_LETTERS = 'Warp'.split('');
const LINK_LETTERS = 'Link'.split('');
const SPARK_ANGLES = [-150, -90, -30, 30, 90, 150];

/**
 * Playful ~1.65s elastic morph launch animation (Discord / 60fps.design style).
 * Zero rings, zero progress bar, zero loading text.
 * Parent (App.tsx) owns <AnimatePresence> so layoutId="warplink-brand-logo"
 * slingshots directly into the titlebar emblem on exit.
 */
export function SplashScreen({ ready, onDismiss }: SplashScreenProps) {
  const [phase, setPhase] = useState<SplashPhase>('drop');
  const [minElapsed, setMinElapsed] = useState(false);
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
      }, 200);
      return () => window.clearTimeout(t);
    }

    const t1 = window.setTimeout(() => setPhase('morph'), MORPH_AT_MS);
    const t2 = window.setTimeout(() => setPhase('wordmark'), WORDMARK_AT_MS);
    const done = window.setTimeout(() => setMinElapsed(true), SPLASH_DURATION_MS);

    return () => {
      window.clearTimeout(t1);
      window.clearTimeout(t2);
      window.clearTimeout(done);
    };
  }, []);

  useEffect(() => {
    if (!minElapsed) return;
    if (ready) {
      dismiss();
      return;
    }
    const fallback = window.setTimeout(dismiss, 350);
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

  const isMorphed = phase !== 'drop';
  const isWordmark = phase === 'wordmark';

  return (
    <motion.div
      key="warplink-splash"
      onClick={dismiss}
      initial={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.26, ease: EASE_OUT_EXPO }}
      className="fixed inset-0 z-[100] bg-[#0E1014] flex items-center justify-center cursor-pointer select-none overflow-hidden"
    >
      {/* Reactive impact spotlight (no rings) */}
      <motion.div
        aria-hidden
        className="pointer-events-none absolute w-[420px] h-[280px] rounded-full bg-[#4C82FB]/20 blur-[92px]"
        initial={{ scale: 0.3, scaleX: 1, opacity: 0 }}
        animate={
          phase === 'drop'
            ? { scale: 0.35, scaleX: 1, opacity: 0.25 }
            : phase === 'morph'
            ? { scale: 1.15, scaleX: 1, opacity: 0.9 }
            : { scale: 1.05, scaleX: 1.55, opacity: 0.72 }
        }
        transition={{ type: 'spring', stiffness: 260, damping: 24, mass: 0.9 }}
      />

      {/* Center lockup row */}
      <div className="relative flex items-center justify-center">
        {/* Impact micro-sparks burst right as the dot lands and inflates */}
        <AnimatePresence>
          {isMorphed && (
            <div className="pointer-events-none absolute left-1/2 top-1/2 z-0" aria-hidden>
              {SPARK_ANGLES.map((deg, idx) => {
                const rad = (deg * Math.PI) / 180;
                const dist = idx % 2 === 0 ? 68 : 56;
                const tx = Math.cos(rad) * dist;
                const ty = Math.sin(rad) * dist;
                return (
                  <motion.span
                    key={deg}
                    className="absolute -left-[5px] -top-[1.5px] w-[10px] h-[3px] rounded-full"
                    style={{
                      backgroundColor: idx % 2 === 0 ? '#7EB0FF' : '#F2F4F8',
                      rotate: deg,
                    }}
                    initial={{ x: 0, y: 0, scale: 1, opacity: 1 }}
                    animate={{ x: tx, y: ty, scale: 0, opacity: 0 }}
                    transition={{ duration: 0.36, ease: EASE_OUT_EXPO }}
                  />
                );
              })}
            </div>
          )}
        </AnimatePresence>

        {/* Shared-element morphing emblem: dot drop -> elastic squircle -> glides left */}
        <motion.div
          layout
          layoutId="warplink-brand-logo"
          transition={{
            layout: { type: 'spring', stiffness: 360, damping: 24, mass: 0.85 },
          }}
          className="relative z-10 shrink-0 flex items-center justify-center"
        >
          {!isMorphed ? (
            <motion.div
              key="warp-drop-dot"
              initial={{ y: -150, scaleX: 0.7, scaleY: 1.45, opacity: 0.85 }}
              animate={{
                y: [-150, 6, 0],
                scaleX: [0.7, 1.65, 1.4],
                scaleY: [1.45, 0.45, 0.6],
                opacity: 1,
              }}
              transition={{
                duration: MORPH_AT_MS / 1000,
                times: [0, 0.78, 1],
                ease: [0.45, 0, 0.9, 1],
              }}
              className="w-[22px] h-[22px] rounded-full bg-[#4C82FB] shadow-[0_0_22px_6px_rgba(108,160,255,0.65)]"
            />
          ) : (
            <motion.div
              key="warp-morph-badge"
              initial={{ scale: 0.24, y: 0, rotate: -12, borderRadius: 48 }}
              animate={
                isWordmark
                  ? {
                      scale: [1, 1.06, 1],
                      y: 0,
                      rotate: [0, -5, 2, 0],
                      borderRadius: 24,
                    }
                  : {
                      scale: 1,
                      y: [0, -14, 0],
                      rotate: [-12, 6, 0],
                      borderRadius: 24,
                    }
              }
              transition={
                isWordmark
                  ? {
                      duration: 0.48,
                      delay: 0.14,
                      times: [0, 0.4, 0.75, 1],
                      ease: EASE_OUT_EXPO,
                    }
                  : {
                      scale: { type: 'spring', stiffness: 420, damping: 18, mass: 0.85 },
                      y: { duration: 0.42, times: [0, 0.45, 1], ease: EASE_OUT_EXPO },
                      rotate: { duration: 0.44, times: [0, 0.55, 1], ease: EASE_OUT_EXPO },
                      borderRadius: { duration: 0.3 },
                    }
              }
              className="w-[96px] h-[96px] overflow-hidden shadow-[0_18px_50px_-12px_rgba(76,130,251,0.45)]"
            >
              <WarpLinkLogo size={96} animated />
            </motion.div>
          )}
        </motion.div>

        {/* Logo-to-wordmark spring reveal */}
        <AnimatePresence initial={false}>
          {isWordmark && (
            <motion.div
              key="warp-wordmark"
              initial={{ width: 0, marginLeft: 0, opacity: 0 }}
              animate={{ width: 'auto', marginLeft: 18, opacity: 1 }}
              exit={{ width: 0, marginLeft: 0, opacity: 0 }}
              transition={{ type: 'spring', stiffness: 380, damping: 26, mass: 0.85 }}
              className="overflow-hidden whitespace-nowrap flex items-center text-[38px] font-bold tracking-tight leading-none py-2 pr-1"
            >
              {WARP_LETTERS.map((ch, idx) => (
                <motion.span
                  key={`w-${idx}`}
                  className="inline-block text-[#F2F4F8]"
                  initial={{ opacity: 0, y: 20, x: -12, rotate: -7, scale: 0.85 }}
                  animate={{ opacity: 1, y: 0, x: 0, rotate: 0, scale: 1 }}
                  transition={{
                    type: 'spring',
                    stiffness: 480,
                    damping: 20,
                    delay: idx * 0.026,
                  }}
                >
                  {ch}
                </motion.span>
              ))}
              {LINK_LETTERS.map((ch, idx) => {
                const i = WARP_LETTERS.length + idx;
                return (
                  <motion.span
                    key={`l-${idx}`}
                    className="inline-block text-[#6CA0FF]"
                    initial={{ opacity: 0, y: 20, x: -12, rotate: -7, scale: 0.85 }}
                    animate={{ opacity: 1, y: 0, x: 0, rotate: 0, scale: 1 }}
                    transition={{
                      type: 'spring',
                      stiffness: 480,
                      damping: 20,
                      delay: i * 0.026,
                    }}
                  >
                    {ch}
                  </motion.span>
                );
              })}
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </motion.div>
  );
}

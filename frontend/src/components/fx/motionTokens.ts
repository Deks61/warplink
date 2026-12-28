/**
 * Centralized motion physics tokens for WarpLink.
 * Calibrated for crisp 60fps desktop interactions (spring physics, zero sluggish drift).
 */
export const EASE_OUT_EXPO = [0.16, 1, 0.3, 1] as const;
export const EASE_SMOOTH = [0.22, 1, 0.36, 1] as const;

/** Sliding pills, active rails, tab transitions */
export const SPRING_SNAPPY = {
  type: 'spring' as const,
  stiffness: 520,
  damping: 36,
  mass: 0.8,
};

/** Tactile buttons, icon morphs, toggle thumb */
export const SPRING_TACTILE = {
  type: 'spring' as const,
  stiffness: 460,
  damping: 28,
  mass: 0.7,
};

/** Modals, popovers, drawers, toasts */
export const SPRING_MODAL = {
  type: 'spring' as const,
  stiffness: 400,
  damping: 32,
  mass: 0.85,
};

/** Splash logo FLIP handoff, card reveals, view entry */
export const SPRING_GENTLE = {
  type: 'spring' as const,
  stiffness: 280,
  damping: 28,
  mass: 1,
};

export const STAGGER_FAST = 0.045;
export const STAGGER_CARDS = 0.06;

export const staggerContainer = (delay = 0) => ({
  hidden: {},
  show: {
    transition: {
      staggerChildren: STAGGER_FAST,
      delayChildren: delay,
    },
  },
});

export const staggerItem = {
  hidden: { opacity: 0, y: 10, scale: 0.985 },
  show: {
    opacity: 1,
    y: 0,
    scale: 1,
    transition: SPRING_GENTLE,
  },
};

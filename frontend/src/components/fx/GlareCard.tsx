import { type MouseEvent, type ReactNode, useRef } from 'react';
import { motion, useMotionTemplate, useMotionValue, useSpring } from 'motion/react';

interface GlareCardProps {
  children: ReactNode;
  className?: string;
  glareColor?: string;
  tilt?: boolean;
  /** Optional stagger entrance delay (seconds) for Bento grid cards. */
  delay?: number;
}

/**
 * Liquid Glass card (Apple + Raycast inspired):
 * - multi-layer translucent backdrop blur
 * - subtle iridescent top specular edge on hover
 * - dual-layer mouse-tracking light reflection
 * - optional subtle 3D perspective tilt & staggered entrance
 */
export function GlareCard({
  children,
  className = '',
  glareColor = 'rgba(255, 255, 255, 0.085)',
  tilt = true,
  delay = 0,
}: GlareCardProps) {
  const ref = useRef<HTMLDivElement | null>(null);
  const mx = useMotionValue(-320);
  const my = useMotionValue(-320);
  const rxRaw = useMotionValue(0);
  const ryRaw = useMotionValue(0);
  const rx = useSpring(rxRaw, { stiffness: 260, damping: 24 });
  const ry = useSpring(ryRaw, { stiffness: 260, damping: 24 });

  const glareBg = useMotionTemplate`radial-gradient(360px circle at ${mx}px ${my}px, ${glareColor}, transparent 68%)`;
  const rimGlow = useMotionTemplate`radial-gradient(220px circle at ${mx}px ${my}px, rgba(255, 255, 255, 0.14), transparent 70%)`;

  function onMove(e: MouseEvent<HTMLDivElement>) {
    const el = ref.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    mx.set(x);
    my.set(y);
    if (tilt) {
      const px = (x / rect.width) * 2 - 1;
      const py = (y / rect.height) * 2 - 1;
      rxRaw.set(-py * 1.4);
      ryRaw.set(px * 1.4);
    }
  }

  function onLeave() {
    mx.set(-320);
    my.set(-320);
    rxRaw.set(0);
    ryRaw.set(0);
  }

  return (
    <motion.div
      ref={ref}
      onMouseMove={onMove}
      onMouseLeave={onLeave}
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.34, delay, ease: [0.16, 1, 0.3, 1] }}
      style={tilt ? { rotateX: rx, rotateY: ry, transformPerspective: 1000 } : undefined}
      className="group relative liquid-glass rounded-2xl overflow-hidden transition-colors duration-300 hover:border-white/[0.16]"
    >
      {/* Subtle iridescent top specular edge */}
      <div
        aria-hidden
        className="liquid-specular pointer-events-none absolute top-0 left-5 right-5 h-px opacity-25 group-hover:opacity-100 transition-opacity duration-300 z-20"
      />
      {/* Ambient cursor wash */}
      <motion.div
        aria-hidden
        className="pointer-events-none absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity duration-300 z-0"
        style={{ background: glareBg }}
      />
      {/* Tight crisp glass highlight */}
      <motion.div
        aria-hidden
        className="pointer-events-none absolute inset-0 opacity-0 group-hover:opacity-60 transition-opacity duration-300 z-0"
        style={{ background: rimGlow, mixBlendMode: 'overlay' }}
      />
      <div className={`relative z-10 ${className}`}>{children}</div>
    </motion.div>
  );
}

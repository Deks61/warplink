import { type MouseEvent, type ReactNode, useRef } from 'react';
import { motion, useMotionTemplate, useMotionValue, useSpring } from 'motion/react';

interface GlareCardProps {
  children: ReactNode;
  className?: string;
  glareColor?: string;
  tilt?: boolean;
}

/**
 * React Bits GlareHover + subtle TiltedCard combined into one Spatial Obsidian surface.
 */
export function GlareCard({
  children,
  className = '',
  glareColor = 'rgba(255, 255, 255, 0.08)',
  tilt = true,
}: GlareCardProps) {
  const ref = useRef<HTMLDivElement | null>(null);
  const mx = useMotionValue(-300);
  const my = useMotionValue(-300);
  const rxRaw = useMotionValue(0);
  const ryRaw = useMotionValue(0);
  const rx = useSpring(rxRaw, { stiffness: 260, damping: 24 });
  const ry = useSpring(ryRaw, { stiffness: 260, damping: 24 });

  const glareBg = useMotionTemplate`radial-gradient(320px circle at ${mx}px ${my}px, ${glareColor}, transparent 70%)`;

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
      rxRaw.set(-py * 1.6);
      ryRaw.set(px * 1.6);
    }
  }

  function onLeave() {
    mx.set(-300);
    my.set(-300);
    rxRaw.set(0);
    ryRaw.set(0);
  }

  return (
    <motion.div
      ref={ref}
      onMouseMove={onMove}
      onMouseLeave={onLeave}
      style={tilt ? { rotateX: rx, rotateY: ry, transformPerspective: 1000 } : undefined}
      className="group relative hud-card rounded-xl overflow-hidden transition-colors duration-200 hover:border-hairlineStrong"
    >
      <motion.div
        aria-hidden
        className="pointer-events-none absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity duration-300 z-0"
        style={{ background: glareBg }}
      />
      <div className={`relative z-10 ${className}`}>{children}</div>
    </motion.div>
  );
}

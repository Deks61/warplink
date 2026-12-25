import { type ReactNode, useId } from 'react';

interface ElectricBorderProps {
  children: ReactNode;
  active?: boolean;
  color?: 'crimson' | 'emerald' | 'indigo';
  className?: string;
}

const COLOR_MAP = {
  crimson: { stroke: '#ff6363', glow: 'rgba(255, 99, 99, 0.35)' },
  emerald: { stroke: '#3ecf8e', glow: 'rgba(62, 207, 142, 0.32)' },
  indigo: { stroke: '#6366f1', glow: 'rgba(99, 102, 241, 0.32)' },
};

/**
 * React Bits-inspired ElectricBorder using an SVG turbulence displacement stroke.
 */
export function ElectricBorder({
  children,
  active = true,
  color = 'emerald',
  className = '',
}: ElectricBorderProps) {
  const uid = useId().replace(/:/g, '');
  const palette = COLOR_MAP[color];

  return (
    <div className={`relative rounded-xl ${className}`}>
      {active && (
        <>
          <svg
            aria-hidden
            className="pointer-events-none absolute -inset-[2px] h-[calc(100%+4px)] w-[calc(100%+4px)] overflow-visible z-10"
          >
            <defs>
              <filter id={`eb-${uid}`} x="-12%" y="-12%" width="124%" height="124%">
                <feTurbulence
                  type="turbulence"
                  baseFrequency="0.025"
                  numOctaves="2"
                  seed="3"
                  result="turb"
                >
                  <animate
                    attributeName="baseFrequency"
                    dur="4.5s"
                    values="0.02;0.045;0.02"
                    repeatCount="indefinite"
                  />
                </feTurbulence>
                <feDisplacementMap
                  in="SourceGraphic"
                  in2="turb"
                  scale="2.6"
                  xChannelSelector="R"
                  yChannelSelector="G"
                />
              </filter>
            </defs>
            <rect
              x="2"
              y="2"
              width="calc(100% - 4px)"
              height="calc(100% - 4px)"
              rx="12"
              ry="12"
              fill="none"
              stroke={palette.stroke}
              strokeOpacity="0.85"
              strokeWidth="1.25"
              filter={`url(#eb-${uid})`}
            />
          </svg>
          <div
            aria-hidden
            className="pointer-events-none absolute inset-0 rounded-xl opacity-80"
            style={{ boxShadow: `0 0 28px -8px ${palette.glow}, inset 0 0 18px -10px ${palette.glow}` }}
          />
        </>
      )}
      <div className="relative z-0">{children}</div>
    </div>
  );
}

const PALETTE = [
  { bg: '#3A4D7A', fg: '#E6EEFF' },
  { bg: '#2F5D50', fg: '#E0F7EF' },
  { bg: '#5B4278', fg: '#EFE6FF' },
  { bg: '#6E4A36', fg: '#FFF0E6' },
  { bg: '#2E566E', fg: '#E3F4FF' },
  { bg: '#6B3D54', fg: '#FFE8F2' },
];

export function initialsFor(name: string): string {
  const clean = (name || 'PC').trim();
  const parts = clean.split(/[\s_-]+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  return clean.slice(0, 2).toUpperCase();
}

function colorFor(name: string, accent?: boolean) {
  if (accent) return { bg: '#4C82FB', fg: '#FFFFFF' };
  let h = 0;
  for (let i = 0; i < name.length; i++) {
    h = (h * 31 + name.charCodeAt(i)) >>> 0;
  }
  return PALETTE[h % PALETTE.length];
}

export function Avatar({
  name,
  size = 40,
  online,
  accent = false,
  ringColor = '#12141B',
  muted = false,
}: {
  name: string;
  size?: number;
  online?: boolean;
  accent?: boolean;
  ringColor?: string;
  muted?: boolean;
}) {
  const col = muted ? { bg: '#262B36', fg: '#8E96A8' } : colorFor(name, accent);
  const dotSize = size >= 40 ? 12 : 10;
  return (
    <div className="relative shrink-0" style={{ width: size, height: size }}>
      <div
        className="w-full h-full rounded-full font-semibold flex items-center justify-center shadow-sm select-none"
        style={{
          backgroundColor: col.bg,
          color: col.fg,
          fontSize: Math.max(11, Math.round(size * 0.34)),
        }}
      >
        {initialsFor(name)}
      </div>
      {online !== undefined && (
        <span
          className="absolute -bottom-0.5 -right-0.5 rounded-full"
          style={{
            width: dotSize,
            height: dotSize,
            backgroundColor: online ? '#3BA55D' : '#525866',
            border: `2px solid ${ringColor}`,
          }}
        />
      )}
    </div>
  );
}

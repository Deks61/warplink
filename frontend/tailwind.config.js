/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        void: '#07080a',
        surface: '#0d0e11',
        card: '#101114',
        elevated: '#17191e',
        hairline: '#242728',
        hairlineStrong: '#34383d',
        crimson: '#ff6363',
        crimsonGlow: '#ff8585',
        emerald: '#3ecf8e',
        emeraldDim: '#1f8a5b',
        indigo: '#6366f1',
        amber: '#f59e0b',
        danger: '#ef4444',
        ink: '#f4f4f6',
        body: '#cdcfd5',
        mute: '#8c9099',
        ash: '#5b5f69',
      },
      fontFamily: {
        sans: ['Inter', 'Segoe UI', 'system-ui', 'sans-serif'],
        mono: ['Geist Mono', 'JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
      },
      boxShadow: {
        obsidian: '0 1px 0 0 rgba(255,255,255,0.05) inset, 0 12px 32px -18px rgba(0,0,0,0.85)',
        glass: '0 1px 0 0 rgba(255,255,255,0.08) inset, 0 20px 50px -20px rgba(0,0,0,0.9)',
        glowCrimson: '0 0 24px -6px rgba(255,99,99,0.55)',
        glowEmerald: '0 0 24px -6px rgba(62,207,142,0.5)',
        glowIndigo: '0 0 24px -6px rgba(99,102,241,0.5)',
      },
    },
  },
  plugins: [],
};

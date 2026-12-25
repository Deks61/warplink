/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        rail: '#090a0d',
        canvas: '#0b0c10',
        panel: '#111217',
        elevated: '#16181f',
        borderSubtle: '#23252a',
        borderStrong: '#34343a',
        brand: '#5e6ad2',
        brandHover: '#727df0',
        ok: '#27a644',
        okGlow: '#34d399',
        warn: '#f59e0b',
        danger: '#ef4444',
        textMain: '#f7f8f8',
        textSub: '#d0d6e0',
        textMuted: '#8a8f98',
      },
      fontFamily: {
        sans: ['Inter', 'Segoe UI', 'system-ui', 'sans-serif'],
        mono: ['JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
      },
      boxShadow: {
        card: '0 1px 0 0 rgba(255,255,255,0.04) inset, 0 8px 24px -12px rgba(0,0,0,0.65)',
        glowBrand: '0 0 20px -4px rgba(94,106,210,0.55)',
        glowOk: '0 0 18px -4px rgba(39,166,68,0.5)',
      },
    },
  },
  plugins: [],
};

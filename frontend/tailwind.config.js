/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        rail: '#1e1f22',
        panel: '#2b2d31',
        canvas: '#313338',
        elevated: '#232428',
        borderSubtle: '#3f4147',
        brand: '#5865F2',
        brandHover: '#4752C4',
        ok: '#23a55a',
        warn: '#f0b232',
        danger: '#f23f43',
        textMain: '#f2f3f5',
        textSub: '#dbdee1',
        textMuted: '#949ba4',
      },
      fontFamily: {
        sans: ['Inter', 'Segoe UI', 'system-ui', 'sans-serif'],
        mono: ['JetBrains Mono', 'Cascadia Code', 'Consolas', 'monospace'],
      },
    },
  },
  plugins: [],
};

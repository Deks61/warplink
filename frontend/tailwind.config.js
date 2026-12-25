/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        sidebar: '#0E1014',
        sidebarFoot: '#0B0D11',
        workspace: '#13151B',
        card: '#181B22',
        cardHover: '#20242E',
        accent: '#4C82FB',
        accentHover: '#5D8FFC',
        online: '#3BA55D',
        onlineBright: '#46C46E',
        live: '#E5484D',
        warn: '#E5A00D',
        ink: '#F2F4F8',
        body: '#C5CBD8',
        mute: '#8E96A8',
        ash: '#6A7184',
      },
      fontFamily: {
        sans: ['Inter', 'Segoe UI', 'system-ui', 'sans-serif'],
        mono: ['Geist Mono', 'Cascadia Code', 'Consolas', 'monospace'],
      },
    },
  },
  plugins: [],
};

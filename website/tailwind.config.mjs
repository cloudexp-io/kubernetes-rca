/** @type {import('tailwindcss').Config} */
export default {
  content: ['./src/**/*.{astro,html,js,jsx,md,mdx,svelte,ts,tsx,vue}'],
  theme: {
    extend: {
      colors: {
        // Dark theme backgrounds with depth
        bg: {
          DEFAULT: '#0B0B0F',
          secondary: '#151519',
          tertiary: '#1C1C24',
          card: '#1A1A26',
        },
        // Text colors for dark theme
        ink: {
          DEFAULT: '#FFFFFF',
          light: '#E2E8F0',
          lighter: '#94A3B8',
          muted: '#64748B',
        },
        // Vibrant blue accent - primary brand color
        accent: {
          DEFAULT: '#4F6FFF',
          dark: '#3A52D9',
          light: '#6B88FF',
          lighter: '#E5E9FF',
          50: '#F3F5FF',
          100: '#E5E9FF',
        },
        // Pink/magenta accent
        pink: {
          DEFAULT: '#FF4D8D',
          dark: '#E6336F',
          light: '#FF6BA3',
          lighter: '#FFE5F0',
          50: '#FFF0F6',
        },
        // Purple accent
        purple: {
          DEFAULT: '#9D4EFF',
          dark: '#7F36DB',
          light: '#B57AFF',
          lighter: '#F3E8FF',
          50: '#FAF5FF',
        },
        // Cyan/teal accent
        teal: {
          DEFAULT: '#00D9C0',
          dark: '#00B8A3',
          light: '#33E3CE',
          lighter: '#CCFAF5',
          50: '#F0FFFD',
        },
      },
      fontFamily: {
        sans: [
          'Inter',
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          '"Segoe UI"',
          'Roboto',
          '"Helvetica Neue"',
          'Arial',
          'sans-serif',
        ],
        mono: [
          'ui-monospace',
          'SFMono-Regular',
          '"SF Mono"',
          'Menlo',
          'Consolas',
          '"Liberation Mono"',
          'monospace',
        ],
      },
      fontSize: {
        // Strong heading scale
        display: ['3.5rem', { lineHeight: '1.1', letterSpacing: '-0.02em' }],
        h1: ['2.5rem', { lineHeight: '1.2', letterSpacing: '-0.01em' }],
        h2: ['2rem', { lineHeight: '1.3', letterSpacing: '-0.01em' }],
        h3: ['1.5rem', { lineHeight: '1.4' }],
        h4: ['1.25rem', { lineHeight: '1.5' }],
        // Readable body
        body: ['1rem', { lineHeight: '1.6' }],
        'body-sm': ['0.875rem', { lineHeight: '1.5' }],
      },
      boxShadow: {
        card: '0 4px 24px rgba(0, 0, 0, 0.4)',
        'card-hover': '0 8px 32px rgba(79, 111, 255, 0.25)',
        glow: '0 0 40px rgba(79, 111, 255, 0.4)',
        'glow-pink': '0 0 50px rgba(255, 77, 141, 0.5)',
        'glow-purple': '0 0 45px rgba(157, 78, 255, 0.45)',
        hero: '0 25px 60px -12px rgba(79, 111, 255, 0.4)',
        'inner-glow': 'inset 0 0 20px rgba(79, 111, 255, 0.1)',
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-hero': 'linear-gradient(135deg, #0B0B0F 0%, #1C1C2E 50%, #0B0B0F 100%)',
        'gradient-mesh': 'radial-gradient(at 27% 37%, rgba(79, 111, 255, 0.15) 0px, transparent 50%), radial-gradient(at 97% 21%, rgba(255, 77, 141, 0.12) 0px, transparent 50%), radial-gradient(at 52% 99%, rgba(157, 78, 255, 0.12) 0px, transparent 50%), radial-gradient(at 10% 29%, rgba(0, 217, 192, 0.1) 0px, transparent 50%)',
      },
      animation: {
        gradient: 'gradient 8s ease infinite',
      },
      keyframes: {
        gradient: {
          '0%, 100%': { backgroundPosition: '0% 50%' },
          '50%': { backgroundPosition: '100% 50%' },
        },
      },
      borderRadius: {
        card: '8px',
        button: '6px',
      },
    },
  },
  plugins: [],
};

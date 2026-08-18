import { defineConfig } from 'vite'
import react, { reactCompilerPreset } from '@vitejs/plugin-react'
import legacy from '@vitejs/plugin-legacy'
import babel from '@rolldown/plugin-babel'

// https://vite.dev/config/
export default defineConfig({
  base: '/',
  plugins: [
    react(),
    babel({ presets: [reactCompilerPreset()] }),
    legacy({
      targets: ['chrome >= 63'],
      renderModernChunks: false,
      polyfills: true,
      additionalLegacyPolyfills: [
        'core-js/proposals/global-this',
      ],
    }),
  ],
  build: {
    target: 'es2015',
    cssTarget: 'chrome63',
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:18555',
      },
    },
  },
})

import { defineConfig } from 'vite'
import react, { reactCompilerPreset } from '@vitejs/plugin-react'
import babel from '@rolldown/plugin-babel'

// https://vite.dev/config/
export default defineConfig({
  base: '/',
  plugins: [
    react(),
    babel({ presets: [reactCompilerPreset()] }),
  ],
  css: {
    preprocessorOptions: {
      scss: {
        // Tabler 仍使用 legacy @import 与全局颜色函数，屏蔽其弃用告警
        quietDeps: true,
        silenceDeprecations: ['import', 'global-builtin', 'color-functions'],
      },
    },
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:18555'
      }
    }
  }
})

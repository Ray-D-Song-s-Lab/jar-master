import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import legacy from '@vitejs/plugin-legacy'

// bootswatch 主题 CSS 顶部会 @import Google Fonts；离线/内网环境无法访问，这里在构建时移除，
// 字体回退到主题自带的系统字体栈。
const stripRemoteFonts = {
  postcssPlugin: 'strip-remote-fonts',
  AtRule: {
    import(rule: { params: string; remove: () => void }) {
      if (/fonts\.(googleapis|gstatic)\.com/.test(rule.params)) rule.remove()
    },
  },
}

// https://vite.dev/config/
export default defineConfig({
  base: '/',
  plugins: [
    react(),
    legacy({
      targets: ['chrome >= 63'],
      renderModernChunks: false,
      polyfills: true,
      additionalLegacyPolyfills: [
        'core-js/proposals/global-this',
      ],
    }),
  ],
  css: {
    postcss: { plugins: [stripRemoteFonts] },
  },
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

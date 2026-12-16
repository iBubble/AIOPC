import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';

// Vite 5 构建与本地开发代理配置（后端 Go 主服务监听 127.0.0.1:29130）
export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src'),
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api/': {
        target: 'http://127.0.0.1:29130',
        changeOrigin: true,
      },
      '/media/': {
        target: 'http://127.0.0.1:29130',
        changeOrigin: true,
      },
      '/output/': {
        target: 'http://127.0.0.1:29130',
        changeOrigin: true,
      },
      '/healthz': {
        target: 'http://127.0.0.1:29130',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
    rollupOptions: {
      output: {
        manualChunks: {
          react: ['react', 'react-dom', 'react-router-dom'],
          icons: ['lucide-react'],
        },
      },
    },
  },
});

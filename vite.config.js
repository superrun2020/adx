import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { gzipSync } from 'node:zlib';

function compressedAssets() {
  return {
    name: 'compressed-assets',
    apply: 'build',
    generateBundle(_, bundle) {
      for (const item of Object.values(bundle)) {
        if (!/\.(js|css)$/.test(item.fileName)) continue;
        const source = item.type === 'chunk' ? item.code : item.source;
        if (source.length < 1024) continue;
        this.emitFile({ type:'asset', fileName:item.fileName + '.gz', source:gzipSync(source) });
      }
    }
  };
}

export default defineConfig({
  plugins: [react(), compressedAssets()],
  server: {
    port: 4173,
    proxy: { '/api': 'http://127.0.0.1:4180' }
  },
  build: {
    outDir: 'dist',
    rollupOptions: {
      output: {
        manualChunks(id) {
          const modulePath = id.replaceAll('\\', '/');
          if (!modulePath.includes('/node_modules/')) return;
          if (modulePath.includes('/node_modules/react-dom/') || modulePath.includes('/node_modules/react/') || modulePath.includes('/node_modules/scheduler/')) return 'react';
          if (modulePath.includes('/node_modules/@ant-design/') || modulePath.includes('/node_modules/antd/') || modulePath.includes('/node_modules/rc-') || modulePath.includes('/node_modules/@rc-component/')) return 'antd';
          if (modulePath.includes('/node_modules/dayjs/')) return 'dayjs';
        }
      }
    }
  }
});

import { fileURLToPath } from 'node:url';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [tailwindcss(), svelte()],
  resolve: { alias: { $lib: fileURLToPath(new URL('./src/lib', import.meta.url)) } },
  // CSP hanya mengizinkan berkas dari domain sendiri, jadi aset tidak boleh jadi data: URI.
  build: { assetsInlineLimit: 0 },
  server: { proxy: { '/v1': process.env.API_URL || 'http://127.0.0.1:8080' } },
});

import vue from '@vitejs/plugin-vue'
import { mkdir, readdir, rm, copyFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig, type Plugin } from 'vite'

const repoRoot = fileURLToPath(new URL('..', import.meta.url))
const apiProxyTarget = process.env.VITE_API_PROXY_TARGET ?? 'http://127.0.0.1:8080'
const allowedHosts = [
  'haohao.local',
  ...((process.env.VITE_ALLOWED_HOSTS ?? '')
    .split(',')
    .map((host) => host.trim())
    .filter(Boolean)),
]

function copyMarkdownDocsPlugin(): Plugin {
  return {
    name: 'copy-markdown-docs',
    apply: 'build',
    async closeBundle() {
      const sourceDir = path.join(repoRoot, 'docs')
      const targetDir = path.join(repoRoot, 'backend/web/dist/_docs')
      await rm(targetDir, { recursive: true, force: true })
      await copyMarkdownDocs(sourceDir, targetDir)
    },
  }
}

async function copyMarkdownDocs(sourceDir: string, targetDir: string) {
  const entries = await readdir(sourceDir, { withFileTypes: true })
  await mkdir(targetDir, { recursive: true })

  for (const entry of entries) {
    if (entry.name.startsWith('.')) {
      continue
    }

    const sourcePath = path.join(sourceDir, entry.name)
    const targetPath = path.join(targetDir, entry.name)
    if (entry.isDirectory()) {
      await copyMarkdownDocs(sourcePath, targetPath)
      continue
    }
    if (entry.isFile() && entry.name.endsWith('.md')) {
      await copyFile(sourcePath, targetPath)
    }
  }
}

export default defineConfig({
  plugins: [vue(), copyMarkdownDocsPlugin()],
  server: {
    host: '0.0.0.0',
    port: 5173,
    strictPort: true,
    allowedHosts,
    proxy: {
      '/api': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
      '/openapi.json': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
      '/openapi.yaml': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
      '/openapi-3.0.json': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
      '/openapi-3.0.yaml': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
      '/docs': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
      '/_docs': {
        target: apiProxyTarget,
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: '../backend/web/dist',
    emptyOutDir: true,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: 'vue-core',
              test: /node_modules[\\/](?:@vue|vue|vue-router|pinia|vue-i18n)[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
  },
})

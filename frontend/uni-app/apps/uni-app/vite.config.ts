import { dirname, resolve } from 'node:path'
import { existsSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import {
  createKratosUniPlugin,
  defineConfig,
  loadEnv,
  viteMessage,
  type ConfigEnv,
  type UserConfig,
} from '@liujitcn/kratos-uni-app-core/vite'
const workspaceRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const appRoot = dirname(fileURLToPath(import.meta.url))
const coreRoot = resolve(appRoot, 'node_modules/@liujitcn/kratos-uni-app-core')
const systemRoot = resolve(appRoot, 'node_modules/@liujitcn/kratos-uni-app-system')

function resolveHttpsOptions(env: Record<string, string>, root: string) {
  if (env.VITE_APP_HTTPS !== 'true') return undefined
  const keyPath = resolve(root, env.VITE_APP_HTTPS_KEY || '../../certs/dev-key.pem')
  const certPath = resolve(root, env.VITE_APP_HTTPS_CERT || '../../certs/dev-cert.pem')
  if (!existsSync(keyPath) || !existsSync(certPath)) {
    throw new Error(viteMessage('https_certificate_missing', { keyPath, certPath }))
  }
  return { key: readFileSync(keyPath), cert: readFileSync(certPath) }
}

function resolveEnv(mode: string) {
  const modeEnv = loadEnv(mode, workspaceRoot, '')
  if (mode === 'development-h5') return { ...loadEnv('development', workspaceRoot, ''), ...modeEnv }
  if (mode === 'production-h5') return { ...loadEnv('production', workspaceRoot, ''), ...modeEnv }
  return modeEnv
}

export default defineConfig(({ mode }: ConfigEnv): UserConfig => {
  const env = resolveEnv(mode)
  const devEnv = mode === 'development-h5' ? loadEnv('development', workspaceRoot, '') : env
  const base = env.VITE_APP_BASE_PATH || (mode === 'production-h5' ? '/uni-app/' : '/')
  const httpsOptions = resolveHttpsOptions(env, workspaceRoot)
  const apiProxyOptions = devEnv.VITE_APP_API_URL?.startsWith('https://') ? { secure: false } : {}
  return {
    base,
    envDir: workspaceRoot,
    resolve: {
      preserveSymlinks: true,
      dedupe: ['vue', 'pinia', '@liujitcn/kratos-uni-app-core', '@liujitcn/kratos-uni-app-system'],
      alias: [
        { find: '@', replacement: resolve(coreRoot, 'src') },
        {
          find: /^@system(?=\/|$)(?!\/uni-app-module(?:\/|$))/,
          replacement: resolve(systemRoot, 'src'),
        },
      ],
    },
    define: {
      process: JSON.stringify({ env: {} }),
      global: 'globalThis',
      'import.meta.env.VITE_APP_PORT': JSON.stringify(env.VITE_APP_PORT || ''),
      'import.meta.env.VITE_APP_BASE_PATH': JSON.stringify(base),
      'import.meta.env.VITE_APP_BASE_API': JSON.stringify(env.VITE_APP_BASE_API || ''),
      'import.meta.env.VITE_APP_API_URL': JSON.stringify(env.VITE_APP_API_URL || ''),
      'import.meta.env.VITE_APP_STATIC_API': JSON.stringify(env.VITE_APP_STATIC_API || ''),
      'import.meta.env.VITE_APP_STATIC_URL': JSON.stringify(env.VITE_APP_STATIC_URL || ''),
    },
    optimizeDeps: {
      // 这两个包引用的 .uvue 组件需要交给 uni-app 插件编译。
      exclude: ['@liujitcn/kratos-uni-app-core', '@liujitcn/kratos-uni-app-system'],
    },
    server: {
      host: '0.0.0.0',
      port: Number(env.VITE_APP_PORT || 5004),
      https: httpsOptions,
      proxy: {
        [env.VITE_APP_BASE_API || '/api']: {
          changeOrigin: true,
          target: devEnv.VITE_APP_API_URL,
          ...apiProxyOptions,
        },
        '/events': { changeOrigin: true, target: devEnv.VITE_APP_API_URL, ...apiProxyOptions },
      },
    },
    build: {
      ...(process.env.UNI_OUTPUT_DIR
        ? { outDir: process.env.UNI_OUTPUT_DIR, emptyOutDir: true }
        : {}),
      sourcemap: process.env.NODE_ENV === 'development',
    },
    plugins: [
      createKratosUniPlugin(),
      {
        name: 'edu:h5-picker-dispose',
        enforce: 'pre',
        /** H5 选择器收起动画结束前切换主题或语言会重建组件，旧实例不能再操作已卸载的节点。 */
        transform(code, id) {
          if (!id.endsWith('/@dcloudio/uni-h5/dist-x/uni-h5.es.js')) return
          return code.replace(
            'setTimeout(() => {\n      let $picker = pickerRef.value;',
            'const $picker = pickerRef.value; setTimeout(() => { if (!rootRef.value) return $picker?.remove();',
          )
        },
      },
    ],
  }
})

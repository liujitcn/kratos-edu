import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import test from 'node:test'
import { optimizeDeps, resolveConfig } from 'vite'

test('H5 冷启动能预打包入口依赖并把 uvue 组件留给 uni-app 编译', async (t) => {
  const cacheDir = mkdtempSync(join(tmpdir(), 'edu-h5-'))
  t.after(() => rmSync(cacheDir, { recursive: true, force: true }))
  // uni 插件按当前目录解析宿主入口，与 dev:h5 的工作目录保持一致。
  process.chdir(resolve(import.meta.dirname, '..'))
  process.env.UNI_INPUT_DIR = process.cwd()
  process.env.UNI_PLATFORM = 'h5'
  const config = await resolveConfig({ cacheDir, mode: 'development-h5' }, 'serve')
  const { optimized } = await optimizeDeps(config, true)
  assert.ok(optimized['@manager/uni-app-module'])
  assert.ok(!optimized['@liujitcn/kratos-uni-app-core'])
  assert.ok(!optimized['@liujitcn/kratos-uni-app-system'])
})

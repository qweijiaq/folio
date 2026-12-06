import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  // 加 vue 插件是为了能在 node 环境里直接 import .vue 面板做渲染测试
  // （后台面板的逻辑都在模板与 loading 分支里，纯函数抽取测不到）。
  plugins: [vue()],
  test: {
    include: ['src/**/*.test.js'],
    environment: 'node'
  }
})

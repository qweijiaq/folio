import { expect, test } from '@playwright/test'
import { apiLogin, login, loginHeadersWithIP } from './helpers'

// 多服务商 + 模型列表拉取：/ask 页应列出对齐 reading-notes 的多家服务商，
// 提供「拉取模型列表」按钮，且本地推理服务（Ollama / LM Studio）不要求 API Key。

let ipSeq = 0
function nextIP() {
  ipSeq += 1
  return loginHeadersWithIP(`10.52.7.${ipSeq}`)
}

test.describe('AI 多服务商', () => {
  test('服务商目录覆盖云端与本地，且本地标记正确', async ({ request }) => {
    const token = await apiLogin(request, 'weijia', nextIP())
    const res = await request.get('/api/ai/providers', { headers: { Authorization: `Bearer ${token}` } })
    expect(res.ok()).toBeTruthy()
    const data = await res.json()
    const ids = (data.providers || []).map((p) => p.id)
    for (const id of ['openai', 'openrouter', 'opencode', 'opendesign', 'ollama', 'lmstudio']) {
      expect(ids, `缺少服务商 ${id}`).toContain(id)
    }
    expect(ids.length).toBeGreaterThanOrEqual(12)
    const locals = (data.providers || []).filter((p) => p.local).map((p) => p.id).sort()
    expect(locals).toEqual(['lmstudio', 'ollama'])
  })

  test('无 Key 拉取模型给出可读提示，未知服务商 400', async ({ request }) => {
    const token = await apiLogin(request, 'weijia', nextIP())
    const headers = { Authorization: `Bearer ${token}` }

    const noKey = await request.get('/api/ai/models?provider=openai', { headers })
    expect(noKey.ok()).toBeTruthy()
    expect((await noKey.json()).error).toContain('API Key')

    const bad = await request.get('/api/ai/models?provider=nope', { headers })
    expect(bad.status()).toBe(400)
  })

  test('选本地 Ollama 时不要求 Key 且显示拉取按钮', async ({ page }) => {
    await page.setExtraHTTPHeaders(nextIP())
    await login(page, 'weijia')
    await page.goto('/ask')
    await expect(page.locator('#ask-provider')).toBeVisible()
    // 用键盘选择：12 家超过菜单可视高度，键盘会自行滚动到高亮项，
    // 也不像鼠标点击那样容易被「滚动即关闭」与菜单重定位打断（顺便验证了键盘可达）。
    await page.locator('#ask-provider').focus()
    await page.keyboard.press('Enter') // 打开菜单
    await page.keyboard.press('End') // 跳到最后一个（本地 LM Studio）
    await page.keyboard.press('ArrowUp') // 上移一格 = 本地 Ollama
    await page.keyboard.press('Enter') // 选中
    // 本地服务免 Key：Key 输入框消失，出现「本地推理」说明。
    await expect(page.locator('#ask-key')).toHaveCount(0)
    await expect(page.getByText('本地服务不需要 API Key')).toBeVisible()
    await expect(page.locator('.ask-mode')).toHaveCount(0)
    await page.getByText('高级模型设置').click()
    const selector = page.locator('#ask-model')
    await selector.focus()
    await selector.press('Enter')
    await expect(selector).toHaveAttribute('aria-expanded', 'true')
    await page.keyboard.press('Escape')
    await expect(selector).toBeFocused()
    const fetchButton = page.locator('.ask-fetch-models')
    let unblock
    const gate = new Promise(resolve => { unblock = resolve })
    await page.route('**/api/ai/models?*', async route => {
      await gate
      await route.fulfill({ json: { models: ['mock-local'] } })
    })
    await fetchButton.click()
    try {
      await expect(fetchButton).toBeDisabled()
    } finally {
      unblock()
    }
    await expect(fetchButton).toBeEnabled()
    await expect(selector).toContainText('mock-local')
  })
})

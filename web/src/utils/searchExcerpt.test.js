import { expect, test } from 'vitest'
import { searchExcerpt } from './searchExcerpt'

test('搜索摘要去掉表格分隔和截断的旁批，保留链接文字', () => {
  expect(searchExcerpt('协议 | 编号 | 含义 | | :--- | ---: | | 400 | 参数有误 | | 401 | 未登录 |')).toContain('400 参数有误，401 未登录')
  expect(searchExcerpt('见 [[手册|安装方法]] ^^[先别急…')).toBe('见 安装方法')
  expect(searchExcerpt('^^[备注]先看 [[示例]]')).toBe('先看 示例')
  expect(searchExcerpt('a || b')).toBe('a || b')
})

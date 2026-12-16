import { describe, expect, it } from 'vitest'
import { parseStreamEvent, readEventStream } from './aiStream.js'

describe('parseStreamEvent', () => {
  it('解析 event 与多行 data', () => {
    expect(parseStreamEvent('event: meta\ndata: {"sources":[]}')).toEqual({
      event: 'meta',
      payload: { sources: [] }
    })
    expect(parseStreamEvent('data: {"text":\ndata: "你好"}')).toEqual({
      event: 'message',
      payload: { text: '你好' }
    })
  })

  it('忽略空块与坏 JSON', () => {
    expect(parseStreamEvent('')).toBeNull()
    expect(parseStreamEvent('event: delta')).toBeNull()
    expect(parseStreamEvent('event: delta\ndata: {bad')).toBeNull()
  })
})

describe('readEventStream', () => {
  function streamResponse(chunks) {
    const encoder = new TextEncoder()
    return {
      body: {
        getReader() {
          let index = 0
          return {
            async read() {
              if (index >= chunks.length) return { done: true, value: undefined }
              return { done: false, value: encoder.encode(chunks[index++]) }
            }
          }
        }
      }
    }
  }

  it('跨 chunk 拼接并逐个派发事件，兼容 CRLF', async () => {
    const events = []
    const res = streamResponse([
      'event: meta\r\ndata: {"retrieved":2}\r\n\r\n',
      'event: delta\ndata: {"text":"你"}\n\n',
      'event: done\ndata: {"truncated":false}'
    ])
    await readEventStream(res, (event, payload) => events.push([event, payload]))
    expect(events).toEqual([
      ['meta', { retrieved: 2 }],
      ['delta', { text: '你' }],
      ['done', { truncated: false }]
    ])
  })

  it('没有可读流时抛出明确错误', async () => {
    await expect(readEventStream({}, () => {})).rejects.toThrow('当前浏览器不支持流式回答')
  })
})

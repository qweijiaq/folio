<script setup>
import { computed, ref } from 'vue'
import PanelDialog from '../../components/PanelDialog.vue'
import MarkdownView from '../../components/MarkdownView.vue'

const props = defineProps({ content: String })
defineEmits(['close', 'insert'])

let n = 1
while (props.content?.includes('[^' + n + ']')) n++
const groups = [
  ['正文', [
    ['标题', '## 一页纸的尺度'],
    ['文字强调', '**加粗**、*斜体*、~~删除~~、==高亮==', true],
    ['上下标', '水的化学式是 H~2~O，面积单位是 m^2^。', true],
    ['链接', '[Folio 首页](/)', true],
    ['图片', '![图片说明](/folio-mark-v2.svg)'],
    ['引用', '> 文字也需要留白。'],
    ['列表', '1. 收集材料\n2. 整理思路\n   - 核对数据\n   - 补充来源'],
    ['任务列表', '- [x] 整理笔记\n- [ ] 校对初稿', false, '在源码中用 x 标记完成，阅读时只展示进度。']
  ]],
  ['结构', [
    ['提示块', '> [!NOTE]\n> 原始数据按月份汇总。', false, '可将 NOTE 换成 TIP、IMPORTANT、WARNING 或 CAUTION。'],
    ['折叠内容', '<details>\n<summary>查看推导过程</summary>\n\n先代入已知条件，再**合并同类项**。\n\n</details>', false, '标题为纯文本。正文支持 Markdown，使用 <details open> 可默认展开。'],
    ['定义列表', '基线\n: 字符排列时所依据的水平线。'],
    ['表格', '| 纸张 | 宽度 |\n| :--- | ---: |\n| A4 | 210 mm |\n| A5 | 148 mm |'],
    ['分隔线', '---'],
    ['HTML 排版', '按 <kbd>Esc</kbd> 关闭预览。', true, '支持排版标签，过滤脚本、表单、样式和事件。']
  ]],
  ['注释', [
    ['脚注', `正文中的引用[^${n}]。\n\n[^${n}]: 在这里填写出处。`, false, '定义可放在文末，重复使用同一个编号即可再次引用。'],
    ['作者页边批注', '这里是需要批注的段落。\n\n^^[补充说明]', false, '紧跟上一段，单独成段。宽屏阅读时，段落首次进入视野会画出括号、显出手写旁批。窄屏点按段落下的批注编号查看。'],
    ['站内双链', '[[文档标题#章节标题|阅读本节]]', true, '填写完整标题。章节和别名均可省略，例如 [[文档标题]] 或 [[文档标题|别名]]。']
  ]],
  ['互动插图', [
    ['分步演示', '```folio-steps title="浏览器如何处理一次请求"\n发出请求 | 浏览器把地址和请求头发给服务器。\n查询数据 | 服务器找到文章，组装响应。\n显示文章 | 浏览器拿到内容，排版并绘制页面。\n```', false, '每行写一个步骤，用 | 隔开名称与说明。支持 2 到 5 步，名称最多 12 个字。图注可以省略。'],
    ['双图对照', '```folio-compare title="拖动分界线，比较三次独立请求的耗时"\n![同时请求 · 200 ms](/examples/parallel.svg)\n![依次请求 · 600 ms](/examples/serial.svg)\n```', false, '换成两张同尺寸图片，方括号里填写图名。支持站内绝对路径或完整的 HTTP、HTTPS 地址。']
  ]],
  ['代码与图表', [
    ['行内代码', '`const count = 1`', true],
    ['代码块', '```js title="print.js" {2}\nconst pages = 12\nconst sheets = pages / 2\n```', false, '文件名和高亮行均可省略。用 {2,4-6} 指定第 2 行及第 4 到 6 行。'],
    ['行内公式', '勾股定理 $a^2 + b^2 = c^2$。', true],
    ['独立公式', '$$\n\\sum_{i=1}^{n} i = \\frac{n(n+1)}{2}\n$$'],
    ['Mermaid 流程图', '```mermaid\nflowchart LR\n  A[初稿] --> B[校对] --> C[出版]\n```']
  ]]
]
const group = ref(0)
const active = ref(0)
const entries = computed(() => groups[group.value][1])
</script>

<template>
  <PanelDialog title="Markdown 语法帮助" @close="$emit('close')">
    <div class="help-groups" role="group" aria-label="语法分类">
      <button v-for="([label], i) in groups" :key="label" type="button"
        :aria-pressed="group === i" @click="group = i; active = 0">{{ label }}</button>
    </div>
    <div v-for="([name, source, inline, hint], i) in entries" :key="name">
      <button class="example-title" type="button" :aria-expanded="active === i"
        @click="active = active === i ? -1 : i">{{ name }} <span aria-hidden="true">{{ active === i ? '−' : '+' }}</span></button>
      <section v-if="active === i" class="example-body" :aria-label="name + '示例'">
        <pre>{{ source }}</pre>
        <p v-if="hint">{{ hint }}</p>
        <MarkdownView v-if="name !== '作者页边批注'" :source="source" />
        <button class="btn btn-ghost btn-sm" type="button" @click="$emit('insert', {source, inline})">插入示例</button>
      </section>
    </div>
  </PanelDialog>
</template>

<style scoped>
.help-groups {
  position: sticky;
  top: calc(-1 * clamp(var(--space-3), 5vw, var(--space-6)));
  background: var(--surface);
  z-index: 1;
  padding-block: var(--space-1);
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-half) var(--space-2);
  margin-block: var(--space-2);
}
.help-groups button, .example-title {
  font: 500 var(--fs-small)/1.6 var(--sans);
  background: transparent;
  border: 0;
  padding: var(--space-1) 0;
  color: var(--ink-soft);
  cursor: pointer;
}
.help-groups button[aria-pressed=true], .help-groups button:hover, .example-title:hover {
  font-weight: 600;
  color: var(--accent-strong);
}
.example-title {
  width: 100%;
  display: flex;
  justify-content: space-between;
  color: var(--ink);
  padding-block: var(--space-compact);
}
.example-title[aria-expanded=true] { font-weight: 650; }
.example-title span { font-family: var(--mono); }
.example-body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); padding-bottom: var(--space-3); }
.example-body pre {
  margin: 0;
  padding: var(--space-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--surface-2);
  font: var(--fs-meta)/1.75 var(--mono);
}
.example-body p { margin: 0; font: var(--fs-small)/1.75 var(--sans); color: var(--ink-soft); }
.example-body .btn { justify-self: end; }
.example-body :deep(.prose) { max-width: 100%; font-size: var(--fs-small); }
.example-body :deep(.prose > :first-child) { margin-block: 0; }
.example-body :deep(.md-image img) { width: var(--space-4); margin: 0; }
</style>

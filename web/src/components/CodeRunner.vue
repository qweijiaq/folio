<script setup>
import { onBeforeUnmount, ref, computed } from 'vue'

// 可运行代码块：在 <iframe sandbox="allow-scripts"> 里执行，绝不给 allow-same-origin，
// 主站 DOM/Cookie 因此不可达。输出经 postMessage 回传，且校验 event.source。
const props = defineProps({
  code: { type: String, required: true },
  lang: { type: String, default: 'js' },
  config: { type: Object, default: () => ({}) }
})

const output = ref([])
const running = ref(false)
const frame = ref(null)
const editable = ref(props.code)

const height = computed(() => Number(props.config.height) || 120)
const timeoutMs = computed(() => Number(props.config.timeoutMs) || 3000)
let timer = null

const supported = computed(() => props.lang === 'js' || props.lang === 'javascript' || props.lang === 'html')

// 沙箱脚本：捕获 console，把日志 postMessage 回主站。不含 allow-same-origin，
// 所以这里不能用 localStorage/cookie，也拿不到主站 window。
function buildSrcdoc(code) {
  const escaped = code.replace(/<\/script>/gi, '<\\/script>')
  return `<!doctype html><html><head><meta charset="utf-8"></head><body>
<script>
(function(){
  var send = function(type, args){ parent.postMessage({__folioRun:true, type:type, args:args}, '*') }
  var fmt = function(v){ try { return typeof v === 'object' ? JSON.stringify(v) : String(v) } catch(e){ return String(v) } }
  ['log','warn','error','info'].forEach(function(level){
    var orig = console[level] ? console[level].bind(console) : function(){}
    console[level] = function(){ send(level, Array.prototype.map.call(arguments, fmt)); orig.apply(console, arguments) }
  })
  window.onerror = function(msg){ send('error', [String(msg)]) }
  try {
${escaped}
  } catch(e){ send('error', [e && e.message ? e.message : String(e)]) }
  send('done', [])
})()
<\/script></body></html>`
}

function onMessage(event) {
  if (!frame.value || event.source !== frame.value.contentWindow) return
  const data = event.data || {}
  if (!data.__folioRun) return
  if (data.type === 'done') {
    running.value = false
    if (timer) clearTimeout(timer)
    return
  }
  const prefix = data.type === 'warn' ? '⚠ ' : data.type === 'error' ? '✕ ' : ''
  output.value.push(prefix + (data.args || []).join(' '))
}

function run() {
  output.value = []
  running.value = true
  if (timer) clearTimeout(timer)
  // 重新挂载 iframe（srcdoc 相同不会重跑，必须重建）。
  const src = buildSrcdoc(editable.value)
  if (frame.value) {
    frame.value.srcdoc = src
  }
  // 超时销毁：防死循环。
  timer = setTimeout(() => {
    if (running.value) {
      output.value.push('✕ 运行超时（超过 ' + timeoutMs.value + 'ms），已终止')
      running.value = false
      if (frame.value) frame.value.srcdoc = '<!doctype html><html></html>'
    }
  }, timeoutMs.value + 500)
}

function stop() {
  running.value = false
  if (timer) clearTimeout(timer)
  if (frame.value) frame.value.srcdoc = '<!doctype html><html></html>'
}

onBeforeUnmount(() => {
  stop()
  if (typeof window !== 'undefined') window.removeEventListener('message', onMessage)
})
if (typeof window !== 'undefined') window.addEventListener('message', onMessage)
</script>

<template>
  <div class="code-runner">
    <div class="code-runner-bar">
      <span class="code-runner-lang">{{ lang }}</span>
      <span class="code-runner-actions">
        <button type="button" class="btn btn-sm btn-primary" :disabled="!supported" @click="run">{{ running ? '重跑' : '运行' }}</button>
        <button v-if="running" type="button" class="btn btn-sm" @click="stop">停止</button>
      </span>
    </div>
    <textarea v-model="editable" class="code-runner-editor" spellcheck="false" :rows="Math.min(16, editable.split('\n').length || 4)"></textarea>
    <p v-if="!supported" class="code-runner-unsupported">暂不支持 {{ lang }}，仅支持在浏览器中可运行的 JS / HTML。</p>
    <div v-show="output.length" class="code-runner-output" :style="{ maxHeight: height + 'px' }">
      <p v-for="(line, i) in output" :key="i">{{ line }}</p>
    </div>
    <iframe
      ref="frame"
      class="code-runner-frame"
      sandbox="allow-scripts"
      title="代码运行沙箱"
      aria-hidden="true"
    ></iframe>
  </div>
</template>

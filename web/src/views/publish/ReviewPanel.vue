<script setup>
// AI 审校结果面板：问题列表、修改建议、标题/摘要/标签建议。
// 契约：读写共享的 provide('publishModel') 模型；审校请求本身仍在壳层
// （头部按钮触发，参数与时机不变）。
import { inject } from 'vue'
import { toast } from '../../stores/toast'
import { applyEdits } from './parse'

const model = inject('publishModel')

function applyAllEdits() {
  model.rawMarkdown = model.revisedMarkdown || applyEdits(model.rawMarkdown, model.edits)
  toast('已应用修改，可以继续预览或再次审校')
}

function useSuggestions() {
  if (model.suggestedTitle && !model.title.trim()) model.title = model.suggestedTitle
  if (model.suggestedAbstract && !model.abstract.trim()) model.abstract = model.suggestedAbstract
  if (model.suggestedTags.length) {
    model.tagsText = [...new Set([...model.tags, ...model.suggestedTags])].slice(0, 6).join('、')
  }
  toast('已填入可用的标题、摘要和标签')
}
</script>

<template>
  <section v-if="model.issues.length || model.edits.length" class="publish-panel">
    <h2>3. AI 审校结果</h2>
    <div v-if="model.issues.length">
      <h3>发现的问题</h3>
      <ul class="publish-issues">
        <li v-for="(issue, index) in model.issues" :key="index">{{ issue }}</li>
      </ul>
    </div>
    <div v-if="model.edits.length">
      <h3>修改建议</h3>
      <div v-for="(edit, index) in model.edits" :key="index" class="publish-edit">
        <p><strong>{{ edit.reason || '建议修改' }}</strong></p>
        <p class="publish-edit-find">原文：{{ edit.find }}</p>
        <p class="publish-edit-replace">改为：{{ edit.replace }}</p>
      </div>
      <button class="btn btn-primary btn-sm" type="button" @click="applyAllEdits">应用全部修改</button>
    </div>
    <div v-if="model.suggestedTitle || model.suggestedAbstract || model.suggestedTags.length" class="publish-suggest">
      <h3>标题 / 摘要 / 标签建议</h3>
      <p v-if="model.suggestedTitle">标题：{{ model.suggestedTitle }}</p>
      <p v-if="model.suggestedAbstract">摘要：{{ model.suggestedAbstract }}</p>
      <p v-if="model.suggestedTags.length">标签：{{ model.suggestedTags.join('、') }}</p>
      <button class="btn btn-ghost btn-sm" type="button" @click="useSuggestions">填入空字段</button>
    </div>
  </section>
</template>

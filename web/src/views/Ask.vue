<script setup>
import SectionSwitch from '../components/SectionSwitch.vue'
import { defineAsyncComponent } from 'vue'
import { usePageMeta } from '../composables/usePageMeta'
import { useAiAsk } from '../composables/useAiAsk'
// 进入页面时还没有回答：首条回答出现后再拉取 Markdown 渲染器 chunk。
const MarkdownView = defineAsyncComponent(() => import('../components/MarkdownView.vue'))
import PasswordInput from '../components/PasswordInput.vue'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import SelectBox from '../components/SelectBox.vue'
import '../styles/pages/ask.css'
import '../styles/pages/site-misc.css'

usePageMeta(() => ({ title: '问 AI', description: '用自己的 API Key 向知微知识库提问', noindex: true }))

const {
  CUSTOM_MODEL,
  examples,
  aiMeta,
  rememberKey,
  providerId,
  providers,
  apiKey,
  model,
  customModel,
  question,
  thread,
  contextDoc,
  loading,
  loadingStage,
  providersLoading,
  providersError,
  error,
  threadEl,
  currentProvider,
  isLocalProvider,
  providerOptions,
  modelSelectOptions,
  knowledge,
  hasSavedKey,
  fetchingModels,
  fetchError,
  fetchNote,
  providerName,
  sourceKindLabel,
  citeId,
  sourceUrl,
  isCited,
  onAnswerClick,
  fetchModels,
  onProviderChange,
  clearContext,
  useExample,
  clearKey,
  updateSticky,
  ask,
  stopAsk,
  clearThread
} = useAiAsk()
</script>

<template>
  <div class="page ask-page">
    <SectionSwitch search :keyword="String($route.query.q || '').trim()" />

    <div class="container ask-layout">
      <section class="panel ask-form-panel">
        <header class="panel-head">
          <div class="ask-panel-title">
            <h2>{{ thread.length ? '继续对话' : '向站内内容提问' }}</h2>
            <button v-if="thread.length" class="text-link" type="button" @click="clearThread">清空对话</button>
          </div>
        </header>

        <div v-if="aiMeta" class="ask-coverage">
          <span>{{ knowledge.articles || 0 }} 篇文章 · {{ knowledge.docs || 0 }} 篇文档 · {{ knowledge.help || 0 }} 条站点帮助</span>
          <RouterLink to="/docs">查看知识库</RouterLink>
        </div>

        <div v-if="contextDoc" class="ask-context">
          <Icon name="spark" :size="15" />
          <span>
            正在针对
            <RouterLink :to="`/${contextDoc.kind === 'doc' ? 'docs' : 'articles'}/${contextDoc.id}`">《{{ contextDoc.title }}》</RouterLink>
            提问
          </span>
          <button type="button" class="text-link" @click="clearContext">取消</button>
        </div>

        <form class="ask-form" @submit.prevent="ask">
          <div class="field">
            <label for="ask-question">{{ thread.length ? '继续追问' : '问题' }}</label>
            <textarea
              id="ask-question"
              v-model="question"
              rows="4"
              maxlength="500"
              :placeholder="thread.length ? '基于上面的回答继续问…' : '怎样在这里发布文章？'"
            ></textarea>
            <span class="hint">{{ question.length }} / 500 · 会先从站内内容中检索相关资料</span>
          </div>

          <details v-if="!thread.length" class="example-picker">
            <summary class="disclosure-summary">问题示例<Icon name="chevronDown" :size="14" class="disclosure-arrow" /></summary>
            <div class="ask-examples">
              <button v-for="text in examples" :key="text" type="button" class="text-link" @click="useExample(text)">{{ text }}</button>
            </div>
          </details>

          <details class="disclosure-panel" :open="!hasSavedKey">
            <summary class="disclosure-summary">服务商与密钥<Icon name="chevronDown" class="disclosure-arrow" :size="14" /></summary>
            <div class="disclosure-body">
          <div class="field">
            <label for="ask-provider">服务商</label>
            <SelectBox
              id="ask-provider"
              :model-value="providerId"
              :options="providerOptions"
              :disabled="providersLoading || !providers.length"
              @update:model-value="onProviderChange"
            />
            <span v-if="providersLoading" class="hint">正在加载服务商…</span>
            <span v-else-if="providersError" class="form-error">{{ providersError }}</span>
            <span v-else class="hint">本站不提供 Key。请选择你有账号的服务商，费用由你的账号承担。</span>
          </div>

          <div v-if="!isLocalProvider" class="field">
            <label for="ask-key">{{ currentProvider?.name || '' }} API Key</label>
            <div class="ask-key-row">
              <PasswordInput
                id="ask-key"
                v-model="apiKey"
                autocomplete="off"
                :placeholder="hasSavedKey ? '已保存，可留空直接提问' : (currentProvider?.keyHint || 'sk-...')"
              />
              <button v-if="apiKey || hasSavedKey" class="text-link" type="button" @click="clearKey">清除</button>
            </div>
            <span v-if="hasSavedKey" class="hint ask-key-saved">
              <Icon name="check" :size="13" />
              已保存，可留空提问。勾选「记住 Key」并输入新密钥会覆盖原密钥。
              <a v-if="currentProvider?.consoleURL" :href="currentProvider.consoleURL" target="_blank" rel="noopener noreferrer">获取 Key</a>
            </span>
            <span v-else class="hint">
              默认只在当前标签页使用。
              <a v-if="currentProvider?.consoleURL" :href="currentProvider.consoleURL" target="_blank" rel="noopener noreferrer">获取 Key</a>
            </span>
            <label class="ask-remember">
              <input v-model="rememberKey" type="checkbox" />
              <span>记住 Key，加密保存在本站服务端，可随时清除</span>
            </label>
          </div>

          <div v-else class="field">
            <span class="ask-field-label">本地推理</span>
            <p class="hint">本地服务不需要 API Key，请求会发往服务器本机的推理端口。请确认该服务已在服务器上运行。</p>
          </div>

          <div class="field">
            <details class="disclosure-panel" :open="model === CUSTOM_MODEL">
              <summary class="disclosure-summary">高级模型设置<Icon name="chevronDown" :size="14" class="disclosure-arrow" /></summary>
              <div class="disclosure-body">
                <label for="ask-model">模型</label>
                <div class="ask-model-row">
                  <SelectBox id="ask-model" v-model="model" :options="modelSelectOptions" :disabled="!currentProvider" />
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm ask-fetch-models"
                    :disabled="fetchingModels || !currentProvider"
                    @click="fetchModels"
                  >
                    {{ fetchingModels ? '拉取中…' : '拉取模型列表' }}
                  </button>
                </div>
                <span v-if="fetchError" class="form-error">{{ fetchError }}</span>
                <span v-else-if="fetchNote" class="hint">{{ fetchNote }}</span>
                <input
                  v-if="model === CUSTOM_MODEL"
                  v-model="customModel"
                  class="ask-custom-model"
                  type="text"
                  maxlength="100"
                  placeholder="例如 deepseek-chat"
                  aria-label="自定义模型名称"
                />
              </div>
            </details>
          </div>

            </div>
          </details>
          <p v-if="error" class="form-error">{{ error }}</p>

          <div class="ask-submit-row">
            <button class="btn btn-primary btn-block" type="submit" :disabled="loading || providersLoading || !currentProvider">
              <Icon name="spark" :size="16" />
              {{ loading ? '正在回答…' : thread.length ? '继续提问' : '提问' }}
            </button>
            <button v-if="loading" class="btn btn-ghost btn-sm ask-stop" type="button" @click="stopAsk">停止</button>
          </div>
        </form>
      </section>

      <section class="panel ask-answer-panel">
        <header class="panel-head">
          <div class="ask-panel-title">
            <h2>回答</h2>
            <span v-if="thread.length" class="hint">{{ thread.filter((item) => item.role === 'user').length }} 轮对话</span>
          </div>
          <p v-if="loading">{{ loadingStage }}</p>
          <p v-else-if="thread.length">每轮都会重新检索站内资料。</p>
        </header>

        <div v-if="thread.length" ref="threadEl" class="ask-thread" @scroll.passive="updateSticky">
          <div v-for="(message, index) in thread" :key="index" class="ask-message" :class="`ask-message--${message.role}`">
            <template v-if="message.role === 'user'">
              <div class="ask-user-bubble">{{ message.content }}</div>
            </template>
            <template v-else>
              <div class="ask-answer-meta">
                <span v-if="message.provider">{{ providerName(message.provider) }} · {{ message.model }}</span>
                <span v-if="message.retrieved"> · {{ message.retrieved }} 个来源</span>
              </div>
              <p v-if="message.pending && !message.content" class="muted loading-line">{{ loadingStage || '正在生成回答…' }}</p>
              <div v-if="message.content" class="ask-answer" @click="onAnswerClick">
                <MarkdownView :source="message.content" :citation-count="message.sources?.length || 0"
                  :cite-prefix="`answer-${index}-cite-`" />
              </div>
              <p v-if="message.error" class="form-error">{{ message.error }}</p>
              <section v-if="message.sources?.length" class="ask-sources">
                <h3>引用资料 <span class="hint">正文里的 [n] 可点回这里</span></h3>
                <details
                  v-for="(source, sourceIndex) in message.sources"
                  :id="`answer-${index}-${citeId(sourceIndex + 1)}`"
                  :key="source.ref || sourceIndex"
                  class="ask-source-item"
                  :class="{ 'is-uncited': message.content && !isCited(message, sourceIndex) }"
                >
                  <summary>
                    <span class="badge">{{ sourceKindLabel(source.kind) }}</span>
                    <span class="ask-source-title">{{ source.title }}</span>
                    <span v-if="source.category" class="ask-source-category">{{ source.category }}</span>
                    <Icon name="chevronDown" :size="14" />
                  </summary>
                  <p class="ask-source-excerpt">{{ source.excerpt }}</p>
                  <a :href="sourceUrl(source)" class="text-link">打开原文</a>
                </details>
              </section>
            </template>
          </div>
        </div>

        <p v-else-if="loading" class="muted loading-line">正在检索资料并组织回答…</p>
        <EmptyState
          v-else
          icon="spark"
          title="还没有回答"
          description="输入问题，回答和引用的原文会显示在这里。"
        />
      </section>
    </div>
  </div>
</template>

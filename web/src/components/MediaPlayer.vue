<script setup>
import { ref } from 'vue'
import { formatDuration } from '../utils/format'
import MediaSlider from './MediaSlider.vue'

defineProps({ src: String, poster: String, video: Boolean })
const root = ref(null)
const media = ref(null)
const playing = ref(false)
const duration = ref(0)
const current = ref(0)
const muted = ref(false)
const volume = ref(1)
const speed = ref(1)
const error = ref('')
const canExpand = document.fullscreenEnabled
async function play() {
  error.value = ''
  try {
    await media.value.play()
  } catch (err) {
    if (err.name !== 'AbortError') error.value = '无法播放，请重试或下载原文件。'
  }
}
function seek(seconds) {
  media.value.currentTime = seconds
}
function jumpTo(seconds) {
  seek(Number(seconds) || 0)
  play()
}
function changeVolume(n) {
  media.value.volume = n
  media.value.muted = n === 0
}
function toggleMute() {
  if (!media.value.volume) changeVolume(1)
  else media.value.muted = !media.value.muted
}
function cycleSpeed() {
  const rates = [1, 1.25, 1.5, 2, 0.75]
  speed.value = rates[(rates.indexOf(speed.value) + 1) % rates.length]
  media.value.playbackRate = speed.value
}
async function expand() {
  try {
    if (document.fullscreenElement === root.value) await document.exitFullscreen()
    else await root.value.requestFullscreen()
  } catch {
    error.value = '当前环境无法切换全屏。'
  }
}
defineExpose({ jumpTo, duration })
</script>

<template>
  <div ref="root" class="player">
    <component :is="video ? 'video' : 'audio'" ref="media" :src="src" :poster="poster" playsinline preload="metadata"
      @durationchange="duration = Number.isFinite($event.target.duration) ? $event.target.duration : 0"
      @timeupdate="current = $event.target.currentTime" @play="playing = true" @pause="playing = false"
      @volumechange="volume = $event.target.volume; muted = $event.target.muted"
      @error="error = '无法加载媒体，请下载原文件。'" />
    <div class="player-bar">
      <MediaSlider class="seek" label="播放进度" :max="duration" :value="current" :step="5" :description="formatDuration(current)" @change="seek" />
      <button type="button" class="btn btn-primary btn-sm" @click="playing ? media.pause() : play()">{{ playing ? '暂停' : '播放' }}</button>
      <span>{{ formatDuration(current) }} / {{ formatDuration(duration) }}</span>
      <button type="button" class="text-link" aria-label="切换播放速度" @click="cycleSpeed">{{ speed }}×</button>
      <button type="button" class="text-link" @click="toggleMute">{{ muted || volume === 0 ? '取消静音' : '静音' }}</button>
      <MediaSlider class="volume" label="音量" :max="1" :value="muted ? 0 : volume" :step=".05"
        :description="Math.round((muted ? 0 : volume) * 100) + '%'" @change="changeVolume" />
      <button v-if="video && canExpand" type="button" class="text-link" @click="expand">切换全屏</button>
    </div>
    <p v-if="error" role="status" class="form-error">{{ error }}</p>
  </div>
</template>

<style scoped>
.player { display: flex; flex-direction: column; justify-content: center; width: 100%; min-width: 0; background: var(--surface); }
.player video { width: 100%; min-height: 0; max-height: 60svh; }
.player:fullscreen video { flex: 1; max-height: none; }
.player-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 0 var(--space-2); padding: 0 var(--space-3) var(--space-2); font-size: var(--fs-small); color: var(--ink); font-variant-numeric: tabular-nums; }
.player-bar button { min-height: var(--space-5); }
.seek { flex: 1 0 100%; }
.volume { flex: 0 1 var(--space-10); }
</style>

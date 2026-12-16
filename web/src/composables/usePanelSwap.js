import { computed, ref } from 'vue'

// 新面板隐藏挂载，首批数据就绪后才替换可见面板。
// 只保留当前与目标两个实例，改选时丢弃未完成的目标，忽略迟到的 loaded。
export function usePanelSwap(tab) {
  const visibleTab = ref(tab.value)
  const changing = computed(() => visibleTab.value !== tab.value)
  const panels = computed(() => changing.value ? [visibleTab.value, tab.value] : [tab.value])
  function onPanelLoaded(key) {
    if (key === tab.value) visibleTab.value = key
  }
  return { visibleTab, changing, panels, onPanelLoaded }
}

// 后台列表面板（内容/用户/图片）共享的分页工具。

// 列表每页条数；后端 pageParams 上限 50，此前传 100 会被静默截成 12。
export const LIST_PAGE_SIZE = 20

// 删除后当前页可能被清空：本页只剩这一条且不是第 1 页时，回退一页再刷新。
export async function reloadAfterRemove(list, pageRef, loader) {
  if (list.value.length <= 1 && pageRef.value > 1) await loader(pageRef.value - 1)
  else await loader()
}

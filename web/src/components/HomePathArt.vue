<script setup>
// 首页门面插画：一条「可重访的路径」。
// 虚线路径串起几张纸片节点，终点是一颗会呼吸的星——呼应站标语，
// 用画面代替作者自我介绍，让首屏有记忆点而不是纯文字。
// 动画全部走 CSS：路径缓慢流动 + 节点入场一次 + 终点呼吸；
// prefers-reduced-motion 下静止成一张图。
</script>

<template>
  <svg
    class="home-art"
    viewBox="0 0 760 260"
    role="img"
    aria-label="一条路径把几页纸串起来，通向一颗星"
    fill="none"
  >
    <!-- 路径 -->
    <path
      class="art-road art-road--base"
      d="M30 208 C 150 208, 170 150, 268 148 S 420 152, 470 118 S 600 66, 700 62"
      stroke="var(--line-strong)"
      stroke-width="1.6"
      stroke-dasharray="1 7"
      stroke-linecap="round"
    />
    <path
      class="art-road art-road--flow"
      d="M30 208 C 150 208, 170 150, 268 148 S 420 152, 470 118 S 600 66, 700 62"
      stroke="var(--accent)"
      stroke-width="1.6"
      stroke-dasharray="44 640"
      stroke-linecap="round"
      opacity="0.55"
    />

    <!-- 节点一：起点纸片（立着的书/卡片） -->
    <g class="art-node art-node--1">
      <rect x="18" y="150" width="52" height="66" rx="6" fill="var(--surface)" stroke="var(--line-strong)" stroke-width="1.4" />
      <line x1="30" y1="168" x2="58" y2="168" stroke="var(--accent)" stroke-width="2.4" stroke-linecap="round" />
      <line x1="30" y1="182" x2="54" y2="182" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="30" y1="192" x2="58" y2="192" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="30" y1="202" x2="46" y2="202" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
    </g>

    <!-- 节点二：平放的纸片 -->
    <g class="art-node art-node--2">
      <rect x="228" y="98" width="80" height="46" rx="6" fill="var(--surface)" stroke="var(--line-strong)" stroke-width="1.4" />
      <line x1="242" y1="114" x2="294" y2="114" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="242" y1="124" x2="282" y2="124" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="242" y1="134" x2="290" y2="134" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
    </g>

    <!-- 节点三：小卡 -->
    <g class="art-node art-node--3">
      <rect x="438" y="66" width="64" height="48" rx="6" fill="var(--surface)" stroke="var(--line-strong)" stroke-width="1.4" />
      <line x1="450" y1="82" x2="490" y2="82" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="450" y1="92" x2="482" y2="92" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="450" y1="102" x2="488" y2="102" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
    </g>

    <!-- 终点：星 -->
    <g class="art-node art-node--end">
      <circle cx="706" cy="58" r="26" stroke="var(--accent)" stroke-width="1.4" opacity="0.35" class="art-halo" />
      <path
        d="M706 40 l4.6 12.4 12.4 4.6 -12.4 4.6 -4.6 12.4 -4.6 -12.4 -12.4 -4.6 12.4 -4.6 Z"
        fill="var(--accent)"
        opacity="0.9"
      />
    </g>
  </svg>
</template>


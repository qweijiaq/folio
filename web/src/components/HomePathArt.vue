<script setup>
// 首页门面插画：一条「可重访的路径」。
// 建筑制图感曲线串起三组书笺节点，终点是一颗柔光星标——呼应站标语。
// 动画全部走 CSS：路径流光 + 节点依序轻浮入场 + 终点星环呼吸；
// prefers-reduced-motion 下静止成一幅清雅版画。
</script>

<template>
  <svg
    class="home-art"
    viewBox="0 0 760 250"
    role="img"
    aria-label="一条路径把几页纸串起来，通向一颗星"
    fill="none"
  >
    <defs>
      <filter id="folio-card-shadow" x="-20%" y="-20%" width="140%" height="150%">
        <feDropShadow dx="0" dy="8" stdDeviation="8" flood-color="#181816" flood-opacity="0.08" />
      </filter>
      <linearGradient id="folio-flow-grad" x1="0%" y1="100%" x2="100%" y2="0%">
        <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.2" />
        <stop offset="50%" stop-color="var(--accent)" stop-opacity="0.9" />
        <stop offset="100%" stop-color="var(--accent-strong)" stop-opacity="0.3" />
      </linearGradient>
      <radialGradient id="folio-star-glow" cx="50%" cy="50%" r="50%">
        <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.24" />
        <stop offset="60%" stop-color="var(--accent)" stop-opacity="0.06" />
        <stop offset="100%" stop-color="var(--accent)" stop-opacity="0" />
      </radialGradient>
    </defs>

    <!-- 细微建筑坐标参考弧线 -->
    <path
      d="M46 218 C 170 218, 200 162, 294 156 S 446 154, 496 122 S 618 76, 700 64"
      stroke="var(--line)"
      stroke-width="1"
      opacity="0.55"
    />

    <!-- 主路径虚线 -->
    <path
      class="art-road art-road--base"
      d="M36 202 C 154 202, 178 148, 272 146 S 422 148, 474 114 S 602 66, 700 58"
      stroke="var(--line-strong)"
      stroke-width="1.35"
      stroke-dasharray="2 7"
      stroke-linecap="round"
    />
    <!-- 流光轨迹 -->
    <path
      class="art-road art-road--flow"
      d="M36 202 C 154 202, 178 148, 272 146 S 422 148, 474 114 S 602 66, 700 58"
      stroke="url(#folio-flow-grad)"
      stroke-width="2"
      stroke-dasharray="56 660"
      stroke-linecap="round"
    />

    <!-- 节点一：起点手稿书笺 -->
    <g class="art-node art-node--1" filter="url(#folio-card-shadow)">
      <rect x="26" y="142" width="56" height="72" rx="10" fill="var(--surface-2)" stroke="var(--line)" stroke-width="1" opacity="0.72" />
      <rect x="18" y="136" width="56" height="72" rx="10" fill="var(--surface)" stroke="var(--line)" stroke-width="1.1" />
      <line x1="30" y1="154" x2="54" y2="154" stroke="var(--accent)" stroke-width="2.4" stroke-linecap="round" />
      <line x1="30" y1="169" x2="62" y2="169" stroke="var(--line-strong)" stroke-width="1.4" stroke-linecap="round" opacity="0.75" />
      <line x1="30" y1="179" x2="58" y2="179" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="30" y1="189" x2="48" y2="189" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <circle cx="46" cy="202" r="3" fill="var(--surface)" stroke="var(--accent)" stroke-width="1.4" />
    </g>

    <!-- 节点二：整理中的索引卡 -->
    <g class="art-node art-node--2" filter="url(#folio-card-shadow)">
      <rect x="226" y="90" width="90" height="54" rx="10" fill="var(--surface)" stroke="var(--line)" stroke-width="1.1" />
      <circle cx="242" cy="106" r="3" fill="var(--accent)" opacity="0.75" />
      <line x1="252" y1="106" x2="294" y2="106" stroke="var(--ink-soft)" stroke-width="1.5" stroke-linecap="round" opacity="0.55" />
      <line x1="239" y1="119" x2="302" y2="119" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <line x1="239" y1="129" x2="286" y2="129" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <circle cx="272" cy="144" r="3" fill="var(--surface)" stroke="var(--accent)" stroke-width="1.4" />
    </g>

    <!-- 节点三：沉淀成体系 -->
    <g class="art-node art-node--3" filter="url(#folio-card-shadow)">
      <rect x="444" y="64" width="70" height="52" rx="10" fill="var(--surface-2)" stroke="var(--line)" stroke-width="1" opacity="0.7" />
      <rect x="438" y="58" width="70" height="52" rx="10" fill="var(--surface)" stroke="var(--line)" stroke-width="1.1" />
      <line x1="451" y1="74" x2="478" y2="74" stroke="var(--accent)" stroke-width="2" stroke-linecap="round" opacity="0.85" />
      <line x1="451" y1="86" x2="494" y2="86" stroke="var(--line-strong)" stroke-width="1.4" stroke-linecap="round" opacity="0.65" />
      <line x1="451" y1="96" x2="484" y2="96" stroke="var(--line)" stroke-width="1.4" stroke-linecap="round" />
      <circle cx="474" cy="110" r="3" fill="var(--surface)" stroke="var(--accent)" stroke-width="1.4" />
    </g>

    <!-- 终点：澄明罗盘星 -->
    <g class="art-node art-node--end">
      <circle cx="704" cy="58" r="46" fill="url(#folio-star-glow)" class="art-halo" />
      <circle cx="704" cy="58" r="24" stroke="var(--accent)" stroke-width="1" stroke-dasharray="2 4" opacity="0.4" class="art-ring" />
      <path
        d="M704 40 l4.2 13.8 13.8 4.2 -13.8 4.2 -4.2 13.8 -4.2 -13.8 -13.8 -4.2 13.8 -4.2 Z"
        fill="var(--accent)"
        opacity="0.92"
      />
    </g>
  </svg>
</template>

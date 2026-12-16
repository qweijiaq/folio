// 首帧主题脚本：在 body 解析前同步应用主题，消除 FOUC。
// 与 stores/ui.js / utils/theme.js 保持同一口径：仅保留黑白双态 light ↔ dark，
// localStorage 显式值优先，其次跟随系统；历史值 paper/terminal 兼容映射，非法值回退浅色。
// 注意：本脚本绝不写 localStorage，避免把"从未手动切换过主题"的用户固化在加载时刻的值上。
(function () {
  try {
    var KEY = 'folio.theme';
    var COLORS = { light: '#ffffff', dark: '#0a0a0a' };
    var stored = null;
    try {
      stored = localStorage.getItem(KEY);
    } catch (e) { /* 隐私模式下 localStorage 可能抛错，忽略 */ }
    var prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    if (stored === 'terminal') stored = 'dark';
    if (stored === 'paper') stored = 'light';
    var valid = stored === 'light' || stored === 'dark';
    var theme = valid ? stored : (prefersDark ? 'dark' : 'light');
    document.documentElement.dataset.theme = theme;
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', COLORS[theme] || COLORS.light);
  } catch (e) { /* 任何异常都不应阻塞页面渲染 */ }
})();

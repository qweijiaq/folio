// 首帧主题脚本：在 body 解析前同步应用暗/浅主题，消除 FOUC。
// 与 stores/ui.js 的解析逻辑保持一致：localStorage 显式值优先，其次跟随系统。
// 注意：本脚本绝不写 localStorage，避免把"从未手动切换过主题"的用户固化在加载时刻的值上。
(function () {
  try {
    var KEY = 'folio.theme';
    var stored = null;
    try {
      stored = localStorage.getItem(KEY);
    } catch (e) { /* 隐私模式下 localStorage 可能抛错，忽略 */ }
    var prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    var theme = stored === 'dark' || stored === 'light' ? stored : (prefersDark ? 'dark' : 'light');
    document.documentElement.dataset.theme = theme;
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', theme === 'dark' ? '#1b1917' : '#f6f2ea');
  } catch (e) { /* 任何异常都不应阻塞页面渲染 */ }
})();

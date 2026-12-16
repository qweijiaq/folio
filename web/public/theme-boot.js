// 首帧主题脚本：在 body 解析前同步应用主题，消除 FOUC。
// 与 stores/ui.js / utils/theme.js 保持同一口径：仅保留黑白双态 light ↔ dark，
// localStorage 显式值优先，其次跟随系统；历史值 paper/terminal 兼容映射，非法值回退浅色。
// 注意：仅在用户主动操作时写 localStorage，避免把"从未手动切换过主题"的用户固化在加载时刻的值上。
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
    function apply(value) {
      document.documentElement.dataset.theme = value;
      var meta = document.querySelector('meta[name="theme-color"]');
      if (meta) meta.setAttribute('content', COLORS[value]);
    }
    apply(theme);
    // 路由和用户信息尚未就绪时，直出的按钮也能响应点击与键盘。
    function toggle(event) {
      if (!event.target.closest('[data-boot-theme]')) return;
      var next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
      apply(next);
      try { localStorage.setItem(KEY, next); } catch (e) { /* 仅当前页面生效 */ }
    }
    document.addEventListener('click', toggle);
    document.addEventListener('folio:mounted', function () {
      document.removeEventListener('click', toggle);
    }, { once: true });
  } catch (e) { /* 任何异常都不应阻塞页面渲染 */ }
})();

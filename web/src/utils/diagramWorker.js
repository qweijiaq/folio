import mermaid from 'mermaid'

// 独立线程只产出图像数据，正文不挂载 Mermaid 返回的 DOM 或交互脚本。
self.onmessage = async ({ data: { source, colors } }) => {
  const { ink, soft, paper, tint, accent, font } = colors
  try {
    if (source.length > 24000 || /^\s*---|%%\s*\{/m.test(source)) throw new Error('config')
    mermaid.initialize({
      startOnLoad: false, securityLevel: 'strict', theme: 'base',
      maxEdges: 400, htmlLabels: false,
      themeVariables: {
        fontFamily: font, background: paper, primaryColor: tint, mainBkg: tint,
        primaryTextColor: ink, nodeTextColor: ink, textColor: ink, titleColor: ink,
        primaryBorderColor: soft, nodeBorder: soft, lineColor: soft,
        secondaryColor: paper, tertiaryColor: tint, edgeLabelBackground: paper,
        actorBkg: tint, actorBorder: soft, actorTextColor: ink, signalColor: soft,
        signalTextColor: ink, noteBkgColor: tint, noteTextColor: ink, noteBorderColor: accent,
        pie1: accent, pie2: soft, pie3: tint, pie4: ink, pieLegendTextColor: ink
      }
    })
    const { svg } = await mermaid.render('folio', source)
    self.postMessage(svg)
  } catch {
    self.postMessage(null)
  }
}

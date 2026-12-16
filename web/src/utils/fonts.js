// 字体栈的 JS 侧唯一出处。CSS 侧在 styles/base.css 的 --hand / --serif / --sans，
// 两边无法互相 import，所以这里遵守「双写约定」：三条栈在两边逐字同序，
// 改一处必须同步另一处；fonts.test.js 解析 base.css 做顺序比对，写歪即红。
//
// --hand 的次序按「平台实际装了什么」排，而不是按观感喜好排：
//   Hannotate SC / HanziPen SC / Kaiti SC / STKaiti  macOS 手写与楷体
//   KaiTi / Kaiti                                   Windows 楷体（SimKai）
//   Noto Serif CJK SC / Source Han Serif SC         Linux / Android / 部分 Windows 的思源宋体
//   Songti SC / SimSun                              最后的「类书法衬线」兜底（mac / Windows）
//   Georgia, serif                                  无 CJK 时至少给西文一个衬线
// 关键是 Noto 系排在 Songti 之前：否则非 Mac 会直接落到宋体，手绘气质最先丢。
export const HAND_FONT_STACK =
  '"Hannotate SC", "HanziPen SC", "Kaiti SC", "STKaiti", "KaiTi", "Kaiti", "Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", "SimSun", Georgia, serif'

// 衬线（h3-h6 / 正文长文）：Mac 先拿 Songti，Windows 落到 SimSun 同属宋体家族。
export const SERIF_FONT_STACK =
  '"Songti SC", "STSong", "Noto Serif CJK SC", "Noto Serif SC", "Source Han Serif SC", "Source Han Serif CN", "SimSun", Georgia, serif'

// 无衬线（正文 / 表单 / 注脚）：PingFang → 冬青 → Noto 系（Linux/Android）→ 雅黑（Windows）。
export const SANS_FONT_STACK =
  '"PingFang SC", "Hiragino Sans GB", "Noto Sans CJK SC", "Noto Sans SC", "Source Han Sans SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'

export default HAND_FONT_STACK

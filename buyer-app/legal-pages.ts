import type { Plugin } from 'vite'
import { LEGAL_DRAFT, LEGAL_UPDATED, PRIVACY, TERMS, type LegalDoc } from './src/legal'

// App 首次启动的隐私弹窗（src/androidPrivacy.json）要能打开协议全文，而且不能依赖网络和登录，
// 所以打包 App 时把 src/legal.ts 的内容生成静态页面 static/legal/{terms,privacy}.html 放进安装包。

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

export function legalHTML(doc: LegalDoc): string {
  const sections = doc.sections
    .map((s) => `<h2>${esc(s.h)}</h2>\n${s.p.map((p) => `<p>${esc(p)}</p>`).join('\n')}`)
    .join('\n')
  return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(doc.title)}</title>
<style>
body{margin:0;background:#f6f7f9;color:#1f2329;font:15px/1.7 -apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif}
main{max-width:760px;margin:0 auto;padding:20px 16px 40px}
h1{font-size:20px;margin:0 0 4px}
h2{font-size:15px;margin:20px 0 6px}
p{margin:0 0 8px}
.muted{color:#86909c;font-size:12px}
.draft{background:#fff7e8;color:#d25f00;border-radius:8px;padding:8px 12px;font-size:12px;margin:12px 0}
</style>
</head>
<body>
<main>
<h1>${esc(doc.title)}</h1>
<div class="muted">更新日期：${esc(LEGAL_UPDATED)}</div>
${LEGAL_DRAFT ? '<div class="draft">本文为草稿，正式版本以平台上线时公布的为准。</div>' : ''}
<p>${esc(doc.intro)}</p>
${sections}
</main>
</body>
</html>
`
}

export function legalPages(): Plugin {
  return {
    name: 'legal-pages',
    apply: () => process.env.UNI_PLATFORM === 'app',
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: 'static/legal/terms.html', source: legalHTML(TERMS) })
      this.emitFile({ type: 'asset', fileName: 'static/legal/privacy.html', source: legalHTML(PRIVACY) })
    },
  }
}

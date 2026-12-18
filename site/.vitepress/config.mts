import { defineConfig, type HeadConfig } from 'vitepress'

const SITE_URL = 'https://tdle.hugopandorax.com'
const REPO_URL = 'https://github.com/HugoSkylight/truth-driven-lifecycle-engineering'
const PUBLISHED_DATE = '2026-12-18'

function pagePathFromRelative(relativePath: string): string {
  const clean = relativePath.replace(/\.md$/, '').replace(/(^|\/)index$/, '$1')
  return clean === '' ? '/' : `/${clean}`
}

export default defineConfig({
  title: 'TDLE',
  description:
    'Truth-Driven Lifecycle Engineering (TDLE) — Zero-lock-in Spec-Driven Development (SDD) and AI engineering governance for Claude Code, OpenAI Codex, and OpenCode.',
  cleanUrls: true,
  lastUpdated: true,
  sitemap: {
    hostname: SITE_URL,
  },
  head: [
    ['meta', { name: 'theme-color', content: '#0f766e' }],
    ['meta', { property: 'og:site_name', content: 'TDLE — Truth-Driven Lifecycle Engineering' }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
  ],
  locales: {
    root: {
      label: 'English',
      lang: 'en-US',
      title: 'TDLE — Truth-Driven Lifecycle Engineering',
      description:
        'Zero-lock-in Spec-Driven Development (SDD) and AI engineering governance for Claude Code, OpenAI Codex, and OpenCode.',
      themeConfig: {
        nav: [
          { text: 'Quick Start', link: '/guide/quick-start' },
          { text: 'Progressive Adoption', link: '/guide/progressive-adoption' },
          { text: 'Compare SDD', link: '/compare/sdd-frameworks' },
          { text: 'Skills & CLI', link: '/reference/skills-and-cli' },
          { text: 'FAQ', link: '/faq' },
        ],
        sidebar: [
          {
            text: 'Guide',
            items: [
              { text: 'What is TDLE?', link: '/' },
              { text: '3-Minute Quick Start', link: '/guide/quick-start' },
              { text: 'Progressive 4-Tier Adoption', link: '/guide/progressive-adoption' },
            ],
          },
          {
            text: 'Compare & Reference',
            items: [
              { text: 'TDLE vs Spec Kit / BMAD / OpenSpec', link: '/compare/sdd-frameworks' },
              { text: '16 Skills & CLI Reference', link: '/reference/skills-and-cli' },
              { text: 'FAQ', link: '/faq' },
            ],
          },
        ],
        editLink: {
          pattern: `${REPO_URL}/edit/main/site/:path`,
          text: 'Edit this page on GitHub',
        },
        footer: {
          message: 'Released under the MIT License. Zero Reverse Dependency.',
          copyright: 'Copyright © 2026 Hugo Light (HugoSkylight)',
        },
      },
    },
    zh: {
      label: '简体中文',
      lang: 'zh-CN',
      title: 'TDLE — 事实驱动生命周期开发工程',
      description:
        '面向 Claude Code、OpenAI Codex、OpenCode 的开源零锁定 Spec-Driven Development (SDD) 与 AI 工程治理体系。',
      themeConfig: {
        nav: [
          { text: '快速上手', link: '/zh/guide/quick-start' },
          { text: '四档渐进接入', link: '/zh/guide/progressive-adoption' },
          { text: '框架对比', link: '/zh/compare/sdd-frameworks' },
          { text: '技能与 CLI', link: '/zh/reference/skills-and-cli' },
          { text: 'FAQ', link: '/zh/faq' },
        ],
        sidebar: [
          {
            text: '指南',
            items: [
              { text: '什么是 TDLE？', link: '/zh/' },
              { text: '3 分钟快速上手', link: '/zh/guide/quick-start' },
              { text: '四档渐进接入与 SSOT', link: '/zh/guide/progressive-adoption' },
            ],
          },
          {
            text: '对比与参考',
            items: [
              { text: 'TDLE vs Spec Kit / BMAD / OpenSpec', link: '/zh/compare/sdd-frameworks' },
              { text: '16 技能与 CLI 参考', link: '/zh/reference/skills-and-cli' },
              { text: '常见问题（FAQ）', link: '/zh/faq' },
            ],
          },
        ],
        editLink: {
          pattern: `${REPO_URL}/edit/main/site/:path`,
          text: '在 GitHub 上编辑此页',
        },
        footer: {
          message: '基于 MIT 许可证开源 · 零反向依赖设计',
          copyright: 'Copyright © 2026 Hugo Light (HugoSkylight)',
        },
      },
    },
  },
  themeConfig: {
    siteTitle: 'TDLE',
    search: {
      provider: 'local',
    },
    socialLinks: [{ icon: 'github', link: REPO_URL }],
  },
  transformHead({ pageData }) {
    const heads: HeadConfig[] = []
    const path = pagePathFromRelative(pageData.relativePath)
    const canonical = `${SITE_URL}${path}`
    const isZh = path === '/zh/' || path.startsWith('/zh/')
    const enPath = isZh ? path.replace(/^\/zh(?=\/|$)/, '') || '/' : path
    const zhPath = isZh ? path : `/zh${path === '/' ? '/' : path}`

    const title = pageData.title || 'Truth-Driven Lifecycle Engineering (TDLE)'
    const description =
      pageData.description ||
      (isZh
        ? 'TDLE 是面向 Claude Code、Codex、OpenCode 的零锁定规范驱动开发（SDD）与 AI 工程治理框架。'
        : 'Truth-Driven Lifecycle Engineering (TDLE) is a zero-lock-in Spec-Driven Development (SDD) and AI engineering governance framework for Claude Code, Codex, and OpenCode.')

    heads.push(['link', { rel: 'canonical', href: canonical }])
    heads.push(['link', { rel: 'alternate', hreflang: 'en', href: `${SITE_URL}${enPath}` }])
    heads.push(['link', { rel: 'alternate', hreflang: 'zh-CN', href: `${SITE_URL}${zhPath}` }])
    heads.push(['link', { rel: 'alternate', hreflang: 'x-default', href: `${SITE_URL}${enPath}` }])
    heads.push(['meta', { property: 'og:url', content: canonical }])
    heads.push(['meta', { property: 'og:title', content: title }])
    heads.push(['meta', { property: 'og:description', content: description }])
    heads.push(['meta', { property: 'og:type', content: path === '/' || path === '/zh/' ? 'website' : 'article' }])

    const modified = pageData.lastUpdated
      ? new Date(pageData.lastUpdated).toISOString().slice(0, 10)
      : PUBLISHED_DATE

    const author = {
      '@type': 'Person',
      name: 'Hugo Light',
      alternateName: 'HugoSkylight',
      url: 'https://github.com/HugoSkylight',
    }

    if (path === '/' || path === '/zh/') {
      const softwareSchema = {
        '@context': 'https://schema.org',
        '@type': 'SoftwareApplication',
        name: 'Truth-Driven Lifecycle Engineering (TDLE)',
        alternateName: 'TDLE',
        applicationCategory: 'DeveloperApplication',
        operatingSystem: 'macOS, Linux, Windows',
        license: 'https://opensource.org/licenses/MIT',
        url: SITE_URL,
        codeRepository: REPO_URL,
        sameAs: [REPO_URL],
        description,
        author,
        offers: {
          '@type': 'Offer',
          price: '0',
          priceCurrency: 'USD',
        },
      }
      heads.push(['script', { type: 'application/ld+json' }, JSON.stringify(softwareSchema)])
    } else {
      const articleSchema = {
        '@context': 'https://schema.org',
        '@type': 'TechArticle',
        headline: title,
        description,
        url: canonical,
        inLanguage: isZh ? 'zh-CN' : 'en-US',
        datePublished: PUBLISHED_DATE,
        dateModified: modified,
        author,
        publisher: {
          '@type': 'Organization',
          name: 'Truth-Driven Lifecycle Engineering (TDLE)',
          url: SITE_URL,
          sameAs: [REPO_URL],
        },
        mainEntityOfPage: canonical,
      }
      heads.push(['script', { type: 'application/ld+json' }, JSON.stringify(articleSchema)])
    }

    return heads
  },
})

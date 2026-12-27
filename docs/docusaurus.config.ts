import {themes as prismThemes} from 'prism-react-renderer';
import type {Config} from '@docusaurus/types';
import type * as Preset from '@docusaurus/preset-classic';

const config: Config = {
  title: 'Posta',
  tagline: 'Self-hosted email delivery platform for developers',
  favicon: 'img/favicon.ico',

  future: {
    v4: true,
  },

  url: 'https://docs.goposta.dev',
  baseUrl: '/',

  organizationName: 'goposta',
  projectName: 'posta',

  onBrokenLinks: 'warn',

  i18n: {
    defaultLocale: 'en',
    locales: ['en'],
  },


  // Mermaid powers the architecture diagram, which is the one page where a
  // picture beats a paragraph.
  markdown: {
    mermaid: true,
  },
  themes: ['@docusaurus/theme-mermaid'],

  presets: [
    [
      'classic',
      {
        docs: {
          sidebarPath: './sidebars.ts',
          editUrl: 'https://github.com/goposta/posta/tree/main/docs/',
          routeBasePath: 'docs',
        },
        blog: false,
        theme: {
          customCss: './src/css/custom.css',
        },
      } satisfies Preset.Options,
    ],
  ],

  themeConfig: {
    // Mermaid 13's default theme draws dark boxes on the light page.
    mermaid: {
      theme: {light: 'classic', dark: 'classic-dark'},
    },
    image: 'img/posta-social-card.png',
    colorMode: {
      defaultMode: 'dark',
      respectPrefersColorScheme: true,
    },
    navbar: {
      title: 'Posta',
      logo: {
        alt: 'Posta Logo',
        src: 'img/logo.png',
      },
      items: [
        {
          type: 'docSidebar',
          sidebarId: 'docsSidebar',
          position: 'left',
          label: 'Documentation',
        },
        {
          to: '/docs/sdks/overview',
          label: 'SDKs',
          position: 'left',
        },
        {
          href: 'https://goposta.discourse.group/',
          label: 'Community',
          position: 'right',
        },
        {
          href: 'https://github.com/goposta/posta',
          label: 'GitHub',
          position: 'right',
        },
      ],
    },
    footer: {
      style: 'dark',
      links: [
        {
          title: 'Documentation',
          items: [
            {label: 'Getting Started', to: '/docs/getting-started/introduction'},
            {label: 'SDKs', to: '/docs/sdks/overview'},
          ],
        },
        {
          title: 'Features',
          items: [
            {label: 'Email Sending', to: '/docs/email-sending/single-email'},
            {label: 'Templates', to: '/docs/templates/overview'},
            {label: 'Webhooks', to: '/docs/webhooks/overview'},
          ],
        },
        {
          title: 'More',
          items: [
            {
              label: 'GitHub',
              href: 'https://github.com/goposta/posta',
            },
            {
              label: 'Community',
              href: 'https://goposta.discourse.group/',
            },
            {
              label: 'Website',
              href: 'https://goposta.dev',
            },
          ],
        },
      ],
      copyright: `Copyright © ${new Date().getFullYear()} Jonas Kaninda. Licensed under AGPL-3.0.`,
    },
    prism: {
      theme: prismThemes.github,
      darkTheme: prismThemes.dracula,
      additionalLanguages: ['bash', 'json', 'go', 'php', 'java', 'rust', 'yaml', 'toml'],
    },
  } satisfies Preset.ThemeConfig,
};

export default config;

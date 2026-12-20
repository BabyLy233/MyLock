// @ts-check
import { defineConfig } from 'astro/config';

// https://astro.build/config
export default defineConfig({
  // GitHub Pages 项目站点地址。public/ 下的绝对路径在组件里用 withBase 拼接，
  // 只有打包进 _astro/ 的资源由 Astro 自动加 base。
  site: 'https://BabyLy233.github.io',
  base: '/MyLock',
});

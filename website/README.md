# MyLock 项目站点

MyLock 的介绍与下载站点，用 [Astro](https://astro.build) 生成的纯静态页面，依赖用 pnpm 管理。由 `.github/workflows/pages.yml` 自动部署到 GitHub Pages：https://BabyLy233.github.io/MyLock/

## 开发

需要 Node 22.23.4 或更新版本和 pnpm。

```bash
pnpm install
pnpm dev      # 本地开发，默认 http://localhost:4321
pnpm build    # 生成静态站点到 dist/
pnpm preview  # 预览构建结果
pnpm check    # Astro / TypeScript 类型检查
```

依赖的版本在 `package.json` 里，更新时用 `pnpm update --latest`；`@astrojs/check` 目前尚不支持 TypeScript 7，所以 `typescript` 固定在 6.x。

## 内容来源

站点不另存一份版本号和更新说明，构建时直接读仓库根目录的文件：

- `../mygo.json`：应用名称、当前版本号、GitHub 仓库地址和更新记录文件名；下载链接按版本号拼成
  `https://github.com/<repo>/releases/latest/download/<资产名>`。
- `../CHANGELOG.md`：首页「更新记录」段落显示最近三个版本，跳过 `## Unreleased`。

对应代码在 `src/data/site.ts`（版本、链接、更新记录解析）和 `src/data/downloads.ts`（各平台安装包命名与说明）。发版后这两处不需要改，只要 `mygo.json` 和 `CHANGELOG.md` 已更新，重新构建即可。

## 替换应用截图

截图位置在 `public/screenshots/`。对应文件不存在时页面会显示设计好的占位框；把真实图片放进去并重新构建就会自动换成图片（`src/components/ScreenshotSlot.astro` 在构建时检查文件是否存在）。

| 文件 | 位置 | 建议比例 / 尺寸 |
| --- | --- | --- |
| `hero.png` | 首屏 | 16:10，1600×1000 左右 |
| `store.png` | 界面预览第一张大图 | 16:9，1600×900 左右 |
| `skins.png` | 界面预览 | 16:10，1600×1000 左右 |
| `compat.png` | 界面预览 | 16:10，1600×1000 左右 |

PNG、WebP 都可以，保持相同文件名和路径即可；用 WebP 时把 `public/screenshots/` 里的文件名改成 `.webp`，并同步修改 `src/components/Hero.astro` 和 `src/components/Screenshots.astro` 里的 `src`。

## 主题

默认跟随系统（`prefers-color-scheme`）。顶栏图标按钮按「跟随系统 → 浅色 → 深色」循环，页脚的「外观」可以直接选；选择保存在 `localStorage` 的 `mylock-theme`。颜色 token 在 `src/styles/global.css` 顶部，用 CSS `light-dark()` 定义明暗两套值；`<head>` 里的内联脚本在首屏绘制前写入 `data-theme`，避免闪白。

## 部署

`pnpm build` 输出到 `dist/`，是纯静态文件。推送到 `main` 且改动涉及 `website/`、`mygo.json` 或 `CHANGELOG.md` 时，`.github/workflows/pages.yml` 会重新构建并发布到 GitHub Pages 的 `/MyLock/` 子路径；也可以手动运行该 workflow。仓库设置里的 Pages Source 需要选 GitHub Actions。

因为站点挂在 `/MyLock/` 子路径下，`public/` 里的静态资源（应用图标、favicon、截图）都要用 `src/data/site.ts` 的 `withBase()` 拼接路径；Astro 只会自动给 `_astro/` 打包资源加 `base`。项目改名或改用自定义域名时，同步修改 `astro.config.mjs` 的 `site` 和 `base`。

站点没有运行时依赖 GitHub API；下载链接都指向 `releases/latest/download/`。

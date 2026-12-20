import { existsSync, readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';

function findUp(start: string, marker: string): string {
  let dir = resolve(start);
  for (;;) {
    if (existsSync(resolve(dir, marker))) return dir;
    const parent = dirname(dir);
    if (parent === dir) {
      throw new Error(`找不到 ${marker}（从 ${start} 开始向上查找）`);
    }
    dir = parent;
  }
}

/** 站点项目根目录（website/），用来定位 public 下的截图。 */
export const siteRootPath = findUp(process.cwd(), 'astro.config.mjs');
/** 仓库根目录，版本号和更新记录的唯一来源都在这里。 */
export const repoRoot = findUp(siteRootPath, 'mygo.json');

interface MygoConfig {
  name: string;
  version: string;
  updates: {
    github: string;
    changelog: string;
  };
}

const mygo = JSON.parse(readFileSync(resolve(repoRoot, 'mygo.json'), 'utf8')) as MygoConfig;

export const projectName = mygo.name;
export const version = mygo.version;
export const githubRepo = mygo.updates.github;
export const repoUrl = `https://github.com/${githubRepo}`;
export const releasesUrl = `${repoUrl}/releases`;
export const latestReleaseUrl = `${repoUrl}/releases/latest`;
export const changelogUrl = `${repoUrl}/blob/main/${mygo.updates.changelog}`;
export const noticeUrl = `${repoUrl}/blob/main/third_party/deadlock-mod-manager/NOTICE.md`;
export const thirdPartyNoticesUrl = `${repoUrl}/blob/main/third_party/deadlock-mod-manager/THIRD-PARTY-NOTICES.md`;
export const originalProjectUrl = 'https://github.com/deadlock-mod-manager/deadlock-mod-manager';
export const gamebananaUrl = 'https://gamebanana.com/games/20948';
export const mygoUrl = 'https://github.com/egoist/mygo';

export function downloadUrl(asset: string): string {
  return `${latestReleaseUrl}/download/${asset}`;
}

/**
 * 给 public/ 下的静态资源路径加上站点 base。
 * GitHub Pages 项目站点挂在 /MyLock/ 下，这些绝对路径不会被 Astro 自动加前缀。
 */
export function withBase(path: string): string {
  const base = import.meta.env.BASE_URL.replace(/\/+$/, '');
  return `${base}/${path.replace(/^\/+/, '')}`;
}

export interface ChangelogEntry {
  version: string;
  bullets: string[];
}

/** 读取仓库里的 CHANGELOG.md，按版本段落拆成条目（跳过 Unreleased 与注释）。 */
export function getChangelog(): ChangelogEntry[] {
  const source = readFileSync(resolve(repoRoot, mygo.updates.changelog), 'utf8');
  const entries: ChangelogEntry[] = [];
  let current: ChangelogEntry | null = null;

  for (const line of source.split(/\r?\n/)) {
    const heading = /^##\s+(.+?)\s*$/.exec(line);
    if (heading) {
      const title = heading[1];
      if (/^unreleased$/i.test(title)) {
        current = null;
        continue;
      }
      const versionMatch = /^(\d+\.\d+\.\d+)/.exec(title);
      current = { version: versionMatch ? versionMatch[1] : title, bullets: [] };
      entries.push(current);
      continue;
    }
    if (!current) continue;

    const bullet = /^-\s+(.+)$/.exec(line);
    if (bullet) {
      current.bullets.push(bullet[1].trim());
      continue;
    }
    // 续行并入上一条
    if (/^\s+\S/.test(line) && current.bullets.length > 0) {
      current.bullets[current.bullets.length - 1] += ` ${line.trim()}`;
    }
  }

  return entries;
}

function escapeHtml(value: string): string {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

/** 更新记录只用到了反引号代码与加粗，转义后再替换成标签。 */
export function renderInline(text: string): string {
  return escapeHtml(text)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
}

import type { IconName } from '../lib/icons';
import { downloadUrl, latestReleaseUrl, version } from './site';

export type Arch = 'amd64' | 'arm64';

export interface DownloadItem {
  id: string;
  icon: IconName;
  title: string;
  badge?: string;
  description: string;
  action: string;
  /** 含 {version} 与 {arch} 占位符的 GitHub Release 资产名。 */
  assetTemplate?: string;
  command?: string;
}

export interface OsPanel {
  id: 'windows' | 'linux';
  name: string;
  icon: IconName;
  badge: string;
  note: string;
  items: DownloadItem[];
}

export const archLabels: Record<Arch, string> = {
  amd64: '普通 Intel / AMD 电脑',
  arm64: 'ARM 设备（骁龙本、ARM 服务器等）',
};

export function assetName(template: string, arch: Arch): string {
  return template.replaceAll('{version}', version).replaceAll('{arch}', arch);
}

export function assetHref(template: string, arch: Arch): string {
  return downloadUrl(assetName(template, arch));
}

export const osPanels: OsPanel[] = [
  {
    id: 'windows',
    name: 'Windows',
    icon: 'monitor',
    badge: '真机测试',
    note: 'Windows 是当前唯一经过真机测试的平台。目前没有代码签名，首次运行可能出现 SmartScreen 提示：点「更多信息」→「仍要运行」即可。',
    items: [
      {
        id: 'win-setup',
        icon: 'download',
        title: '安装版',
        badge: '推荐',
        description: '按提示安装，默认装在当前用户目录，不需要管理员权限。',
        action: '下载安装版',
        assetTemplate: 'mylock-setup-{version}-{arch}.exe',
      },
      {
        id: 'win-portable',
        icon: 'package',
        title: '便携版',
        badge: '压缩包',
        description:
          '解压后运行 MyLock.exe。放在 Program Files 这类没有写权限的位置时不能自动更新，请手动下载新版本。',
        action: '下载便携版',
        assetTemplate: 'mylock-{version}-windows-{arch}.tar.gz',
      },
    ],
  },
  {
    id: 'linux',
    name: 'Linux',
    icon: 'terminal',
    badge: '自动测试',
    note: 'Linux 版本可以正常构建并通过自动化测试，但尚未在真实设备上验证。通过 install.sh 或解压到用户可写目录安装的版本可以应用内自动更新。',
    items: [
      {
        id: 'linux-script',
        icon: 'terminal',
        title: '安装脚本',
        badge: '推荐',
        description:
          '装到当前用户目录，不需要 root。脚本检查更新签名时需要 OpenSSL 3.0 或更新版本。',
        action: '复制命令',
        command: `curl -fsSL ${latestReleaseUrl}/download/install.sh | sh`,
      },
      {
        id: 'linux-tar',
        icon: 'package',
        title: '压缩包',
        badge: 'tar.gz',
        description:
          '解压后直接运行 ./mylock。想放进应用菜单，把同一 Release 的 install.sh 放到压缩包旁边，执行 sh install.sh <文件名>。',
        action: '下载压缩包',
        assetTemplate: 'mylock-{version}-linux-{arch}.tar.gz',
      },
      {
        id: 'linux-deb',
        icon: 'package',
        title: 'Debian / Ubuntu 安装包',
        badge: '.deb',
        description:
          '用 sudo apt install ./<文件名> 安装。由包管理器安装的版本随系统升级，不能应用内自更新。',
        action: '下载 .deb',
        assetTemplate: 'mylock_{version}_{arch}.deb',
      },
    ],
  },
];

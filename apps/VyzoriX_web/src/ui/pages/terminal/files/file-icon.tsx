import { Icon, useTheme2, type IconName, type IconSize, type VyzorixTheme } from '@vyzorix/ui';
import { languageForPath } from '@/ui/components/shared/code-block';

export type FileIconTone = 'default' | 'primary' | 'success' | 'info' | 'warning' | 'error';

export interface FileIconSpec {
  icon: IconName;
  tone: FileIconTone;
}

const IMAGE = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'svg', 'ico', 'avif', 'heic', 'heif', 'tif', 'tiff']);
const VIDEO = new Set(['mp4', 'm4v', 'mkv', 'webm', 'mov', 'avi', 'mpg', 'mpeg', '3gp', 'ogv', 'ts']);
const AUDIO = new Set(['mp3', 'wav', 'flac', 'ogg', 'oga', 'm4a', 'aac', 'opus', 'wma', 'aiff']);
const ARCHIVE = new Set(['zip', 'tar', 'gz', 'tgz', 'bz2', 'xz', '7z', 'rar', 'jar', 'apk', 'deb', 'rpm', 'zst']);
const BINARY = new Set([
  'bin', 'exe', 'dll', 'so', 'dylib', 'img', 'iso', 'o', 'a', 'lib', 'wasm', 'class', 'dex', 'elf',
  'msi', 'dmg', 'vmdk', 'qcow2', 'ova', 'ovf', 'dat', 'db', 'sqlite', 'sqlite3', 'mdb', 'pdb', 'pak',
]);
const SHEET = new Set(['csv', 'tsv', 'xls', 'xlsx', 'ods', 'numbers']);
const LOG = new Set(['log', 'out', 'err', 'trace', 'journal']);
const TERMINAL = new Set(['sh', 'bash', 'zsh', 'fish', 'ksh', 'ps1', 'bat', 'cmd', 'service', 'conf']);

export function fileIconFor(name: string, isDirectory: boolean): FileIconSpec {
  if (isDirectory) return { icon: 'folder', tone: 'primary' };

  const lower = name.toLowerCase();
  const dot = lower.lastIndexOf('.');
  const ext = dot > 0 ? lower.slice(dot + 1) : '';

  if (IMAGE.has(ext)) return { icon: 'file-image', tone: 'success' };
  if (VIDEO.has(ext)) return { icon: 'file-video', tone: 'info' };
  if (AUDIO.has(ext)) return { icon: 'file-audio', tone: 'info' };
  if (ARCHIVE.has(ext)) return { icon: 'file-archive', tone: 'warning' };
  if (BINARY.has(ext)) return { icon: 'binary', tone: 'warning' };
  if (SHEET.has(ext)) return { icon: 'file-spreadsheet', tone: 'success' };
  if (LOG.has(ext)) return { icon: 'scroll-text', tone: 'default' };
  if (TERMINAL.has(ext)) return { icon: 'file-terminal', tone: 'default' };
  if (ext === 'pdf') return { icon: 'file-text', tone: 'error' };
  if (ext === 'json' || ext === 'jsonc' || ext === 'json5') return { icon: 'file-json', tone: 'warning' };
  if (ext === 'md' || ext === 'mdx' || ext === 'rst') return { icon: 'scroll-text', tone: 'default' };

  const language = languageForPath(name);
  if (language !== 'text') return { icon: 'file-code', tone: 'info' };

  return { icon: 'file', tone: 'default' };
}

function toneColor(theme: VyzorixTheme, tone: FileIconTone): string {
  switch (tone) {
    case 'primary':
      return theme.colors.primary.text;
    case 'success':
      return theme.colors.success.text;
    case 'info':
      return theme.colors.info.text;
    case 'warning':
      return theme.colors.warning.text;
    case 'error':
      return theme.colors.error.text;
    default:
      return theme.colors.text.secondary;
  }
}

export interface FileTypeIconProps {
  name: string;
  isDirectory?: boolean;
  size?: IconSize;
}

export function FileTypeIcon({ name, isDirectory = false, size = 'sm' }: FileTypeIconProps) {
  const theme = useTheme2();
  const spec = fileIconFor(name, isDirectory);

  return (
    <span style={{ display: 'inline-flex', color: toneColor(theme, spec.tone) }} aria-hidden="true">
      <Icon name={spec.icon} size={size} />
    </span>
  );
}

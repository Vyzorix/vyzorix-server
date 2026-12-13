export type LogLevel = 'V' | 'D' | 'I' | 'W' | 'E' | 'F' | '?';

export interface LogLine {

  id: number;
  time: string;
  pid: string;
  tid: string;
  level: LogLevel;
  tag: string;
  message: string;
  raw: string;
}

const THREADTIME =
  /^(\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}\.\d+)\s+(\d+)\s+(\d+)\s+([VDIWEF])\s+(.*?)\s*:\s?(.*)$/;

const LEVELS: Record<LogLevel, number> = { V: 0, D: 1, I: 2, W: 3, E: 4, F: 5, '?': 6 };

export function levelRank(level: LogLevel): number {
  return LEVELS[level] ?? LEVELS['?'];
}

export function parseLogcat(text: string): LogLine[] {
  if (!text) return [];

  const lines: LogLine[] = [];
  let index = 0;

  for (const rawLine of text.split(/\r?\n/)) {
    const raw = rawLine.replace(/\r$/, '');
    if (raw.trim() === '') continue;

    const match = THREADTIME.exec(raw);
    if (match) {
      lines.push({
        id: index++,
        time: match[1] ?? '',
        pid: match[2] ?? '',
        tid: match[3] ?? '',
        level: (match[4] ?? '?') as LogLevel,
        tag: match[5] ?? '',
        message: match[6] ?? '',
        raw,
      });
      continue;
    }

    lines.push({
      id: index++,
      time: '',
      pid: '',
      tid: '',
      level: '?',
      tag: '',
      message: raw,
      raw,
    });
  }

  return lines;
}

export function countByLevel(lines: LogLine[]): Record<LogLevel, number> {
  const counts: Record<LogLevel, number> = { V: 0, D: 0, I: 0, W: 0, E: 0, F: 0, '?': 0 };
  for (const line of lines) counts[line.level] += 1;
  return counts;
}

export function filterLines(
  lines: LogLine[],
  options: { minLevel: LogLevel; tag: string; search: string },
): LogLine[] {
  const min = levelRank(options.minLevel);
  const search = options.search.trim().toLowerCase();

  return lines.filter((line) => {

    if (line.level === '?') return min === 0 && options.tag === '' && search === '';
    if (levelRank(line.level) < min) return false;
    if (options.tag !== '' && line.tag !== options.tag) return false;
    if (search !== '' && !`${line.tag} ${line.message}`.toLowerCase().includes(search)) return false;
    return true;
  });
}

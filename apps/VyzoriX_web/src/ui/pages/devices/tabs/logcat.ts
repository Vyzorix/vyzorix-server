/**
 * Logcat parsing for the device Logs tab.
 *
 * `logcat -d` prints the threadtime format:
 *
 *   12-13 00:11:33.958 19703  6585 E AndroidRuntime: FATAL EXCEPTION: vyzorix-telemetry
 *   MM-DD HH:MM:SS.mmm  PID   TID L TAG: message
 *
 * A few lines are not entries (`--------- beginning of crash`), and a message can
 * itself contain newlines. The parser keeps the raw line so the viewer can show
 * anything it could not split without inventing fields.
 */

export type LogLevel = 'V' | 'D' | 'I' | 'W' | 'E' | 'F' | '?';

export interface LogLine {
  /** Stable index in the parsed buffer; the list is replaced, never mutated. */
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

/** Orders levels by severity, so "W and above" is a comparison, not a list. */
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

    // Not a threadtime entry: a section marker, or a continuation line from a
    // multi-line message. Keep it, labelled so it is not mistaken for a level.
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
    // Unlevelled rows are section markers and continuation lines. They belong in
    // the unfiltered view, and are noise once a level filter is applied.
    if (line.level === '?') return min === 0 && options.tag === '' && search === '';
    if (levelRank(line.level) < min) return false;
    if (options.tag !== '' && line.tag !== options.tag) return false;
    if (search !== '' && !`${line.tag} ${line.message}`.toLowerCase().includes(search)) return false;
    return true;
  });
}

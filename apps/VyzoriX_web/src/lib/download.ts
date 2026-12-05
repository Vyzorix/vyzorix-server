/** Triggers a browser download for in-memory text. */
export function downloadText(filename: string, content: string, mime = 'text/plain') {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

/** Minimal RFC 4180 CSV writer for client-side exports. */
export function toCsv(rows: (string | number | boolean | undefined | null)[][]): string {
  return rows
    .map((row) =>
      row
        .map((value) => {
          const text = value === undefined || value === null ? '' : String(value);
          return /[",\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
        })
        .join(','),
    )
    .join('\n');
}

type Sender = (data: string) => void;

let sender: Sender | null = null;

export function registerTerminalSender(next: Sender | null): void {
  sender = next;
}

export function openInTerminal(path: string): boolean {
  if (!sender) return false;

  const quoted = `'${path.replaceAll("'", "'\\''")}'`;
  sender(`cd -- ${quoted}\r`);

  return true;
}

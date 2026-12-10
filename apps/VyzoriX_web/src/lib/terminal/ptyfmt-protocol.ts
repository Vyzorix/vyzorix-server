export type PtyFormatRequest =
  | { type: 'create'; id: number; highlight: boolean }
  | { type: 'format'; id: number; seq: number; bytes: Uint8Array }
  | { type: 'flush'; id: number; seq: number }
  | { type: 'typed'; id: number; bytes: Uint8Array }
  | { type: 'highlight'; id: number; highlight: boolean }
  | { type: 'reset'; id: number }
  | { type: 'release'; id: number };

export type PtyFormatResponse =
  | { type: 'result'; seq: number; bytes: Uint8Array }

  | { type: 'broken'; message: string };

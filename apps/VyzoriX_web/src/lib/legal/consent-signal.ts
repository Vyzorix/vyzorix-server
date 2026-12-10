type ConsentListener = () => void;

const listeners = new Set<ConsentListener>();

export function subscribeConsentRequired(listener: ConsentListener): () => void {
  listeners.add(listener);

  return () => {
    listeners.delete(listener);
  };
}

export function notifyConsentRequired(): void {
  for (const listener of listeners) {
    try {
      listener();
    } catch {}
  }
}

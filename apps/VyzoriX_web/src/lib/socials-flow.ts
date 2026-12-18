export const SOCIALS_VISITED_KEY = 'vyzorix.socials.visited';
export const META_VISITED_KEY = 'vyzorix.socials.meta.visited';

function read(key: string): boolean {
  try {
    return sessionStorage.getItem(key) === '1';
  } catch {
    return false;
  }
}

function write(key: string): void {
  try {
    sessionStorage.setItem(key, '1');
  } catch {
    void 0;
  }
}

export function hasSocialsVisited(): boolean {
  return read(SOCIALS_VISITED_KEY);
}

export function hasMetaVisited(): boolean {
  return read(META_VISITED_KEY);
}

export function markSocialsVisited(): void {
  write(SOCIALS_VISITED_KEY);
}

export function markMetaVisited(): void {
  if (hasSocialsVisited()) write(META_VISITED_KEY);
}

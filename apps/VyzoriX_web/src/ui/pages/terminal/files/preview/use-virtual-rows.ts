import { useCallback, useEffect, useRef, useState } from 'react';

export interface VirtualRows {
  ref: React.RefObject<HTMLDivElement | null>;
  onScroll: () => void;
  start: number;
  end: number;
}

export function useVirtualRows(count: number, rowHeight: number, overscan = 10): VirtualRows {
  const ref = useRef<HTMLDivElement | null>(null);
  const [range, setRange] = useState({ start: 0, end: Math.min(count, overscan * 2) });

  const measure = useCallback(() => {
    const element = ref.current;
    if (!element) return;

    const visible = Math.ceil(element.clientHeight / rowHeight) + overscan * 2;
    const start = Math.max(0, Math.floor(element.scrollTop / rowHeight) - overscan);
    setRange({ start, end: Math.min(count, start + visible) });
  }, [count, rowHeight, overscan]);

  useEffect(() => {
    measure();
    const element = ref.current;
    if (!element || typeof ResizeObserver === 'undefined') return;

    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, [measure]);

  return { ref, onScroll: measure, start: range.start, end: range.end };
}

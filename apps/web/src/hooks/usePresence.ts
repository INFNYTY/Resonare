import { useEffect, useRef, useState } from "react";

export function usePresence(open: boolean, exitMs = 200): { mounted: boolean; state: "enter" | "exit" } {
  const [exiting, setExiting] = useState(false);
  const prevOpenRef = useRef(open);
  const timerRef = useRef<number | null>(null);

  if (prevOpenRef.current && !open && !exiting) {
    setExiting(true);
  } else if (open && exiting) {
    setExiting(false);
  }
  prevOpenRef.current = open;

  useEffect(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    if (!open && exiting) {
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null;
        setExiting(false);
      }, exitMs);
    }
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, [open, exiting, exitMs]);

  return {
    mounted: open || exiting,
    state: open ? "enter" : "exit",
  };
}

export function useLastValue<T>(value: T | null | undefined, active = true): T | null {
  const [cached, setCached] = useState<T | null>(value ?? null);

  useEffect(() => {
    if (value !== null && value !== undefined) {
      setCached(value);
    } else if (!active) {
      setCached(null);
    }
  }, [value, active]);

  return value !== null && value !== undefined ? value : cached;
}

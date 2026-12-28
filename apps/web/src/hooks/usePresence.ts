import { useEffect, useRef, useState } from "react";

export function usePresence(open: boolean, exitMs = 200): { mounted: boolean; state: "enter" | "exit" } {
  const [mounted, setMounted] = useState(open);
  const [state, setState] = useState<"enter" | "exit">(open ? "enter" : "exit");
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    if (open) {
      setMounted(true);
      setState("enter");
      return;
    }
    if (mounted) {
      setState("exit");
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null;
        setMounted(false);
      }, exitMs);
    }
  }, [open, exitMs, mounted]);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

  return { mounted, state };
}

export function useLastValue<T>(value: T | null | undefined): T | null {
  const ref = useRef<T | null>(value ?? null);
  if (value !== null && value !== undefined) {
    ref.current = value;
  }
  return value !== null && value !== undefined ? value : ref.current;
}

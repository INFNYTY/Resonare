import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

const TOOLTIP_DELAY_MS = 480;
const TOOLTIP_EXIT_MS = 120;
const TOOLTIP_VIEWPORT_PAD = 10;
const TOOLTIP_GAP = 8;

interface ActiveTooltip {
  text: string;
  target: HTMLElement;
  preferRight: boolean;
}

function resolveTooltip(node: EventTarget | null): ActiveTooltip | null {
  if (!(node instanceof Element)) return null;
  const explicit = node.closest<HTMLElement>("[data-tooltip]");
  if (explicit) {
    const text = explicit.getAttribute("data-tooltip")?.trim() ?? "";
    if (text) {
      return {
        text,
        target: explicit,
        preferRight: Boolean(explicit.closest(".app-rail")),
      };
    }
  }
  let cur: HTMLElement | null = node instanceof HTMLElement ? node : node.parentElement;
  for (let depth = 0; depth < 3 && cur; depth++) {
    const autoAttr = cur.hasAttribute("data-tooltip-auto");
    const isClipped = cur.scrollWidth > cur.clientWidth + 1;
    if (isClipped) {
      const style = window.getComputedStyle(cur);
      if (autoAttr || style.textOverflow === "ellipsis") {
        const text = cur.textContent?.trim() ?? "";
        if (text && text.length <= 240) {
          return {
            text,
            target: cur,
            preferRight: false,
          };
        }
      }
    }
    cur = cur.parentElement;
  }
  return null;
}

export function TooltipLayer() {
  const [active, setActive] = useState<ActiveTooltip | null>(null);
  const [exiting, setExiting] = useState(false);
  const [pos, setPos] = useState<{ left: number; top: number; placement: "top" | "bottom" | "right" }>({
    left: -9999,
    top: -9999,
    placement: "top",
  });
  const tipRef = useRef<HTMLDivElement | null>(null);
  const showTimerRef = useRef<number | null>(null);
  const exitTimerRef = useRef<number | null>(null);
  const pendingTargetRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    const clearShow = () => {
      if (showTimerRef.current !== null) {
        window.clearTimeout(showTimerRef.current);
        showTimerRef.current = null;
      }
      pendingTargetRef.current = null;
    };

    const clearExit = () => {
      if (exitTimerRef.current !== null) {
        window.clearTimeout(exitTimerRef.current);
        exitTimerRef.current = null;
      }
    };

    const hideNow = () => {
      clearShow();
      clearExit();
      setActive(null);
      setExiting(false);
    };

    const hideSmooth = () => {
      clearShow();
      setActive((prev) => {
        if (!prev) return null;
        clearExit();
        setExiting(true);
        exitTimerRef.current = window.setTimeout(() => {
          exitTimerRef.current = null;
          setActive(null);
          setExiting(false);
        }, TOOLTIP_EXIT_MS);
        return prev;
      });
    };

    const schedule = (candidate: ActiveTooltip | null) => {
      if (!candidate) {
        hideSmooth();
        return;
      }
      if (pendingTargetRef.current === candidate.target) return;
      clearShow();
      clearExit();
      setExiting(false);
      pendingTargetRef.current = candidate.target;
      showTimerRef.current = window.setTimeout(() => {
        showTimerRef.current = null;
        if (!candidate.target.isConnected) {
          pendingTargetRef.current = null;
          return;
        }
        setActive(candidate);
      }, TOOLTIP_DELAY_MS);
    };

    const onPointerOver = (e: PointerEvent) => {
      if (e.pointerType === "touch") return;
      schedule(resolveTooltip(e.target));
    };

    const onPointerOut = (e: PointerEvent) => {
      if (e.pointerType === "touch") return;
      const related = resolveTooltip(e.relatedTarget);
      if (related && pendingTargetRef.current === related.target) return;
      hideSmooth();
    };

    const onFocusIn = (e: FocusEvent) => {
      const target = e.target;
      if (!(target instanceof HTMLElement)) return;
      if (!target.matches(":focus-visible")) return;
      schedule(resolveTooltip(target));
    };

    const onFocusOut = () => hideSmooth();
    const onPointerDown = () => hideNow();
    const onScroll = () => hideNow();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") hideNow();
    };

    document.addEventListener("pointerover", onPointerOver, true);
    document.addEventListener("pointerout", onPointerOut, true);
    document.addEventListener("focusin", onFocusIn, true);
    document.addEventListener("focusout", onFocusOut, true);
    document.addEventListener("pointerdown", onPointerDown, true);
    window.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", onScroll);
    window.addEventListener("keydown", onKeyDown, true);

    return () => {
      clearShow();
      clearExit();
      document.removeEventListener("pointerover", onPointerOver, true);
      document.removeEventListener("pointerout", onPointerOut, true);
      document.removeEventListener("focusin", onFocusIn, true);
      document.removeEventListener("focusout", onFocusOut, true);
      document.removeEventListener("pointerdown", onPointerDown, true);
      window.removeEventListener("scroll", onScroll, true);
      window.removeEventListener("resize", onScroll);
      window.removeEventListener("keydown", onKeyDown, true);
    };
  }, []);

  useLayoutEffect(() => {
    if (!active || !tipRef.current) return;
    const rect = active.target.getBoundingClientRect();
    const tipRect = tipRef.current.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;

    if (active.preferRight && rect.right + TOOLTIP_GAP + tipRect.width <= vw - TOOLTIP_VIEWPORT_PAD) {
      const top = Math.max(
        TOOLTIP_VIEWPORT_PAD,
        Math.min(vh - tipRect.height - TOOLTIP_VIEWPORT_PAD, rect.top + (rect.height - tipRect.height) / 2),
      );
      setPos({ left: rect.right + TOOLTIP_GAP, top, placement: "right" });
      return;
    }

    const centeredLeft = rect.left + (rect.width - tipRect.width) / 2;
    const left = Math.max(
      TOOLTIP_VIEWPORT_PAD,
      Math.min(vw - tipRect.width - TOOLTIP_VIEWPORT_PAD, centeredLeft),
    );
    const aboveTop = rect.top - tipRect.height - TOOLTIP_GAP;
    if (aboveTop >= TOOLTIP_VIEWPORT_PAD) {
      setPos({ left, top: aboveTop, placement: "top" });
      return;
    }
    const belowTop = Math.min(vh - tipRect.height - TOOLTIP_VIEWPORT_PAD, rect.bottom + TOOLTIP_GAP);
    setPos({ left, top: Math.max(TOOLTIP_VIEWPORT_PAD, belowTop), placement: "bottom" });
  }, [active]);

  if (!active) return null;

  return createPortal(
    <div
      ref={tipRef}
      role="tooltip"
      className={`rsr-tooltip rsr-tooltip-${pos.placement} ${exiting ? "rsr-tooltip-exit" : ""}`}
      style={{ left: pos.left, top: pos.top }}
    >
      {active.text}
    </div>,
    document.body,
  );
}

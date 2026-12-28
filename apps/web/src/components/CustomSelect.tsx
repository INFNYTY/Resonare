import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { usePresence } from "../hooks/usePresence";

export interface SelectOption {
  value: string;
  label: string;
  meta?: string;
  disabled?: boolean;
}

interface CustomSelectProps {
  value: string;
  options: SelectOption[];
  onChange: (value: string) => void;
  placeholder?: string;
  variant?: "field" | "pill";
  placement?: "down" | "up";
  title?: string;
  disabled?: boolean;
  style?: React.CSSProperties;
}

interface MenuCoords {
  top?: number;
  bottom?: number;
  left: number;
  minWidth: number;
  maxWidth: number;
  maxHeight: number;
  dir: "down" | "up";
}

export function CustomSelect({
  value,
  options,
  onChange,
  placeholder,
  variant = "field",
  placement = "down",
  title,
  disabled,
  style,
}: CustomSelectProps) {
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const [coords, setCoords] = useState<MenuCoords | null>(null);
  const lastCoordsRef = useRef<MenuCoords | null>(null);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const { mounted, state: presenceState } = usePresence(open, 140);

  const selected = options.find((o) => o.value === value);

  const measure = () => {
    const el = triggerRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const margin = 8;
    const gap = 6;
    const spaceBelow = vh - rect.bottom - margin - gap;
    const spaceAbove = rect.top - margin - gap;

    let dir: "down" | "up" = placement;
    if (placement === "down" && spaceBelow < 220 && spaceAbove > spaceBelow) {
      dir = "up";
    } else if (placement === "up" && spaceAbove < 180 && spaceBelow > spaceAbove) {
      dir = "down";
    }

    const maxWidth = Math.min(320, vw - margin * 2);
    const minWidth = Math.min(Math.max(rect.width, variant === "pill" ? 168 : rect.width), maxWidth);
    const estimatedWidth = Math.max(minWidth, Math.min(260, maxWidth));
    let left = rect.left;
    if (left + estimatedWidth > vw - margin) {
      left = Math.max(margin, vw - margin - estimatedWidth);
    }
    if (left < margin) left = margin;

    const maxHeight = Math.max(120, Math.min(260, dir === "down" ? spaceBelow : spaceAbove));

    const nextCoords: MenuCoords = {
      top: dir === "down" ? rect.bottom + gap : undefined,
      bottom: dir === "up" ? vh - rect.top + gap : undefined,
      left,
      minWidth,
      maxWidth,
      maxHeight,
      dir,
    };
    lastCoordsRef.current = nextCoords;
    setCoords(nextCoords);
  };

  useLayoutEffect(() => {
    if (!open) {
      return;
    }
    measure();
  }, [open, placement, variant]);

  useEffect(() => {
    if (!open) return;
    const onDocDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (rootRef.current?.contains(target)) return;
      if (menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onDocKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" || e.key === "Tab") {
        setOpen(false);
      }
    };
    const onResize = () => setOpen(false);
    const onScroll = (e: Event) => {
      const target = e.target as Node | null;
      if (target && menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    document.addEventListener("mousedown", onDocDown);
    document.addEventListener("keydown", onDocKey);
    window.addEventListener("resize", onResize);
    window.addEventListener("scroll", onScroll, true);
    return () => {
      document.removeEventListener("mousedown", onDocDown);
      document.removeEventListener("keydown", onDocKey);
      window.removeEventListener("resize", onResize);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [open]);

  const toggle = () => {
    if (disabled) return;
    const next = !open;
    if (next) {
      const idx = options.findIndex((o) => o.value === value);
      setActiveIndex(idx >= 0 ? idx : 0);
    }
    setOpen(next);
  };

  const commit = (idx: number) => {
    const opt = options[idx];
    if (!opt || opt.disabled) return;
    onChange(opt.value);
    setOpen(false);
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (disabled) return;
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (!open) {
        setOpen(true);
        return;
      }
      setActiveIndex((prev) => (prev + 1) % Math.max(options.length, 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      if (!open) {
        setOpen(true);
        return;
      }
      setActiveIndex((prev) => (prev - 1 + Math.max(options.length, 1)) % Math.max(options.length, 1));
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      if (!open) {
        toggle();
      } else {
        commit(activeIndex);
      }
    }
  };

  const rootClass = [
    "rsr-select-wrap",
    variant === "pill" ? "rsr-select-wrap-pill" : "rsr-select-wrap-field",
  ].join(" ");

  const triggerClass = [
    "rsr-select-trigger",
    variant === "pill" ? "rsr-select-trigger-pill" : "rsr-select-trigger-field",
    open ? "rsr-select-trigger-open" : "",
  ]
    .filter(Boolean)
    .join(" ");

  const renderCoords = coords ?? lastCoordsRef.current;

  const menuEl =
    mounted && renderCoords
      ? createPortal(
          <div
            ref={menuRef}
            className={`rsr-select-menu rsr-select-menu-portal ${renderCoords.dir === "up" ? "rsr-select-menu-up" : "rsr-select-menu-down"} ${presenceState === "exit" ? "rsr-select-menu-exit" : ""}`}
            role="listbox"
            style={{
              top: renderCoords.top,
              bottom: renderCoords.bottom,
              left: renderCoords.left,
              minWidth: renderCoords.minWidth,
              maxWidth: renderCoords.maxWidth,
              maxHeight: renderCoords.maxHeight,
            }}
          >
            {options.map((opt, idx) => {
              const isSelected = opt.value === value;
              const isFocused = idx === activeIndex;
              const itemClass = [
                "rsr-select-option",
                isSelected ? "rsr-select-option-selected" : "",
                isFocused ? "rsr-select-option-active" : "",
                opt.disabled ? "rsr-select-option-disabled" : "",
              ]
                .filter(Boolean)
                .join(" ");
              return (
                <button
                  key={opt.value}
                  type="button"
                  role="option"
                  aria-selected={isSelected}
                  disabled={opt.disabled}
                  className={itemClass}
                  onMouseEnter={() => setActiveIndex(idx)}
                  onClick={() => commit(idx)}
                >
                  <span className="rsr-select-opt-main">
                    <span className="rsr-select-opt-label">{opt.label}</span>
                    {opt.meta && <span className="rsr-select-opt-meta">{opt.meta}</span>}
                  </span>
                  {isSelected && (
                    <svg
                      width="14"
                      height="14"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="2.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      aria-hidden="true"
                    >
                      <polyline points="20 6 9 17 4 12" />
                    </svg>
                  )}
                </button>
              );
            })}
          </div>,
          document.body,
        )
      : null;

  return (
    <div ref={rootRef} className={rootClass} style={style}>
      <button
        ref={triggerRef}
        type="button"
        className={triggerClass}
        onClick={toggle}
        onKeyDown={onKeyDown}
        disabled={disabled}
        data-tooltip={title}
        aria-haspopup="listbox"
        aria-expanded={open}
      >
        <span className="rsr-select-label">{selected?.label ?? placeholder ?? "—"}</span>
        <svg
          className={`rsr-select-chevron ${open ? "rsr-select-chevron-open" : ""}`}
          width="14"
          height="14"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <polyline points="6 9 12 15 18 9" />
        </svg>
      </button>
      {menuEl}
    </div>
  );
}

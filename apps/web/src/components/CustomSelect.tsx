import { useEffect, useRef, useState } from "react";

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
  const rootRef = useRef<HTMLDivElement | null>(null);

  const selected = options.find((o) => o.value === value);

  useEffect(() => {
    if (!open) return;
    const onDocClick = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onDocKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onDocClick);
    document.addEventListener("keydown", onDocKey);
    return () => {
      document.removeEventListener("mousedown", onDocClick);
      document.removeEventListener("keydown", onDocKey);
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

  const menuClass = [
    "rsr-select-menu",
    placement === "up" ? "rsr-select-menu-up" : "rsr-select-menu-down",
  ].join(" ");

  return (
    <div ref={rootRef} className={rootClass} style={style}>
      <button
        type="button"
        className={triggerClass}
        onClick={toggle}
        onKeyDown={onKeyDown}
        disabled={disabled}
        title={title}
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

      {open && (
        <div className={menuClass} role="listbox">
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
        </div>
      )}
    </div>
  );
}
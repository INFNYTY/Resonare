import { useEffect } from "react";
import { useLastValue, usePresence } from "../hooks/usePresence";

interface LightboxProps {
  src: string | null;
  alt: string;
  closeLabel: string;
  onClose: () => void;
}

export function Lightbox({ src, alt, closeLabel, onClose }: LightboxProps) {
  const { mounted, state } = usePresence(Boolean(src), 170);
  const displaySrc = useLastValue(src);

  useEffect(() => {
    if (!src) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [src, onClose]);

  if (!mounted || !displaySrc) return null;

  return (
    <div
      className={`rsr-lightbox ${state === "exit" ? "rsr-lightbox-exit" : ""}`}
      onClick={(e) => {
        if (state !== "exit" && e.target === e.currentTarget) onClose();
      }}
    >
      <button type="button" className="rsr-btn app-btn-sm rsr-lightbox-close" onClick={onClose}>
        {closeLabel}
      </button>
      <img src={displaySrc} alt={alt} className="rsr-lightbox-img" />
    </div>
  );
}

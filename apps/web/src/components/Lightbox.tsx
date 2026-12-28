import { useEffect } from "react";

interface LightboxProps {
  src: string | null;
  alt: string;
  closeLabel: string;
  onClose: () => void;
}

export function Lightbox({ src, alt, closeLabel, onClose }: LightboxProps) {
  useEffect(() => {
    if (!src) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [src, onClose]);

  if (!src) return null;

  return (
    <div
      className="rsr-lightbox"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <button type="button" className="rsr-btn app-btn-sm rsr-lightbox-close" onClick={onClose}>
        {closeLabel}
      </button>
      <img src={src} alt={alt} className="rsr-lightbox-img" />
    </div>
  );
}
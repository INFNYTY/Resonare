import { useId } from "react";

export interface LogoProps {
  size?: number;
  variant?: "color" | "mono";
  className?: string;
}

export function Logo({ size = 32, variant = "color", className }: LogoProps) {
  const gradId = useId();
  if (variant === "mono") {
    return (
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 64 64"
        width={size}
        height={size}
        fill="none"
        className={className}
        role="img"
        aria-label="Resonare"
      >
        <path d="M 9.5 36.8 A 23 23 0 0 1 36.8 9.5" stroke="currentColor" strokeWidth="5" strokeLinecap="round" />
        <path d="M 54.5 27.2 A 23 23 0 0 1 27.2 54.5" stroke="currentColor" strokeWidth="5" strokeLinecap="round" />
        <path
          d="M 30.0 18.1 A 14 14 0 0 1 45.9 30.0"
          stroke="currentColor"
          strokeWidth="4.5"
          strokeLinecap="round"
          opacity="0.72"
        />
        <path
          d="M 34.0 45.9 A 14 14 0 0 1 18.1 34.0"
          stroke="currentColor"
          strokeWidth="4.5"
          strokeLinecap="round"
          opacity="0.72"
        />
        <circle cx="32" cy="32" r="5.5" fill="currentColor" />
      </svg>
    );
  }

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 64 64"
      width={size}
      height={size}
      fill="none"
      className={className}
      role="img"
      aria-label="Resonare"
    >
      <defs>
        <linearGradient id={gradId} x1="26" y1="26" x2="38" y2="38" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#FA86C4" />
          <stop offset="100%" stopColor="#87CEEB" />
        </linearGradient>
      </defs>
      <path d="M 9.5 36.8 A 23 23 0 0 1 36.8 9.5" stroke="#FA86C4" strokeWidth="5" strokeLinecap="round" />
      <path d="M 54.5 27.2 A 23 23 0 0 1 27.2 54.5" stroke="#87CEEB" strokeWidth="5" strokeLinecap="round" />
      <path d="M 30.0 18.1 A 14 14 0 0 1 45.9 30.0" stroke="#87CEEB" strokeWidth="4.5" strokeLinecap="round" />
      <path d="M 34.0 45.9 A 14 14 0 0 1 18.1 34.0" stroke="#FA86C4" strokeWidth="4.5" strokeLinecap="round" />
      <circle cx="32" cy="32" r="5.5" fill={`url(#${gradId})`} />
    </svg>
  );
}

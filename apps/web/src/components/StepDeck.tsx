import type { ReactNode } from "react";

interface StepDeckProps {
  stepIndex: number;
  direction: "forward" | "backward";
  totalSteps: number;
  stepLabels?: string[];
  children: ReactNode;
}

export function StepDeck({ stepIndex, direction, totalSteps, stepLabels, children }: StepDeckProps) {
  const dots = Array.from({ length: totalSteps }, (_, i) => i);
  const currentLabel = stepLabels?.[stepIndex];

  return (
    <div className="rsr-step-deck">
      {totalSteps > 1 && (
        <div className="rsr-step-head">
          <div className="rsr-step-dots" aria-hidden="true">
            {dots.map((i) => (
              <span
                key={i}
                className={`rsr-step-dot ${i === stepIndex ? "rsr-step-dot-active" : i < stepIndex ? "rsr-step-dot-done" : ""}`}
              />
            ))}
          </div>
          {currentLabel && <span className="rsr-step-label">{currentLabel}</span>}
        </div>
      )}
      <div className="rsr-step-viewport">
        <div
          key={stepIndex}
          className={`rsr-step-pane ${direction === "forward" ? "rsr-step-forward" : "rsr-step-backward"}`}
        >
          {children}
        </div>
      </div>
    </div>
  );
}

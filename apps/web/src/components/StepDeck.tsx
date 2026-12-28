import { useEffect, useRef, useState, type ReactNode } from "react";

interface StepDeckProps {
  stepIndex: number;
  direction: "forward" | "backward";
  totalSteps: number;
  stepLabels?: string[];
  children: ReactNode;
}

interface ExitingSlide {
  index: number;
  node: ReactNode;
  dir: "forward" | "backward";
}

export function StepDeck({ stepIndex, direction, totalSteps, stepLabels, children }: StepDeckProps) {
  const [exiting, setExiting] = useState<ExitingSlide | null>(null);
  const prevRef = useRef<{ index: number; node: ReactNode }>({ index: stepIndex, node: children });
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    if (prevRef.current.index !== stepIndex) {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
      setExiting({
        index: prevRef.current.index,
        node: prevRef.current.node,
        dir: direction,
      });
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null;
        setExiting(null);
      }, 240);
    }
    prevRef.current = { index: stepIndex, node: children };
  }, [stepIndex, direction, children]);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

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
        {exiting && (
          <div
            key={`exit-${exiting.index}`}
            className={`rsr-step-exit ${exiting.dir === "forward" ? "rsr-step-exit-left" : "rsr-step-exit-right"}`}
            aria-hidden="true"
          >
            {exiting.node}
          </div>
        )}
        <div
          key={`step-${stepIndex}`}
          className={`rsr-step-pane ${direction === "forward" ? "rsr-step-forward" : "rsr-step-backward"}`}
        >
          {children}
        </div>
      </div>
    </div>
  );
}

import * as React from "react";
import { firstAnimationListValue, parseCssTime, releaseAnimation } from "./animation-utils";
import { createPersistentMotionVisibility } from "./persistent-motion-visibility";

type CompositorPulseProps = React.ComponentProps<"span"> & {
  minimumOpacity?: number;
  /** Hold at each extreme and fade between them in this many discrete steps. */
  fadeSteps?: number;
};

const useCompositorEffect = typeof window === "undefined" ? React.useEffect : React.useLayoutEffect;

// The compositor draws only when a step changes, so holds and discrete steps
// bound the frame rate of a long-lived pulse.
function pulseKeyframes(minimumOpacity: number, fadeSteps?: number): Keyframe[] {
  if (!fadeSteps) return [{ opacity: 1 }, { opacity: minimumOpacity }, { opacity: 1 }];
  const easing = `steps(${fadeSteps})`;
  return [
    { opacity: 1, offset: 0 },
    { opacity: 1, offset: 0.3, easing },
    { opacity: minimumOpacity, offset: 0.5 },
    { opacity: minimumOpacity, offset: 0.8, easing },
    { opacity: 1, offset: 1 },
  ];
}

function CompositorPulse({ minimumOpacity = 0.5, fadeSteps, ...props }: CompositorPulseProps) {
  const elementRef = React.useRef<HTMLSpanElement>(null);

  useCompositorEffect(() => {
    const element = elementRef.current;
    if (!element) return;

    const inlineAnimation = element.style.animation;
    const visibility = createPersistentMotionVisibility(element);
    const registration = visibility.register(element);
    if (typeof element.animate !== "function") {
      return () => {
        registration.unregister();
        visibility.dispose();
      };
    }

    let animation: Animation | null = null;
    let reducedMotionQuery: MediaQueryList | null = null;
    try {
      reducedMotionQuery = window.matchMedia?.("(prefers-reduced-motion: reduce)") ?? null;
    } catch {
      // An unavailable media-query implementation does not block the CSS or
      // Web Animations paths.
    }

    const restoreAnimation = () => {
      if (animation) releaseAnimation(animation);
      animation = null;
      element.style.animation = inlineAnimation;
      registration.setAnimation(null);
    };

    const startAnimation = () => {
      if (animation || reducedMotionQuery?.matches) return;

      const computedStyle = window.getComputedStyle(element);
      if (firstAnimationListValue(computedStyle.animationName) === "none") return;

      const duration = parseCssTime(computedStyle.animationDuration);
      const delay = parseCssTime(computedStyle.animationDelay);
      const easing = firstAnimationListValue(computedStyle.animationTimingFunction);
      if (duration === null || duration <= 0 || delay === null || !easing) return;

      const boundedMinimum = Math.min(1, Math.max(0, minimumOpacity));
      try {
        animation = element.animate(pulseKeyframes(boundedMinimum, fadeSteps), {
          delay,
          duration,
          easing,
          iterations: Infinity,
        });
      } catch {
        return;
      }

      element.style.animation = "none";
      registration.setAnimation(animation);
    };

    const handleMotionPreferenceChange = () => {
      restoreAnimation();
      startAnimation();
    };

    startAnimation();
    reducedMotionQuery?.addEventListener("change", handleMotionPreferenceChange);

    return () => {
      reducedMotionQuery?.removeEventListener("change", handleMotionPreferenceChange);
      restoreAnimation();
      registration.unregister();
      visibility.dispose();
    };
  }, [fadeSteps, minimumOpacity, props.className]);

  return <span {...props} ref={elementRef} data-compositor-pulse="" />;
}

export { CompositorPulse };
export type { CompositorPulseProps };

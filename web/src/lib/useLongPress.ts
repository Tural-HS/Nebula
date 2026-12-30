import { useRef, type MouseEvent, type PointerEvent } from "react";

const HOLD_MS = 450;
const SLOP_PX = 10;

export interface HoldHandlers {
  onPointerDown: (e: PointerEvent) => void;
  onPointerMove: (e: PointerEvent) => void;
  onPointerUp: () => void;
  onPointerCancel: () => void;
  onClickCapture: (e: MouseEvent) => void;
  onContextMenu: (e: MouseEvent) => void;
}

/**
 * Press and hold on a touch screen. The click that follows a hold is
 * swallowed, so holding a card does not open it as well; a scroll or a swipe
 * (movement, or the browser's pointercancel) is not a hold. The handlers stay
 * the same without onHold: the click after the hold that started a mode still
 * has to be swallowed once the mode is on.
 */
export function useLongPress(onHold: ((n: number) => void) | undefined): (n: number) => HoldHandlers {
  const s = useRef<{ timer: number; x: number; y: number; held: boolean }>({ timer: 0, x: 0, y: 0, held: false });
  const stop = () => { window.clearTimeout(s.current.timer); };
  return (n) => ({
    onPointerDown: (e) => {
      stop();
      s.current.held = false;
      if (!onHold || e.pointerType === "mouse") return;
      s.current.x = e.clientX;
      s.current.y = e.clientY;
      s.current.timer = window.setTimeout(() => { s.current.held = true; onHold(n); }, HOLD_MS);
    },
    onPointerMove: (e) => {
      if (Math.hypot(e.clientX - s.current.x, e.clientY - s.current.y) > SLOP_PX) stop();
    },
    onPointerUp: stop,
    onPointerCancel: stop,
    onClickCapture: (e) => {
      if (!s.current.held) return;
      s.current.held = false;
      e.preventDefault();
      e.stopPropagation();
    },
    // Android's own menu for a held link or text.
    onContextMenu: (e) => { if (s.current.held) e.preventDefault(); },
  });
}

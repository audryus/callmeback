/** True when the visitor asked for less motion: every effect stays still. */
export const reducedMotion = () =>
  typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

/** True for a mouse or trackpad: the cursor effects need one. */
export const finePointer = () =>
  typeof window !== 'undefined' && !!window.matchMedia?.('(pointer: fine)').matches

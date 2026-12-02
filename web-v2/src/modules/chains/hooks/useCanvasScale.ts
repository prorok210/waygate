import { createContext, useContext } from 'react';

export const CanvasScaleContext = createContext<number>(1);

export function useCanvasScale(): number {
  return useContext(CanvasScaleContext);
}

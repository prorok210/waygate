import type { SlotDTO } from "../api/types";

export const NEW_PROFILE_VALUE = "new";

export function computeNextProfileSlot(slots: SlotDTO[]): number {
  let maxSlot = 0;
  for (const s of slots) {
    if (Number.isInteger(s.slot) && s.slot > maxSlot) {
      maxSlot = s.slot;
    }
  }
  return maxSlot + 1;
}

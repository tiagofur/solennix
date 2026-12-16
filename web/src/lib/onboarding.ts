/** localStorage key marking that the user already produced a quick quote. */
export const quickQuoteDoneKey = (userId: string) => `quickQuoteDone_${userId}`;

export function markQuickQuoteDone(userId: string | undefined | null): void {
  if (!userId) return;
  try {
    localStorage.setItem(quickQuoteDoneKey(userId), 'true');
  } catch {
    // Storage unavailable (private mode): the checklist just won't tick this step.
  }
}

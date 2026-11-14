// clipboard.ts: copy helper with a boolean result so callers can toast
// common.copied / common.copyFailed (onboarding UI spec §7.5).
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}

// download.ts: save a fetched Blob under a display name (PRD original download, PRD multiformat
// spec §8). The binary endpoints sit behind the Bearer token, so a plain <a href> navigation can
// never carry it — downloads fetch through axios and hand the blob to a throwaway anchor here.
export function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  // Keep the URL alive for the click to settle, then release (browsers cap live object URLs).
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

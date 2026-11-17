// kind.ts (PRD multiformat spec §8): pure mime → preview-kind mapping for the PrdFilePreview
// dispatcher. Extracted as a module so the dispatch table is unit-testable without mounting the
// heavy async children (pdf.js / SheetJS chunks never load in the kind spec). The backend mime
// whitelist (prddocs_handlers.go prdMIME) is the value domain; unknown mimes degrade to
// 'unsupported' which renders the download hint instead of guessing.
export type PreviewKind = 'pdf' | 'docx' | 'xlsx' | 'image' | 'text' | 'unsupported'

/** A PRD document as addressed by the preview layer (id drives the file endpoint, name/mime/size are display) */
export interface PrdPreviewFile {
  id: number
  name: string
  mime: string
  size: number
}

const DOCX_MIME = 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'
const XLSX_MIME = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'

export function previewKindFor(mime: string): PreviewKind {
  if (mime === 'application/pdf') return 'pdf'
  if (mime === DOCX_MIME) return 'docx'
  if (mime === XLSX_MIME) return 'xlsx'
  if (mime.startsWith('image/')) return 'image'
  // text/plain; charset=utf-8 and text/markdown; charset=utf-8 carry parameters — prefix match
  if (mime.startsWith('text/plain') || mime.startsWith('text/markdown')) return 'text'
  return 'unsupported'
}

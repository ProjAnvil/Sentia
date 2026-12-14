export const releaseKeys = [
  'version', 'scope', 'window', 'owner', 'config',
  'network', 'middleware', 'cache_access', 'database_access',
  'tables', 'cache_data', 'pre_scripts', 'deploy', 'post_scripts', 'observe', 'verify', 'rollback',
] as const

export type Checklist = Record<typeof releaseKeys[number], { text: string; blank: boolean }>

export function draftChecklist(row: { checklist?: Partial<Checklist>; version?: string; rollback_note?: string }): Checklist {
  const draft = {} as Checklist
  for (const key of releaseKeys) {
    const item = row.checklist?.[key]
    const legacy = key === 'version' ? row.version : key === 'rollback' ? row.rollback_note : ''
    draft[key] = { text: item?.text ?? legacy ?? '', blank: item?.blank === true }
  }
  return draft
}

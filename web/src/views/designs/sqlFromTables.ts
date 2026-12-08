// sqlFromTables.ts — seed a human-editable SQL DDL from the stored JSON schema snapshot.
// The database-design list stores tables_json; the detail page speaks SQL. This converter is a
// best-effort starting point, not a schema parser: unknown shapes fall back to a commented stub
// so the editor always opens with valid, editable SQL instead of raw JSON.
export interface ColumnSeed {
  name: string
  type: string
  nullable?: boolean
  primaryKey?: boolean
  comment?: string
}

function quoteIdent(name: string): string {
  const v = String(name || '').trim()
  if (!v) return '"column"'
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(v) ? v : `"${v.replace(/"/g, '""')}"`
}

function inferType(v: unknown): string {
  if (typeof v === 'string' && v.trim()) return v.trim().toUpperCase()
  if (v && typeof v === 'object') {
    const o = v as Record<string, unknown>
    const t = String(o.type || o.dataType || o.data_type || '').trim()
    if (t) return t.toUpperCase()
  }
  return 'VARCHAR(255)'
}

function seedColumn(raw: unknown): ColumnSeed | null {
  if (typeof raw === 'string') {
    return { name: raw, type: 'VARCHAR(255)' }
  }
  if (!raw || typeof raw !== 'object') return null
  const o = raw as Record<string, unknown>
  const name = String(o.name || o.column || o.field || '').trim()
  if (!name) return null
  const seed: ColumnSeed = { name, type: inferType(o) }
  if (o.nullable === false || o.not_null === true || o.required === true) seed.nullable = false
  if (o.primary_key === true || o.primaryKey === true || o.pk === true) seed.primaryKey = true
  const comment = String(o.comment || o.description || '').trim()
  if (comment) seed.comment = comment
  return seed
}

function columnsOf(value: unknown): ColumnSeed[] {
  const out: ColumnSeed[] = []
  const push = (v: unknown) => {
    const c = seedColumn(v)
    if (c) out.push(c)
  }
  if (Array.isArray(value)) {
    value.forEach(push)
    return out
  }
  if (value && typeof value === 'object') {
    const o = value as Record<string, unknown>
    const cols = o.columns || o.fields || o.attributes
    if (Array.isArray(cols)) {
      cols.forEach(push)
    } else if (cols && typeof cols === 'object') {
      Object.entries(cols as Record<string, unknown>).forEach(([name, def]) => {
        push(typeof def === 'string' ? { name, type: def } : { ...(def as object), name })
      })
    } else {
      // Plain column-name -> type map.
      Object.entries(o).forEach(([name, def]) => {
        if (['columns', 'fields', 'attributes', 'indexes', 'comment', 'description'].includes(name)) return
        push({ name, type: inferType(def) })
      })
    }
  }
  return out
}

function renderTable(name: string, value: unknown): string {
  const cols = columnsOf(value)
  const lines: string[] = []
  if (!cols.length) {
    lines.push(`  ${quoteIdent('id')} BIGINT`)
  } else {
    for (const c of cols) {
      let line = `  ${quoteIdent(c.name)} ${c.type}`
      if (c.primaryKey || c.nullable === false) line += ' NOT NULL'
      if (c.primaryKey) line += ' PRIMARY KEY'
      if (c.comment) line += ` -- ${c.comment.replace(/\s+/g, ' ')}`
      lines.push(line)
    }
  }
  return `CREATE TABLE ${quoteIdent(name)} (\n${lines.join(',\n')}\n);`
}

/** Convert a tables_json snapshot into DDL text. Never throws — malformed input yields a stub. */
export function sqlFromTablesJson(raw: string): string {
  const header = '-- Generated from the stored JSON schema snapshot. Edit and save to keep this DDL.'
  let parsed: unknown
  try {
    parsed = raw?.trim() ? JSON.parse(raw) : null
  } catch {
    return `${header}\n-- Invalid JSON snapshot: write the DDL manually below.\n\nCREATE TABLE your_table (\n  id BIGINT PRIMARY KEY\n);\n`
  }
  if (!parsed || typeof parsed !== 'object') {
    return `${header}\n-- No schema snapshot stored yet: write the DDL manually below.\n\nCREATE TABLE your_table (\n  id BIGINT PRIMARY KEY\n);\n`
  }
  const blocks: string[] = []
  if (Array.isArray(parsed)) {
    for (const entry of parsed) {
      if (!entry || typeof entry !== 'object') continue
      const o = entry as Record<string, unknown>
      const name = String(o.name || o.table || o.table_name || '').trim()
      if (name) blocks.push(renderTable(name, o.columns ?? o))
    }
  } else {
    for (const [name, value] of Object.entries(parsed as Record<string, unknown>)) {
      blocks.push(renderTable(name, value))
    }
  }
  if (!blocks.length) {
    return `${header}\n-- Empty schema snapshot: write the DDL manually below.\n\nCREATE TABLE your_table (\n  id BIGINT PRIMARY KEY\n);\n`
  }
  return `${header}\n\n${blocks.join('\n\n')}\n`
}

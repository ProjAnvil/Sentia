// Enum detail renders values_json as key/value pairs, never as a raw JSON blob.
// Two stored shapes exist: an object map ({"ACTIVE": 1}) and an array of records
// ([{"value": 0, "label": "pending"}]). Both project onto the same read-only table.

export interface EnumPair {
  key: string
  value: string
}

function renderValue(v: unknown): string {
  if (v === null || v === undefined) return ''
  if (typeof v === 'string') return v
  if (typeof v === 'number' || typeof v === 'boolean') return String(v)
  return JSON.stringify(v)
}

function pairOfRecord(item: Record<string, unknown>, index: number): EnumPair {
  const hasCodeKey = 'key' in item || 'code' in item
  if (hasCodeKey) {
    return {
      key: String(item.key ?? item.code ?? index + 1),
      value: renderValue(item.value ?? item.label ?? item.text ?? ''),
    }
  }
  if ('value' in item || 'label' in item) {
    return {
      key: renderValue(item.value ?? index + 1),
      value: renderValue(item.label ?? item.text ?? item.name ?? ''),
    }
  }
  return { key: String(index + 1), value: renderValue(item) }
}

/** Parse values_json into display pairs. Malformed or empty input yields no rows. */
export function enumPairsOf(raw?: string | null): EnumPair[] {
  if (!raw || !raw.trim()) return []
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return []
  }
  if (Array.isArray(parsed)) {
    return parsed.map((item, i) => {
      if (item && typeof item === 'object' && !Array.isArray(item)) {
        return pairOfRecord(item as Record<string, unknown>, i)
      }
      return { key: String(i + 1), value: renderValue(item) }
    })
  }
  if (parsed && typeof parsed === 'object') {
    return Object.entries(parsed as Record<string, unknown>).map(([key, value]) => ({
      key,
      value: renderValue(value),
    }))
  }
  return [{ key: 'value', value: renderValue(parsed) }]
}

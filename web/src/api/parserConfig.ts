import { api } from './http'

export interface FormatConfig {
  engine: string
  image_read: boolean
  vision_provider_id: string
}

export interface ParserConfig {
  version: number
  formats: Record<string, FormatConfig>
  fallback: string[]
  vision_models: Record<string, boolean>
}

export interface ModelCapability {
  id: string
  name: string
  provider_name: string
  model_name: string
  vision: boolean
  vision_detected: boolean
  vision_override: boolean
}

export interface ParserEngine {
  id: string
  name: string
  formats: string[]
}

export interface ParserConfigPayload {
  config: ParserConfig
  models: ModelCapability[]
  engines: ParserEngine[]
}

export async function getParserConfig(): Promise<ParserConfigPayload> {
  const { data } = await api.get<ParserConfigPayload>('/parser-config')
  return data
}

export async function putParserConfig(payload: ParserConfigPayload): Promise<void> {
  // The server validates and stores only the policy object. models/engines are
  // read-only catalog data returned by GET.
  await api.put('/parser-config', payload.config)
}

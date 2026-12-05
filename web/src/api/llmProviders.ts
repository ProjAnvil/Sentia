import { api } from './http'

// Registered LLM provider view. The API returns key_set only; plaintext keys
// never cross the wire in responses.
export interface LLMProvider {
  id: string
  name: string
  base_url: string
  key_set: boolean
  model: string
  is_global: boolean
}

export interface LLMProviderPayload {
  name: string
  base_url: string
  key: string
  model: string
}

export interface LLMProviderList {
  providers: LLMProvider[]
  global_id: string
  bindings: Record<string, string>
}

export interface LLMProviderTestPayload {
  provider_id?: string
  base_url?: string
  key?: string
  model?: string
}

// Product functions that may bind their own provider. The order mirrors the
// backend feature catalog and the feature binding table.
export const PROVIDER_FEATURES = [
  'requirement', 'spec', 'plan', 'testcase', 'release',
  'chat', 'perception', 'kb', 'document_vision',
] as const

export type ProviderFeature = (typeof PROVIDER_FEATURES)[number]

export async function listLLMProviders(): Promise<LLMProviderList> {
  const { data } = await api.get<LLMProviderList>('/llm-providers')
  return data
}

export async function createLLMProvider(payload: LLMProviderPayload): Promise<LLMProvider> {
  const { data } = await api.post<LLMProvider>('/llm-providers', payload)
  return data
}

export async function updateLLMProvider(id: string, payload: LLMProviderPayload): Promise<LLMProvider> {
  const { data } = await api.put<LLMProvider>(`/llm-providers/${id}`, payload)
  return data
}

export async function deleteLLMProvider(id: string): Promise<void> {
  await api.delete(`/llm-providers/${id}`)
}

export async function setGlobalLLMProvider(id: string): Promise<void> {
  await api.put(`/llm-providers/${id}/global`)
}

export async function bindLLMProvider(featureId: ProviderFeature | string, providerId: string): Promise<void> {
  await api.put(`/llm-providers/bindings/${featureId}`, { provider_id: providerId })
}

export async function clearLLMProviderBinding(featureId: ProviderFeature | string): Promise<void> {
  await api.delete(`/llm-providers/bindings/${featureId}`)
}

export async function testLLMProvider(payload: LLMProviderTestPayload): Promise<void> {
  await api.post('/llm-providers/test', payload)
}

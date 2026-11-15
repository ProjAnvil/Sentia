// Workflows-page api (2026-11-15): the global run list + gate assignment. Same
// conventions as features.ts — snake_case bodies pass through unmapped, the
// module owns routing only. Page-load reads carry _silent (failures surface via
// useAsyncPage's ErrorState, not toasts); assign is a user action and keeps the
// interceptor toast on failure (errMsg covers the coded GATE_* errors).
import { api } from './http'

// Every run with its current node (GET /runs, backend aggregates the
// current-node join). status filters server-side; only "waiting_gate" is
// meaningful today, any other value returns the unfiltered list.
export const listAllRuns = (status?: string) =>
  api.get('/runs', { ...(status ? { params: { status } } : {}), _silent: true })

// Gate ownership marker (POST /runs/:id/nodes/:node/assign, body {user_id}):
// the caller needs gate:confirm and the target must belong to the node's
// GateRole group — coded failures: GATE_ROLE_REQUIRED / GATE_NOT_WAITING /
// VALIDATION_INVALID_PARAM.
export const assignNode = (runId: number | string, node: string, userId: number) =>
  api.post(`/runs/${runId}/nodes/${node}/assign`, { user_id: userId })

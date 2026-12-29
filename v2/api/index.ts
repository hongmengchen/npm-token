// Generated from OpenAPI by harness-core. Keep positional IPC callers type-safe.
import * as client from './client'
export const operations = {
  "check": () => client.callCheck(),
  "autoRefresh": () => client.callAutoRefresh(),
  "setToken": (input: Parameters<typeof client.callSetToken>[0]["input"]) => client.callSetToken({ input }),
  "auto": (input?: Parameters<typeof client.callAuto>[0]["input"]) => client.callAuto({ input }),
  "doctor": () => client.callDoctor(),
  "glabStatus": () => client.callGlabStatus(),
  "glabLogin": (input: Parameters<typeof client.callGlabLogin>[0]["input"]) => client.callGlabLogin({ input }),
  "glabLogout": (input: Parameters<typeof client.callGlabLogout>[0]["input"]) => client.callGlabLogout({ input })
} as const

export type Method = keyof typeof operations
export type Args<M extends Method> = Parameters<(typeof operations)[M]>
export type Result<M extends Method> = Awaited<ReturnType<(typeof operations)[M]>>
export function invoke<M extends Method>(method: M, ...args: Args<M>): Promise<Result<M>> {
  if (!Object.hasOwn(operations, method)) throw Error('Invalid plugin method')
  const call = operations[method] as (...args: Args<M>) => Promise<Result<M>>
  return call(...args)
}

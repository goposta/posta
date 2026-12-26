import api from './client'
import type { ApiResponse, PaginatedResponse, SmtpResolution, SmtpServer, SmtpServerInput, SmtpServerStats } from './types'

export const smtpApi = {
  list(page = 0, size = 20) {
    return api.get<PaginatedResponse<SmtpServer>>('/workspaces/current/smtp-servers', { params: { page, size } })
  },
  get(id: number) {
    return api.get<ApiResponse<SmtpServer>>(`/workspaces/current/smtp-servers/${id}`)
  },
  create(data: SmtpServerInput) {
    return api.post<ApiResponse<SmtpServer>>('/workspaces/current/smtp-servers', data)
  },
  update(id: number, data: Partial<SmtpServerInput>) {
    return api.put<ApiResponse<SmtpServer>>(`/workspaces/current/smtp-servers/${id}`, data)
  },
  delete(id: number) {
    return api.delete(`/workspaces/current/smtp-servers/${id}`)
  },
  test(id: number) {
    return api.post(`/workspaces/current/smtp-servers/${id}/test`)
  },
  stats(id: number, days = 30) {
    return api.get<ApiResponse<SmtpServerStats>>(`/workspaces/current/smtp-servers/${id}/stats`, { params: { days } })
  },
  statsSummary(days = 30) {
    return api.get<ApiResponse<SmtpServerStats[]>>('/workspaces/current/smtp-servers/stats', { params: { days } })
  },
  statsRange(from: string, to: string) {
    return api.get<ApiResponse<SmtpServerStats[]>>('/workspaces/current/smtp-servers/stats', { params: { from, to } })
  },
  resolve(sender: string) {
    return api.get<ApiResponse<SmtpResolution>>('/workspaces/current/smtp-servers/resolve', { params: { sender } })
  },
}

type SmtpTarget = { host: string; port: number; encryption?: string; username?: string }

export function needsPasswordAgain(saved: SmtpTarget | null, form: SmtpTarget) {
  if (!saved?.username) return false
  return saved.host !== form.host || saved.port !== form.port || saved.encryption !== form.encryption
}

export function smtpServerLabel(s: { name?: string; host: string }) {
  return s.name?.trim() || s.host
}

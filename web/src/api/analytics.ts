import api from './client'
import type { ApiResponse, AnalyticsResponse, BreakdownResponse, DashboardAnalyticsResponse, FailureReason, ProviderBreakdownResponse } from './types'

export type AnalyticsSource = 'api' | 'campaign' | 'other'

/** Narrows workspace analytics; values of one field are ORed, fields are ANDed. */
export interface AnalyticsFilter {
  server: string[]
  template: string[]
  sender: string[]
  source: string[]
}

export const emptyAnalyticsFilter = (): AnalyticsFilter => ({ server: [], template: [], sender: [], source: [] })

export const isFilterEmpty = (f?: AnalyticsFilter) =>
  !f || (!f.server.length && !f.template.length && !f.sender.length && !f.source.length)

function filterParams(f?: AnalyticsFilter): Record<string, string> {
  const params: Record<string, string> = {}
  if (!f) return params
  for (const k of ['server', 'template', 'sender', 'source'] as const) {
    if (f[k].length) params[k] = f[k].join(',')
  }
  return params
}

export const analyticsApi = {
  user(from?: string, to?: string, status?: string, filter?: AnalyticsFilter) {
    const params: Record<string, string> = filterParams(filter)
    if (from) params.from = from
    if (to) params.to = to
    if (status) params.status = status
    return api.get<ApiResponse<AnalyticsResponse>>('/workspaces/current/analytics', { params })
  },
  admin(from?: string, to?: string, status?: string) {
    const params: Record<string, string> = {}
    if (from) params.from = from
    if (to) params.to = to
    if (status) params.status = status
    return api.get<ApiResponse<AnalyticsResponse>>('/admin/analytics', { params })
  },
  dashboardAnalytics(from?: string, to?: string, filter?: AnalyticsFilter) {
    const params: Record<string, string> = filterParams(filter)
    if (from) params.from = from
    if (to) params.to = to
    return api.get<ApiResponse<DashboardAnalyticsResponse>>('/workspaces/current/analytics/dashboard', { params })
  },
  adminDashboardAnalytics(from?: string, to?: string) {
    const params: Record<string, string> = {}
    if (from) params.from = from
    if (to) params.to = to
    return api.get<ApiResponse<DashboardAnalyticsResponse>>('/admin/analytics/dashboard', { params })
  },
  providerBreakdown(from?: string, to?: string, filter?: AnalyticsFilter) {
    const params: Record<string, string> = filterParams(filter)
    if (from) params.from = from
    if (to) params.to = to
    return api.get<ApiResponse<ProviderBreakdownResponse>>('/workspaces/current/analytics/providers', { params })
  },
  adminProviderBreakdown(from?: string, to?: string) {
    const params: Record<string, string> = {}
    if (from) params.from = from
    if (to) params.to = to
    return api.get<ApiResponse<ProviderBreakdownResponse>>('/admin/analytics/providers', { params })
  },
  breakdown(by: 'template' | 'domain' | 'sender', from?: string, to?: string, filter?: AnalyticsFilter) {
    return api.get<ApiResponse<BreakdownResponse>>('/workspaces/current/analytics/breakdown', {
      params: { by, from, to, ...filterParams(filter) },
    })
  },
  failures(from?: string, to?: string, limit = 5, filter?: AnalyticsFilter) {
    return api.get<ApiResponse<{ reasons: FailureReason[] }>>('/workspaces/current/analytics/failures', {
      params: { from, to, limit, ...filterParams(filter) },
    })
  },
}

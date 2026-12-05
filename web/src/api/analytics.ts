import api from './client'
import type { ApiResponse, AnalyticsResponse, BreakdownResponse, DashboardAnalyticsResponse, FailureReason, ProviderBreakdownResponse } from './types'

export const analyticsApi = {
  user(from?: string, to?: string, status?: string) {
    const params: Record<string, string> = {}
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
  dashboardAnalytics(from?: string, to?: string) {
    const params: Record<string, string> = {}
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
  providerBreakdown(from?: string, to?: string) {
    const params: Record<string, string> = {}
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
  breakdown(by: 'template' | 'domain', from?: string, to?: string) {
    return api.get<ApiResponse<BreakdownResponse>>('/workspaces/current/analytics/breakdown', { params: { by, from, to } })
  },
  failures(from?: string, to?: string, limit = 5) {
    return api.get<ApiResponse<{ reasons: FailureReason[] }>>('/workspaces/current/analytics/failures', {
      params: { from, to, limit },
    })
  },
}

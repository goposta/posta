export interface ApiResponse<T> {
  success: boolean
  data: T
  error?: ApiError
}

export interface ApiError {
  code: string
  message: string
  error: string
}

export interface Pageable {
  current_page: number
  size: number
  total_pages: number
  total_elements: number
  empty: boolean
}

export interface PaginatedResponse<T> {
  success: boolean
  data: T[]
  pageable: Pageable
}

export interface User {
  id: number
  name: string
  email: string
  role: 'admin' | 'user'
  active: boolean
  two_factor_enabled: boolean
  auth_method: string
  plan_id: number | null
  scheduled_deletion_at: string | null
  email_verified_at: string | null
  created_at: string
  last_login_at: string | null
}

export interface AuthResponse {
  token: string
  user: User
}

export interface Email {
  id: number
  uuid: string
  user_id: number
  api_key_id: number
  api_key_name?: string
  smtp_hostname: string | null
  smtp_server_id?: number | null
  sender: string
  recipients: string[]
  subject: string
  template_name?: string
  html_body: string
  text_body: string
  attachments_json: string
  headers_json: string
  list_unsubscribe_url: string
  list_unsubscribe_post: boolean
  status: 'pending' | 'queued' | 'processing' | 'sent' | 'failed' | 'suppressed' | 'scheduled'
  error_message: string
  retry_count: number
  created_at: string
  sent_at: string | null
  scheduled_at: string | null
  provider?: string
}

export type InboundEmailStatus = 'received' | 'forwarded' | 'failed' | 'rejected' | 'quarantined'
export type InboundSource = 'smtp' | 'webhook'

export interface InboundAttachmentMeta {
  filename: string
  content_type: string
  size: number
  storage_key?: string
  content?: string
}

export interface InboundEmail {
  id: number
  uuid: string
  user_id: number
  workspace_id?: number | null
  domain_id: number
  message_id: string
  sender: string
  recipients: string[]
  subject: string
  text_body: string
  html_body: string
  attachments_json: string
  headers_json: string
  raw_storage_key?: string
  size: number
  spam_score?: number | null
  status: InboundEmailStatus
  source: InboundSource
  error_message?: string
  retry_count: number
  received_at: string
  forwarded_at?: string | null
  created_at: string
}

export interface ApiKey {
  id: number
  user_id: number
  name: string
  key_prefix: string
  created_at: string
  expires_at: string | null
  last_used_at: string | null
  revoked: boolean
  allowed_ips: string[] | null
  scopes: string[] | null
  created_by?: ActorRef | null
}

export interface Contact {
  id: number
  user_id: number
  email: string
  name: string
  sent_count: number
  fail_count: number
  suppressed: boolean
  last_sent_at: string | null
  created_at: string
}

export interface ApiKeyCreateResponse {
  key: string
  id: number
  name: string
  prefix: string
  scopes: string[] | null
  expires_at: string | null
  message: string
}

export interface SMTPCredential {
  id: number
  workspace_id: number
  user_id: number
  name: string
  username: string
  revoked: boolean
  allowed_ips: string[] | null
  created_at: string
  last_used_at: string | null
}

export interface SMTPCredentialCreateResponse {
  id: number
  name: string
  username: string
  password: string
  host: string
  port: number
  encryption: 'none' | 'starttls'
  created_at: string
  message: string
}

/** A template as the list returns it: the record plus the languages it is translated into. */
export interface TemplateListItem extends Template {
  languages: string[]
}

export interface ActorRef {
  id: number
  name: string
}

export interface Template {
  id: number
  user_id: number
  name: string
  display_name: string
  default_language: string
  active_version_id?: number | null
  description: string
  active_version?: TemplateVersion | null
  sample_data: string | null
  last_edited_by_id?: number | null
  created_by?: ActorRef | null
  last_edited_by?: ActorRef | null
  created_at: string
  updated_at?: string
}

export interface TemplateInput {
  name?: string
  display_name?: string
  sample_data?: string | null
  default_language?: string
  description?: string
}

/** A template being created or edited: creating sends the typed name and the server derives the identifier. */
export type TemplateDraft = TemplateInput & { name: string }

export interface TemplateExportLocalization {
  language: string
  subject_template: string
  html_template: string
  text_template: string
}

export interface TemplateExportVersion {
  version: number
  sample_data: string | null
  is_active: boolean
  stylesheet?: ExportStyleSheet | null
  localizations: TemplateExportLocalization[]
}

export interface TemplateExport {
  posta_version?: string
  exported_at?: string
  name: string
  description: string
  default_language: string
  sample_data: string | null
  versions: TemplateExportVersion[]
}

export interface TemplatePreview {
  subject: string
  html: string
  text: string
}

export interface SendTestInput {
  to: string[]
  from?: string
  language?: string
  template_data?: Record<string, any>
}

export interface SendTestResponse {
  id: string
  status: string
}

export interface TemplateVersion {
  id: number
  template_id: number
  version: number
  stylesheet_id?: number | null
  stylesheet?: StyleSheet | null
  localizations?: TemplateLocalization[] | null
  sample_data: string | null
  content_hash?: string
  created_at: string
}

export interface TemplateVersionInput {
  stylesheet_id?: number | null
  sample_data?: string | null
}

export interface TemplateLocalization {
  id: number
  version_id: number
  language: string
  subject_template: string
  html_template: string
  text_template: string
  builder_json?: string
  created_at: string
  updated_at?: string
}

export interface TemplateLocalizationInput {
  language: string
  subject_template: string
  html_template: string
  text_template: string
  builder_json?: string
}

export interface Language {
  id: number
  user_id: number
  code: string
  name: string
  is_default: boolean
  created_at: string
}

export interface LanguageInput {
  code: string
  name: string
  is_default?: boolean
}

export interface UnsubscribeListItem {
  id: number
  uuid: string
  user_id: number
  workspace_id?: number | null
  name: string
  public_name?: string
  description?: string
  active: boolean
  created_at: string
  updated_at?: string | null
}

export interface UnsubscribeListInput {
  name: string
  public_name?: string
  description?: string
  active?: boolean
}

export interface StyleSheet {
  id: number
  user_id: number
  name: string
  display_name: string
  css: string
  created_at: string
  updated_at?: string
}

export interface StyleSheetInput {
  name?: string
  display_name?: string
  css: string
}

export type ServerStatus = 'enabled' | 'disabled' | 'invalid'

export interface SharedServer {
  id: number
  name: string
  host: string
  port: number
  username: string
  encryption: 'none' | 'starttls' | 'ssl'
  max_retries: number
  status: ServerStatus
  allowed_domains: string[]
  security_mode: 'permissive' | 'strict'
  sent_count: number
  failed_count: number
  validation_error: string
  validated_at: string | null
  created_at: string
  updated_at: string
}

export interface SharedServerInput {
  name: string
  host: string
  port: number
  username?: string
  password?: string
  encryption?: 'none' | 'starttls' | 'ssl'
  max_retries?: number
  status?: ServerStatus
  allowed_domains?: string[]
  security_mode?: 'permissive' | 'strict'
}

export interface SmtpServer {
  id: number
  user_id: number
  name: string
  host: string
  port: number
  username: string
  password: string
  encryption: 'none' | 'starttls' | 'ssl'
  max_retries: number
  allowed_emails: string[]
  priority: number
  weight: number
  status: ServerStatus
  validation_error: string
  validated_at: string | null
  consecutive_failures: number
  last_failure_at: string | null
  last_failure_error: string
  circuit_open_until: string | null
  created_at: string
}

export interface SmtpServerTotals {
  smtp_server_id: number
  sent: number
  rejected: number
  faults: number
  success_rate: number
  last_sent_at: string | null
}

export interface SmtpServerDailyCount {
  date: string
  sent: number
  rejected: number
  faults: number
}

export interface SmtpServerStats extends SmtpServerTotals {
  from: string
  to: string
  daily: SmtpServerDailyCount[]
}

export interface SmtpCandidate {
  id: number
  name: string
  host: string
  priority: number
  weight: number
  match: 'listed' | 'any_sender'
  paused_until?: string
}

export interface SmtpSkipped {
  id: number
  name: string
  host: string
  reason: 'disabled' | 'invalid' | 'sender_not_allowed'
}

export interface SmtpResolution {
  sender: string
  candidates: SmtpCandidate[]
  skipped: SmtpSkipped[]
  problem?: 'no_enabled_server' | 'sender_not_allowed'
}

export interface EmailStatusCount {
  status: Email['status']
  count: number
}

export interface BreakdownRow {
  key: string
  sent: number
  failed: number
  suppressed: number
  bounced: number
  total: number
  delivery_rate: number
  bounce_rate: number
}

export interface BreakdownResponse {
  by: 'template' | 'domain' | 'sender'
  rows: BreakdownRow[] | null
}

export type FailureKind = 'rejected' | 'temporary' | 'server' | 'setup' | 'other'

export interface FailureReason {
  reason: string
  kind: FailureKind
  count: number
}

export interface SmtpServerInput {
  name?: string
  host: string
  port: number
  username: string
  password: string
  encryption: 'none' | 'starttls' | 'ssl'
  max_retries?: number
  allowed_emails?: string[]
  priority?: number
  weight?: number
  status?: ServerStatus
}

export interface Domain {
  id: number
  user_id: number
  domain: string
  ownership_verified: boolean
  spf_verified: boolean
  dkim_verified: boolean
  dmarc_verified: boolean
  verification_token: string
  created_at: string
  dns_records?: DnsRecords
}

export interface DnsRecords {
  verification: DnsRecord
  spf: DnsRecord
  dkim: DnsRecord
  dmarc: DnsRecord
}

export interface DnsRecord {
  type: string
  name: string
  value: string
}

export interface AdminDomainRow {
  id: number
  domain: string
  workspace_id?: number | null
  workspace_name: string
  owner_id: number
  owner_email: string
  ownership_verified: boolean
  spf_verified: boolean
  dkim_verified: boolean
  dmarc_verified: boolean
  fully_verified: boolean
  created_at: string
}

export interface AdminDomainDetail extends AdminDomainRow {
  verification_token: string
  records: DnsRecords | null
  /** Set when a different workspace already holds this name verified. */
  conflict_workspace_id?: number | null
  conflict_workspace_name?: string
}

export interface AdminWorkspaceRow {
  id: number
  display_name: string
  name: string
  system: boolean
  owner_id: number
  owner_name: string
  owner_email: string
  plan_id: number | null
  plan_name: string
  member_count: number
  /** A platform admin took the workspace's hosted form pages offline. */
  hosted_forms_disabled: boolean
  created_at: string
}

export interface AdminWorkspaceMember {
  user_id: number
  name: string
  email: string
  active: boolean
  role: WorkspaceRole
  joined_at: string
}

export interface AdminWorkspaceDetail extends AdminWorkspaceRow {
  description: string
  default_language: string
  updated_at: string
  members: AdminWorkspaceMember[]
  pending_invitations: number
  usage: {
    emails: number
    templates: number
    contacts: number
    subscribers: number
    campaigns: number
    domains: number
    smtp_servers: number
    api_keys: number
    webhooks: number
  }
}

export interface AdminDomainVerifyResult {
  domain: Domain
  verification: {
    ownership_verified: boolean
    spf_verified: boolean
    dkim_verified: boolean
    dmarc_verified: boolean
    spf_record?: string
    dkim_record?: string
    dmarc_record?: string
  }
  fully_verified: boolean
  /** Set when DNS passed but another workspace already holds the name verified. */
  conflict_workspace_id?: number | null
  conflict_workspace_name?: string
}

export interface Webhook {
  id: number
  user_id: number
  url: string
  events: string[]
  filters: string[] | null
  secret?: string
  created_at: string
}

export interface WebhookInput {
  url: string
  events: string[]
  filters: string[]
}

export interface Bounce {
  id: number
  user_id: number
  email_id: number
  recipient: string
  type: 'hard' | 'soft' | 'complaint'
  reason: string
  created_at: string
}

export interface Suppression {
  id: number
  user_id: number
  email: string
  list_id?: number | null
  kind?: string
  reason: string
  created_at: string
}

export interface WebhookDelivery {
  id: number
  webhook_id: number
  user_id: number
  event: string
  status: 'success' | 'failed'
  http_status_code: number
  error_message?: string
  attempt: number
  created_at: string
}

export interface WebhookDeliveryStats {
  total_deliveries: number
  success_deliveries: number
  failed_deliveries: number
  success_rate: number
}

export interface DashboardStats {
  total_emails: number
  queued_emails: number
  processing_emails: number
  sent_emails: number
  failed_emails: number
  suppressed_emails: number
  failure_rate: number
  total_domains: number
  total_smtp_servers: number
  total_api_keys: number
  active_api_keys: number
  total_contacts: number
  total_bounces: number
  total_suppressions: number
  total_webhooks: number
  total_contact_lists: number
  total_inbound: number
  forwarded_inbound: number
  failed_inbound: number
  daily_volume: DailyVolume[]
  webhook_deliveries: WebhookDeliveryStats | null
  unverified_domains: number
  expiring_api_keys: number
  bounce_rate: number
  total_forms: number
  total_messages: number
  unread_messages: number
  spam_messages: number
  total_templates: number
  total_campaigns: number
  total_subscribers: number
  features: DashboardFeatures
}

export interface DashboardFeatures {
  messages: boolean
  inbound: boolean
  relay: boolean
  chat: boolean
}

export interface DailyVolume {
  date: string
  sent: number
  failed: number
}

export interface AdminMetrics {
  total_users: number
  total_emails: number
  queued_emails: number
  processing_emails: number
  sent_emails: number
  failed_emails: number
  suppressed_emails: number
  failure_rate: number
  total_api_keys: number
  active_api_keys: number
  total_bounces: number
  total_suppressions: number
  active_workers: number
  shared_smtp_servers: number
  total_domains: number
  total_workspaces: number
  // Always emitted by the platform metrics endpoint; zero when inbound is off.
  total_inbound: number
  forwarded_inbound: number
  failed_inbound: number
  received_inbound: number
  rejected_inbound: number
  webhook_deliveries: WebhookDeliveryStats | null
  server_uptime_seconds: number
  current_goroutines: number
  current_memory_usage: number
  active_sessions: number
  failed_logins_last_24h: number
  two_factor_adoption_rate: number
  two_factor_users: number
  users_without_workspace: number
}

export interface WorkerStatus {
  active_workers: number
  workers: WorkerDetail[]
  server_version?: string
  version_mismatch?: boolean
}

export interface SystemStatus {
  server_uptime_seconds: number
  current_goroutines: number
  current_memory_usage: number
}

export interface WorkerDetail {
  host: string
  pid: number
  queues: Record<string, number>
  type: 'embedded' | 'standalone'
  version?: string
  outdated?: boolean
}

export interface Event {
  id: number
  category: 'user' | 'email' | 'system' | 'audit'
  type: string
  workspace_id?: number | null
  actor_id: number | null
  actor_name: string
  client_ip?: string
  message: string
  metadata: string
  created_at: string
}

export interface UserDetailMetrics {
  user: User
  total_emails: number
  sent_emails: number
  failed_emails: number
  suppressed_emails: number
  failure_rate: number
  total_api_keys: number
  active_api_keys: number
  total_contacts: number
  total_bounces: number
  total_suppressions: number
  total_domains: number
  total_smtp_servers: number
  total_inbound?: number
  forwarded_inbound?: number
  failed_inbound?: number
  webhook_deliveries: WebhookDeliveryStats | null
}

export interface DailyCount {
  date: string
  count: number
}

export interface StatusBreakdown {
  status: string
  count: number
}

export interface AnalyticsResponse {
  daily_counts: DailyCount[]
  status_breakdown: StatusBreakdown[]
}

export interface DeliveryRatePoint {
  date: string
  sent: number
  failed: number
  total: number
  delivery_rate: number
}

export interface BounceRatePoint {
  date: string
  hard: number
  soft: number
  complaint: number
  total: number
}

export interface LatencyPercentiles {
  p50: number
  p75: number
  p90: number
  p99: number
  avg: number
}

export interface DashboardAnalyticsResponse {
  delivery_rate_trends: DeliveryRatePoint[]
  bounce_rate_trends: BounceRatePoint[]
  latency_percentiles: LatencyPercentiles
}

export interface ProviderBreakdownPoint {
  provider: string
  sent: number
  failed: number
  /** Blocked before sending because every recipient was suppressed. Not a bounce. */
  suppressed: number
  total: number
  delivery_rate: number
}

export interface ProviderBreakdownResponse {
  providers: ProviderBreakdownPoint[]
}

export interface ContactList {
  id: number
  user_id: number
  name: string
  description: string
  created_at: string
  updated_at: string
}

export interface ContactListWithCount extends ContactList {
  member_count: number
}

export interface ContactListMember {
  id: number
  list_id: number
  email: string
  name: string
  created_at: string
}

export interface AdminSetting {
  id: number
  key: string
  value: string
  type: 'string' | 'int' | 'bool'
  created_at: string
  updated_at: string
}

export interface AdminSettingInput {
  key: string
  value: string
  type: string
}

export interface UserSettings {
  id: number
  user_id: number
  timezone: string
  default_sender_name: string
  default_sender_email: string
  email_notifications: boolean
  notification_email: string
  webhook_retry_count: number
  default_template_id: number | null
  api_key_expiry_days: number
  bounce_auto_suppress: boolean
  daily_report: boolean
  notify_bounce_alerts: boolean
  notify_api_key_expiry: boolean
  notify_workspace_activity: boolean
  notify_new_message: boolean
  notify_new_chat: boolean
  created_at: string
  updated_at: string
}

export interface CronJob {
  name: string
  schedule: string
  running: boolean
  last_run_at: string | null
  last_error?: string
  next_run_at: string | null
}

export interface UpdateInfo {
  current_version: string
  latest_version?: string
  release_url?: string
  published_at?: string
  /** False when up to date, when checks are disabled, and when this exact version was dismissed. */
  update_available: boolean
  enabled: boolean
  checked_at?: string
  /** Set when the checker could not reach GitHub, so a silent failure is visible. */
  last_error?: string
}

export interface Setup2FAResponse {
  secret: string
  url: string
}

export interface UserProfile extends User {
  require_verified_domain: boolean
  scheduled_deletion_at: string | null
  email_verification_required: boolean
  default_workspace_id: number | null
}

export interface ExportStyleSheet {
  name: string
  css: string
}

export interface ExportLanguage {
  code: string
  name: string
}

export interface ExportContact {
  email: string
  name: string
  sent_count: number
  fail_count: number
}

export interface ExportContactList {
  name: string
  description: string
  members: ExportContactMember[]
}

export interface ExportContactMember {
  email: string
  name: string
  data?: string
}

export interface ExportSuppression {
  email: string
  reason: string
}

export interface ExportWebhook {
  url: string
  events: string[]
  filters?: string[]
}

export interface ExportUserSettings {
  timezone: string
  default_sender_name: string
  default_sender_email: string
  email_notifications: boolean
  notification_email: string
  webhook_retry_count: number
  api_key_expiry_days: number
  bounce_auto_suppress: boolean
  daily_report: boolean
}

export interface GDPRDeleteResult {
  deleted: number
  message: string
}

export interface WorkspaceDataExport {
  posta_version?: string
  exported_at?: string
  workspace_settings: ExportWorkspaceSettings
  templates: TemplateExport[]
  stylesheets: ExportStyleSheet[]
  languages: ExportLanguage[]
  contacts: ExportContact[]
  contact_lists: ExportContactList[]
  suppressions: ExportSuppression[]
  webhooks: ExportWebhook[]
  smtp_servers: ExportSMTPServer[]
  domains: ExportDomain[]
  subscribers: ExportSubscriber[]
  subscriber_lists: ExportSubscriberList[]
}

export interface ExportWorkspaceSettings {
  name: string
  description: string
  default_language: string
}

export interface ExportSMTPServer {
  host: string
  port: number
  username: string
  encryption: string
  max_retries: number
  allowed_emails?: string[]
}

export interface ExportDomain {
  domain: string
}

export interface ExportSubscriber {
  email: string
  name: string
  status: string
  custom_fields?: Record<string, unknown>
  timezone?: string
  language?: string
}

export interface ExportSubscriberList {
  name: string
  description: string
  type: string
  filter_rules?: { field: string; operator: string; value: unknown }[]
}

export type WorkspaceRole = 'owner' | 'admin' | 'editor' | 'viewer'

export interface Workspace {
  id: number
  display_name: string
  name: string
  description: string
  owner_id: number
  role: WorkspaceRole
  system: boolean
  created_at: string
}

export interface WorkspaceSettings {
  id: number
  workspace_id: number
  timezone: string
  default_sender_name: string
  default_sender_email: string
  webhook_retry_count: number
  api_key_expiry_days: number
  bounce_auto_suppress: boolean
  require_verified_domain: boolean
  track_opens: boolean
  track_clicks: boolean
  created_at: string
  updated_at: string
}

export interface WorkspaceInput {
  display_name?: string
  name?: string
  description?: string
  /** Starter templates, stylesheet and languages. Omitted means true. */
  seed_defaults?: boolean
}

export interface WorkspaceMember {
  id: number
  user_id: number
  name: string
  email: string
  role: WorkspaceRole
  created_at: string
}

export interface WorkspaceInvitation {
  id: number
  workspace_id: number
  workspace?: string
  email: string
  role: WorkspaceRole
  status: 'pending' | 'accepted' | 'declined'
  expires_at: string
  created_at: string
}

export interface InviteMemberInput {
  email: string
  role: WorkspaceRole
}

export interface OAuthProviderInfo {
  id: number
  name: string
  display_name: string
  type: 'google' | 'oidc'
}

export interface OAuthLinkedAccount {
  id: number
  provider_id: number
  provider_name: string
  provider_type: string
  email: string
  created_at: string
}

export interface OAuthProviderAdmin {
  id: number
  display_name: string
  name: string
  type: string
  issuer: string
  scopes: string
  enabled: boolean
  hidden: boolean
  auto_register: boolean
  trust_email: boolean
  allowed_domains: string
  created_at: string
}

export interface OAuthProviderInput {
  display_name?: string
  name: string
  type: string
  client_id: string
  client_secret: string
  issuer?: string
  auth_url?: string
  token_url?: string
  userinfo_url?: string
  scopes?: string
  auto_register?: boolean
  trust_email?: boolean
  hidden?: boolean
  allowed_domains?: string
}

export interface SSODiscovery {
  name: string
  display_name: string
  type: string
}

export interface WorkspaceSSOConfig {
  provider_id: number
  provider_name: string
  enforce_sso: boolean
  auto_provision: boolean
  allowed_domains: string
}

export type SubscriberStatus = 'subscribed' | 'unsubscribed' | 'bounced' | 'complained'

export interface Subscriber {
  id: number
  email: string
  name: string
  status: SubscriberStatus
  custom_fields: Record<string, any>
  subscribed_at: string | null
  unsubscribed_at: string | null
  created_at: string
  updated_at: string | null
}

export type SubscriberListType = 'static' | 'dynamic'

export interface FilterRule {
  field: string
  operator: 'eq' | 'neq' | 'contains' | 'starts_with' | 'ends_with' | 'gt' | 'lt' | 'in'
  value: any
}

export interface SubscriberListItem {
  id: number
  name: string
  description: string
  type: SubscriberListType
  filter_rules?: FilterRule[]
  member_count: number
  created_at: string
  updated_at: string | null
}

export interface BulkImportResult {
  created: number
  skipped: number
  total: number
  // Imported anyway, with no timezone.
  invalid_timezones?: number
}

export type CampaignStatus = 'draft' | 'scheduled' | 'sending' | 'sent' | 'paused' | 'cancelled'

export interface CampaignStats {
  total: number
  pending: number
  queued: number
  sent: number
  failed: number
  skipped: number
}

export interface Campaign {
  id: number
  name: string
  subject: string
  from_email: string
  from_name: string
  template_id: number
  template_version_id?: number
  language: string
  template_data?: Record<string, any>
  status: CampaignStatus
  list_id: number
  send_rate: number
  scheduled_at?: string
  started_at?: string
  completed_at?: string
  track_opens?: boolean
  track_clicks?: boolean
  created_at: string
  updated_at?: string
  stats?: CampaignStats
}

export type CampaignMessageStatus = 'pending' | 'queued' | 'sent' | 'failed' | 'skipped'

export interface CampaignMessage {
  id: number
  campaign_id: number
  subscriber_id: number
  email_id?: number
  status: CampaignMessageStatus
  error_message?: string
  sent_at?: string
  created_at: string
  subscriber?: Subscriber
}

export interface Plan {
  id: number
  name: string
  description: string
  is_default: boolean
  is_active: boolean
  daily_rate_limit: number
  hourly_rate_limit: number
  max_attachment_size_mb: number
  max_batch_size: number
  max_api_keys: number
  max_domains: number
  max_smtp_servers: number
  max_chat_widgets: number
  max_chat_agents: number
  monthly_conversation_limit: number
  max_workspaces: number
  email_log_retention_days: number
  created_at: string
  updated_at: string
}

export interface AdminWorkspace {
  id: number
  display_name: string
  name: string
  owner_id: number
  plan_id: number | null
  plan_name: string
  created_at: string
  updated_at: string
}

export interface PlanInput {
  name: string
  description: string
  is_default?: boolean
  daily_rate_limit: number
  hourly_rate_limit: number
  max_attachment_size_mb: number
  max_batch_size: number
  max_api_keys: number
  max_domains: number
  max_smtp_servers: number
  max_chat_widgets: number
  max_chat_agents: number
  monthly_conversation_limit: number
  max_workspaces: number
  email_log_retention_days: number
}

export interface CampaignAnalyticsData {
  analytics: {
    total_messages: number; sent_messages: number; failed_messages: number
    opened_messages: number; clicked_messages: number; bounced_messages: number; unsubscribed: number
    delivery_rate: number; open_rate: number; click_rate: number; bounce_rate: number; unsubscribe_rate: number
  }
  links: Array<{ id: number; original_url: string; hash: string; click_count: number }>
  open_series: Array<{ time: string; count: number }>
  click_series: Array<{ time: string; count: number }>
}

export type FormStatus = 'active' | 'paused' | 'archived'
/** inbox: submissions are conversations. collect: responses read as a table. */
export type FormMode = 'inbox' | 'collect'
export type MessagePriority = 'low' | 'normal' | 'high' | 'urgent'
export type NotifyMode = 'immediate' | 'hourly' | 'daily' | 'off'
export type MessageStatus = 'received' | 'flagged' | 'quarantined' | 'rejected'
export type MessageState = 'new' | 'open' | 'replied' | 'closed' | 'spam'
export type MessageReplyKind = 'operator' | 'inbound'
export type FilterKind = 'keyword' | 'phrase' | 'regex' | 'email' | 'domain' | 'ip'
export type FilterAction = 'score' | 'flag' | 'quarantine' | 'reject' | 'allowlist'

export interface Form {
  id: number
  uuid: string
  workspace_id?: number | null
  display_name: string
  name: string
  description: string
  public_key: string
  status: FormStatus
  mode: FormMode
  allowed_origins: string[]
  strict_origin: boolean
  redirect_url: string
  max_body_bytes: number
  max_fields: number
  allow_attachments: boolean
  honeypot_field: string
  require_nonce: boolean
  min_fill_seconds: number
  scan_enabled: boolean
  flag_threshold: number
  quarantine_threshold: number
  reject_threshold: number
  notify_enabled: boolean
  notify_emails: string[]
  notify_mode: NotifyMode
  notify_on_flagged: boolean
  /** Leave answers to personal-data questions out of webhook payloads. */
  redact_pii_in_webhooks: boolean
  /** The deployment encrypts personal-data answers at rest; they cannot be filtered or searched. */
  pii_encrypted?: boolean
  reply_from: string
  reply_from_name: string
  retention_days: number
  fields?: FormField[] | null
  schema_version: number
  unknown_fields: 'keep' | 'drop' | 'reject'
  error_redirect_url: string
  confirmation_message: string
  closed_message: string
  close_at?: string | null
  max_responses: number
  allow_another_response: boolean
  appearance?: FormAppearance | null
  message_count: number
  spam_count: number
  last_message_at?: string | null
  created_at: string
  updated_at?: string | null
}

export interface FormFieldOption {
  value: string
  label?: string
  /** Single choice only: a later section's key, or "submit". */
  goto?: string
}

export type FormFieldType =
  | 'text' | 'textarea' | 'email' | 'phone' | 'number' | 'url' | 'date' | 'time'
  | 'select' | 'multiselect' | 'checkbox' | 'scale' | 'rating' | 'hidden'
  /** Not a question: starts a new page. */
  | 'section'

export type FormFieldRole = '' | 'sender_email' | 'sender_name' | 'sender_phone' | 'subject' | 'body'

export interface FormField {
  key: string
  label: string
  type: FormFieldType
  required?: boolean
  role?: FormFieldRole
  pii?: boolean
  min_len?: number
  max_len?: number
  min?: number
  max?: number
  pattern?: string
  options?: FormFieldOption[]
  display?: '' | 'radio' | 'dropdown' | 'checkboxes' | 'list'
  min_label?: string
  max_label?: string
  placeholder?: string
  help?: string
  archived?: boolean
  /** Sections only: where the page leads, a later section's key or "submit". */
  next?: string
}

export interface FormAppearance {
  accent?: string
  theme?: '' | 'light' | 'dark' | 'auto'
  header_image_url?: string
}

export interface MessageField {
  key: string
  value: string
}

export interface MessageReply {
  id: number
  uuid: string
  message_id: number
  kind: MessageReplyKind
  author_id?: number | null
  from_addr: string
  to_addr: string
  subject: string
  html_body: string
  text_body: string
  email_uuid?: string
  sender_mismatch?: boolean
  created_at: string
  author?: { id: number; name: string; email: string } | null
}

export interface Message {
  id: number
  uuid: string
  workspace_id?: number | null
  form_id: number
  sender_email: string
  sender_name: string
  sender_phone: string
  subject: string
  body: string
  client_ip?: string
  user_agent?: string
  referer?: string
  origin?: string
  status: MessageStatus
  state: MessageState
  spam_score: number
  scan_reasons: string[] | null
  tags: string[]
  priority: MessagePriority
  team_id?: number | null
  team?: { id: number; name: string } | null
  matched_rules?: string[] | null
  /** The rules that routed this submission, by name. */
  routed_by?: { uuid: string; name: string }[]
  notified_at?: string | null
  assigned_to_id?: number | null
  read_at?: string | null
  replied_at?: string | null
  reply_count: number
  created_at: string
  updated_at?: string | null
  fields?: MessageField[]
  /** Typed answers, for forms with questions. */
  data?: Record<string, unknown> | null
  schema_version?: number
  attachments?: InboundAttachmentMeta[]
  form?: Form | null
  assigned_to?: { id: number; name: string; email: string } | null
  replies?: MessageReply[]
}

export interface MessageFilterRule {
  id: number
  workspace_id?: number | null
  form_id?: number | null
  /** Scopes the filter to one chat widget. */
  widget_id?: number | null
  kind: FilterKind
  pattern: string
  action: FilterAction
  score: number
  fields: string[] | null
  case_sensitive: boolean
  enabled: boolean
  hit_count: number
  last_hit_at?: string | null
  note: string
  created_at: string
  updated_at?: string | null
}

export interface MessageStats {
  total: number
  unread: number
  spam: number
  forms: number
}

export interface FormSnippet {
  endpoint: string
  public_key: string
  html: string
  fetch: string
  widget: string
  share_url: string
  /** Why the share link is offline: the instance serves no hosted pages, or an admin took this workspace's offline. */
  share_unavailable?: 'platform' | 'workspace'
}

export interface SubmissionOptionCount {
  value: string
  label: string
  count: number
}

export interface SubmissionFieldSummary {
  key: string
  label: string
  type: FormFieldType
  pii?: boolean
  answered: number
  options?: SubmissionOptionCount[]
  mean?: number
  min?: number
  max?: number
  samples?: string[]
  samples_hidden?: boolean
}

export interface SubmissionSummary {
  total: number
  truncated: boolean
  fields: SubmissionFieldSummary[]
}

/** One answer filter: equality, or a bound on number, scale, rating, date and time questions. */
export interface SubmissionFieldFilter {
  key: string
  op: 'eq' | 'gte' | 'lte'
  value: string
}

export interface SubmissionQuery {
  page?: number
  size?: number
  status?: string
  q?: string
  after?: string
  before?: string
  tag?: string
  priority?: string
  filters?: SubmissionFieldFilter[]
}

export interface TagCount {
  tag: string
  count: number
}

export type RuleOp =
  | 'eq' | 'neq' | 'in' | 'not_in' | 'contains' | 'not_contains' | 'matches'
  | 'exists' | 'not_exists' | 'gt' | 'gte' | 'lt' | 'lte'

export interface RuleCondition {
  /** A question key, or a built-in: $origin, $referer, $sender_email, $spam_score, $status. */
  field: string
  op: RuleOp
  value?: string | number | boolean | string[] | null
}

export type RuleActionType =
  | 'notify_emails' | 'notify_members' | 'notify_team' | 'assign_member' | 'assign_team'
  | 'add_tags' | 'set_priority' | 'webhook' | 'suppress_default'

export interface RuleAction {
  type: RuleActionType
  emails?: string[]
  user_ids?: number[]
  team_id?: number | null
  tags?: string[]
  priority?: string
  webhook_id?: number | null
}

export interface FormRule {
  id: number
  uuid: string
  form_id: number
  name: string
  position: number
  enabled: boolean
  match: 'all' | 'any'
  conditions: RuleCondition[]
  actions: RuleAction[]
  stop: boolean
  hit_count: number
  last_hit_at?: string | null
  created_at: string
  updated_at?: string | null
}

export type FormRuleInput = Pick<FormRule, 'name' | 'enabled' | 'match' | 'conditions' | 'actions' | 'stop'>

export interface RuleOutcome {
  notify?: { email?: string; user_id?: number; team_id?: number }[]
  assign_user?: number
  assign_team?: number
  tags?: string[]
  priority?: string
  webhooks?: number[]
  suppress_default?: boolean
  matched?: string[]
}

export interface RuleTestResult {
  scanned: number
  matched: number
  rules: { index: number; name: string; matches: number }[]
  samples: {
    message_uuid: string
    sender: string
    subject: string
    received_at: string
    matched: number[]
    outcome: RuleOutcome
  }[]
}

export interface Team {
  id: number
  uuid: string
  name: string
  email: string
  members?: { team_id: number; user_id: number; user?: { id: number; name: string } | null }[]
  created_at: string
}

export interface TeamMemberView {
  user_id: number
  name: string
  email: string
  role: string
}

export interface TeamRuleRef {
  id: number
  name: string
  enabled: boolean
  form_id: number
  form_name: string
}

export interface TeamDetail {
  id: number
  uuid: string
  name: string
  email: string
  created_at: string
  members: TeamMemberView[]
  /** Routing rules that notify or assign this team. */
  rules: TeamRuleRef[]
  /** Submissions routed to the team that are new or open. */
  open_messages: number
  messages: number
}

export interface TeamInput {
  name: string
  email?: string
  user_ids: number[]
}

export type ChatWidgetStatus = 'active' | 'paused' | 'archived'
export type ChatState = 'open' | 'pending' | 'closed' | 'spam'
/** note is an agent's internal note, which the visitor never sees. */
export type ChatAuthorKind = 'visitor' | 'agent' | 'system' | 'note'
export type ChatPresenceStatus = 'online' | 'away' | 'offline'
export type ChatOfflineMode = 'email' | 'hide'

/** A staffed range on one weekday: day 0 is Sunday, times are HH:MM. */
export interface ChatHoursRange {
  day: number
  from: string
  to: string
}

/** Weekly staffed hours in one time zone. No days means always. */
export interface ChatBusinessHours {
  timezone?: string
  days?: ChatHoursRange[]
}

export interface ChatWidget {
  id: number
  uuid: string
  workspace_id?: number
  name: string
  display_name: string
  public_key: string
  status: ChatWidgetStatus
  allowed_origins: string[] | null
  strict_origin: boolean
  title: string
  greeting: string
  accent_color: string
  position: 'left' | 'right'
  avatar_url: string
  show_agent_names: boolean
  ask_rating: boolean
  home: ChatHome | null
  theme: ChatTheme
  /** auto follows each visitor's browser; a code makes the widget always speak that language. */
  language: string
  launcher: ChatLauncher | null
  teaser: ChatTeaser | null
  one_open_conversation: boolean
  require_email: boolean
  require_name: boolean
  business_hours: ChatBusinessHours | null
  offline_mode: ChatOfflineMode
  offline_greeting: string
  reply_from: string
  reply_from_name: string
  scan_enabled: boolean
  flag_threshold: number
  quarantine_threshold: number
  reject_threshold: number
  max_message_bytes: number
  allow_attachments: boolean
  auto_assign: boolean
  max_open_per_agent: number
  retention_days: number
  has_identity_secret: boolean
  last_edited_by_id?: number
  created_at: string
  updated_at?: string
  last_edited_by?: { id: number; name: string }
}

export type ChatHomeItemKind = 'message' | 'link' | 'card'

export type ChatTheme = 'auto' | 'light' | 'dark'

export interface ChatLauncher {
  label?: string
  icon?: '' | 'chat' | 'help' | 'mail'
  offset_x?: number
  offset_y?: number
  hide_on_mobile?: boolean
}

export interface ChatTeaser {
  enabled: boolean
  text?: string
  delay_seconds: number
  paths?: string[]
}

export interface ChatWidgetAsset {
  id: string
  filename: string
  content_type: string
  size: number
  url: string
  created_at: string
}

export interface ChatHomeItem {
  id: string
  kind: ChatHomeItemKind
  title: string
  body?: string
  url?: string
  link_label?: string
  new_tab: boolean
  image_asset?: string
}

export interface ChatHelpLink {
  id: string
  title: string
  description?: string
  url: string
}

export interface ChatHome {
  enabled: boolean
  show_reply_time?: boolean
  show_agents?: boolean
  logo_asset?: string
  header_color?: string
  headline?: string
  items?: ChatHomeItem[]
  help_title?: string
  help_links?: ChatHelpLink[]
}

export interface ChatWidgetSnippet {
  public_key: string
  script_url: string
  html: string
}

export interface ChatVisitor {
  id: number
  uuid: string
  widget_id: number
  name: string
  email: string
  first_seen_ip: string
  last_seen_ip: string
  user_agent: string
  last_page_url: string
  last_seen_at: string
  created_at: string
  /** Set only by a signed identity from the customer's server. */
  email_verified?: boolean
  external_id?: string
  attributes?: Record<string, string | number | boolean> | null
  banned_at?: string | null
}

export interface ChatAttachment {
  filename: string
  content_type: string
  size: number
}

export interface ChatVisitorContext {
  visitor: ChatVisitor | null
  history: ChatConversation[]
  contact?: { id: number; email: string; name: string } | null
}

export interface ChatSnippet {
  id: number
  shortcut: string
  title: string
  body: string
  created_at?: string
  updated_at?: string
}

export interface ChatAnalytics {
  conversations: number
  open: number
  closed: number
  spam: number
  messages: number
  unanswered: number
  first_response_avg: number | null
  first_response_median: number | null
  resolution_avg: number | null
  resolution_median: number | null
  by_day: { day: string; conversations: number }[]
  home_clicks?: { widget_id: number; item_id: string; title: string; clicks: number }[]
}

export interface ChatConversation {
  id: number
  uuid: string
  workspace_id?: number
  widget_id: number
  visitor_id: number
  state: ChatState
  status: 'received' | 'flagged' | 'quarantined' | 'rejected'
  spam_score: number
  scan_reasons?: string[] | null
  assigned_to_id?: number | null
  visitor_read_seq: number
  agent_read_seq: number
  emailed_through_seq: number
  /** Computed on GET: the visitor's widget is connected now. */
  visitor_live?: boolean
  /** Computed on GET: a reply now would reach the visitor by email. */
  reply_by_email?: boolean
  last_seq: number
  last_author_kind: ChatAuthorKind | ''
  last_message_preview: string
  /** The visitor's rating once the conversation closed. */
  rating?: 'good' | 'bad' | ''
  rating_comment?: string
  rated_at?: string
  last_message_at: string
  last_visitor_msg_at?: string
  first_response_at?: string
  closed_at?: string | null
  start_page_url: string
  created_at: string
  updated_at?: string
  visitor?: ChatVisitor
  widget?: { id: number; name: string; display_name: string }
  assigned_to?: { id: number; name: string } | null
}

export interface ChatMessage {
  /** The message's UUID. */
  id: string
  seq: number
  author_kind: ChatAuthorKind
  author_id?: number
  body: string
  client_msg_id?: string
  /** "email" for a visitor's emailed answer. */
  channel?: 'chat' | 'email'
  /** Set on agent messages delivered to a visitor who left, by email. */
  email_uuid?: string
  attachments?: ChatAttachment[] | null
  created_at: string
  author?: { id: number; name: string }
}

export interface ChatSummary {
  awaiting_reply: number
}

/** Data of a chat.message event on the dashboard stream. */
export interface ChatMessageEvent {
  conversation_id: string
  message: ChatMessage
}

/** Data of a chat.conversation event on the dashboard stream. */
export interface ChatConversationEvent {
  conversation_id: string
  started?: boolean
  state: ChatState
  assigned_to_id: number | null
  last_seq: number
  rating?: 'good' | 'bad'
  visitor_name?: string
  preview?: string
}

/** One agent's status, from GET /chat/presence or a chat.presence event. */
export interface ChatAgentPresence {
  user_id: number
  status: ChatPresenceStatus
}

/** Data of a chat.typing event: the visitor is writing. */
export interface ChatTypingEvent {
  conversation_id: string
  author: ChatAuthorKind
  name?: string
}

/** Data of a chat.read event: how far the visitor has read. */
export interface ChatReadEvent {
  conversation_id: string
  reader: ChatAuthorKind
  seq: number
}

/** Data of a chat.visitor event: whether the visitor's widget is connected. */
export interface ChatVisitorEvent {
  conversation_id: string
  live: boolean
}

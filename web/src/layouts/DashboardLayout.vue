<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useThemeStore } from '../stores/theme'
import { useWorkspaceStore } from '../stores/workspace'
import { infoApi, type AppInfo } from '../api/info'
import { adminApi } from '../api/admin'
import NotificationBell from '../components/NotificationBell.vue'
import type { UpdateInfo } from '../api/types'
import EmailVerificationBanner from '../components/EmailVerificationBanner.vue'
import { useLicenseStore } from '../stores/license'
import { licenseApi } from '../api/license'
import { useChatStore } from '../stores/chat'
import { alertsOn, setAlerts } from '../composables/chatAlerts'
import { unifiedInboxApi } from '../api/unifiedInbox'
import { smtpApi } from '../api/smtp'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const theme = useThemeStore()
const wsStore = useWorkspaceStore()
const chat = useChatStore()
// One chat stream for the whole dashboard, restarted when the workspace changes.
watch(() => wsStore.currentWorkspaceId, (id) => {
  if (id) chat.start()
  else chat.stop()
}, { immediate: true })
// Counts the workspace's SMTP servers that are paused or fail their test, for a dot in the sidebar.
const smtpTrouble = ref(0)
let smtpCheckedAt = 0
const SMTP_CHECK_MS = 60_000
async function checkSmtp(force = false) {
  if (!wsStore.currentWorkspaceId) {
    smtpTrouble.value = 0
    return
  }
  if (!force && Date.now() - smtpCheckedAt < SMTP_CHECK_MS) return
  smtpCheckedAt = Date.now()
  try {
    const res = await smtpApi.list(0, 100)
    const now = Date.now()
    smtpTrouble.value = res.data.data.filter(
      (s) => s.status === 'invalid' || (s.status === 'enabled' && !!s.circuit_open_until && new Date(s.circuit_open_until).getTime() > now),
    ).length
  } catch {
    smtpTrouble.value = 0
  }
}
watch(() => wsStore.currentWorkspaceId, () => void checkSmtp(true), { immediate: true })
watch(() => route.path, () => void checkSmtp())

// The unified inbox exists only when forms, inbound or chat is enabled.
const inboxAvailable = ref(false)
watch(() => wsStore.currentWorkspaceId, async (id) => {
  if (!id) {
    inboxAvailable.value = false
    return
  }
  try {
    await unifiedInboxApi.list({ size: 1 })
    inboxAvailable.value = true
  } catch (e: any) {
    inboxAvailable.value = e?.response?.status !== 404 && inboxAvailable.value
  }
}, { immediate: true })
const license = useLicenseStore()
const sidebarCollapsed = ref(localStorage.getItem('posta_sidebar_collapsed') === 'true')
const mobileOpen = ref(false)
const appInfo = ref<AppInfo | null>(null)
const userMenuOpen = ref(false)
const wsSwitcherOpen = ref(false)
const themeModes = ['light', 'dark', 'system'] as const


function goWorkspaceSettings() {
  const id = wsStore.currentWorkspace?.id
  if (id) router.push(`/workspaces/${id}`)
}

function closeUserMenu(e: MouseEvent) {
  const el = document.querySelector('.user-menu')
  if (el && !el.contains(e.target as Node)) {
    userMenuOpen.value = false
  }
  if (wsSwitcherOpen.value) {
    const inSwitcher = (e.target as Element)?.closest?.('.ws-switcher')
    if (!inSwitcher) wsSwitcherOpen.value = false
  }
}

const toggleSidebar = () => {
  sidebarCollapsed.value = !sidebarCollapsed.value
  localStorage.setItem('posta_sidebar_collapsed', String(sidebarCollapsed.value))
}

// Dismissal is stored server-side per version: it must survive a browser change and return when the next version lands.
const update = ref<UpdateInfo | null>(null)
const showUpdateBanner = computed(() => auth.isAdmin && update.value?.update_available === true)

async function loadUpdate() {
  if (!auth.isAdmin) return
  try {
    update.value = (await adminApi.getUpdate()).data.data
  } catch {
    // Non-critical; the dashboard works without it.
  }
}

const licenseWarnings = ref<string[]>([])
const LICENSE_WARNINGS: Record<string, { title: string; text: string; variant: string }> = {
  nearing_expiry: {
    title: 'Your Posta Enterprise license expires soon',
    text: 'Renew it to keep Enterprise settings editable.',
    variant: 'app-banner--warning',
  },
  license_grace: {
    title: 'Your Posta Enterprise license has expired',
    text: 'Everything still works during the grace period. Renew before it ends.',
    variant: 'app-banner--warning',
  },
  license_expired: {
    title: 'Your Posta Enterprise license has expired',
    text: 'Enterprise features keep running, but their settings are read-only until it is renewed.',
    variant: 'app-banner--danger',
  },
  binding_mismatch: {
    title: 'Enterprise features are off',
    text: 'The installed license is bound to a different installation.',
    variant: 'app-banner--danger',
  },
  unknown_signing_key: {
    title: 'Enterprise features are off',
    text: 'The installed license is signed by a key this version of Posta does not know.',
    variant: 'app-banner--danger',
  },
}
const licenseBanner = computed(() => {
  if (!auth.isAdmin || route.path === '/admin/license') return null
  const w = licenseWarnings.value.find((k) => LICENSE_WARNINGS[k])
  return w ? LICENSE_WARNINGS[w] : null
})

async function loadLicenseWarnings() {
  if (!auth.isAdmin) return
  try {
    licenseWarnings.value = (await licenseApi.get()).data.data.warnings ?? []
  } catch {
    // Non-critical; the License page shows the same.
  }
}

async function dismissUpdate() {
  const version = update.value?.latest_version
  if (!version) return
  const previous = update.value
  update.value = { ...previous!, update_available: false } // optimistic
  try {
    await adminApi.dismissUpdate(version)
  } catch {
    update.value = previous
  }
}

onMounted(async () => {
  document.addEventListener('click', closeUserMenu)
  try {
    const res = await infoApi.get()
    appInfo.value = res.data.data
  } catch {
    // Version display is non-critical
  }

  loadUpdate()
  loadLicenseWarnings()
  license.load()
  wsStore.fetchWorkspaces()
})
onBeforeUnmount(() => {
  document.removeEventListener('click', closeUserMenu)
  chat.stop()
})

const user = computed(() => auth.user)

interface NavItem {
  name: string
  path: string
  icon: string
  /** Render as a plain external link instead of a router-link. */
  external?: boolean
  /** Only show when a real workspace (not Personal) is selected. */
  requiresWorkspace?: boolean
  /** Only show when the user is an owner or admin of the current workspace. */
  requiresWorkspaceAdmin?: boolean
  /** Hidden while the active workspace is the platform's system workspace. */
  hideInSystem?: boolean
  /** Only show when the backend exposes the OpenAPI docs. */
  requiresOpenapiDocs?: boolean
  /** Deep-link into a WorkspaceSettings tab of the current workspace. */
  workspaceTab?: 'members' | 'plan' | 'settings'
  /** Link to a dedicated workspace sub-page (e.g. /workspaces/:id/members). */
  workspaceSubpath?: string
  /** Additional route path prefixes that should keep this item highlighted (grouped tab pages). */
  matchPaths?: string[]
  children?: NavItem[]
  /** Only show when the server runs live chat (POSTA_CHAT_ENABLED). */
  requiresChat?: boolean
  /** Only show when the unified inbox exists (forms, inbound or chat enabled). */
  requiresInbox?: boolean
  /** Show the count of chats awaiting a reply. */
  chatBadge?: boolean
  /** Show a dot when an SMTP server of the workspace is paused or failing its test. */
  smtpAlert?: boolean
}

interface NavSection {
  id: string
  title: string
  items: NavItem[]
  /** Hidden in Personal mode; only shown when a real workspace is selected. */
  requiresWorkspace?: boolean
  /** Whether the section starts expanded. Defaults to true. */
  defaultOpen?: boolean
}

const workspaceNavSections: NavSection[] = [
  {
    id: 'overview',
    title: 'Overview',
    items: [
      { name: 'Dashboard', path: '/', icon: 'grid' },
      { name: 'Analytics', path: '/analytics', icon: 'bar-chart' },
    ],
  },
  {
    id: 'sending',
    title: 'Sending',
    items: [
      { name: 'Emails', path: '/emails', icon: 'mail' },
      { name: 'Campaigns', path: '/campaigns', icon: 'send' },
      {
        name: 'Templates',
        path: '/templates',
        icon: 'file-text',
        children: [
          { name: 'Stylesheets', path: '/stylesheets', icon: 'type' },
          { name: 'Languages', path: '/languages', icon: 'globe' },
        ],
      },
    ],
  },
  {
    id: 'inbound',
    title: 'Inbound',
    items: [
      { name: 'Inbox', path: '/inbox', icon: 'layers', requiresInbox: true },
      { name: 'Inbound Emails', path: '/inbound-emails', icon: 'inbox' },
      {
        name: 'Messages',
        path: '/messages',
        icon: 'message-square',
        children: [
          { name: 'Forms', path: '/forms', icon: 'edit-3' },
          { name: 'Teams', path: '/teams', icon: 'users' },
          { name: 'Spam Filters', path: '/message-filters', icon: 'shield' },
        ],
      },
    ],
  },
  {
    id: 'chat',
    title: 'Chat',
    items: [
      { name: 'Conversations', path: '/chat', icon: 'message-square', requiresChat: true, chatBadge: true },
      { name: 'Chat Widgets', path: '/chat-widgets', icon: 'edit-3', requiresChat: true },
      { name: 'Canned Replies', path: '/chat/canned-replies', icon: 'file-text', requiresChat: true },
      { name: 'Chat Analytics', path: '/chat/analytics', icon: 'bar-chart', requiresChat: true },
    ],
  },
  {
    id: 'audience',
    title: 'Audience',
    items: [
      { name: 'Contacts', path: '/contacts', icon: 'users' },
      { name: 'Subscribers', path: '/subscribers', icon: 'user-check' },
      { name: 'Subscriber Lists', path: '/subscriber-lists', icon: 'list' },
      { name: 'Unsubscribe Lists', path: '/unsubscribe-lists', icon: 'mail-x' },
    ],
  },
  {
    id: 'deliverability',
    title: 'Deliverability',
    items: [
      { name: 'Bounces & Suppressions', path: '/bounces', icon: 'alert-triangle' },
    ],
  },
  {
    id: 'developers',
    title: 'Developers',
    defaultOpen: true,
    items: [
      { name: 'API Keys', path: '/api-keys', icon: 'key' },
      { name: 'SMTP Relay', path: '/smtp-relay', icon: 'server' },
      { name: 'Webhooks', path: '/webhooks', icon: 'link' },
      { name: 'Webhook Deliveries', path: '/webhook-deliveries', icon: 'activity' },
      { name: 'API Reference', path: '/docs', icon: 'book-open', external: true, requiresOpenapiDocs: true },
    ],
  },
  {
    id: 'infrastructure',
    title: 'Infrastructure',
    defaultOpen: true,
    items: [
      { name: 'Domains', path: '/domains', icon: 'globe' },
      { name: 'SMTP Servers', path: '/smtp-servers', icon: 'server', smtpAlert: true },
    ],
  },
  {
    id: 'workspace',
    title: 'Workspace',
    requiresWorkspace: true,
    defaultOpen: true,
    items: [
      { name: 'All Workspaces', path: '/workspaces', icon: 'layers' },
      { name: 'Members', path: '', icon: 'users', workspaceSubpath: 'members' },
      { name: 'Audit Log', path: '/audit-log', icon: 'history' },
      { name: 'Settings', path: '', icon: 'settings', workspaceTab: 'settings', requiresWorkspaceAdmin: true },
    ],
  },
]

// Its own console so a tenant's resources and the whole server's never share a sidebar.
const adminNavSections: NavSection[] = [
  {
    id: 'admin-overview',
    title: 'Overview',
    items: [
      { name: 'Dashboard', path: '/admin/dashboard', icon: 'pie-chart' },
      { name: 'Jobs', path: '/admin/jobs', icon: 'clock' },
      { name: 'Events', path: '/admin/events', icon: 'zap' },
    ],
  },
  {
    id: 'admin-identity',
    title: 'Identity',
    items: [
      { name: 'Users', path: '/admin/users', icon: 'users' },
      { name: 'OAuth Providers', path: '/admin/oauth', icon: 'shield' },
      { name: 'LDAP Directories', path: '/admin/ldap', icon: 'server' },
    ],
  },
  {
    id: 'admin-tenants',
    title: 'Tenants',
    items: [
      { name: 'Workspaces', path: '/admin/workspaces', icon: 'briefcase' },
      { name: 'Plans', path: '/admin/plans', icon: 'layers' },
      { name: 'Announcements', path: '/admin/announcements', icon: 'bell' },
    ],
  },
  {
    id: 'admin-delivery',
    title: 'Delivery',
    items: [
      { name: 'Shared Servers', path: '/admin/servers', icon: 'server' },
      { name: 'Domains', path: '/admin/domains', icon: 'globe' },
    ],
  },
  {
    id: 'admin-platform',
    title: 'Platform',
    items: [
      { name: 'Platform Settings', path: '/admin/settings', icon: 'settings' },
      { name: 'License', path: '/admin/license', icon: 'key' },
    ],
  },
]

// The router decides access (meta.admin); this only picks the sidebar and the switcher's identity.
const ADMIN_HOME = '/admin'
const isAdminConsole = computed(() => route.path === ADMIN_HOME || route.path.startsWith(ADMIN_HOME + '/'))
const consoleHome = computed(() => (isAdminConsole.value ? ADMIN_HOME : '/'))
const navSections = computed(() => (isAdminConsole.value ? adminNavSections : workspaceNavSections))

// Section open/closed state, remembered per console: the two have different sections.
const SECTION_STATE_KEYS = { workspace: 'posta_nav_sections', admin: 'posta_admin_nav_sections' } as const

function loadSectionState(sections: NavSection[], key: string): Record<string, boolean> {
  const defaults: Record<string, boolean> = {}
  sections.forEach((s) => {
    defaults[s.id] = s.defaultOpen !== false
  })
  try {
    const saved = JSON.parse(localStorage.getItem(key) || '{}')
    return { ...defaults, ...saved }
  } catch {
    return defaults
  }
}

const sectionOpen = ref<Record<string, boolean>>({
  ...loadSectionState(workspaceNavSections, SECTION_STATE_KEYS.workspace),
  ...loadSectionState(adminNavSections, SECTION_STATE_KEYS.admin),
})

function toggleSection(id: string) {
  sectionOpen.value[id] = !sectionOpen.value[id]
  const sections = isAdminConsole.value ? adminNavSections : workspaceNavSections
  const key = isAdminConsole.value ? SECTION_STATE_KEYS.admin : SECTION_STATE_KEYS.workspace
  const state: Record<string, boolean> = {}
  sections.forEach((s) => {
    state[s.id] = sectionOpen.value[s.id]
  })
  try {
    localStorage.setItem(key, JSON.stringify(state))
  } catch {
    // Storage refused: the section still toggles, it just isn't remembered.
  }
}

const visibleSections = computed(() =>
  navSections.value.filter((s) => {
    if (s.requiresWorkspace && !wsStore.isWorkspaceContext) return false
    return sectionItems(s).length > 0
  })
)

// Where each console was last left; per device by design ("where was I", not a preference).
const RETURN_KEYS = { workspace: 'posta_return_workspace', admin: 'posta_return_admin' } as const

function rememberRoute(key: string, path: string) {
  try {
    localStorage.setItem(key, path)
  } catch {
    // A browser refusing storage costs a landing spot, nothing more.
  }
}

function storedRoute(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function enterAdmin() {
  rememberRoute(RETURN_KEYS.workspace, route.fullPath)
  const stored = storedRoute(RETURN_KEYS.admin)
  closeSwitcher()
  router.push(stored?.startsWith(ADMIN_HOME + '/') ? stored : ADMIN_HOME)
}

function leaveAdmin() {
  rememberRoute(RETURN_KEYS.admin, route.fullPath)
  // A stored /admin path would bounce straight back, so only a workspace path is trusted.
  const stored = storedRoute(RETURN_KEYS.workspace)
  closeSwitcher()
  router.push(stored?.startsWith('/') && !stored.startsWith(ADMIN_HOME) ? stored : '/')
}

function closeSwitcher() {
  wsSwitcherOpen.value = false
  mobileOpen.value = false
}

function sectionItems(section: NavSection): NavItem[] {
  return section.items.filter((item) => {
    if (item.requiresWorkspace && !wsStore.isWorkspaceContext) return false
    if (item.requiresWorkspaceAdmin && !wsStore.isWorkspaceAdmin) return false
    if (item.hideInSystem && wsStore.currentWorkspaceIsSystem) return false
    if (item.requiresOpenapiDocs && !appInfo.value?.openapi_docs) return false
    if (item.requiresChat && !chat.enabled) return false
    if (item.requiresInbox && !inboxAvailable.value) return false
    return true
  })
}

function itemTo(item: NavItem): string {
  if (item.workspaceSubpath) {
    return `/workspaces/${wsStore.currentWorkspaceId}/${item.workspaceSubpath}`
  }
  if (item.workspaceTab) {
    return `/workspaces/${wsStore.currentWorkspaceId}?tab=${item.workspaceTab}`
  }
  return item.path
}

function isActive(path: string): boolean {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(path + '/')
}

function isItemActive(item: NavItem): boolean {
  if (item.workspaceSubpath) {
    return route.path === `/workspaces/${wsStore.currentWorkspaceId}/${item.workspaceSubpath}`
  }
  if (item.workspaceTab) {
    return (
      route.path === `/workspaces/${wsStore.currentWorkspaceId}` &&
      (route.query.tab || 'settings') === item.workspaceTab
    )
  }
  // "Manage Workspaces…" highlights only on the list page itself, not on a workspace detail/tab page.
  if (item.path === '/workspaces') return route.path === '/workspaces'
  if (item.matchPaths?.some((p) => route.path === p || route.path.startsWith(p + '/'))) return true
  return isActive(item.path)
}

function navigate(path: string) {
  router.push(path)
}

function switchContext(wsId: number | null) {
  wsStore.setWorkspace(wsId)
  wsSwitcherOpen.value = false
  router.push('/')
}

function manageWorkspaces() {
  wsSwitcherOpen.value = false
  mobileOpen.value = false
  router.push('/workspaces')
}

function createWorkspace() {
  wsSwitcherOpen.value = false
  mobileOpen.value = false
  router.push('/workspaces?create=1')
}

async function logout() {
  // Go offline in chat while the session still exists.
  chat.stop()
  await auth.logout()
  router.push('/login')
}

function getIcon(name: string): string {
  const icons: Record<string, string> = {
    'grid': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><rect x="1.5" y="1.5" width="6" height="6" rx="1.5" stroke="currentColor" stroke-width="1.5"/><rect x="10.5" y="1.5" width="6" height="6" rx="1.5" stroke="currentColor" stroke-width="1.5"/><rect x="1.5" y="10.5" width="6" height="6" rx="1.5" stroke="currentColor" stroke-width="1.5"/><rect x="10.5" y="10.5" width="6" height="6" rx="1.5" stroke="currentColor" stroke-width="1.5"/></svg>',
    'mail': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><rect x="2" y="3.5" width="14" height="11" rx="2" stroke="currentColor" stroke-width="1.5"/><path d="M2 5.5l7 5 7-5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'inbox': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M16.5 10.5H13.5l-1.5 2.25h-6L4.5 10.5H1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M4.1 3.2L1.5 10.5v4.5A1.5 1.5 0 003 16.5h12a1.5 1.5 0 001.5-1.5v-4.5l-2.6-7.3A1.5 1.5 0 0012.48 2.25H5.52a1.5 1.5 0 00-1.42 1.05z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'key': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M15.5 2.5l-2 2m1 1l-2 2-3-3 2-2m-3.18 3.18a4 4 0 10-5.64 5.64 4 4 0 005.64-5.64z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'file-text': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M10.5 1.5H4.5a1.5 1.5 0 00-1.5 1.5v12a1.5 1.5 0 001.5 1.5h9a1.5 1.5 0 001.5-1.5V6l-4.5-4.5z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M10.5 1.5V6H15M12 9.75H6M12 12.75H6M7.5 6.75H6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'server': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><rect x="2" y="2" width="14" height="5" rx="1.5" stroke="currentColor" stroke-width="1.5"/><rect x="2" y="11" width="14" height="5" rx="1.5" stroke="currentColor" stroke-width="1.5"/><circle cx="5" cy="4.5" r="0.75" fill="currentColor"/><circle cx="5" cy="13.5" r="0.75" fill="currentColor"/></svg>',
    'bell': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M13.5 6a4.5 4.5 0 10-9 0c0 5.25-2.25 6.75-2.25 6.75h13.5S13.5 11.25 13.5 6z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M10.3 15.75a1.5 1.5 0 01-2.6 0" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'globe': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><circle cx="9" cy="9" r="7" stroke="currentColor" stroke-width="1.5"/><path d="M2 9h14M9 2a11.05 11.05 0 013 7 11.05 11.05 0 01-3 7 11.05 11.05 0 01-3-7 11.05 11.05 0 013-7z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'link': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M7.5 10.5a3.75 3.75 0 005.3.45l2.25-2.25a3.75 3.75 0 00-5.3-5.3l-1.29 1.28" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M10.5 7.5a3.75 3.75 0 00-5.3-.45L2.96 9.3a3.75 3.75 0 005.3 5.3l1.28-1.28" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'alert-triangle': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M7.86 2.87L1.21 14.25a1.31 1.31 0 001.14 1.97h13.3a1.31 1.31 0 001.14-1.97L10.14 2.87a1.31 1.31 0 00-2.28 0z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M9 6.75v3M9 12.75h.007" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
    'users': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M12.75 15.75v-1.5a3 3 0 00-3-3h-6a3 3 0 00-3 3v1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="6.75" cy="5.25" r="3" stroke="currentColor" stroke-width="1.5"/><path d="M17.25 15.75v-1.5a3 3 0 00-2.25-2.9M12 2.33a3 3 0 010 5.84" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'bar-chart': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M13.5 15V7.5M9 15V3M4.5 15v-4.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'type': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M3 3h12M9 3v12M5.25 15h7.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'clock': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><circle cx="9" cy="9" r="7" stroke="currentColor" stroke-width="1.5"/><path d="M9 4.5V9l3 1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'activity': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M16.5 9h-3l-2.25 6.75L6.75 2.25 4.5 9h-3" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'book-open': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M1.5 2.25h5.25a3 3 0 013 3v10.5a2.25 2.25 0 00-2.25-2.25H1.5V2.25zM16.5 2.25h-5.25a3 3 0 00-3 3v10.5a2.25 2.25 0 012.25-2.25h6V2.25z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'list': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M6.75 4.5h9M6.75 9h9M6.75 13.5h9M2.25 4.5h.007M2.25 9h.007M2.25 13.5h.007" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'edit-3': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M12 2.25l3.75 3.75L6 15.75H2.25V12L12 2.25z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'send': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M16.5 1.5L8.25 9.75M16.5 1.5l-5.25 15-3-6.75L1.5 6.75l15-5.25z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'briefcase': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><rect x="2" y="6" width="14" height="10" rx="1.5" stroke="currentColor" stroke-width="1.5"/><path d="M12 6V4.5A1.5 1.5 0 0010.5 3h-3A1.5 1.5 0 006 4.5V6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'settings': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><circle cx="9" cy="9" r="2.25" stroke="currentColor" stroke-width="1.5"/><path d="M14.7 11.1a1.2 1.2 0 00.24 1.32l.04.04a1.46 1.46 0 11-2.06 2.06l-.04-.04a1.2 1.2 0 00-1.32-.24 1.2 1.2 0 00-.73 1.1v.12a1.46 1.46 0 01-2.91 0v-.06a1.2 1.2 0 00-.79-1.1 1.2 1.2 0 00-1.32.24l-.04.04a1.46 1.46 0 11-2.06-2.06l.04-.04a1.2 1.2 0 00.24-1.32 1.2 1.2 0 00-1.1-.73h-.12a1.46 1.46 0 010-2.91h.06a1.2 1.2 0 001.1-.79 1.2 1.2 0 00-.24-1.32l-.04-.04a1.46 1.46 0 112.06-2.06l.04.04a1.2 1.2 0 001.32.24h.06a1.2 1.2 0 00.73-1.1v-.12a1.46 1.46 0 012.91 0v.06a1.2 1.2 0 00.73 1.1 1.2 1.2 0 001.32-.24l.04-.04a1.46 1.46 0 112.06 2.06l-.04.04a1.2 1.2 0 00-.24 1.32v.06a1.2 1.2 0 001.1.73h.12a1.46 1.46 0 010 2.91h-.06a1.2 1.2 0 00-1.1.73z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'layers': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M9 1.5L1.5 6 9 10.5 16.5 6 9 1.5z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M1.5 12L9 16.5 16.5 12" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M1.5 9L9 13.5 16.5 9" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'info': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><circle cx="9" cy="9" r="7" stroke="currentColor" stroke-width="1.5"/><path d="M9 12.75V9M9 5.25h.007" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
    'mail-x': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M16 8.5V4a2 2 0 00-2-2H4a2 2 0 00-2 2v8a2 2 0 002 2h6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M2 4.5l7 5 7-5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M12.5 12.5l3.5 3.5M16 12.5l-3.5 3.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
    'user-check': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M11.25 15.75v-1.5a3 3 0 00-3-3h-4.5a3 3 0 00-3 3v1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="6" cy="5.25" r="3" stroke="currentColor" stroke-width="1.5"/><path d="M12.75 9l1.5 1.5 3-3" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'credit-card': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><rect x="1.5" y="3.75" width="15" height="10.5" rx="1.5" stroke="currentColor" stroke-width="1.5"/><path d="M1.5 7.5h15" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/><path d="M4.5 11.25h3" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
    'history': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M2.25 9a6.75 6.75 0 113.02 5.62" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M2.25 13.5V9.75H6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M9 5.25V9l2.25 1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'shield': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M9 1.5l6 2.25v4.5c0 3.6-2.55 6.6-6 7.5-3.45-.9-6-3.9-6-7.5v-4.5L9 1.5z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M6.75 9l1.5 1.5 3-3" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'pie-chart': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M16.5 11.4A7.5 7.5 0 116.6 1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M16.5 9A7.5 7.5 0 009 1.5V9h7.5z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'zap': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M9.75 1.5L3 10.5h5.25L8.25 16.5 15 7.5H9.75l0-6z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'code': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M12 4.5L16.5 9 12 13.5M6 4.5L1.5 9 6 13.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'shield-admin': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M9 1.5l6 2.25v4.5c0 3.6-2.55 6.6-6 7.5-3.45-.9-6-3.9-6-7.5v-4.5L9 1.5z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M6 10.5l.75-3.75L9 8.25l2.25-1.5.75 3.75H6z" stroke="currentColor" stroke-width="1.25" stroke-linejoin="round"/></svg>',
    'arrow-left': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M14.25 9H3.75M8.25 4.5L3.75 9l4.5 4.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'chevron-right': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M6.75 4.5L11.25 9l-4.5 4.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
    'message-square': '<svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M15.75 11.25a1.5 1.5 0 01-1.5 1.5H5.25L2.25 15.75V3.75a1.5 1.5 0 011.5-1.5h10.5a1.5 1.5 0 011.5 1.5v7.5z" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  }
  return icons[name] || ''
}
</script>

<template>
  <div class="layout" :class="{ 'sidebar-collapsed': sidebarCollapsed, 'console-admin': isAdminConsole }">
    <aside class="sidebar">
        <div class="sidebar-header">
            <img src="/logo-navy.png" alt="Posta" class="sidebar-logo" @click="navigate(consoleHome)" />
            <span class="sidebar-brand-text" @click="navigate(consoleHome)">Posta<span class="sidebar-brand-text-dot">.</span></span>
         
          <button class="sidebar-collapse-btn" @click="toggleSidebar"
            :title="sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'"
            :aria-label="sidebarCollapsed ? 'Expand sidebar' : 'Collapse sidebar'">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
              stroke-linecap="round" stroke-linejoin="round">
              <rect x="3" y="3" width="18" height="18" rx="2" />
              <path d="M9 3v18" />
              <path :d="sidebarCollapsed ? 'm14 9 3 3-3 3' : 'm16 15-3-3 3-3'" />
            </svg>
          </button>

        </div>
        <div class="ws-switcher">
          <div class="ws-switcher-toggle" @click="wsSwitcherOpen = !wsSwitcherOpen">
            <div class="ws-switcher-current">
              <div v-if="isAdminConsole" class="ws-avatar ws-avatar-admin" v-html="getIcon('shield-admin')"></div>
              <div v-else class="ws-avatar">{{ wsStore.currentWorkspace?.display_name?.charAt(0)?.toUpperCase() || 'P' }}</div>
              <span v-if="!sidebarCollapsed" class="ws-switcher-name">
                {{ isAdminConsole ? 'Platform' : wsStore.contextLabel }}
                <span v-if="isAdminConsole" class="ws-admin-badge">Admin</span>
              </span>
            </div>
            <svg v-if="!sidebarCollapsed" width="14" height="14" viewBox="0 0 16 16" fill="none">
              <path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"
                stroke-linejoin="round" />
            </svg>
          </div>
          <div v-if="wsSwitcherOpen" class="ws-switcher-dropdown">
            <div v-for="ws in wsStore.workspaces" :key="ws.id" class="ws-switcher-option"
              :class="{ active: !isAdminConsole && wsStore.currentWorkspaceId === ws.id }" @click="switchContext(ws.id)">
              <div class="ws-avatar-sm">{{ ws.display_name.charAt(0).toUpperCase() }}</div>
              <span>{{ ws.display_name }}</span>
              <span class="ws-role-badge" :class="{ 'ws-role-badge--system': ws.system }">{{ ws.system ? 'system' : ws.role }}</span>
            </div>
            <div class="ws-switcher-divider"></div>
            <div class="ws-switcher-action" @click="createWorkspace">
              <span class="ws-switcher-action-icon">+</span>
              <span>Create workspace</span>
            </div>
            <div class="ws-switcher-action" @click="manageWorkspaces">
              <span class="nav-icon" v-html="getIcon('briefcase')"></span>
              <span>Manage workspaces…</span>
            </div>
            <template v-if="auth.isAdmin">
              <div class="ws-switcher-divider"></div>
              <div v-if="isAdminConsole" class="ws-switcher-action" @click="leaveAdmin">
                <span class="nav-icon" v-html="getIcon('arrow-left')"></span>
                <span>Back to {{ wsStore.isWorkspaceContext ? wsStore.contextLabel : 'workspaces' }}</span>
              </div>
              <div v-else class="ws-switcher-action ws-switcher-enter" @click="enterAdmin">
                <span class="nav-icon" v-html="getIcon('shield-admin')"></span>
                <span>Platform admin</span>
                <span class="nav-icon ws-switcher-enter-chevron" v-html="getIcon('chevron-right')"></span>
              </div>
            </template>
          </div>
        </div>

        <nav class="sidebar-nav">
          <div v-for="section in visibleSections" :key="section.id" class="nav-section">
            <button v-if="!sidebarCollapsed" class="nav-section-title nav-section-toggle"
              :aria-expanded="sectionOpen[section.id]" @click="toggleSection(section.id)">
              <span>{{ section.title }}</span>
              <svg class="nav-section-chevron" :class="{ collapsed: !sectionOpen[section.id] }" width="12" height="12"
                viewBox="0 0 16 16" fill="none">
                <path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"
                  stroke-linejoin="round" />
              </svg>
            </button>
            <div v-show="sidebarCollapsed || sectionOpen[section.id]" class="nav-section-items">
              <template v-for="item in sectionItems(section)" :key="item.name">
                <a v-if="item.external" class="nav-item" :href="item.path" target="_blank" rel="noopener noreferrer"
                  :title="sidebarCollapsed ? item.name : ''">
                  <span class="nav-icon" v-html="getIcon(item.icon)"></span>
                  <span v-if="!sidebarCollapsed" class="nav-label">{{ item.name }}</span>
                </a>
                <router-link v-else class="nav-item" :class="{ active: isItemActive(item) }"
                  :title="sidebarCollapsed ? item.name : ''" :to="itemTo(item)">
                  <span class="nav-icon" v-html="getIcon(item.icon)"></span>
                  <span v-if="!sidebarCollapsed" class="nav-label">{{ item.name }}</span>
                  <span v-if="item.chatBadge && chat.awaitingReply > 0" class="nav-count"
                    :title="`${chat.awaitingReply} awaiting a reply`">{{ chat.awaitingReply }}</span>
                  <span v-if="item.smtpAlert && smtpTrouble > 0" class="nav-alert-dot" role="img"
                    :aria-label="`${smtpTrouble} SMTP server${smtpTrouble === 1 ? '' : 's'} need attention`"
                    :title="`${smtpTrouble} SMTP server${smtpTrouble === 1 ? '' : 's'} paused or failing`"></span>
                </router-link>
                <router-link v-for="child in item.children" :key="child.path" class="nav-item nav-subitem"
                  :class="{ active: isItemActive(child) }" :title="sidebarCollapsed ? child.name : ''" :to="child.path">
                  <span class="nav-icon" v-html="getIcon(child.icon)"></span>
                  <span v-if="!sidebarCollapsed" class="nav-label">{{ child.name }}</span>
                </router-link>
              </template>
            </div>
          </div>
        </nav>
    </aside>

    <div class="main-wrapper">
      <header class="topbar">
        <div class="topbar-left">
          <button class="mobile-menu-btn" @click="mobileOpen = true">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
              stroke-linecap="round" stroke-linejoin="round">
              <line x1="3" y1="12" x2="21" y2="12" />
              <line x1="3" y1="6" x2="21" y2="6" />
              <line x1="3" y1="18" x2="21" y2="18" />
            </svg>
          </button>
        </div>
        <div class="topbar-right">
          <div v-if="chat.enabled && wsStore.canEdit" class="chat-presence"
            :title="`Your chat availability${chat.autoAway ? ': away while you are idle, back online at your next click' : ''}. ${chat.onlineCount} agent${chat.onlineCount === 1 ? '' : 's'} online.`">
            <span class="presence-dot" :class="chat.myStatus" aria-hidden="true"></span>
            <select class="presence-select" :value="chat.myStatus" aria-label="Chat availability"
              @change="chat.setStatus(($event.target as HTMLSelectElement).value as 'online' | 'away' | 'offline')">
              <option value="online">Online</option>
              <option value="away">Away</option>
              <option value="offline">Offline</option>
            </select>
            <span class="presence-count">{{ chat.onlineCount }} online</span>
            <button type="button" class="chat-alerts-btn" :class="{ off: !alertsOn }" :aria-pressed="alertsOn"
              :title="alertsOn ? 'Chat alerts on: a sound, and a browser notification when Posta is in the background' : 'Chat alerts off'"
              :aria-label="alertsOn ? 'Turn chat alerts off' : 'Turn chat alerts on'" @click="setAlerts(!alertsOn)">
              <svg v-if="alertsOn" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11 5 6 9H2v6h4l5 4V5z" /><path d="M15.5 8.5a5 5 0 0 1 0 7" /><path d="M19 5a10 10 0 0 1 0 14" /></svg>
              <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11 5 6 9H2v6h4l5 4V5z" /><path d="m22 9-6 6" /><path d="m16 9 6 6" /></svg>
            </button>
          </div>
          <NotificationBell />
          <div class="user-menu" @click="userMenuOpen = !userMenuOpen">
            <div class="user-avatar">{{ user?.name?.charAt(0)?.toUpperCase() || '?' }}</div>
            <div class="user-menu-info">
              <div class="user-name">{{ user?.name || 'User' }}</div>
              <div class="user-email">{{ user?.email || '' }}</div>
            </div>
            <svg width="14" height="14" viewBox="0 0 16 16" fill="none">
              <path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"
                stroke-linejoin="round" />
            </svg>

            <div v-if="userMenuOpen" class="user-dropdown">
              <div class="user-dropdown-header">
                <span class="user-avatar user-avatar-lg">{{ user?.name?.charAt(0)?.toUpperCase() || '?' }}</span>
                <div class="user-dropdown-info">
                  <div class="user-dropdown-name">{{ user?.name || 'User' }}</div>
                  <div class="user-dropdown-email">{{ user?.email || '' }}</div>
                </div>
              </div>
              <div class="user-dropdown-divider" />

              <a class="user-dropdown-item" @click.stop="navigate('/profile'); userMenuOpen = false">
                <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                  <path d="M12.67 14v-1.33A2.67 2.67 0 0010 10H6a2.67 2.67 0 00-2.67 2.67V14" stroke="currentColor"
                    stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
                  <circle cx="8" cy="5.33" r="2.67" stroke="currentColor" stroke-width="1.5" />
                </svg>
                My Profile
              </a>
              <a class="user-dropdown-item" @click.stop="navigate('/settings'); userMenuOpen = false">
                <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                  <circle cx="8" cy="8" r="2" stroke="currentColor" stroke-width="1.5" />
                  <path d="M13 9.6a1.1 1.1 0 00.22 1.18l.04.04a1.3 1.3 0 11-1.84 1.84l-.04-.04a1.1 1.1 0 00-1.18-.22 1.1 1.1 0 00-.66.98v.12a1.3 1.3 0 11-2.6 0v-.06a1.1 1.1 0 00-.7-.98 1.1 1.1 0 00-1.18.22l-.04.04a1.3 1.3 0 11-1.84-1.84l.04-.04a1.1 1.1 0 00.22-1.18A1.1 1.1 0 002.28 9H2.2a1.3 1.3 0 110-2.6h.06a1.1 1.1 0 00.98-.7 1.1 1.1 0 00-.22-1.18l-.04-.04a1.3 1.3 0 111.84-1.84l.04.04a1.1 1.1 0 001.18.22h.06a1.1 1.1 0 00.66-.98V1.8a1.3 1.3 0 112.6 0v.06a1.1 1.1 0 00.66.98 1.1 1.1 0 001.18-.22l.04-.04a1.3 1.3 0 111.84 1.84l-.04.04a1.1 1.1 0 00-.22 1.18v.06a1.1 1.1 0 00.98.66h.12a1.3 1.3 0 110 2.6h-.06a1.1 1.1 0 00-.98.66z"
                    stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
                Settings
              </a>
              <a class="user-dropdown-item" @click.stop="navigate('/about'); userMenuOpen = false">
                <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                  <circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.5" />
                  <path d="M8 7.33V11.33" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
                  <circle cx="8" cy="4.83" r="0.83" fill="currentColor" />
                </svg>
                About
              </a>
              <div class="user-dropdown-divider"></div>
              <div class="user-dropdown-theme">
                <div class="user-dropdown-theme-label">
                  <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                    <circle cx="8" cy="8" r="3" stroke="currentColor" stroke-width="1.5" />
                    <path
                      d="M8 1v2M8 13v2M1 8h2M13 8h2M3.05 3.05l1.41 1.41M11.54 11.54l1.41 1.41M3.05 12.95l1.41-1.41M11.54 4.46l1.41-1.41"
                      stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
                  </svg>
                  Theme
                </div>
                <div class="theme-switcher">
                  <button v-for="m in themeModes" :key="m" :class="['theme-btn', { active: theme.mode === m }]"
                    :title="m.charAt(0).toUpperCase() + m.slice(1)" @click.stop="theme.setMode(m)">
                    <svg v-if="m === 'light'" width="14" height="14" viewBox="0 0 16 16" fill="none">
                      <circle cx="8" cy="8" r="3" stroke="currentColor" stroke-width="1.5" />
                      <path
                        d="M8 1v2M8 13v2M1 8h2M13 8h2M3.05 3.05l1.41 1.41M11.54 11.54l1.41 1.41M3.05 12.95l1.41-1.41M11.54 4.46l1.41-1.41"
                        stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
                    </svg>
                    <svg v-else-if="m === 'dark'" width="14" height="14" viewBox="0 0 16 16" fill="none">
                      <path d="M14 9.5A6.5 6.5 0 016.5 2 6.5 6.5 0 1014 9.5z" stroke="currentColor" stroke-width="1.5"
                        stroke-linecap="round" stroke-linejoin="round" />
                    </svg>
                    <svg v-else width="14" height="14" viewBox="0 0 16 16" fill="none">
                      <rect x="2" y="3" width="12" height="10" rx="1.5" stroke="currentColor" stroke-width="1.5" />
                      <path d="M2 5.5h12" stroke="currentColor" stroke-width="1.5" />
                    </svg>
                  </button>
                </div>
              </div>
              <div class="user-dropdown-divider"></div>
              <a class="user-dropdown-item user-dropdown-logout" @click.stop="logout">
                <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                  <path
                    d="M6 14H3.33A1.33 1.33 0 012 12.67V3.33A1.33 1.33 0 013.33 2H6M10.67 11.33L14 8l-3.33-3.33M14 8H6"
                    stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
                Logout
              </a>
            </div>
          </div>
        </div>
      </header>
      <main class="main-content">
        <EmailVerificationBanner />
        <div v-if="showUpdateBanner" class="app-banner app-banner--success">
          <svg class="app-banner-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
            stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="10" />
            <line x1="12" y1="16" x2="12" y2="8" />
            <polyline points="8 12 12 8 16 12" />
          </svg>
          <div class="app-banner-content">
            <p class="app-banner-title">Posta {{ update?.latest_version }} is available</p>
            <p class="app-banner-text">
              You're running <strong>{{ update?.current_version }}</strong>.
            </p>
          </div>
          <div class="app-banner-actions">
            <a class="app-banner-btn" :href="update?.release_url" target="_blank" rel="noopener noreferrer">
              Release notes
            </a>
            <button class="app-banner-dismiss" title="Dismiss until the next release"
              aria-label="Dismiss until the next release" @click="dismissUpdate">×</button>
          </div>
        </div>
        <div v-if="licenseBanner" class="app-banner" :class="licenseBanner.variant" role="status">
          <div class="app-banner-content">
            <p class="app-banner-title">{{ licenseBanner.title }}</p>
            <p class="app-banner-text">{{ licenseBanner.text }}</p>
          </div>
          <div class="app-banner-actions">
            <router-link class="app-banner-btn" to="/admin/license">License</router-link>
          </div>
        </div>
        <router-view />
      </main>
      <footer class="main-footer">
        <div class="footer-left">
          <span>&copy; {{ new Date().getFullYear() }} Jonas Kaninda</span>
          <span v-if="appInfo" class="footer-version" :title="appInfo.commit_id ? `Commit: ${appInfo.commit_id}` : ''">
            v{{ appInfo.version }}<template v-if="appInfo.commit_id"> ({{ appInfo.commit_id.slice(0, 7) }})</template>
          </span>
        </div>
        <div class="footer-right">
          <a href="https://github.com/goposta/posta" target="_blank" rel="noopener noreferrer" class="footer-link">
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <path
                d="M8 1C4.13 1 1 4.13 1 8a7 7 0 004.79 6.65c.35.06.48-.15.48-.34 0-.17-.01-.71-.01-1.29-1.76.33-2.2-.43-2.34-.82-.08-.2-.42-.82-.71-.99-.24-.13-.59-.46-.01-.47.55-.01.94.51 1.07.71.63 1.05 1.63.76 2.03.57.06-.45.24-.76.44-.93-1.55-.17-3.18-.78-3.18-3.46 0-.76.27-1.39.71-1.88-.07-.17-.31-.89.07-1.85 0 0 .58-.19 1.9.71a6.5 6.5 0 013.46 0c1.32-.9 1.9-.71 1.9-.71.38.96.14 1.68.07 1.85.44.49.71 1.11.71 1.88 0 2.69-1.64 3.29-3.19 3.46.25.22.47.64.47 1.29 0 .93-.01 1.68-.01 1.91 0 .19.13.41.48.34A7 7 0 0015 8c0-3.87-3.13-7-7-7z"
                fill="currentColor" />
            </svg>
            GitHub
          </a>
        </div>
      </footer>
    </div>
    <Transition name="overlay-fade">
      <div v-if="mobileOpen" class="sidebar-overlay" @click="mobileOpen = false" />
    </Transition>

    <Transition name="sidebar-slide">
      <aside v-if="mobileOpen" class="sidebar sidebar-mobile">
        <div class="sidebar-header">
          <img src="/logo.png" alt="Posta" class="sidebar-logo" />
          <span class="sidebar-brand-text">Posta<span class="sidebar-brand-text-dot">.</span></span>
          <button class="sidebar-collapse-btn" @click="mobileOpen = false">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
              stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
        </div>

        <div class="ws-switcher">
          <div class="ws-switcher-toggle" @click="wsSwitcherOpen = !wsSwitcherOpen">
            <div style="display: flex; align-items: center; gap: 8px; overflow: hidden;">
              <span v-if="isAdminConsole" class="ws-avatar ws-avatar-admin" v-html="getIcon('shield-admin')"></span>
              <span v-else class="ws-avatar">
                {{ wsStore.currentWorkspace?.display_name?.charAt(0)?.toUpperCase() || 'P' }}
              </span>
              <span class="ws-name">
                {{ isAdminConsole ? 'Platform' : wsStore.contextLabel }}
                <span v-if="isAdminConsole" class="ws-admin-badge">Admin</span>
              </span>
            </div>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
              stroke-linecap="round" stroke-linejoin="round">
              <polyline points="6 9 12 15 18 9" />
            </svg>
          </div>

          <Transition name="dropdown">
            <div v-if="wsSwitcherOpen" class="ws-dropdown">
              <div v-for="ws in wsStore.workspaces" :key="ws.id" class="ws-option"
                :class="{ active: !isAdminConsole && wsStore.currentWorkspaceId === ws.id }"
                @click="switchContext(ws.id); mobileOpen = false">
                <span class="ws-avatar">{{ ws.display_name?.charAt(0)?.toUpperCase() }}</span>
                <div style="display: flex; flex-direction: column;">
                  <span>{{ ws.display_name }}</span>
                  <small style="font-size: 0.75rem; opacity: 0.7;">{{ ws.system ? 'system' : ws.role }}</small>
                </div>
              </div>

              <div class="ws-switcher-divider"></div>
              <div class="ws-option" @click="createWorkspace">
                <span class="ws-switcher-action-icon">+</span>
                <span>Create workspace</span>
              </div>
              <div class="ws-option" @click="manageWorkspaces">
                <span class="nav-icon" v-html="getIcon('briefcase')"></span>
                <span>Manage workspaces…</span>
              </div>
              <template v-if="auth.isAdmin">
                <div class="ws-switcher-divider"></div>
                <div v-if="isAdminConsole" class="ws-option" @click="leaveAdmin">
                  <span class="nav-icon" v-html="getIcon('arrow-left')"></span>
                  <span>Back to {{ wsStore.isWorkspaceContext ? wsStore.contextLabel : 'workspaces' }}</span>
                </div>
                <div v-else class="ws-option ws-switcher-enter" @click="enterAdmin">
                  <span class="nav-icon" v-html="getIcon('shield-admin')"></span>
                  <span>Platform admin</span>
                  <span class="nav-icon ws-switcher-enter-chevron" v-html="getIcon('chevron-right')"></span>
                </div>
              </template>
            </div>
          </Transition>
        </div>

        <nav class="sidebar-nav">
          <div v-for="section in visibleSections" :key="section.id" class="nav-section">
            <button class="nav-section-title nav-section-toggle" :aria-expanded="sectionOpen[section.id]"
              @click="toggleSection(section.id)">
              <span>{{ section.title }}</span>
              <svg class="nav-section-chevron" :class="{ collapsed: !sectionOpen[section.id] }" width="12" height="12"
                viewBox="0 0 16 16" fill="none">
                <path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"
                  stroke-linejoin="round" />
              </svg>
            </button>
            <div v-show="sectionOpen[section.id]" class="nav-section-items">
              <template v-for="item in sectionItems(section)" :key="item.name">
                <a v-if="item.external" class="nav-item" :href="item.path" target="_blank" rel="noopener noreferrer"
                  @click="mobileOpen = false">
                  <span class="nav-icon" v-html="getIcon(item.icon)"></span>
                  <span class="nav-label">{{ item.name }}</span>
                </a>
                <router-link v-else class="nav-item" :class="{ active: isItemActive(item) }"
                  @click="mobileOpen = false" :to="itemTo(item)">
                  <span class="nav-icon" v-html="getIcon(item.icon)"></span>
                  <span class="nav-label">{{ item.name }}</span>
                  <span v-if="item.chatBadge && chat.awaitingReply > 0" class="nav-count">{{ chat.awaitingReply }}</span>
                  <span v-if="item.smtpAlert && smtpTrouble > 0" class="nav-alert-dot" role="img"
                    :aria-label="`${smtpTrouble} SMTP server${smtpTrouble === 1 ? '' : 's'} need attention`"></span>
                </router-link>
                <router-link v-for="child in item.children" :key="child.path" class="nav-item nav-subitem"
                  :class="{ active: isItemActive(child) }" @click="mobileOpen = false" :to="child.path">
                  <span class="nav-icon" v-html="getIcon(child.icon)"></span>
                  <span class="nav-label">{{ child.name }}</span>
                </router-link>
              </template>
            </div>
          </div>
        </nav>
      </aside>
    </Transition>
  </div>
</template>


<style scoped>
.layout {
  display: flex;
  min-height: 100vh;
  background: var(--bg-secondary);
}

.sidebar {
  position: fixed;
  top: 0;
  left: 0;
  bottom: 0;
  width: 240px;
  background: var(--bg-sidebar);
  display: flex;
  flex-direction: column;
  z-index: 40;
  transition: width var(--transition-slow);
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) {
  width: 64px;
}

/* The platform console is tinted so you can tell at a glance which scope a destructive action hits. */
.console-admin .sidebar {
  background:
    linear-gradient(to bottom,
      color-mix(in srgb, var(--primary-600, #9333ea) 28%, transparent),
      color-mix(in srgb, var(--primary-700, #7e22ce) 10%, transparent) 45%,
      transparent 80%),
    var(--bg-sidebar);
  box-shadow: inset -2px 0 0 color-mix(in srgb, var(--primary-500, #a855f7) 55%, transparent);
}

.ws-avatar.ws-avatar-admin {
  background: linear-gradient(135deg, #a855f7 0%, #7e22ce 100%);
}

.ws-avatar-admin :deep(svg) {
  width: 15px;
  height: 15px;
}

.ws-admin-badge {
  margin-left: 6px;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  vertical-align: middle;
  color: #d8b4fe;
  background: color-mix(in srgb, var(--primary-500, #a855f7) 22%, transparent);
}

.ws-switcher-enter-chevron {
  margin-left: auto;
  opacity: 0.6;
}

.sidebar-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 16px 14px 12px;
  flex-shrink: 0;
  position: relative;
}

.sidebar-logo {
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  border-radius: 6px;
  cursor: pointer;
}

.sidebar-brand-text-dot {
  color: var(--primary-500);
  margin-left: 1px;
}
.sidebar-brand-text {
  font-size: 15px;
  font-weight: 700;
  color: #ffffff;
  white-space: nowrap;
  overflow: hidden;
  opacity: 1;
  transition: opacity var(--transition-slow);
  cursor: pointer;
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .sidebar-brand-text {
  opacity: 0;
  width: 0;
}

.sidebar-collapse-btn {
  background: none;
  border: none;
  color: var(--sidebar-text);
  cursor: pointer;
  padding: 4px;
  border-radius: var(--radius-sm);
  display: flex;
  align-items: center;
  justify-content: center;
  transition: color var(--transition), background var(--transition);
  flex-shrink: 0;
  position: absolute;
  top: 18px;
  right: 10px;
}

.sidebar-collapse-btn:hover {
  color: #ffffff;
  background: var(--sidebar-hover);
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .sidebar-collapse-btn {
  /* left: 50%; */
  transform: translateX(-50%);
  right: -15px;
  top: 20px;
  z-index: 999;
}

.sidebar-nav {
  flex: 1;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 8px;
}

.nav-section {
  margin-bottom: 2px;
}

.nav-section + .nav-section {
  margin-top: 18px;
}

.nav-section-title {
  font-size: 10.5px;
  font-weight: 600;
  color: var(--sidebar-text);
  text-transform: uppercase;
  letter-spacing: 0.08em;
  padding: 4px 12px 6px;
  white-space: nowrap;
  overflow: hidden;
  opacity: 0.55;
  transition: opacity var(--transition-slow);
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .nav-section-title {
  opacity: 0;
  height: 0;
  padding: 0;
  margin: 0;
}

.nav-section-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  background: none;
  border: none;
  cursor: pointer;
  font-family: inherit;
  border-radius: var(--radius-sm);
}

.nav-section-toggle:hover {
  color: var(--sidebar-text-active);
}

.nav-section-chevron {
  flex-shrink: 0;
  opacity: 0.7;
  transition: transform var(--transition);
}

.nav-section-chevron.collapsed {
  transform: rotate(-90deg);
}

.nav-subitem {
  padding-left: 34px;
  font-size: 13px;
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .nav-subitem {
  padding-left: 9px;
}

.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 12px;
  border-radius: var(--radius);
  color: var(--sidebar-text);
  font-size: 13px;
  font-weight: 400;
  cursor: pointer;
  transition: background var(--transition), color var(--transition);
  text-decoration: none;
  white-space: nowrap;
  overflow: hidden;
}

.main-content > .app-banner {
  margin-bottom: 20px;
}

.nav-item:hover {
  background: var(--sidebar-hover);
  color: var(--sidebar-text-active);
}

.nav-item.active {
  background: var(--sidebar-hover);
  color: var(--sidebar-text-active);
  font-weight: 500;
}

.nav-item.active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 50%;
  transform: translateY(-50%);
  width: 3px;
  height: 20px;
  background: var(--primary-500);
  border-radius: 0 3px 3px 0;
}

.nav-icon {
  flex-shrink: 0;
  width: 17px;
  height: 17px;
  opacity: 0.7;
}

.nav-item.active .nav-icon {
  opacity: 1;
}

.nav-alert-dot {
  margin-left: auto;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--warning-500);
  flex: none;
}

.nav-count {
  margin-left: auto;
  min-width: 20px;
  padding: 1px 6px;
  border-radius: 10px;
  background: var(--primary-600);
  color: #fff;
  font-size: 11px;
  font-weight: 600;
  line-height: 16px;
  text-align: center;
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .nav-count {
  display: none;
}

.nav-label {
  overflow: hidden;
  opacity: 1;
  transition: opacity var(--transition-slow);
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .nav-label {
  opacity: 0;
  width: 0;
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .nav-item {
  justify-content: center;
  padding: 9px;
}

.main-wrapper {
  flex: 1;
  margin-left: 240px;
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  transition: margin-left var(--transition-slow);
}

.sidebar-collapsed .main-wrapper {
  margin-left: 64px;
}

.topbar {
  position: sticky;
  top: 0;
  z-index: 30;
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 56px;
  padding: 0 24px;
  background: var(--bg-primary);
  border-bottom: 1px solid var(--border-primary);
  transition: background var(--transition-slow), border-color var(--transition-slow);
}

.topbar-left {
  display: flex;
  align-items: center;
}

.mobile-menu-btn {
  display: none;
  align-items: center;
  justify-content: center;
  background: none;
  border: none;
  color: var(--text-tertiary);
  cursor: pointer;
  padding: 6px;
  border-radius: var(--radius-sm);
  transition: color var(--transition), background var(--transition);
}

.mobile-menu-btn:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.chat-presence {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border: 1px solid var(--border-primary);
  border-radius: 999px;
  font-size: 13px;
}

.presence-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--text-muted);
}

.presence-dot.online {
  background: #22c55e;
}

.presence-dot.away {
  background: #f59e0b;
}

.presence-select {
  border: 0;
  background: transparent;
  color: var(--text-primary);
  font: inherit;
  cursor: pointer;
  padding: 0;
}

.presence-count {
  color: var(--text-muted);
  font-size: 12px;
}

.chat-alerts-btn {
  display: inline-flex;
  align-items: center;
  border: 0;
  background: transparent;
  color: var(--text-secondary);
  padding: 2px;
  cursor: pointer;
  border-radius: 4px;
}

.chat-alerts-btn:hover {
  color: var(--text-primary);
}

.chat-alerts-btn.off {
  color: var(--text-muted);
}

@media (max-width: 768px) {
  .presence-count {
    display: none;
  }
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-left: auto;
}

.ws-switcher {
  padding: 0 8px 8px;
  position: relative;
}

.ws-switcher-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 10px;
  border-radius: var(--radius, 8px);
  cursor: pointer;
  transition: all var(--transition, 150ms ease);
  color: var(--sidebar-text);
  border: 1px solid var(--sidebar-border);
}

.ws-switcher-toggle:hover {
  background: var(--sidebar-hover);
  color: var(--sidebar-text-active);
}

.ws-switcher-current {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow: hidden;
}

.ws-avatar {
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--primary-600, #9333ea);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  flex-shrink: 0;
}

.ws-avatar-sm {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  background: var(--primary-600, #9333ea);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 10px;
  font-weight: 600;
  flex-shrink: 0;
}

.ws-switcher-name {
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-switcher.collapsed .ws-switcher-toggle {
  justify-content: center;
  padding: 8px;
  border: none;
}

.ws-switcher-dropdown {
  position: absolute;
  top: calc(100% + 2px);
  left: 8px;
  right: 8px;
  background: var(--bg-primary, #fff);
  border: 1px solid var(--border-primary, #e5e7eb);
  border-radius: var(--radius, 8px);
  box-shadow: var(--shadow-lg, 0 10px 25px rgba(0, 0, 0, 0.08));
  padding: 4px;
  z-index: 200;
  min-width: 200px;
}

.ws-switcher-option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-secondary, #4b5563);
  border-radius: var(--radius-sm, 6px);
  cursor: pointer;
  transition: all var(--transition, 150ms ease);
}

.ws-switcher-option:hover {
  background: var(--bg-secondary, #f9fafb);
  color: var(--text-primary, #111827);
}

.ws-switcher-option.active {
  background: var(--primary-50, #faf5ff);
  color: var(--primary-700, #7e22ce);
}

.ws-role-badge {
  margin-left: auto;
  font-size: 10px;
  font-weight: 600;
  text-transform: uppercase;
  color: var(--text-muted, #9ca3af);
  letter-spacing: 0.05em;
}

.ws-switcher-divider {
  height: 1px;
  background: var(--border-primary, #e5e7eb);
  margin: 4px 6px;
}

.ws-switcher-action {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-secondary, #4b5563);
  border-radius: var(--radius-sm, 6px);
  cursor: pointer;
  transition: all var(--transition, 150ms ease);
}

.ws-switcher-action:hover {
  background: var(--bg-secondary, #f9fafb);
  color: var(--text-primary, #111827);
}

.ws-switcher-action-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  font-size: 18px;
  font-weight: 400;
  line-height: 1;
}

.user-menu {
  position: relative;
}

.user-menu-trigger {
  display: flex;
  align-items: center;
  gap: 8px;
  background: none;
  border: 1px solid transparent;
  padding: 5px 10px 5px 5px;
  border-radius: var(--radius);
  cursor: pointer;
  color: var(--text-secondary);
  font-family: inherit;
  font-size: 14px;
  transition: background var(--transition), border-color var(--transition);
}

.user-menu-trigger:hover {
  background: var(--bg-hover);
  border-color: var(--border-primary);
}

.user-avatar {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  background: var(--primary-600);
  color: var(--text-on-primary);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  font-weight: 600;
  flex-shrink: 0;
}

.user-avatar-lg {
  width: 36px;
  height: 36px;
  font-size: 15px;
}

.user-name {
  font-weight: 500;
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-dropdown {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  width: 280px;
  background: var(--bg-primary);
  border: 1px solid var(--border-primary);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg);
  z-index: 50;
  overflow: hidden;
}

.user-dropdown-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 16px;
}

.user-dropdown-info {
  overflow: hidden;
}

.user-dropdown-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-dropdown-email {
  font-size: 12px;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-dropdown-divider {
  height: 1px;
  background: var(--border-primary);
}

.user-dropdown-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 16px;
  font-size: 14px;
  color: var(--text-secondary);
  cursor: pointer;
  transition: background var(--transition), color var(--transition);
  text-decoration: none;
  border: none;
  background: none;
  width: 100%;
  font-family: inherit;
}

.user-dropdown-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.user-dropdown-logout {
  color: var(--danger-600);
}

.user-dropdown-logout:hover {
  background: var(--danger-50);
  color: var(--danger-700);
}

.user-dropdown-theme {
  padding: 10px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.user-dropdown-theme-label {
  font-size: 13px;
  color: var(--text-muted);
  font-weight: 500;
}

.theme-switcher {
  display: flex;
  background: var(--bg-tertiary);
  border-radius: var(--radius-sm);
  padding: 2px;
  gap: 2px;
}

.theme-btn {
  padding: 4px 10px;
  border: none;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  color: var(--text-tertiary);
  background: transparent;
  font-family: inherit;
  transition: all var(--transition);
}

.theme-btn:hover {
  color: var(--text-primary);
}

.theme-btn.active {
  background: var(--bg-primary);
  color: var(--text-primary);
  box-shadow: var(--shadow-sm);
}

.main-content {
  flex: 1;
  padding: 28px;
}

.ws-role-badge--system {
  background: var(--warning-50);
  color: var(--warning-600);
}

.main-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 28px;
  border-top: 1px solid var(--border-primary);
  font-size: 13px;
  color: var(--text-muted);
  background: var(--bg-primary);
  transition: background var(--transition-slow), border-color var(--transition-slow);
}

.main-footer a {
  color: var(--primary-600);
  text-decoration: none;
}

.main-footer a:hover {
  color: var(--primary-700);
}

.footer-version {
  color: var(--text-muted);
  font-size: 12px;
}

.footer-github {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-muted);
  transition: color var(--transition);
}

.footer-github:hover {
  color: var(--text-primary);
}

.sidebar-overlay {
  position: fixed;
  inset: 0;
  background: var(--overlay);
  z-index: 35;
  backdrop-filter: blur(4px);
}

.sidebar-mobile {
  z-index: 45;
  width: 240px;
}

.user-menu {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 12px;
  border-radius: var(--radius);
  cursor: pointer;
  transition: all var(--transition);
  position: relative;
  user-select: none;
  color: var(--text-secondary);
}

.user-menu:hover {
  background: var(--bg-secondary);
}

.user-avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: var(--primary-600);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  font-weight: 600;
  flex-shrink: 0;
}

.user-menu-info {
  overflow: hidden;
}

.user-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.user-email {
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.user-dropdown {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  min-width: 200px;
  background: var(--bg-primary);
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  box-shadow: var(--shadow-lg);
  padding: 4px;
  z-index: 200;
}

.dropdown-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-secondary);
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: all var(--transition);
  text-decoration: none;
}

.dropdown-item:hover {
  background: var(--bg-secondary);
  color: var(--text-primary);
}

.dropdown-item-danger:hover {
  background: var(--danger-50, #fef2f2);
  color: var(--danger-600, #dc2626);
}

.dropdown-divider {
  height: 1px;
  background: var(--border-primary);
  margin: 4px 0;
}

.sidebar-app-info {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 12px 2px;
  gap: 6px;
}

.sidebar-app-name {
  font-size: 12px;
  font-weight: 600;
  color: var(--sidebar-text-active);
  opacity: 0.75;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sidebar-app-version {
  font-size: 11px;
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  color: var(--sidebar-text);
  opacity: 0.5;
  flex-shrink: 0;
}

.overlay-fade-enter-active {
  transition: opacity 200ms ease;
}

.overlay-fade-leave-active {
  transition: opacity 150ms ease;
}

.overlay-fade-enter-from,
.overlay-fade-leave-to {
  opacity: 0;
}

.sidebar-slide-enter-active {
  transition: transform 200ms ease;
}

.sidebar-slide-leave-active {
  transition: transform 150ms ease;
}

.sidebar-slide-enter-from,
.sidebar-slide-leave-to {
  transform: translateX(-100%);
}

@media (max-width: 1024px) {
  .sidebar:not(.sidebar-mobile) {
    display: none;
  }

  .main-wrapper {
    margin-left: 0 !important;
  }

  .mobile-menu-btn {
    display: flex;
  }
}

@media (max-width: 640px) {
  .main-content {
    padding: 20px 16px;
    width: 100%;
    max-width: 100vw;
    box-sizing: border-box;
    min-width: 0;
    overflow-x: hidden;
  }

  .topbar {
    padding: 0 16px;
  }

  .main-footer {
    padding: 14px 16px;
    flex-direction: column;
    gap: 8px;
    text-align: center;
  }

  .user-name,
  .user-email {
    display: none;
  }
}

.ws-switcher {
  padding: 0 8px 8px;
  position: relative;
}

.ws-switcher-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 10px;
  border-radius: var(--radius);
  cursor: pointer;
  color: var(--sidebar-text);
  border: 1px solid var(--sidebar-border);
  transition: background var(--transition), color var(--transition);
}

.ws-switcher-toggle:hover {
  background: var(--sidebar-hover);
  color: var(--sidebar-text-active);
}

.ws-avatar {
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--primary-600);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  flex-shrink: 0;
}

.ws-name {
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-dropdown {
  position: absolute;
  top: 100%;
  left: 8px;
  right: 8px;
  background: var(--bg-primary);
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  box-shadow: var(--shadow-lg);
  padding: 4px;
  z-index: 200;
  margin-top: 4px;
}

.ws-option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 13px;
  color: var(--text-secondary);
  transition: background var(--transition), color var(--transition);
}

.ws-option:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.ws-option.active {
  background: var(--primary-50, rgba(99, 102, 241, 0.1));
  color: var(--primary-600);
  font-weight: 500;
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .ws-switcher-toggle {
  justify-content: center;
  padding: 8px;
}

.sidebar-collapsed .sidebar:not(.sidebar-mobile) .ws-switcher-toggle .ws-name,
.sidebar-collapsed .sidebar:not(.sidebar-mobile) .ws-switcher-toggle svg.nav-label {
  opacity: 0;
  width: 0;
  overflow: hidden;
}
</style>

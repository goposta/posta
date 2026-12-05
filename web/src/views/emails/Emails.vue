<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { emailsApi } from '../../api/emails'
import { apiKeysApi } from '../../api/apikeys'
import { smtpApi, smtpServerLabel } from '../../api/smtp'
import { suppressionsApi } from '../../api/bounces'
import { useNotificationStore } from '../../stores/notification'
import { useConfirm } from '../../composables/useConfirm'
import { useWorkspaceStore } from '../../stores/workspace'
import { apiMessage } from '../../composables/apiError'
import { absoluteTime, relativeTime } from '../../composables/relativeTime'
import type { Email } from '../../api/types'
import Pagination from '../../components/Pagination.vue'
import MultiSelect from '../../components/MultiSelect.vue'
import { usePagination } from '../../composables/usePagination'
import { getToken, hasFlag, setToken, toggleFlag } from '../../composables/searchTokens'

const route = useRoute()
const router = useRouter()
const notify = useNotificationStore()
const wsStore = useWorkspaceStore()
const { confirm } = useConfirm()
const loading = ref(true)
const emails = ref<Email[]>([])
const retryingId = ref<string | null>(null)
const showFilters = ref(false)

// The search string is the single source of truth, mirrored to the URL (?q=).
const queryText = ref<string>(typeof route.query.q === 'string' ? route.query.q : '')
// Optional sort key (e.g. 'subject', '-sent_at'); empty keeps the default order.
const sortValue = ref<string>(typeof route.query.sort === 'string' ? route.query.sort : '')

const load = async (page: number) => {
  loading.value = true
  try {
    const res = await emailsApi.list(page, pageable.value.size, queryText.value, sortValue.value)
    emails.value = res.data.data
    pageable.value = res.data.pageable
    selected.value = new Set()
    nowTs.value = Date.now()
    if (detail.value) detail.value = emails.value.find((e) => e.uuid === detail.value!.uuid) ?? detail.value
  } catch (e) {
    console.error('Failed to load emails', e)
  } finally {
    loading.value = false
  }
}

const { pageable, goToPage } = usePagination(load)

let searchTimeout: ReturnType<typeof setTimeout> | null = null
function clearSearchTimeout() {
  if (searchTimeout) {
    clearTimeout(searchTimeout)
    searchTimeout = null
  }
}

function applySearch() {
  // Drop a pending debounce so an immediate apply (Enter, a quick filter) isn't followed by a duplicate fire.
  clearSearchTimeout()
  router.replace({ query: { ...route.query, q: queryText.value || undefined, page: undefined } })
  load(0)
  void loadCounts()
}

// Debounce free-text typing; discrete controls call applySearch directly.
function onSearchInput() {
  clearSearchTimeout()
  searchTimeout = setTimeout(applySearch, 300)
}

function resetSearch() {
  queryText.value = ''
  applySearch()
}

// Mirrored to the URL (?sort=); clicking a column cycles ascending, descending, then the default (newest first).
const sortField = computed(() => sortValue.value.replace(/^-/, ''))
const sortDesc = computed(() => sortValue.value.startsWith('-'))
function toggleSort(field: string) {
  let next: string
  if (sortField.value !== field) next = field
  else if (!sortDesc.value) next = '-' + field
  else next = ''
  sortValue.value = next
  router.replace({ query: { ...route.query, sort: next || undefined, page: undefined } })
  load(0)
}
function sortIcon(field: string) {
  if (sortField.value !== field) return 'mdi-unfold-more-horizontal th-sort__arrow--idle'
  return sortDesc.value ? 'mdi-arrow-down' : 'mdi-arrow-up'
}

const hasAttachment = computed({
  get: () => hasFlag(queryText.value, 'has:attachment') || hasFlag(queryText.value, 'has:attachments'),
  set: (on: boolean) => {
    let s = toggleFlag(queryText.value, 'has:attachments', false)
    s = toggleFlag(s, 'has:attachment', on)
    queryText.value = s
    applySearch()
  },
})
const afterDate = computed({
  get: () => getToken(queryText.value, 'after'),
  set: (v: string) => {
    queryText.value = setToken(queryText.value, 'after', v)
    applySearch()
  },
})
const beforeDate = computed({
  get: () => getToken(queryText.value, 'before'),
  set: (v: string) => {
    queryText.value = setToken(queryText.value, 'before', v)
    applySearch()
  },
})
const STATUS_OPTIONS = [
  { value: 'sent', label: 'Sent' },
  { value: 'queued', label: 'Queued' },
  { value: 'pending', label: 'Pending' },
  { value: 'processing', label: 'Processing' },
  { value: 'scheduled', label: 'Scheduled' },
  { value: 'failed', label: 'Failed' },
  { value: 'suppressed', label: 'Suppressed' },
]
const PROVIDER_OPTIONS = [
  'Gmail', 'Google Workspace', 'Outlook', 'Yahoo', 'Apple iCloud', 'Yandex',
  'Proton', 'Zoho', 'Fastmail', 'GMX', 'AOL', 'Other',
].map((p) => ({ value: p, label: p }))
const serverNames = ref(new Map<number, string>())
const keyNames = ref<string[]>([])
onMounted(async () => {
  void loadCounts()
  const [servers, keys] = await Promise.allSettled([smtpApi.list(0, 100), apiKeysApi.list(0, 100)])
  if (servers.status === 'fulfilled') serverNames.value = new Map(servers.value.data.data.map((s) => [s.id, smtpServerLabel(s)]))
  if (keys.status === 'fulfilled') keyNames.value = keys.value.data.data.map((k) => k.name)
})
onBeforeUnmount(clearSearchTimeout)

// Multi-select filters — each stored as a comma-separated `key:` token.
function listFilter(key: string) {
  return computed<string[]>({
    get: () => {
      const raw = getToken(queryText.value, key)
      return raw ? raw.split(',').map((s) => s.trim()).filter(Boolean) : []
    },
    set: (vals: string[]) => {
      queryText.value = setToken(queryText.value, key, vals.join(','))
      applySearch()
    },
  })
}
const statuses = listFilter('status')
const providers = listFilter('provider')
const servers = listFilter('server')
const apiKeys = listFilter('key')

const serverOptions = computed(() => [...new Set(serverNames.value.values())].map((n) => ({ value: n, label: n })))
const keyOptions = computed(() => keyNames.value.map((k) => ({ value: k, label: k })))

const statusLabel = (v: string) => STATUS_OPTIONS.find((o) => o.value === v)?.label ?? v

const LIST_CHIPS = [
  { key: 'status', title: 'Status', filter: statuses },
  { key: 'provider', title: 'Provider', filter: providers },
  { key: 'server', title: 'Server', filter: servers },
  { key: 'key', title: 'API key', filter: apiKeys },
]

const activeChips = computed(() => {
  const chips: { key: string; label: string }[] = []
  for (const c of LIST_CHIPS) {
    for (const v of c.filter.value) {
      chips.push({ key: `${c.key}:${v}`, label: `${c.title}: ${c.key === 'status' ? statusLabel(v) : v}` })
    }
  }
  if (afterDate.value) chips.push({ key: 'after', label: `After: ${afterDate.value}` })
  if (beforeDate.value) chips.push({ key: 'before', label: `Before: ${beforeDate.value}` })
  if (hasAttachment.value) chips.push({ key: 'attachment', label: 'Has attachments' })
  return chips
})

function removeChip(key: string) {
  const i = key.indexOf(':')
  const list = LIST_CHIPS.find((c) => c.key === key.slice(0, i))
  if (list) list.filter.value = list.filter.value.filter((v) => v !== key.slice(i + 1))
  else if (key === 'attachment') hasAttachment.value = false
  else if (key === 'after') afterDate.value = ''
  else if (key === 'before') beforeDate.value = ''
}

function hasAttachments(email: Email): boolean {
  const a = email.attachments_json
  return !!a && a !== '' && a !== '[]'
}

const counts = ref<Record<string, number>>({})

async function loadCounts() {
  try {
    const res = await emailsApi.statusCounts(queryText.value)
    counts.value = Object.fromEntries(res.data.data.map((c) => [c.status, c.count]))
  } catch {
    counts.value = {}
  }
}

const TABS = [
  { key: 'all', label: 'All', statuses: [] as string[] },
  { key: 'sent', label: 'Sent', statuses: ['sent'] },
  { key: 'failed', label: 'Failed', statuses: ['failed'] },
  { key: 'suppressed', label: 'Suppressed', statuses: ['suppressed'] },
  { key: 'progress', label: 'In progress', statuses: ['pending', 'queued', 'processing'] },
  { key: 'scheduled', label: 'Scheduled', statuses: ['scheduled'] },
]

const activeTab = computed(() => {
  const current = [...statuses.value].sort().join(',')
  return TABS.find((t) => [...t.statuses].sort().join(',') === current)?.key ?? null
})

function tabCount(statusList: string[]) {
  const keys = statusList.length ? statusList : Object.keys(counts.value)
  return keys.reduce((sum, k) => sum + (counts.value[k] ?? 0), 0)
}

const visibleTabs = computed(() =>
  TABS.filter((t) => t.key !== 'scheduled' || tabCount(t.statuses) > 0 || activeTab.value === 'scheduled'),
)

function selectTab(statusList: string[]) {
  statuses.value = [...statusList]
}

const nowTs = ref(Date.now())

function serverFor(em: Email) {
  if (em.smtp_server_id) return serverNames.value.get(em.smtp_server_id) ?? em.smtp_hostname ?? `Server #${em.smtp_server_id}`
  return em.smtp_hostname || '–'
}

function recipientsLabel(em: Email) {
  const [first, ...rest] = em.recipients
  if (!first) return '–'
  return rest.length ? `${first} +${rest.length}` : first
}

function whenOf(em: Email) {
  return em.sent_at ?? em.scheduled_at ?? em.created_at
}

const selected = ref(new Set<string>())
const allChecked = computed(() => emails.value.length > 0 && emails.value.every((e) => selected.value.has(e.uuid)))
const selectedEmails = computed(() => emails.value.filter((e) => selected.value.has(e.uuid)))
const selectedFailed = computed(() => selectedEmails.value.filter((e) => e.status === 'failed'))
const bulkBusy = ref(false)

function toggleRow(uuid: string) {
  const next = new Set(selected.value)
  if (next.has(uuid)) next.delete(uuid)
  else next.add(uuid)
  selected.value = next
}

function toggleAll() {
  selected.value = allChecked.value ? new Set() : new Set(emails.value.map((e) => e.uuid))
}

async function retryOne(em: Email) {
  const res = await emailsApi.retry(em.uuid)
  em.status = res.data.data.status as Email['status']
  em.error_message = ''
}

async function retryEmail(em: Email) {
  if (retryingId.value) return
  retryingId.value = em.uuid
  try {
    await retryOne(em)
    notify.success('Email re-queued for delivery')
    void loadCounts()
  } catch (err) {
    notify.error(apiMessage(err, 'Failed to retry email'))
  } finally {
    retryingId.value = null
  }
}

async function retrySelected() {
  const list = selectedFailed.value
  if (!list.length || bulkBusy.value) return
  bulkBusy.value = true
  let done = 0
  for (const em of list) {
    try {
      await retryOne(em)
      done++
    } catch {
      // Counted below; one refusal must not stop the rest.
    }
  }
  bulkBusy.value = false
  if (done === list.length) notify.success(`${done} email${done === 1 ? '' : 's'} re-queued for delivery`)
  else notify.error(`${done} of ${list.length} emails re-queued; the others could not be retried`)
  selected.value = new Set()
  void loadCounts()
}

async function suppressSelected() {
  const addresses = [...new Set(selectedEmails.value.flatMap((e) => e.recipients.map((r) => r.toLowerCase())))]
  if (!addresses.length || bulkBusy.value) return
  const ok = await confirm({
    title: 'Suppress recipients',
    message: `Stop sending to ${addresses.length} address${addresses.length === 1 ? '' : 'es'}? Future emails to ${addresses.length === 1 ? 'it' : 'them'} are suppressed until removed from the suppression list.`,
    confirmText: 'Suppress',
    variant: 'danger',
  })
  if (!ok) return
  bulkBusy.value = true
  const results = await Promise.allSettled(addresses.map((email) => suppressionsApi.create({ email, reason: 'Added from the email log' })))
  bulkBusy.value = false
  const done = results.filter((r) => r.status === 'fulfilled').length
  if (done === addresses.length) notify.success(`${done} address${done === 1 ? '' : 'es'} suppressed`)
  else notify.error(`${done} of ${addresses.length} addresses suppressed; the others failed or were already suppressed`)
  selected.value = new Set()
}

const detail = ref<Email | null>(null)

function openDetail(em: Email) {
  detail.value = detail.value?.uuid === em.uuid ? null : em
}

interface Step {
  label: string
  sub?: string
  at?: string | null
  tone: 'muted' | 'success' | 'danger' | 'info' | 'warning'
}

const timeline = computed<Step[]>(() => {
  const em = detail.value
  if (!em) return []
  const steps: Step[] = [{ label: 'Accepted by Posta', at: em.created_at, tone: 'muted' }]
  if (em.scheduled_at) steps.push({ label: 'Scheduled', at: em.scheduled_at, tone: 'info' })
  switch (em.status) {
    case 'sent':
      steps.push({
        label: serverFor(em) === '–' ? 'Handed to the SMTP server' : `Handed to ${serverFor(em)}`,
        sub: 'The SMTP server accepted the message',
        at: em.sent_at,
        tone: 'success',
      })
      break
    case 'failed':
      steps.push({
        label: 'Failed',
        sub: em.retry_count ? `After ${em.retry_count} ${em.retry_count === 1 ? 'retry' : 'retries'}` : 'No retries yet',
        tone: 'danger',
      })
      break
    case 'suppressed':
      steps.push({ label: 'Suppressed', sub: 'A recipient is on the suppression list, so nothing was sent', tone: 'warning' })
      break
    case 'scheduled':
      break
    default:
      steps.push({ label: 'Waiting to send', sub: em.retry_count ? `Retry ${em.retry_count}` : undefined, tone: 'info' })
  }
  return steps
})

function statusBadgeClass(status: string) {
  switch (status) {
    case 'sent': return 'badge badge-success'
    case 'failed': return 'badge badge-danger'
    case 'pending': return 'badge badge-warning'
    case 'queued': return 'badge badge-info'
    case 'processing': return 'badge badge-warning'
    case 'suppressed': return 'badge badge-secondary'
    case 'scheduled': return 'badge badge-info'
    default: return 'badge'
  }
}
</script>

<template>
  <div>
    <div class="page-header">
      <h1>Emails</h1>
      <button class="btn btn-secondary" @click="router.push('/templates/preview')">Preview Template</button>
    </div>

    <div class="log-layout">
      <div class="card log-main">
        <div class="card-body filters">
          <div class="filters__bar">
            <div class="filters__search">
              <span class="mdi mdi-magnify filters__search-icon"></span>
              <input
                v-model="queryText"
                class="form-input filters__search-input"
                placeholder="Search — from: to: subject: template: provider: server: server_id: key: has:attachment after: before: status:"
                @input="onSearchInput"
                @keyup.enter="applySearch"
              />
            </div>
            <button
              class="btn btn-secondary filters__toggle"
              :class="{ 'filters__toggle--active': showFilters }"
              @click="showFilters = !showFilters"
            >
              <span class="mdi mdi-tune-variant"></span>
              <span class="filters__toggle-label">Filters</span>
              <span v-if="activeChips.length" class="filters__badge">{{ activeChips.length }}</span>
            </button>
          </div>

          <div v-if="activeChips.length" class="filters__chips">
            <button
              v-for="c in activeChips"
              :key="c.key"
              class="filters__chip"
              @click="removeChip(c.key)"
            >
              {{ c.label }}
              <span class="mdi mdi-close"></span>
            </button>
            <button class="filters__chip filters__chip--clear" @click="resetSearch">Clear all</button>
          </div>

          <div v-show="showFilters" class="filters__panel">
            <div class="filters__group">
              <span class="filters__group-title">Delivery</span>
              <div class="filters__row">
                <div class="filters__field">
                  <label class="form-label">Status</label>
                  <MultiSelect v-model="statuses" :options="STATUS_OPTIONS" placeholder="Any status" plural="statuses" />
                </div>
                <div class="filters__field">
                  <label class="form-label">Provider (first recipient)</label>
                  <MultiSelect v-model="providers" :options="PROVIDER_OPTIONS" placeholder="Any provider" plural="providers" />
                </div>
                <div class="filters__field">
                  <label class="form-label">SMTP server</label>
                  <MultiSelect v-model="servers" :options="serverOptions" placeholder="Any server" plural="servers" />
                </div>
                <div class="filters__field">
                  <label class="form-label">API key</label>
                  <MultiSelect v-model="apiKeys" :options="keyOptions" placeholder="Any key" plural="keys" />
                </div>
              </div>
            </div>

            <div class="filters__group">
              <span class="filters__group-title">Date &amp; content</span>
              <div class="filters__row">
                <div class="filters__field">
                  <label class="form-label">After</label>
                  <input v-model="afterDate" type="date" class="form-input" />
                </div>
                <div class="filters__field">
                  <label class="form-label">Before</label>
                  <input v-model="beforeDate" type="date" class="form-input" />
                </div>
                <label class="filters__check">
                  <input v-model="hasAttachment" type="checkbox" />
                  <span>Has attachments</span>
                </label>
                <button class="btn btn-secondary filters__reset" @click="resetSearch">Reset</button>
              </div>
            </div>
          </div>
        </div>

        <div class="status-tabs" role="tablist" aria-label="Status">
          <button
            v-for="t in visibleTabs"
            :key="t.key"
            role="tab"
            class="status-tabs__tab"
            :class="{ 'status-tabs__tab--active': activeTab === t.key }"
            :aria-selected="activeTab === t.key"
            @click="selectTab(t.statuses)"
          >
            {{ t.label }}
            <span class="status-tabs__count">{{ tabCount(t.statuses).toLocaleString() }}</span>
          </button>
        </div>

        <div v-if="selected.size" class="bulk-bar" role="region" aria-label="Selected emails">
          <strong>{{ selected.size }} selected</strong>
          <button
            v-if="wsStore.canEdit && selectedFailed.length"
            class="btn btn-secondary btn-sm"
            :disabled="bulkBusy"
            @click="retrySelected"
          >
            Retry {{ selectedFailed.length }} failed
          </button>
          <button v-if="wsStore.canEdit" class="btn btn-secondary btn-sm" :disabled="bulkBusy" @click="suppressSelected">
            Suppress recipients
          </button>
          <button class="btn btn-ghost btn-sm" @click="selected = new Set()">Clear</button>
        </div>

        <div v-if="loading" class="loading-page">
          <div class="spinner"></div>
        </div>

        <template v-else>
          <div v-if="emails.length === 0" class="empty-state">
            <h3>No emails found</h3>
            <p v-if="queryText">No emails match your search. Try adjusting the filters.</p>
            <p v-else>Emails sent through the API will appear here.</p>
          </div>
          <template v-else>
            <div class="table-wrapper">
              <table class="log-table">
                <thead>
                  <tr>
                    <th class="col-check">
                      <input type="checkbox" :checked="allChecked" aria-label="Select all on this page" @change="toggleAll" />
                    </th>
                    <th class="th-sort col-status" :class="{ 'th-sort--active': sortField === 'status' }" @click="toggleSort('status')">
                      <span class="th-sort__inner">Status<span class="mdi th-sort__arrow" :class="sortIcon('status')"></span></span>
                    </th>
                    <th class="th-sort" :class="{ 'th-sort--active': sortField === 'subject' }" @click="toggleSort('subject')">
                      <span class="th-sort__inner">Subject<span class="mdi th-sort__arrow" :class="sortIcon('subject')"></span></span>
                    </th>
                    <th>To</th>
                    <th class="col-server">Server</th>
                    <th class="th-sort col-when" :class="{ 'th-sort--active': sortField === 'sent_at' }" @click="toggleSort('sent_at')">
                      <span class="th-sort__inner">When<span class="mdi th-sort__arrow" :class="sortIcon('sent_at')"></span></span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="email in emails"
                    :key="email.uuid"
                    class="log-row"
                    :class="{ 'log-row--open': detail?.uuid === email.uuid, 'log-row--selected': selected.has(email.uuid) }"
                    @click="openDetail(email)"
                  >
                    <td class="col-check" @click.stop>
                      <input
                        type="checkbox"
                        :checked="selected.has(email.uuid)"
                        :aria-label="`Select ${email.subject}`"
                        @change="toggleRow(email.uuid)"
                      />
                    </td>
                    <td class="col-status"><span :class="statusBadgeClass(email.status)">{{ email.status }}</span></td>
                    <td>
                      <span class="subject-line">
                        <span v-if="hasAttachments(email)" class="mdi mdi-paperclip log-clip" title="Has attachments"></span>
                        <button class="log-subject" @click.stop="openDetail(email)">{{ email.subject || '(no subject)' }}</button>
                        <span v-if="email.template_name" class="log-template">{{ email.template_name }}</span>
                      </span>
                    </td>
                    <td class="cell-clip log-muted" :title="email.recipients.join(', ')">{{ recipientsLabel(email) }}</td>
                    <td class="cell-clip col-server log-small">{{ serverFor(email) }}</td>
                    <td class="col-when log-small" :title="absoluteTime(whenOf(email))">{{ relativeTime(whenOf(email), nowTs) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <Pagination :pageable="pageable" @page="goToPage" />
          </template>
        </template>
      </div>

      <aside v-if="detail" class="card log-detail" aria-label="Email detail" @keydown.esc="detail = null">
        <div class="log-detail__head">
          <h2>{{ detail.subject || '(no subject)' }}</h2>
          <button class="btn btn-ghost btn-sm" aria-label="Close detail" @click="detail = null">
            <span class="mdi mdi-close"></span>
          </button>
        </div>
        <dl class="log-detail__meta">
          <dt>Status</dt>
          <dd><span :class="statusBadgeClass(detail.status)">{{ detail.status }}</span></dd>
          <dt>From</dt>
          <dd>{{ detail.sender }}</dd>
          <dt>To</dt>
          <dd>{{ detail.recipients.join(', ') }}</dd>
          <template v-if="detail.template_name">
            <dt>Template</dt>
            <dd>{{ detail.template_name }}</dd>
          </template>
          <dt>Server</dt>
          <dd>
            <router-link v-if="detail.smtp_server_id" :to="`/smtp-servers/${detail.smtp_server_id}`">{{ serverFor(detail) }}</router-link>
            <template v-else>{{ serverFor(detail) }}</template>
          </dd>
          <template v-if="detail.provider">
            <dt>Provider</dt>
            <dd>{{ detail.provider }}</dd>
          </template>
        </dl>

        <div>
          <h3 class="log-detail__title">What happened</h3>
          <ol class="timeline">
            <li v-for="(step, i) in timeline" :key="i" class="timeline__step">
              <span class="timeline__dot" :class="`timeline__dot--${step.tone}`" aria-hidden="true"></span>
              <span class="timeline__text">
                {{ step.label }}
                <span v-if="step.sub" class="timeline__sub">{{ step.sub }}</span>
              </span>
              <time v-if="step.at" class="timeline__at" :datetime="step.at" :title="absoluteTime(step.at)">
                {{ relativeTime(step.at, nowTs) }}
              </time>
            </li>
          </ol>
        </div>

        <pre v-if="detail.error_message" class="log-detail__error">{{ detail.error_message }}</pre>

        <div class="log-detail__actions">
          <router-link :to="`/emails/${detail.uuid}`" class="btn btn-secondary btn-sm">Full details</router-link>
          <button
            v-if="detail.status === 'failed' && wsStore.canEdit"
            class="btn btn-primary btn-sm"
            :disabled="retryingId === detail.uuid"
            @click="retryEmail(detail)"
          >
            {{ retryingId === detail.uuid ? 'Retrying…' : 'Retry' }}
          </button>
        </div>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.log-layout {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 16px;
}

.log-main {
  flex: 999 1 560px;
  min-width: 0;
}

.status-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 0 24px;
  border-bottom: 1px solid var(--border-primary);
}

.status-tabs__tab {
  font: inherit;
  font-size: 13px;
  padding: 10px 12px;
  background: none;
  border: 0;
  border-bottom: 2px solid transparent;
  margin-bottom: -1px;
  color: var(--text-secondary);
  cursor: pointer;
}

.status-tabs__tab:hover {
  color: var(--text-primary);
}

.status-tabs__tab--active {
  color: var(--text-primary);
  font-weight: 600;
  border-bottom-color: var(--primary-600);
}

.status-tabs__count {
  margin-left: 4px;
  font-weight: 400;
  color: var(--text-tertiary);
}

.bulk-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 10px 24px;
  font-size: 13px;
  background: var(--primary-50);
  border-bottom: 1px solid var(--border-primary);
}

.log-table {
  table-layout: fixed;
  width: 100%;
}

.log-table td {
  padding-top: 9px;
  padding-bottom: 9px;
}

.log-row {
  cursor: pointer;
}

.log-row--selected td {
  background: var(--primary-50);
}

.log-row--open td {
  background: var(--bg-active);
}

.cell-clip {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.col-check {
  width: 40px;
}

.col-status {
  width: 112px;
}

.col-server {
  width: 160px;
}

.col-when {
  width: 84px;
  text-align: right;
  white-space: nowrap;
}

.subject-line {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.log-subject {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font: inherit;
  font-weight: 500;
  color: var(--text-primary);
  background: none;
  border: 0;
  padding: 0;
  cursor: pointer;
  text-align: left;
}

.log-subject:hover {
  text-decoration: underline;
}

.log-template,
.log-muted {
  color: var(--text-tertiary);
}

.log-template,
.log-small {
  font-size: 12px;
}

.log-template {
  flex: 0 1 auto;
  min-width: 40px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.log-small {
  color: var(--text-tertiary);
}

.log-clip {
  margin-right: 4px;
  color: var(--text-tertiary);
}

.log-detail {
  flex: 1 1 340px;
  max-width: 480px;
  position: sticky;
  top: 16px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 18px;
  font-size: 13px;
}

.log-detail__head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
}

.log-detail__head h2 {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
  overflow-wrap: anywhere;
}

.log-detail__meta {
  display: grid;
  grid-template-columns: 76px 1fr;
  gap: 6px 10px;
  margin: 0;
}

.log-detail__meta dt {
  color: var(--text-tertiary);
}

.log-detail__meta dd {
  margin: 0;
  color: var(--text-primary);
  overflow-wrap: anywhere;
}

.log-detail__title {
  font-size: 13px;
  font-weight: 600;
  margin-bottom: 8px;
  color: var(--text-primary);
}

.timeline {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.timeline__step {
  display: grid;
  grid-template-columns: 14px 1fr auto;
  gap: 10px;
  align-items: start;
}

.timeline__dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  margin-top: 4px;
  background: var(--text-muted);
}

.timeline__dot--success { background: var(--success-500); }
.timeline__dot--danger { background: var(--danger-500); }
.timeline__dot--warning { background: var(--warning-500); }
.timeline__dot--info { background: var(--primary-500); }

.timeline__text {
  color: var(--text-primary);
}

.timeline__sub {
  display: block;
  font-size: 12px;
  color: var(--text-tertiary);
}

.timeline__at {
  font-size: 12px;
  color: var(--text-tertiary);
  white-space: nowrap;
}

.log-detail__error {
  margin: 0;
  padding: 10px;
  font-size: 12px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  border-radius: var(--radius);
  background: var(--danger-50);
  color: var(--danger-text);
}

.log-detail__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.th-sort {
  cursor: pointer;
  user-select: none;
  white-space: nowrap;
}

.th-sort__inner {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.th-sort__arrow {
  font-size: 15px;
  line-height: 1;
}

.th-sort__arrow--idle {
  opacity: 0;
  transition: opacity var(--transition);
}

.th-sort:hover .th-sort__arrow--idle {
  opacity: 0.45;
}

.th-sort--active {
  color: var(--text-primary);
}

.filters {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.filters__bar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
}

.filters__search {
  position: relative;
  flex: 1 1 240px;
  min-width: 200px;
}

.filters__search-icon {
  position: absolute;
  left: 12px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 18px;
  color: var(--text-muted, var(--text-tertiary));
  pointer-events: none;
}

.filters__search-input {
  height: 44px;
  padding-left: 38px;
}

.filters__toggle {
  flex: 0 0 auto;
  height: 44px;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  white-space: nowrap;
}

.filters__toggle .mdi {
  font-size: 18px;
}

.filters__toggle--active {
  border-color: var(--primary-600);
  color: var(--primary-600);
}

.filters__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--primary-600);
  color: #fff;
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
}

.filters__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.filters__chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  font-size: 13px;
  border-radius: 999px;
  border: 1px solid var(--border-primary);
  background: var(--bg-tertiary);
  color: var(--text-secondary);
  cursor: pointer;
  transition: background var(--transition), border-color var(--transition);
}

.filters__chip:hover {
  background: var(--bg-hover);
}

.filters__chip .mdi {
  font-size: 14px;
  color: var(--text-tertiary);
}

.filters__chip--clear {
  border-style: dashed;
  background: transparent;
}

.filters__panel {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding-top: 2px;
}

.filters__group {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.filters__group-title {
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-tertiary);
}

.filters__row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 14px 16px;
}

.filters__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1 1 150px;
  min-width: 140px;
  max-width: 220px;
}

.filters__field .form-label {
  margin: 0;
}

.filters__field .form-input,
.filters__field .form-select {
  height: 44px;
}

.filters__check {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 44px;
  white-space: nowrap;
  cursor: pointer;
  user-select: none;
  color: var(--text-secondary);
  font-size: 14px;
}

.filters__check input {
  width: 16px;
  height: 16px;
  cursor: pointer;
}

.filters__reset {
  height: 44px;
  align-self: flex-end;
  margin-left: auto;
}

@media (max-width: 640px) {
  .filters__toggle {
    flex: 1 1 auto;
    justify-content: center;
  }
}
</style>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { needsPasswordAgain, smtpApi, smtpServerLabel } from '../../api/smtp'
import type { SmtpResolution, SmtpServer, SmtpServerInput, SmtpServerStats } from '../../api/types'
import { useNotificationStore } from '../../stores/notification'
import { useConfirm } from '../../composables/useConfirm'
import { useModalSafeClose } from '../../composables/useModalSafeClose'
import { useWorkspaceStore } from '../../stores/workspace'
import { apiMessage } from '../../composables/apiError'
import MiniBars from '../../components/MiniBars.vue'

const router = useRouter()
const notify = useNotificationStore()
const wsStore = useWorkspaceStore()
const { confirm } = useConfirm()

// A workspace has a handful of servers; tiers only make sense when they are all on one page.
const MAX_SERVERS = 100
const STATS_DAYS = 30

const servers = ref<SmtpServer[]>([])
const stats = ref(new Map<number, SmtpServerStats>())
const loading = ref(true)
const showDisabled = ref(false)
const openMenu = ref<number | null>(null)
const nowTs = ref(Date.now())

async function loadStats() {
  try {
    const res = await smtpApi.statsSummary(STATS_DAYS)
    stats.value = new Map(res.data.data.map((t) => [t.smtp_server_id, t]))
  } catch {
    stats.value = new Map()
  }
}

async function load() {
  loading.value = true
  void loadStats()
  try {
    const res = await smtpApi.list(0, MAX_SERVERS)
    servers.value = res.data.data
    nowTs.value = Date.now()
  } catch (e) {
    notify.error(apiMessage(e, 'Failed to load SMTP servers'))
  } finally {
    loading.value = false
  }
}

function isPaused(s: SmtpServer) {
  return s.status === 'enabled' && !!s.circuit_open_until && new Date(s.circuit_open_until).getTime() > nowTs.value
}

const active = computed(() => servers.value.filter((s) => s.status !== 'disabled'))
const disabled = computed(() => servers.value.filter((s) => s.status === 'disabled'))

interface Tier {
  priority: number
  servers: SmtpServer[]
  splits: { title: string; parts: { id: number; share: number }[] }[]
}

// Weight only shares mail between servers of one priority that answer the same senders; a listed server always goes before an any-sender one.
function weightSplits(list: SmtpServer[]) {
  const sendable = list.filter((s) => s.status === 'enabled')
  const groups = [
    { title: 'any sender', members: sendable.filter((s) => !s.allowed_emails?.length) },
    ...[...new Set(sendable.filter((s) => s.allowed_emails?.length).map((s) => [...s.allowed_emails].sort().join(', ')))].map((key) => ({
      title: key,
      members: sendable.filter((s) => s.allowed_emails?.length && [...s.allowed_emails].sort().join(', ') === key),
    })),
  ]
  return groups
    .filter((g) => g.members.length > 1)
    .map((g) => {
      const total = g.members.reduce((sum, s) => sum + Math.max(1, s.weight), 0)
      return { title: g.title, parts: g.members.map((s) => ({ id: s.id, share: Math.max(1, s.weight) / total })) }
    })
}

const tiers = computed<Tier[]>(() => {
  const byPriority = new Map<number, SmtpServer[]>()
  for (const s of active.value) {
    const list = byPriority.get(s.priority) ?? []
    list.push(s)
    byPriority.set(s.priority, list)
  }
  return [...byPriority.entries()]
    .sort((a, b) => a[0] - b[0])
    .map(([priority, list]) => ({
      priority,
      servers: [...list].sort((a, b) => Number(!a.allowed_emails?.length) - Number(!b.allowed_emails?.length) || b.weight - a.weight || a.id - b.id),
      splits: weightSplits(list),
    }))
})

function tierHint(index: number) {
  if (index === 0) return 'Tried first'
  return 'Used when every server before it is paused or fails for the sender'
}

function splitLabel(split: Tier['splits'][number]) {
  return `${split.parts.map((p) => `${Math.round(p.share * 100)}%`).join(' / ')} by weight · ${split.title}`
}

// Adjacent candidates with the same priority and match are drawn by weight per email, so their order is not fixed.
const probeShuffles = computed(() => {
  const c = resolution.value?.candidates ?? []
  return c.some((x, i) => i > 0 && x.priority === c[i - 1].priority && x.match === c[i - 1].match)
})

const SPLIT_SHADES = ['var(--primary-600)', 'var(--primary-300)', 'var(--primary-400)', 'var(--primary-200)', 'var(--primary-500)']

function statFor(id: number) {
  return stats.value.get(id)
}

function successRate(id: number) {
  const t = statFor(id)
  if (!t || t.sent + t.rejected + t.faults === 0) return '–'
  return `${(t.success_rate * 100).toFixed(1)}%`
}

function successClass(id: number) {
  const t = statFor(id)
  if (!t || t.sent + t.rejected + t.faults === 0) return ''
  if (t.success_rate < 0.9) return 'stat--bad'
  return 'stat--good'
}

function sentSeries(id: number) {
  return statFor(id)?.daily.map((d) => d.sent) ?? []
}

function problemSeries(id: number) {
  return statFor(id)?.daily.map((d) => d.rejected + d.faults) ?? []
}

function sendsAs(s: SmtpServer) {
  return s.allowed_emails?.length ? s.allowed_emails.join(', ') : 'any sender'
}

function encryptionLabel(s: SmtpServer) {
  if (s.encryption === 'ssl') return 'SSL/TLS'
  if (s.encryption === 'starttls') return 'STARTTLS'
  return 'No encryption'
}

function timeOf(iso: string | null) {
  if (!iso) return ''
  return new Date(iso).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
}

function minutesLeft(iso: string | null) {
  if (!iso) return 0
  return Math.max(1, Math.ceil((new Date(iso).getTime() - nowTs.value) / 60000))
}

const probe = ref('')
const probing = ref(false)
const resolution = ref<SmtpResolution | null>(null)

async function runProbe() {
  const sender = probe.value.trim()
  if (!sender) return
  probing.value = true
  try {
    const res = await smtpApi.resolve(sender)
    resolution.value = res.data.data
  } catch (e) {
    notify.error(apiMessage(e, 'Failed to check the sender'))
  } finally {
    probing.value = false
  }
}

const SKIP_REASONS: Record<string, string> = {
  disabled: 'disabled',
  invalid: 'failing its connection test',
  sender_not_allowed: 'the address is not in its allowed emails',
}

const showModal = ref(false)
const editing = ref<SmtpServer | null>(null)
const form = ref<SmtpServerInput>(emptyForm())
const passwordNeeded = computed(() => needsPasswordAgain(editing.value, form.value))
const allowedEmailsText = ref('')
const saving = ref(false)

function emptyForm(): SmtpServerInput {
  return { name: '', host: '', port: 587, username: '', password: '', encryption: 'starttls', max_retries: 0, allowed_emails: [], priority: 0, weight: 1 }
}

function openCreate() {
  editing.value = null
  form.value = emptyForm()
  allowedEmailsText.value = ''
  showModal.value = true
}

function openEdit(server: SmtpServer) {
  openMenu.value = null
  editing.value = server
  form.value = {
    name: server.name ?? '',
    host: server.host,
    port: server.port,
    username: server.username,
    password: '',
    encryption: server.encryption,
    max_retries: server.max_retries || 0,
    allowed_emails: server.allowed_emails || [],
    priority: server.priority ?? 0,
    weight: server.weight || 1,
  }
  allowedEmailsText.value = (server.allowed_emails || []).join(', ')
  showModal.value = true
}

async function save() {
  saving.value = true
  const data: SmtpServerInput = {
    ...form.value,
    allowed_emails: allowedEmailsText.value
      .split(',')
      .map((e) => e.trim())
      .filter((e) => e.length > 0),
  }
  try {
    if (editing.value) {
      await smtpApi.update(editing.value.id, data)
      notify.success('SMTP server updated')
    } else {
      await smtpApi.create(data)
      notify.success('SMTP server created')
    }
    showModal.value = false
    await load()
  } catch (e) {
    notify.error(apiMessage(e, 'Failed to save SMTP server'))
  } finally {
    saving.value = false
  }
}

const testingId = ref<number | null>(null)

async function testServer(server: SmtpServer) {
  testingId.value = server.id
  try {
    const res = await smtpApi.test(server.id)
    if (res.data.data?.success) notify.success(`${smtpServerLabel(server)}: connection works`)
    else notify.error(`Connection test failed: ${res.data.data?.message ?? 'unknown error'}`)
  } catch (e) {
    notify.error(apiMessage(e, 'Connection test failed'))
  } finally {
    testingId.value = null
    await load()
  }
}

async function toggleStatus(server: SmtpServer) {
  openMenu.value = null
  const status = server.status === 'disabled' ? 'enabled' : 'disabled'
  try {
    const res = await smtpApi.update(server.id, { status })
    const updated = res.data.data
    if (status === 'enabled' && updated.status === 'invalid') {
      notify.error('SMTP server could not be enabled: ' + (updated.validation_error || 'connection test failed'))
    } else {
      notify.success(status === 'enabled' ? 'SMTP server enabled' : 'SMTP server disabled')
    }
    await load()
  } catch (e) {
    notify.error(apiMessage(e, 'Failed to update SMTP server'))
  }
}

async function deleteServer(server: SmtpServer) {
  openMenu.value = null
  const confirmed = await confirm({
    title: 'Delete SMTP Server',
    message: `Are you sure you want to delete "${smtpServerLabel(server)}"? Emails using this server will no longer be delivered.`,
    confirmText: 'Delete',
    variant: 'danger',
  })
  if (!confirmed) return
  try {
    await smtpApi.delete(server.id)
    notify.success('SMTP server deleted')
    await load()
  } catch (e) {
    notify.error(apiMessage(e, 'Failed to delete SMTP server'))
  }
}

function toggleMenu(id: number) {
  openMenu.value = openMenu.value === id ? null : id
}

function closeMenu(e: MouseEvent) {
  if (!(e.target as HTMLElement).closest('.server-menu')) openMenu.value = null
}

let clock = 0
onMounted(() => {
  void load()
  document.addEventListener('click', closeMenu)
  clock = window.setInterval(() => (nowTs.value = Date.now()), 30_000)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', closeMenu)
  window.clearInterval(clock)
})

const { watchClickStart, confirmClickEnd } = useModalSafeClose(() => {
  showModal.value = false
})
</script>

<template>
  <div>
    <div class="page-header">
      <div>
        <h1>SMTP Servers</h1>
        <p class="page-subtitle">Lower priority is tried first. Servers with the same priority share mail by weight.</p>
      </div>
      <button v-if="wsStore.canEdit" class="btn btn-primary" @click="openCreate">Add Server</button>
    </div>

    <div v-if="loading" class="loading-page">
      <div class="spinner"></div>
    </div>

    <div v-else-if="servers.length === 0" class="card">
      <div class="empty-state">
        <h3>No SMTP servers</h3>
        <p>Add an SMTP server to start sending emails.</p>
      </div>
    </div>

    <div v-else class="smtp-page">
      <form class="card probe" @submit.prevent="runProbe">
        <label for="smtp-probe" class="probe__label">Which server sends as</label>
        <input
          id="smtp-probe"
          v-model="probe"
          type="email"
          class="form-input probe__input"
          placeholder="noreply@yourdomain.com"
          required
        />
        <button type="submit" class="btn btn-secondary btn-sm" :disabled="probing">{{ probing ? 'Checking…' : 'Check' }}</button>
        <div v-if="resolution" class="probe__result" aria-live="polite">
          <template v-if="resolution.problem === 'no_enabled_server'">
            No server of this workspace is enabled, so the operator's shared servers send it, if there are any.
          </template>
          <template v-else-if="resolution.problem === 'sender_not_allowed'">
            <strong>No server sends as {{ resolution.sender }}.</strong> Add it to a server's allowed emails, or add a server
            that allows any sender.
          </template>
          <template v-else>
            <ol class="probe__order">
              <li v-for="c in resolution.candidates" :key="c.id">
                <router-link :to="`/smtp-servers/${c.id}`">{{ smtpServerLabel(c) }}</router-link>
                <span class="text-muted">
                  · priority {{ c.priority }}{{ c.match === 'listed' ? ' · lists this address' : ' · any sender' }}
                </span>
                <span v-if="c.paused_until" class="badge badge-warning">Paused until {{ timeOf(c.paused_until) }}</span>
              </li>
            </ol>
            <p v-if="probeShuffles" class="probe__note text-muted">
              Servers with the same priority and sender rule share mail by weight, so their order changes from one email to the next.
            </p>
          </template>
          <ul v-if="resolution.skipped.length" class="probe__skipped text-muted">
            <li v-for="s in resolution.skipped" :key="s.id">
              {{ smtpServerLabel(s) }} is skipped: {{ SKIP_REASONS[s.reason] ?? s.reason }}
            </li>
          </ul>
        </div>
      </form>

      <section v-for="(tier, ti) in tiers" :key="tier.priority" class="tier" :aria-label="`Priority ${tier.priority}`">
        <div class="tier__head">
          <h2>Priority {{ tier.priority }}</h2>
          <span class="text-muted tier__hint">{{ tierHint(ti) }}</span>
          <template v-for="split in tier.splits" :key="split.title">
            <div class="tier__split" role="img" :aria-label="splitLabel(split)">
              <div
                v-for="(p, i) in split.parts"
                :key="p.id"
                :style="{ flex: p.share, background: SPLIT_SHADES[i % SPLIT_SHADES.length] }"
              ></div>
            </div>
            <span class="tier__split-label">{{ splitLabel(split) }}</span>
          </template>
        </div>

        <div class="tier__grid">
          <article
            v-for="s in tier.servers"
            :key="s.id"
            class="card server"
            :class="{ 'server--paused': isPaused(s), 'server--invalid': s.status === 'invalid' }"
          >
            <div class="server__head">
              <div class="server__title">
                <router-link :to="`/smtp-servers/${s.id}`" class="server__name">{{ smtpServerLabel(s) }}</router-link>
                <span class="server__host">{{ s.host }}:{{ s.port }}</span>
              </div>
              <span v-if="isPaused(s)" class="badge badge-warning">Paused · {{ minutesLeft(s.circuit_open_until) }} min</span>
              <span v-else-if="s.status === 'invalid'" class="badge badge-danger">Invalid</span>
              <span v-else class="badge badge-success">Healthy</span>
            </div>

            <p v-if="isPaused(s)" class="server__alert server__alert--warning">
              {{ s.consecutive_failures }} faults in a row<template v-if="s.last_failure_error"> · last: {{ s.last_failure_error }}</template>
              · back at {{ timeOf(s.circuit_open_until) }}, or run Test to resume now
            </p>
            <p v-else-if="s.status === 'invalid'" class="server__alert server__alert--danger">
              Not used for sending: {{ s.validation_error || 'the connection test failed' }}
            </p>

            <dl class="server__stats">
              <div>
                <dt>Sent {{ STATS_DAYS }}d</dt>
                <dd>{{ (statFor(s.id)?.sent ?? 0).toLocaleString() }}</dd>
              </div>
              <div>
                <dt>Success</dt>
                <dd :class="successClass(s.id)">{{ successRate(s.id) }}</dd>
              </div>
              <div>
                <dt>Faults</dt>
                <dd>{{ (statFor(s.id)?.faults ?? 0).toLocaleString() }}</dd>
              </div>
              <div>
                <dt>Retries</dt>
                <dd>{{ s.max_retries }}</dd>
              </div>
            </dl>

            <MiniBars
              :values="sentSeries(s.id)"
              :alert="problemSeries(s.id)"
              :height="30"
              :label="`Sent per day over ${STATS_DAYS} days; rejections and faults in orange`"
            />

            <div class="server__foot">
              <span class="server__meta">
                Sends as <strong>{{ sendsAs(s) }}</strong> · {{ encryptionLabel(s) }} · weight {{ s.weight }}
              </span>
              <div class="server__actions">
                <button
                  v-if="wsStore.canEdit"
                  class="btn btn-secondary btn-sm"
                  :disabled="testingId === s.id"
                  @click="testServer(s)"
                >
                  {{ testingId === s.id ? 'Testing…' : 'Test' }}
                </button>
                <button v-if="wsStore.canEdit" class="btn btn-secondary btn-sm" @click="openEdit(s)">Edit</button>
                <button v-else class="btn btn-secondary btn-sm" @click="router.push(`/smtp-servers/${s.id}`)">View</button>
                <div v-if="wsStore.canEdit" class="server-menu">
                  <button
                    class="btn btn-secondary btn-sm"
                    :aria-expanded="openMenu === s.id"
                    aria-haspopup="menu"
                    :aria-label="`More actions for ${smtpServerLabel(s)}`"
                    @click.stop="toggleMenu(s.id)"
                  >
                    <span class="mdi mdi-dots-horizontal"></span>
                  </button>
                  <div v-if="openMenu === s.id" class="server-menu__list" role="menu">
                    <button role="menuitem" @click="router.push(`/smtp-servers/${s.id}`)">View details</button>
                    <button role="menuitem" @click="router.push(`/emails?q=server_id:${s.id}`)">View emails</button>
                    <button role="menuitem" @click="toggleStatus(s)">Disable</button>
                    <button role="menuitem" class="server-menu__danger" @click="deleteServer(s)">Delete</button>
                  </div>
                </div>
              </div>
            </div>
          </article>
        </div>
      </section>

      <section v-if="disabled.length" class="card disabled-list">
        <div class="disabled-list__head">
          <span>
            <strong>Disabled ({{ disabled.length }})</strong>
            <span class="text-muted"> · not used for any sender</span>
          </span>
          <button class="btn btn-ghost btn-sm" :aria-expanded="showDisabled" @click="showDisabled = !showDisabled">
            {{ showDisabled ? 'Hide' : 'Show' }}
          </button>
        </div>
        <ul v-if="showDisabled" class="disabled-list__items">
          <li v-for="s in disabled" :key="s.id">
            <router-link :to="`/smtp-servers/${s.id}`">{{ smtpServerLabel(s) }}</router-link>
            <span class="text-muted">{{ s.host }}:{{ s.port }} · priority {{ s.priority }}</span>
            <span class="disabled-list__actions">
              <button v-if="wsStore.canEdit" class="btn btn-secondary btn-sm" @click="toggleStatus(s)">Enable</button>
              <button v-if="wsStore.canEdit" class="btn btn-ghost btn-sm" @click="deleteServer(s)">Delete</button>
            </span>
          </li>
        </ul>
      </section>
    </div>

    <div v-if="showModal" class="modal-overlay" @mousedown="watchClickStart" @mouseup="confirmClickEnd">
      <div class="modal" @mousedown.stop @mouseup.stop>
        <div class="modal-header">
          <h3>{{ editing ? 'Edit SMTP Server' : 'Add SMTP Server' }}</h3>
        </div>
        <form @submit.prevent="save">
          <div class="modal-body">
            <div class="form-group">
              <label class="form-label" for="smtp-name">Name</label>
              <input id="smtp-name" v-model="form.name" type="text" class="form-input" maxlength="100" placeholder="Transactional pool" />
              <span class="form-hint">Optional. Shown instead of the host, so servers on the same host are told apart.</span>
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-host">Host</label>
              <input id="smtp-host" v-model="form.host" type="text" class="form-input" placeholder="smtp.example.com" required />
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-port">Port</label>
              <input id="smtp-port" v-model.number="form.port" type="number" class="form-input" placeholder="587" required />
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-user">Username</label>
              <input id="smtp-user" v-model="form.username" type="text" class="form-input" required />
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-pass">Password</label>
              <input id="smtp-pass" v-model="form.password" type="password" class="form-input" :placeholder="editing && !passwordNeeded ? 'Leave blank to keep current' : ''" :required="!editing || passwordNeeded" />
              <span v-if="passwordNeeded" class="form-hint">Enter the password again: the host, port or encryption changed.</span>
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-enc">Encryption</label>
              <select id="smtp-enc" v-model="form.encryption" class="form-select">
                <option value="none">None</option>
                <option value="starttls">STARTTLS (port 587)</option>
                <option value="ssl">SSL/TLS (port 465)</option>
              </select>
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-priority">Priority</label>
              <input id="smtp-priority" v-model.number="form.priority" type="number" class="form-input" min="0" max="1000" placeholder="0" />
              <span class="form-hint">Lower is tried first, like MX records. Backup servers get a higher number.</span>
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-weight">Weight</label>
              <input id="smtp-weight" v-model.number="form.weight" type="number" class="form-input" min="1" max="100" placeholder="1" />
              <span class="form-hint">Share of traffic among servers with the same priority: weights 3 and 1 split it 75/25.</span>
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-retries">Max Retries</label>
              <input id="smtp-retries" v-model.number="form.max_retries" type="number" class="form-input" min="0" max="10" placeholder="0" />
              <span class="form-hint">Number of times to retry failed emails. Set to 0 to disable retries.</span>
            </div>
            <div class="form-group">
              <label class="form-label" for="smtp-allowed">Allowed Emails</label>
              <input id="smtp-allowed" v-model="allowedEmailsText" type="text" class="form-input" placeholder="user@example.com, admin@example.com" />
              <span class="form-hint">Comma-separated list of allowed sender emails. Leave empty to allow all.</span>
            </div>
          </div>
          <div class="modal-footer">
            <button type="button" class="btn btn-secondary" @click="showModal = false">Cancel</button>
            <button type="submit" class="btn btn-primary" :disabled="saving">
              {{ saving ? 'Saving...' : (editing ? 'Update' : 'Create') }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>

<style scoped>
.page-subtitle {
  margin-top: 4px;
  font-size: 13px;
  color: var(--text-tertiary);
}

.smtp-page {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.probe {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  padding: 14px 18px;
}

.probe__label {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
}

.probe__input {
  flex: 0 1 280px;
  min-width: 200px;
}

.probe__result {
  flex: 1 0 100%;
  font-size: 13px;
  color: var(--text-secondary);
}

.probe__order {
  margin: 0;
  padding-left: 20px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.probe__order .badge {
  margin-left: 6px;
}

.probe__note {
  margin-top: 6px;
  font-size: 12px;
}

.probe__skipped {
  margin: 6px 0 0;
  padding-left: 20px;
  font-size: 12px;
}

.tier {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.tier__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 14px;
}

.tier__head h2 {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.tier__hint {
  font-size: 12px;
}

.tier__split {
  display: flex;
  flex: 1 1 160px;
  max-width: 360px;
  height: 8px;
  border-radius: 4px;
  overflow: hidden;
  background: var(--bg-tertiary);
}

.tier__split-label {
  font-size: 12px;
  color: var(--text-secondary);
}

.tier__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(380px, 1fr));
  gap: 16px;
}

.server {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
}

.server--paused {
  border-color: var(--warning-500);
}

.server--invalid {
  border-color: var(--danger-500);
}

.server__head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 10px;
}

.server__title {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.server__name {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
  overflow-wrap: anywhere;
}

.server__host {
  font-size: 12px;
  color: var(--text-tertiary);
}

.server__alert {
  margin: 0;
  font-size: 12px;
  border-radius: var(--radius);
  padding: 8px 10px;
  overflow-wrap: anywhere;
}

.server__alert--warning {
  background: var(--warning-50);
  color: var(--warning-text);
}

.server__alert--danger {
  background: var(--danger-50);
  color: var(--danger-text);
}

.server__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin: 0;
}

.server__stats dt {
  font-size: 12px;
  color: var(--text-tertiary);
}

.server__stats dd {
  margin: 2px 0 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary);
}

.stat--good {
  color: var(--success-text) !important;
}

.stat--bad {
  color: var(--danger-text) !important;
}

.server__foot {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  border-top: 1px solid var(--border-primary);
  padding-top: 12px;
}

.server__meta {
  font-size: 12px;
  color: var(--text-secondary);
  min-width: 0;
  overflow-wrap: anywhere;
}

.server__meta strong {
  font-weight: 500;
  color: var(--text-primary);
}

.server__actions {
  display: flex;
  gap: 6px;
}

.server-menu {
  position: relative;
}

.server-menu__list {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  z-index: 20;
  min-width: 160px;
  display: flex;
  flex-direction: column;
  padding: 4px;
  background: var(--bg-primary);
  border: 1px solid var(--border-primary);
  border-radius: var(--radius);
  box-shadow: var(--shadow-md);
}

.server-menu__list button {
  text-align: left;
  padding: 8px 10px;
  font: inherit;
  font-size: 13px;
  color: var(--text-primary);
  background: none;
  border: 0;
  border-radius: var(--radius-sm);
  cursor: pointer;
}

.server-menu__list button:hover {
  background: var(--bg-hover);
}

.server-menu__list .server-menu__danger {
  color: var(--danger-600);
}

.disabled-list {
  padding: 14px 18px;
  border-style: dashed;
  box-shadow: none;
}

.disabled-list__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.disabled-list__items {
  list-style: none;
  margin: 12px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.disabled-list__items li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  font-size: 13px;
}

.disabled-list__actions {
  margin-left: auto;
  display: flex;
  gap: 6px;
}

@media (max-width: 640px) {
  .tier__grid {
    grid-template-columns: 1fr;
  }
}
</style>

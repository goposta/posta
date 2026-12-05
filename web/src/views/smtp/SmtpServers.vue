<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { smtpApi } from '../../api/smtp'
import type { SmtpServer, SmtpServerInput, SmtpServerTotals, Pageable } from '../../api/types'
import { useNotificationStore } from '../../stores/notification'
import { useConfirm } from '../../composables/useConfirm'
import { useModalSafeClose } from '../../composables/useModalSafeClose';
import { useWorkspaceStore } from '../../stores/workspace'
import { usePagination } from '@/composables/usePagination'
import Pagination from '@/components/Pagination.vue'


const router = useRouter()
const notify = useNotificationStore()
const wsStore = useWorkspaceStore()
const { confirm } = useConfirm()

const servers = ref<SmtpServer[]>([])
const totals = ref(new Map<number, SmtpServerTotals>())

async function loadTotals() {
  try {
    const res = await smtpApi.statsSummary(30)
    totals.value = new Map(res.data.data.map((t) => [t.smtp_server_id, t]))
  } catch {
    totals.value = new Map()
  }
}

function successRate(id: number) {
  const t = totals.value.get(id)
  if (!t || t.sent + t.rejected + t.faults === 0) return '-'
  return `${(t.success_rate * 100).toFixed(1)}%`
}
const loading = ref(true)
const currentPage = ref(0)

const showModal = ref(false)
const editing = ref<SmtpServer | null>(null)
  const form = ref<SmtpServerInput>({
  host: '',
  port: 587,
  username: '',
  password: '',
  encryption: 'starttls',
  allowed_emails: [],
})
const allowedEmailsText = ref('')
const saving = ref(false)

const { pageable, goToPage } = usePagination(async (page) => {
  loading.value = true
  void loadTotals()
  try {
    const res = await smtpApi.list(currentPage.value)
    servers.value = res.data.data
    pageable.value = res.data.pageable
  } catch (e) {
    console.error('Failed to load SMTP servers', e)
  } finally {
    loading.value = false
  }
})

function openCreate() {
  editing.value = null
  form.value = { host: '', port: 587, username: '', password: '', encryption: 'starttls', max_retries: 0, allowed_emails: [], priority: 0, weight: 1 }
  allowedEmailsText.value = ''
  showModal.value = true
}

function openEdit(server: SmtpServer) {
  editing.value = server
  form.value = {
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
      .map(e => e.trim())
      .filter(e => e.length > 0),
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
    await goToPage(pageable.value.current_page)
  } catch {
    notify.error('Failed to save SMTP server')
  } finally {
    saving.value = false
  }
}

function isPaused(s: SmtpServer) {
  return !!s.circuit_open_until && new Date(s.circuit_open_until) > new Date()
}

async function toggleStatus(server: SmtpServer) {
  const status = server.status === 'disabled' ? 'enabled' : 'disabled'
  try {
    const res = await smtpApi.update(server.id, { status })
    const updated = res.data.data
    if (status === 'enabled' && updated.status === 'invalid') {
      notify.error('SMTP server could not be enabled: ' + (updated.validation_error || 'connection test failed'))
    } else {
      notify.success(status === 'enabled' ? 'SMTP server enabled' : 'SMTP server disabled')
    }
    await goToPage(pageable.value.current_page)
  } catch {
    notify.error('Failed to update SMTP server')
  }
}

async function deleteServer(server: SmtpServer) {
  const confirmed = await confirm({
    title: 'Delete SMTP Server',
    message: `Are you sure you want to delete "${server.host}"? Emails using this server will no longer be delivered.`,
    confirmText: 'Delete',
    variant: 'danger',
  })
  if (!confirmed) return
  try {
    await smtpApi.delete(server.id)
    notify.success('SMTP server deleted')
    await goToPage(pageable.value.current_page)
  } catch {
    notify.error('Failed to delete SMTP server')
  }
}

const { watchClickStart, confirmClickEnd } = useModalSafeClose(() => {
  showModal.value = false;
});
</script>

<template>
  <div>
    <div class="page-header">
      <h1>SMTP Servers</h1>
      <button v-if="wsStore.canEdit" class="btn btn-primary" @click="openCreate">Add Server</button>
    </div>

    <div v-if="loading" class="loading-page">
      <div class="spinner"></div>
    </div>

    <template v-else>
      <div class="card">
        <div class="table-wrapper" v-if="servers.length > 0">
          <table>
            <thead>
              <tr>
                <th>Host</th>
                <th>Port</th>
                <th>Username</th>
                <th>Encryption</th>
                <th>Status</th>
                <th title="Emails sent through this server in the last 30 days">Sent (30d)</th>
                <th title="Sent over all send attempts in the last 30 days">Success (30d)</th>
                <th title="Lower priority is tried first; weight shares traffic within a priority">Priority / Weight</th>
                <th>Max Retries</th>
                <th>Allowed Emails</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="server in servers" :key="server.id">
                <td>{{ server.host }}</td>
                <td>{{ server.port }}</td>
                <td>{{ server.username }}</td>
                <td>
                  <span class="badge badge-success" v-if="server.encryption === 'ssl'">SSL</span>
                  <span class="badge badge-info" v-else-if="server.encryption === 'starttls'">STARTTLS</span>
                  <span class="badge badge-neutral" v-else>None</span>
                </td>
                <td>
                  <span v-if="server.status === 'enabled' && isPaused(server)" class="badge badge-warning" :title="server.last_failure_error">Paused</span>
                  <span v-else-if="server.status === 'enabled'" class="badge badge-success">Enabled</span>
                  <span v-else-if="server.status === 'invalid'" class="badge badge-danger">Invalid</span>
                  <span v-else class="badge badge-neutral">Disabled</span>
                </td>
                <td>{{ (totals.get(server.id)?.sent ?? 0).toLocaleString() }}</td>
                <td>{{ successRate(server.id) }}</td>
                <td>{{ server.priority }} / {{ server.weight }}</td>
                <td>{{ server.max_retries }}</td>
                <td>
                  <span v-if="server.allowed_emails && server.allowed_emails.length > 0">
                    {{ server.allowed_emails.join(', ') }}
                  </span>
                  <span v-else class="text-muted">All</span>
                </td>
                <td>
                  <div class="flex gap-2">
                    <button class="btn btn-secondary btn-sm" @click="router.push(`/smtp-servers/${server.id}`)">View</button>
                    <button v-if="wsStore.canEdit" class="btn btn-secondary btn-sm" @click="openEdit(server)">Edit</button>
                    <button v-if="wsStore.canEdit" class="btn btn-secondary btn-sm" @click="toggleStatus(server)">{{ server.status === 'disabled' ? 'Enable' : 'Disable' }}</button>
                    <button v-if="wsStore.canEdit" class="btn btn-danger btn-sm" @click="deleteServer(server)">Delete</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-else class="empty-state">
          <h3>No SMTP servers</h3>
          <p>Add an SMTP server to start sending emails.</p>
        </div>

  <Pagination :pageable="pageable" @page="goToPage" />
      </div>
    </template>

    <div v-if="showModal" class="modal-overlay" @mousedown="watchClickStart" @mouseup="confirmClickEnd">
      <div class="modal" @mousedown.stop @mouseup.stop>
        <div class="modal-header">
          <h3>{{ editing ? 'Edit SMTP Server' : 'Add SMTP Server' }}</h3>
        </div>
        <form @submit.prevent="save">
          <div class="modal-body">
            <div class="form-group">
              <label class="form-label">Host</label>
              <input v-model="form.host" type="text" class="form-input" placeholder="smtp.example.com" required />
            </div>
            <div class="form-group">
              <label class="form-label">Port</label>
              <input v-model.number="form.port" type="number" class="form-input" placeholder="587" required />
            </div>
            <div class="form-group">
              <label class="form-label">Username</label>
              <input v-model="form.username" type="text" class="form-input" required />
            </div>
            <div class="form-group">
              <label class="form-label">Password</label>
              <input v-model="form.password" type="password" class="form-input" :required="!editing" />
            </div>
            <div class="form-group">
              <label class="form-label">Encryption</label>
              <select v-model="form.encryption" class="form-select">
                <option value="none">None</option>
                <option value="starttls">STARTTLS (port 587)</option>
                <option value="ssl">SSL/TLS (port 465)</option>
              </select>
            </div>
            <div class="form-group">
              <label class="form-label">Priority</label>
              <input v-model.number="form.priority" type="number" class="form-input" min="0" max="1000" placeholder="0" />
              <span class="form-hint">Lower is tried first, like MX records. Backup servers get a higher number.</span>
            </div>
            <div class="form-group">
              <label class="form-label">Weight</label>
              <input v-model.number="form.weight" type="number" class="form-input" min="1" max="100" placeholder="1" />
              <span class="form-hint">Share of traffic among servers with the same priority: weights 3 and 1 split it 75/25.</span>
            </div>
            <div class="form-group">
              <label class="form-label">Max Retries</label>
              <input v-model.number="form.max_retries" type="number" class="form-input" min="0" max="10" placeholder="0" />
              <span class="form-hint">Number of times to retry failed emails. Set to 0 to disable retries.</span>
            </div>
            <div class="form-group">
              <label class="form-label">Allowed Emails</label>
              <input v-model="allowedEmailsText" type="text" class="form-input" placeholder="user@example.com, admin@example.com" />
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

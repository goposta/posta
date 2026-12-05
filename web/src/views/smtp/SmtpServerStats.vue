<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { smtpApi } from '../../api/smtp'
import type { SmtpServerStats } from '../../api/types'
import { formatNumber, formatPercent, longDate } from '../analytics/chart'
import StackedBars, { type BarPoint, type Series } from '../analytics/StackedBars.vue'

const props = defineProps<{ serverId: number }>()

const ranges = [7, 30, 90]
const days = ref(30)
const stats = ref<SmtpServerStats | null>(null)
const loading = ref(true)
const failed = ref(false)

const series: Series[] = [
  { key: 'sent', label: 'Sent', colorVar: '--success-500' },
  { key: 'rejected', label: 'Rejected', colorVar: '--warning-500' },
  { key: 'faults', label: 'Server faults', colorVar: '--danger-500' },
]

const bars = computed<BarPoint[]>(() =>
  (stats.value?.daily ?? []).map((d) => ({
    date: d.date,
    values: { sent: d.sent, rejected: d.rejected, faults: d.faults },
  })),
)

const attempts = computed(() => (stats.value ? stats.value.sent + stats.value.rejected + stats.value.faults : 0))

async function load() {
  loading.value = true
  failed.value = false
  try {
    const res = await smtpApi.stats(props.serverId, days.value)
    stats.value = res.data.data
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

watch(days, load)
onMounted(load)
defineExpose({ reload: load })
</script>

<template>
  <div class="card">
    <div class="card-header">
      <h2>Sending Statistics</h2>
      <div class="ranges" role="group" aria-label="Period">
        <button
          v-for="r in ranges"
          :key="r"
          class="btn btn-sm"
          :class="r === days ? 'btn-primary' : 'btn-secondary'"
          @click="days = r"
        >{{ r }} days</button>
      </div>
    </div>
    <div class="card-body">
      <div v-if="loading && !stats" class="text-muted">Loading statistics...</div>
      <div v-else-if="failed" class="text-muted">Statistics could not be loaded.</div>
      <template v-else-if="stats">
        <div class="tiles">
          <div class="tile">
            <span class="tile-label">Sent</span>
            <strong>{{ formatNumber(stats.sent) }}</strong>
          </div>
          <div class="tile">
            <span class="tile-label">Rejected</span>
            <strong>{{ formatNumber(stats.rejected) }}</strong>
            <span class="tile-hint">refused by the server for that message</span>
          </div>
          <div class="tile">
            <span class="tile-label">Server faults</span>
            <strong>{{ formatNumber(stats.faults) }}</strong>
            <span class="tile-hint">connection, TLS or login failures</span>
          </div>
          <div class="tile">
            <span class="tile-label">Success rate</span>
            <strong>{{ attempts ? formatPercent(stats.success_rate * 100) : '-' }}</strong>
          </div>
          <div class="tile">
            <span class="tile-label">Last sent</span>
            <strong class="tile-date">{{ stats.last_sent_at ? new Date(stats.last_sent_at).toLocaleString() : 'Never' }}</strong>
          </div>
        </div>

        <div v-if="attempts === 0" class="empty-state chart-empty">
          <h3>No sends in this period</h3>
          <p>Attempts through this server appear here.</p>
        </div>
        <template v-else>
          <StackedBars :points="bars" :series="series" chart-label="Send attempts through this SMTP server per day">
            <template #tip="{ point }">
              <strong>{{ longDate(point.date) }}</strong>
              <span v-for="s in series" :key="s.key">
                <i class="key" :style="{ background: `var(${s.colorVar})` }"></i>{{ (point.values[s.key] ?? 0).toLocaleString() }} {{ s.label.toLowerCase() }}
              </span>
            </template>
          </StackedBars>
          <div class="legend">
            <span v-for="s in series" :key="s.key"><i class="key" :style="{ background: `var(${s.colorVar})` }"></i>{{ s.label }}</span>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>

<style scoped>
.ranges {
  display: flex;
  gap: 6px;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 12px;
  margin-bottom: 20px;
}

.tile {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px;
  border: 1px solid var(--border-secondary);
  border-radius: 8px;
}

.tile strong {
  font-size: 20px;
  color: var(--text-primary);
}

.tile .tile-date {
  font-size: 13px;
}

.tile-label {
  font-size: 12px;
  color: var(--text-tertiary);
}

.tile-hint {
  font-size: 11px;
  color: var(--text-tertiary);
}

.chart-empty {
  padding: 36px 16px;
}

.legend {
  display: flex;
  gap: 16px;
  margin-top: 14px;
  font-size: 12px;
  color: var(--text-tertiary);
}

.key {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 2px;
  margin-right: 6px;
}
</style>

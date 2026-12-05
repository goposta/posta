<script setup lang="ts">
import { computed } from "vue";
import { useRouter } from "vue-router";
import MiniBars from "../../components/MiniBars.vue";
import type { BounceRatePoint, DashboardStats, DeliveryRatePoint } from "../../api/types";
import { delta, rateOf, type WindowTotals } from "../analytics/chart";

const props = defineProps<{
  stats: DashboardStats;
  trends: DeliveryRatePoint[];
  bounces: BounceRatePoint[];
  current: WindowTotals;
  previous: WindowTotals | null;
  from: string;
}>();
const router = useRouter();

const sentSeries = computed(() => props.trends.map((d) => d.sent));
const failedSeries = computed(() => props.trends.map((d) => d.failed));
const bounceSeries = computed(() => props.bounces.map((d) => d.hard + d.soft + d.complaint));

const deliveryRate = computed(() => rateOf(props.current.sent, props.current));
const bounceRate = computed(() => rateOf(props.current.bounces, props.current));
const priorDelivery = computed(() => (props.previous ? rateOf(props.previous.sent, props.previous) : null));
const priorBounce = computed(() => (props.previous ? rateOf(props.previous.bounces, props.previous) : null));

const inFlight = computed(() => props.stats.queued_emails + props.stats.processing_emails);

function formatNumber(n: number): string {
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(1) + "M";
  if (n >= 10_000) return (n / 1_000).toFixed(1) + "K";
  return n.toLocaleString();
}

interface Change {
  text: string;
  tone: "good" | "bad" | "flat";
}

// Percent change for counts, percentage points for rates; null hides the line rather than inventing a baseline.
function change(cur: number | null, prev: number | null, kind: "count" | "points", higherIsBetter: boolean): Change | null {
  if (cur === null || prev === null || !props.previous) return null;
  const diff = kind === "count" ? delta(cur, prev) : cur - prev;
  if (diff === null) return null;
  if (Math.abs(diff) < 0.05) return { text: "no change", tone: "flat" };
  const arrow = diff > 0 ? "▲" : "▼";
  const value = kind === "count" ? `${Math.abs(diff).toFixed(0)}%` : `${Math.abs(diff).toFixed(1)} pt`;
  return { text: `${arrow} ${value}`, tone: diff > 0 === higherIsBetter ? "good" : "bad" };
}

const sentChange = computed(() => change(props.current.sent, props.previous?.sent ?? null, "count", true));
const deliveryChange = computed(() => change(deliveryRate.value, priorDelivery.value, "points", true));
const bounceChange = computed(() => change(bounceRate.value, priorBounce.value, "points", false));
const failedChange = computed(() => change(props.current.failed, props.previous?.failed ?? null, "count", false));

function deliveryTone(rate: number | null) {
  if (rate === null || rate >= 98) return "success";
  if (rate >= 90) return "warning";
  return "danger";
}

function emailsWith(q: string) {
  router.push({ path: "/emails", query: { q } });
}
</script>

<template>
  <div class="stats-grid">
    <button class="stat-card stat-clickable" @click="emailsWith(`status:sent after:${from}`)">
      <div class="stat-header">
        <div class="stat-label">Delivered</div>
        <span v-if="sentChange" class="stat-change" :class="`stat-change--${sentChange.tone}`">{{ sentChange.text }}</span>
      </div>
      <div class="stat-value">{{ formatNumber(current.sent) }}</div>
      <MiniBars class="stat-spark" :values="sentSeries" :height="28" />
      <div class="stat-sub">of {{ formatNumber(current.sent + current.failed) }} attempted</div>
    </button>

    <button class="stat-card stat-clickable" @click="router.push('/analytics')">
      <div class="stat-header">
        <div class="stat-label">Delivery rate</div>
        <span v-if="deliveryChange" class="stat-change" :class="`stat-change--${deliveryChange.tone}`">{{ deliveryChange.text }}</span>
      </div>
      <div class="stat-value" :class="`stat-value--${deliveryTone(deliveryRate)}`">
        {{ deliveryRate === null ? "–" : `${deliveryRate.toFixed(1)}%` }}
      </div>
      <div class="stat-sub">
        <template v-if="priorDelivery !== null">{{ priorDelivery.toFixed(1) }}% the period before</template>
        <template v-else>no earlier period to compare</template>
      </div>
    </button>

    <button class="stat-card stat-clickable" @click="router.push('/bounces')">
      <div class="stat-header">
        <div class="stat-label">Bounce rate</div>
        <span v-if="bounceChange" class="stat-change" :class="`stat-change--${bounceChange.tone}`">{{ bounceChange.text }}</span>
      </div>
      <div class="stat-value">{{ bounceRate === null ? "–" : `${bounceRate.toFixed(1)}%` }}</div>
      <MiniBars class="stat-spark" :values="bounceSeries.map(() => 0)" :alert="bounceSeries" :height="28" />
      <div class="stat-sub">{{ formatNumber(current.bounces) }} bounces and complaints</div>
    </button>

    <button
      class="stat-card stat-clickable"
      :class="{ 'stat-alert': current.failed > 0 && (deliveryRate ?? 100) < 90 }"
      @click="emailsWith(`status:failed after:${from}`)"
    >
      <div class="stat-header">
        <div class="stat-label">Failed</div>
        <span v-if="failedChange" class="stat-change" :class="`stat-change--${failedChange.tone}`">{{ failedChange.text }}</span>
      </div>
      <div class="stat-value">{{ formatNumber(current.failed) }}</div>
      <MiniBars class="stat-spark" :values="failedSeries.map(() => 0)" :alert="failedSeries" :height="28" />
      <div class="stat-sub">{{ formatNumber(stats.suppressed_emails) }} suppressed in all</div>
    </button>

    <button v-if="inFlight > 0" class="stat-card stat-clickable" @click="emailsWith('status:pending,queued,processing')">
      <div class="stat-header">
        <div class="stat-label">In flight</div>
        <div class="stat-icon stat-icon-info">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>
        </div>
      </div>
      <div class="stat-value">{{ formatNumber(inFlight) }}</div>
      <div class="stat-sub">{{ formatNumber(stats.queued_emails) }} queued · {{ formatNumber(stats.processing_emails) }} sending</div>
    </button>

    <button
      v-if="stats.features?.messages"
      class="stat-card stat-clickable"
      :class="{ 'stat-alert': stats.unread_messages > 0 }"
      @click="router.push('/messages')"
    >
      <div class="stat-header">
        <div class="stat-label">Messages</div>
        <div class="stat-icon stat-icon-primary">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
        </div>
      </div>
      <div class="stat-value">{{ formatNumber(stats.total_messages) }}</div>
      <div class="stat-sub">
        <span v-if="stats.unread_messages > 0" class="stat-sub-strong">{{ stats.unread_messages }} unread</span>
        <span v-else>all read</span>
        <span v-if="stats.spam_messages > 0"> · {{ formatNumber(stats.spam_messages) }} spam</span>
      </div>
    </button>

    <button
      v-if="stats.features?.inbound && stats.total_inbound > 0"
      class="stat-card stat-clickable"
      @click="router.push('/inbound-emails')"
    >
      <div class="stat-header">
        <div class="stat-label">Inbound</div>
        <div class="stat-icon stat-icon-info">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/></svg>
        </div>
      </div>
      <div class="stat-value">{{ formatNumber(stats.total_inbound) }}</div>
      <div class="stat-sub">{{ formatNumber(stats.forwarded_inbound) }} forwarded · {{ formatNumber(stats.failed_inbound) }} failed</div>
    </button>
  </div>
</template>

<style scoped>
.stat-clickable {
  display: block;
  width: 100%;
  text-align: left;
  font: inherit;
  cursor: pointer;
  transition: border-color 0.15s, transform 0.15s, box-shadow 0.15s;
}

.stat-clickable:hover {
  border-color: var(--border-input);
  transform: translateY(-1px);
  box-shadow: var(--shadow-md);
}

.stat-clickable:focus-visible {
  outline: 2px solid var(--border-focus);
  outline-offset: 2px;
}

.stat-alert {
  border-color: var(--warning-500);
}

.stat-spark {
  margin: 10px 0 6px;
  width: 100%;
}

.stat-change {
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.stat-change--good { color: var(--success-text); }
.stat-change--bad { color: var(--danger-text); }
.stat-change--flat { color: var(--text-tertiary); }

.stat-value--warning { color: var(--warning-600); }
.stat-value--danger { color: var(--danger-600); }

.stat-sub-strong {
  color: var(--warning-600);
  font-weight: 600;
}
</style>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { analyticsApi, emptyAnalyticsFilter, isFilterEmpty, type AnalyticsFilter } from "../../api/analytics";
import { smtpApi, smtpServerLabel } from "../../api/smtp";
import { useWorkspaceStore } from "../../stores/workspace";
import { useNotificationStore } from "../../stores/notification";
import { apiMessage } from "../../composables/apiError";
import type {
  BreakdownRow,
  DashboardAnalyticsResponse,
  SmtpServer,
  SmtpServerStats,
  ProviderBreakdownPoint,
  StatusBreakdown,
} from "../../api/types";
import { delta, isoDay, precedingWindow, windowTotals } from "./chart";
import AnalyticsHeader from "./AnalyticsHeader.vue";
import KpiTiles, { type Kpi } from "./KpiTiles.vue";
import DeliveryTrend from "./DeliveryTrend.vue";
import StatusMix from "./StatusMix.vue";
import ProviderTable from "./ProviderTable.vue";
import BounceTrend from "./BounceTrend.vue";
import LatencyPanel from "./LatencyPanel.vue";
import BreakdownTable, { type BreakdownColumn, type BreakdownTableRow } from "./BreakdownTable.vue";
import FilterChip, { type FilterOption } from "./FilterChip.vue";

const route = useRoute();
const router = useRouter();
const notify = useNotificationStore();
const ws = useWorkspaceStore();
const { currentWorkspaceId } = storeToRefs(ws);

const PRESET_DAYS: Record<string, number> = { "7d": 7, "30d": 30, "90d": 90 };

const preset = ref("30d");
const from = ref("");
const to = ref("");

const loading = ref(true);
const refreshing = ref(false);
const dash = ref<DashboardAnalyticsResponse | null>(null);
const statusRows = ref<StatusBreakdown[]>([]);
const providers = ref<ProviderBreakdownPoint[]>([]);
const previous = ref<{ sent: number; failed: number; bounces: number; latency: number } | null>(null);
const byTemplate = ref<BreakdownRow[]>([]);
const byDomain = ref<BreakdownRow[]>([]);
const smtpServers = ref<SmtpServer[]>([]);
const smtpStats = ref<SmtpServerStats[]>([]);

const FILTER_KEYS = ["server", "template", "sender", "source"] as const;
const SOURCE_OPTIONS: FilterOption[] = [
  { value: "api", label: "API" },
  { value: "campaign", label: "Campaigns" },
  { value: "other", label: "Other" },
];
const filter = ref<AnalyticsFilter>(emptyAnalyticsFilter());
const filtered = computed(() => !isFilterEmpty(filter.value));
const templateOptions = ref<FilterOption[]>([]);
const senderOptions = ref<FilterOption[]>([]);
const serverOptions = computed<FilterOption[]>(() =>
  smtpServers.value.map((s) => ({ value: String(s.id), label: smtpServerLabel(s) })),
);

const updatedAt = ref<Date | null>(null);
const nowTs = ref(Date.now());
let clockTimer = 0;

function applyPreset(key: string) {
  preset.value = key;
  if (key === "custom") return;
  const days = PRESET_DAYS[key] ?? 30;
  const end = new Date();
  const start = new Date();
  start.setDate(start.getDate() - (days - 1));
  from.value = isoDay(start);
  to.value = isoDay(end);
}

applyPreset("30d");

const priorRange = computed(() => precedingWindow(from.value, to.value));

const totals = computed(() => {
  const trends = dash.value?.delivery_rate_trends ?? [];
  let sent = 0;
  let failed = 0;
  for (const p of trends) {
    sent += p.sent;
    failed += p.failed;
  }
  const bounces = (dash.value?.bounce_rate_trends ?? []).reduce(
    (sum, p) => sum + p.hard + p.soft + p.complaint,
    0
  );
  const attempts = sent + failed;
  return {
    sent,
    failed,
    attempts,
    bounces,
    deliveryRate: attempts > 0 ? (sent / attempts) * 100 : 0,
    // Bounces over everything attempted, as the dashboard and health alerts define it, so this page agrees with the dashboard.
    bounceRate: attempts > 0 ? (bounces / attempts) * 100 : 0,
    latency: dash.value?.latency_percentiles?.p90 ?? 0,
  };
});

const comparable = computed(() => previous.value !== null);

const kpis = computed<Kpi[]>(() => {
  const t = totals.value;
  const p = previous.value;
  const priorAttempts = p ? p.sent + p.failed : 0;
  const priorDelivery = priorAttempts > 0 ? (p!.sent / priorAttempts) * 100 : null;
  const priorBounce = priorAttempts > 0 ? (p!.bounces / priorAttempts) * 100 : null;

  return [
    {
      key: "delivered",
      label: "Delivered",
      value: t.sent,
      kind: "count",
      hint: `of ${t.attempts.toLocaleString()} attempted`,
      change: p ? delta(t.sent, p.sent) : null,
      higherIsBetter: true,
    },
    {
      key: "delivery-rate",
      label: "Delivery rate",
      value: t.deliveryRate,
      kind: "percent",
      hint: t.attempts > 0 ? `${t.failed.toLocaleString()} failed` : "no sends yet",
      change: priorDelivery === null ? null : t.deliveryRate - priorDelivery,
      higherIsBetter: true,
    },
    {
      key: "bounce-rate",
      label: "Bounce rate",
      value: t.bounceRate,
      kind: "percent",
      hint: `${t.bounces.toLocaleString()} bounced of ${t.attempts.toLocaleString()} attempted`,
      change: priorBounce === null ? null : t.bounceRate - priorBounce,
      higherIsBetter: false,
    },
    {
      key: "latency",
      label: "Time to deliver (p90)",
      value: t.latency,
      kind: "latency",
      hint: "9 in 10 arrive faster",
      change: p && p.latency > 0 ? delta(t.latency, p.latency) : null,
      higherIsBetter: false,
    },
  ];
});

const updatedLabel = computed(() => {
  if (!updatedAt.value) return "";
  const secs = Math.max(0, Math.floor((nowTs.value - updatedAt.value.getTime()) / 1000));
  if (secs < 10) return "just now";
  if (secs < 60) return `${secs}s ago`;
  const mins = Math.floor(secs / 60);
  if (mins < 60) return `${mins}m ago`;
  return `${Math.floor(mins / 60)}h ago`;
});

const hasData = computed(
  () => (dash.value?.delivery_rate_trends?.length ?? 0) > 0 || statusRows.value.length > 0
);

async function load(showSpinner: boolean, withOptions = true) {
  if (showSpinner) loading.value = true;
  else refreshing.value = true;
  if (withOptions) void loadOptions();
  try {
    const prior = priorRange.value;
    const f = filter.value;
    const [dashRes, statusRes, provRes] = await Promise.all([
      analyticsApi.dashboardAnalytics(from.value, to.value, f),
      analyticsApi.user(from.value, to.value, undefined, f),
      analyticsApi.providerBreakdown(from.value, to.value, f),
    ]);

    dash.value = dashRes.data.data;
    statusRows.value = statusRes.data.data.status_breakdown || [];
    providers.value = provRes.data.data.providers || [];
    updatedAt.value = new Date();

    void loadBreakdowns();

    // Loaded separately so a slow or failing prior-window query never blocks the main numbers.
    try {
      const priorRes = await analyticsApi.dashboardAnalytics(prior.from, prior.to, f);
      previous.value = windowTotals(priorRes.data.data);
    } catch {
      previous.value = null;
    }
  } catch (e: any) {
    notify.error(apiMessage(e, "Failed to load analytics"));
  } finally {
    loading.value = false;
    refreshing.value = false;
  }
}

async function loadBreakdowns() {
  const [tpl, dom, st] = await Promise.allSettled([
    analyticsApi.breakdown("template", from.value, to.value, filter.value),
    analyticsApi.breakdown("domain", from.value, to.value, filter.value),
    smtpApi.statsRange(from.value, to.value),
  ]);
  byTemplate.value = tpl.status === "fulfilled" ? tpl.value.data.data.rows ?? [] : [];
  byDomain.value = dom.status === "fulfilled" ? dom.value.data.data.rows ?? [] : [];
  smtpStats.value = st.status === "fulfilled" ? st.value.data.data ?? [] : [];
}

// Unfiltered on purpose: choosing a template must not hide the other templates from its own menu.
async function loadOptions() {
  const [tpl, snd, list] = await Promise.allSettled([
    analyticsApi.breakdown("template", from.value, to.value),
    analyticsApi.breakdown("sender", from.value, to.value),
    smtpApi.list(0, 100),
  ]);
  templateOptions.value =
    tpl.status === "fulfilled" ? (tpl.value.data.data.rows ?? []).filter((r) => r.key).map((r) => ({ value: r.key, label: r.key })) : [];
  senderOptions.value =
    snd.status === "fulfilled" ? (snd.value.data.data.rows ?? []).filter((r) => r.key).map((r) => ({ value: r.key, label: r.key })) : [];
  smtpServers.value = list.status === "fulfilled" ? list.value.data.data ?? [] : [];
}

function setFilter(key: (typeof FILTER_KEYS)[number], values: string[]) {
  filter.value = { ...filter.value, [key]: values };
  syncUrl();
  void load(false, false);
}

function clearFilter() {
  filter.value = emptyAnalyticsFilter();
  syncUrl();
  void load(false, false);
}

const rateTone = (v: number | null) => (v === null ? "" : v < 90 ? "bad" : v < 95 ? "warn" : "good");
const bounceTone = (v: number | null) => (v === null ? "" : v >= 5 ? "bad" : v >= 2 ? "warn" : "");

const DELIVERY_COLUMNS: BreakdownColumn[] = [
  { key: "total", label: "Emails", kind: "count" },
  { key: "delivery", label: "Delivery", kind: "percent", tone: rateTone },
  { key: "bounce", label: "Bounce", kind: "percent", tone: bounceTone },
];

const SERVER_COLUMNS: BreakdownColumn[] = [
  { key: "sent", label: "Sent", kind: "count" },
  { key: "rejected", label: "Rejected", kind: "count" },
  { key: "faults", label: "Faults", kind: "count", tone: (v) => (v ? "warn" : "") },
  { key: "success", label: "Success", kind: "percent", tone: rateTone },
];

function breakdownRows(rows: BreakdownRow[], label: (k: string) => string, query: (k: string) => string | null): BreakdownTableRow[] {
  return rows.map((r) => {
    const attempted = r.sent + r.failed > 0;
    const q = query(r.key);
    return {
      id: r.key,
      label: label(r.key),
      to: q ? `/emails?q=${encodeURIComponent(`${q} after:${from.value}`)}` : undefined,
      values: {
        total: r.total,
        delivery: attempted ? r.delivery_rate : null,
        bounce: attempted ? r.bounce_rate : null,
      },
    };
  });
}

const templateRows = computed(() =>
  breakdownRows(
    byTemplate.value,
    (k) => k || "No template",
    (k) => (k ? `template:${/\s/.test(k) ? `"${k}"` : k}` : null),
  ),
);

const domainRows = computed(() =>
  breakdownRows(
    byDomain.value,
    (k) => k || "Unknown",
    (k) => (k ? `to:@${k}` : null),
  ),
);

const serverHint = computed(() => {
  const f = filter.value;
  if (f.template.length || f.sender.length || f.source.length) {
    return "From each server's own counters, so the template, sender and source filters do not apply here";
  }
  return "From each server's own counters; faults are attempts that failover moved past";
});

const serverRows = computed<BreakdownTableRow[]>(() => {
  const names = new Map(smtpServers.value.map((s) => [s.id, smtpServerLabel(s)]));
  const only = new Set(filter.value.server);
  return smtpStats.value
    .filter((t) => names.has(t.smtp_server_id) && (!only.size || only.has(String(t.smtp_server_id))))
    .sort((a, b) => b.sent + b.rejected + b.faults - (a.sent + a.rejected + a.faults))
    .map((t) => ({
      id: String(t.smtp_server_id),
      label: names.get(t.smtp_server_id)!,
      to: `/smtp-servers/${t.smtp_server_id}`,
      values: {
        sent: t.sent,
        rejected: t.rejected,
        faults: t.faults,
        success: t.sent + t.rejected + t.faults > 0 ? t.success_rate * 100 : null,
      },
    }));
});

function exportCsv() {
  const lines: string[] = [];
  const esc = (v: string | number) => {
    const s = String(v);
    return /[",\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
  };

  lines.push(`# Posta analytics ${from.value} to ${to.value}`);
  if (filtered.value) {
    const parts = FILTER_KEYS.filter((k) => filter.value[k].length).map((k) => `${k}=${filter.value[k].join("|")}`);
    lines.push(`# Filter: ${parts.join("; ")}`);
  }
  lines.push("");
  lines.push("section,key,delivered,failed,other,rate");
  for (const p of dash.value?.delivery_rate_trends ?? []) {
    lines.push(["delivery", p.date, p.sent, p.failed, "", p.delivery_rate.toFixed(2)].map(esc).join(","));
  }
  for (const p of dash.value?.bounce_rate_trends ?? []) {
    lines.push(["bounces", p.date, "", "", p.hard + p.soft + p.complaint, ""].map(esc).join(","));
  }
  for (const r of statusRows.value) {
    lines.push(["status", r.status, r.count, "", "", ""].map(esc).join(","));
  }
  for (const r of providers.value) {
    lines.push(["provider", r.provider, r.sent, r.failed, r.suppressed, r.delivery_rate.toFixed(2)].map(esc).join(","));
  }
  for (const r of byTemplate.value) {
    lines.push(["template", r.key, r.sent, r.failed, r.suppressed, r.delivery_rate.toFixed(2)].map(esc).join(","));
  }
  for (const r of byDomain.value) {
    lines.push(["domain", r.key, r.sent, r.failed, r.suppressed, r.delivery_rate.toFixed(2)].map(esc).join(","));
  }

  const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `posta-analytics-${from.value}-to-${to.value}.csv`;
  a.click();
  URL.revokeObjectURL(url);
}

// Mirror the range into the URL so a reload or a shared link opens the same
// report. Replace rather than push, so the back button still leaves the page.
function syncUrl() {
  const query: Record<string, string> = { range: preset.value };
  if (preset.value === "custom") {
    query.from = from.value;
    query.to = to.value;
  }
  for (const k of FILTER_KEYS) {
    if (filter.value[k].length) query[k] = filter.value[k].join(",");
  }
  const keys = ["range", "from", "to", ...FILTER_KEYS];
  if (keys.some((k) => query[k] !== route.query[k])) {
    router.replace({ query });
  }
}

function seedFromUrl() {
  const r = typeof route.query.range === "string" ? route.query.range : "";
  const qf = typeof route.query.from === "string" ? route.query.from : "";
  const qt = typeof route.query.to === "string" ? route.query.to : "";
  if (r === "custom" && qf && qt) {
    preset.value = "custom";
    from.value = qf;
    to.value = qt;
  } else if (r && PRESET_DAYS[r]) {
    applyPreset(r);
  }
  const f = emptyAnalyticsFilter();
  for (const k of FILTER_KEYS) {
    const v = route.query[k];
    if (typeof v === "string") f[k] = [...new Set(v.split(",").map((x) => x.trim()).filter(Boolean))];
  }
  f.source = f.source.filter((v) => SOURCE_OPTIONS.some((o) => o.value === v));
  filter.value = f;
}

function onPreset(key: string) {
  applyPreset(key);
  if (key !== "custom") {
    syncUrl();
    void load(true);
  }
}

function onCustomDate(which: "from" | "to", value: string) {
  if (!value) return;
  if (which === "from") from.value = value;
  else to.value = value;
  if (from.value > to.value) {
    notify.error("The start of the range has to come before its end");
    return;
  }
  syncUrl();
  void load(true);
}

onMounted(() => {
  seedFromUrl();
  syncUrl();
  void load(true);
  clockTimer = window.setInterval(() => {
    nowTs.value = Date.now();
  }, 10_000);
});

onBeforeUnmount(() => window.clearInterval(clockTimer));

watch(currentWorkspaceId, () => load(true));
</script>

<template>
  <div>
    <AnalyticsHeader
      :preset="preset"
      :from="from"
      :to="to"
      :loading="loading"
      :refreshing="refreshing"
      :updated-label="updatedLabel"
      :can-export="hasData"
      @update:preset="onPreset"
      @update:from="onCustomDate('from', $event)"
      @update:to="onCustomDate('to', $event)"
      @refresh="load(false)"
      @export="exportCsv"
    />

    <div class="filters" role="group" aria-label="Filter analytics">
      <span class="filters__title">Filter</span>
      <FilterChip
        label="Server"
        plural="servers"
        :options="serverOptions"
        :model-value="filter.server"
        @update:model-value="setFilter('server', $event)"
      />
      <FilterChip
        label="Template"
        plural="templates"
        :options="templateOptions"
        :model-value="filter.template"
        @update:model-value="setFilter('template', $event)"
      />
      <FilterChip
        label="Sender"
        plural="senders"
        :options="senderOptions"
        :model-value="filter.sender"
        @update:model-value="setFilter('sender', $event)"
      />
      <FilterChip
        label="Source"
        plural="sources"
        :options="SOURCE_OPTIONS"
        :model-value="filter.source"
        @update:model-value="setFilter('source', $event)"
      />
      <button v-if="filtered" type="button" class="filters__clear" @click="clearFilter">Clear filters</button>
    </div>

    <div v-if="loading" class="loading-page"><div class="spinner"></div></div>

    <template v-else>
      <KpiTiles :kpis="kpis" :comparable="comparable" />

      <div class="stack">
        <DeliveryTrend :points="dash?.delivery_rate_trends ?? []" />
        <div class="pair">
          <BreakdownTable
            title="By SMTP server"
            :hint="serverHint"
            :columns="SERVER_COLUMNS"
            :rows="serverRows"
            empty-text="This workspace has no SMTP server of its own."
          />
          <BreakdownTable
            title="By template"
            hint="One template bouncing more than the rest usually means a stale list behind it"
            :columns="DELIVERY_COLUMNS"
            :rows="templateRows"
          />
        </div>
        <div class="pair">
          <BreakdownTable
            title="By recipient domain"
            hint="First recipient's domain; a low rate points at one receiving server"
            :columns="DELIVERY_COLUMNS"
            :rows="domainRows"
          />
          <BounceTrend :points="dash?.bounce_rate_trends ?? []" />
        </div>
        <ProviderTable :rows="providers" />
        <div class="pair">
          <StatusMix :rows="statusRows" />
          <LatencyPanel
            v-if="dash?.latency_percentiles"
            :latency="dash.latency_percentiles"
          />
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin: -8px 0 20px;
}

.filters__title {
  font-size: 12px;
  color: var(--text-tertiary);
}

.filters__clear {
  border: 0;
  background: none;
  padding: 4px 6px;
  color: var(--info-text);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
}

.stack {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.pair {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(420px, 1fr));
  gap: 24px;
  align-items: start;
}

.pair > * {
  min-width: 0;
}

@media (max-width: 520px) {
  .pair {
    grid-template-columns: 1fr;
  }
}
</style>

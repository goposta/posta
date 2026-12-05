<script setup lang="ts">
import { computed } from "vue";
import { useRouter } from "vue-router";
import { smtpServerLabel } from "../../api/smtp";
import type { SmtpServer, SmtpServerStats } from "../../api/types";

const props = defineProps<{ servers: SmtpServer[]; stats: Map<number, SmtpServerStats>; now: number }>();
const router = useRouter();

function paused(s: SmtpServer) {
  return s.status === "enabled" && !!s.circuit_open_until && new Date(s.circuit_open_until).getTime() > props.now;
}

const rows = computed(() =>
  [...props.servers]
    .sort((a, b) => Number(a.status === "disabled") - Number(b.status === "disabled") || a.priority - b.priority || b.weight - a.weight)
    .map((s) => {
      const t = props.stats.get(s.id);
      const attempts = t ? t.sent + t.rejected + t.faults : 0;
      let status = { label: "Healthy", tone: "success" };
      if (s.status === "disabled") status = { label: "Disabled", tone: "neutral" };
      else if (s.status === "invalid") status = { label: "Invalid", tone: "danger" };
      else if (paused(s)) status = { label: "Paused", tone: "warning" };
      return {
        id: s.id,
        label: smtpServerLabel(s),
        meta: `Priority ${s.priority} · weight ${s.weight} · ${s.allowed_emails?.length ? s.allowed_emails.join(", ") : "any sender"}`,
        sent: t?.sent ?? 0,
        rate: attempts ? `${((t!.success_rate) * 100).toFixed(1)}%` : "–",
        status,
      };
    }),
);
</script>

<template>
  <div class="card">
    <div class="card-header">
      <h2>SMTP servers</h2>
      <button class="btn btn-secondary btn-sm" @click="router.push('/smtp-servers')">Manage</button>
    </div>
    <div v-if="!rows.length" class="empty-state sh-empty">
      <h3>No SMTP server of your own</h3>
      <p>Mail goes through the operator's shared servers, if there are any.</p>
    </div>
    <ul v-else class="sh-list">
      <li v-for="r in rows" :key="r.id" class="sh-item">
        <span class="sh-dot" :class="`sh-dot--${r.status.tone}`" aria-hidden="true"></span>
        <span class="sh-main">
          <router-link :to="`/smtp-servers/${r.id}`" class="sh-name">{{ r.label }}</router-link>
          <span class="sh-meta">{{ r.meta }}</span>
        </span>
        <span class="sh-num">{{ r.sent.toLocaleString() }} sent<br />{{ r.rate }}</span>
        <span class="badge" :class="`badge-${r.status.tone}`">{{ r.status.label }}</span>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.sh-empty {
  padding: 28px 24px;
}

.sh-list {
  list-style: none;
  margin: 0;
  padding: 4px 24px 12px;
}

.sh-item {
  display: grid;
  grid-template-columns: 10px minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-top: 1px solid var(--border-primary);
}

.sh-item:first-child {
  border-top: 0;
}

.sh-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
}

.sh-dot--success { background: var(--success-500); }
.sh-dot--warning { background: var(--warning-500); }
.sh-dot--danger { background: var(--danger-500); }
.sh-dot--neutral { background: var(--text-muted); }

.sh-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.sh-name {
  font-size: 13px;
  font-weight: 500;
  color: var(--text-primary);
}

.sh-meta {
  font-size: 12px;
  color: var(--text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sh-num {
  font-size: 12px;
  color: var(--text-secondary);
  text-align: right;
  white-space: nowrap;
}
</style>

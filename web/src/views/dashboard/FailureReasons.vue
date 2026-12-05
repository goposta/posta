<script setup lang="ts">
import { useRouter } from "vue-router";
import type { FailureKind, FailureReason } from "../../api/types";

const props = defineProps<{ reasons: FailureReason[]; from: string; failed: number }>();
const router = useRouter();

const KINDS: Record<FailureKind, { label: string; hint: string; tone: string }> = {
  rejected: { label: "Rejected", hint: "The receiving server refused the address or message", tone: "danger" },
  temporary: { label: "Temporary", hint: "Usually clears on retry", tone: "info" },
  server: { label: "Server fault", hint: "Your SMTP server could not be reached or refused the login", tone: "warning" },
  setup: { label: "Setup", hint: "Fix the sender or SMTP configuration", tone: "setup" },
  other: { label: "Other", hint: "", tone: "muted" },
};

function openFailed() {
  router.push({ path: "/emails", query: { q: `status:failed after:${props.from}` } });
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <h2>Why emails failed</h2>
      <button v-if="failed > 0" class="btn btn-secondary btn-sm" @click="openFailed">All failed</button>
    </div>
    <div v-if="!reasons.length" class="empty-state fr-empty">
      <h3>No failures</h3>
      <p>Nothing failed in this period.</p>
    </div>
    <ul v-else class="fr-list">
      <li v-for="r in reasons" :key="r.reason" class="fr-item">
        <span class="fr-reason" :title="r.reason">{{ r.reason }}</span>
        <span class="fr-count">{{ r.count.toLocaleString() }}</span>
        <span class="fr-hint">{{ KINDS[r.kind].hint }}</span>
        <span class="fr-kind" :class="`fr-kind--${KINDS[r.kind].tone}`">{{ KINDS[r.kind].label }}</span>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.fr-empty {
  padding: 28px 24px;
}

.fr-list {
  list-style: none;
  margin: 0;
  padding: 4px 24px 12px;
}

.fr-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 2px 12px;
  padding: 10px 0;
  border-top: 1px solid var(--border-primary);
}

.fr-item:first-child {
  border-top: 0;
}

.fr-reason {
  font-size: 13px;
  font-weight: 500;
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}

.fr-count {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  text-align: right;
}

.fr-hint {
  font-size: 12px;
  color: var(--text-tertiary);
}

.fr-kind {
  font-size: 12px;
  font-weight: 600;
  text-align: right;
}

.fr-kind--danger { color: var(--danger-text); }
.fr-kind--warning { color: var(--warning-text); }
.fr-kind--info { color: var(--info-text); }
.fr-kind--setup { color: var(--primary-600); }
.fr-kind--muted { color: var(--text-tertiary); }
</style>

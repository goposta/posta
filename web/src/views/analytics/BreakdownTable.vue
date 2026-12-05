<script setup lang="ts">
import { computed, ref } from "vue";
import { formatNumber } from "./chart";

export interface BreakdownColumn {
  key: string;
  label: string;
  kind: "count" | "percent";
  tone?: (value: number | null) => "" | "good" | "warn" | "bad";
}

export interface BreakdownTableRow {
  id: string;
  label: string;
  to?: string;
  values: Record<string, number | null>;
}

const props = withDefaults(
  defineProps<{
    title: string;
    hint?: string;
    columns: BreakdownColumn[];
    rows: BreakdownTableRow[];
    emptyText?: string;
    limit?: number;
  }>(),
  { hint: "", emptyText: "Nothing in this period.", limit: 8 },
);

const expanded = ref(false);
const shown = computed(() => (expanded.value ? props.rows : props.rows.slice(0, props.limit)));

function format(col: BreakdownColumn, v: number | null | undefined) {
  if (v === null || v === undefined) return "–";
  return col.kind === "percent" ? `${v.toFixed(1)}%` : formatNumber(v);
}
</script>

<template>
  <div class="card bd">
    <div class="card-header bd__header">
      <h2>{{ title }}</h2>
    </div>
    <p v-if="hint" class="bd__hint">{{ hint }}</p>
    <div v-if="!rows.length" class="empty-state bd__empty">
      <p>{{ emptyText }}</p>
    </div>
    <div v-else class="table-wrapper">
      <table class="bd__table">
        <thead>
          <tr>
            <th>{{ title.replace(/^By /, "") }}</th>
            <th v-for="c in columns" :key="c.key" class="bd__num">{{ c.label }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in shown" :key="r.id">
            <td class="bd__label">
              <router-link v-if="r.to" :to="r.to">{{ r.label }}</router-link>
              <span v-else>{{ r.label }}</span>
            </td>
            <td
              v-for="c in columns"
              :key="c.key"
              class="bd__num"
              :class="c.tone ? `bd__tone--${c.tone(r.values[c.key] ?? null)}` : ''"
            >
              {{ format(c, r.values[c.key]) }}
            </td>
          </tr>
        </tbody>
      </table>
      <button v-if="rows.length > limit" class="btn btn-ghost btn-sm bd__more" @click="expanded = !expanded">
        {{ expanded ? "Show fewer" : `Show all ${rows.length}` }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.bd__header {
  border-bottom: 0;
  padding-bottom: 4px;
}

.bd__hint {
  margin: 0;
  padding: 0 24px 10px;
  font-size: 12px;
  color: var(--text-tertiary);
}

.bd__empty {
  padding: 20px 24px 28px;
}

.bd__table {
  width: 100%;
}

.bd__label {
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bd__num {
  text-align: right;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.bd__tone--good { color: var(--success-text); font-weight: 600; }
.bd__tone--warn { color: var(--warning-text); font-weight: 600; }
.bd__tone--bad { color: var(--danger-text); font-weight: 600; }

.bd__more {
  margin: 6px 16px 12px;
}
</style>

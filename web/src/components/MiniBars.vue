<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    values: number[]
    alert?: number[]
    height?: number
    label?: string
  }>(),
  { alert: () => [], height: 28, label: '' },
)

const bars = computed(() => {
  const totals = props.values.map((v, i) => v + (props.alert[i] ?? 0))
  const max = Math.max(1, ...totals)
  return props.values.map((v, i) => {
    const a = props.alert[i] ?? 0
    return {
      ok: `${(v / max) * 100}%`,
      alert: `${(a / max) * 100}%`,
      empty: v + a === 0,
    }
  })
})
</script>

<template>
  <div
    class="mini-bars"
    :style="{ height: `${height}px` }"
    :role="label ? 'img' : undefined"
    :aria-label="label || undefined"
    :aria-hidden="label ? undefined : 'true'"
  >
    <div v-for="(b, i) in bars" :key="i" class="mini-bars__col" :class="{ 'mini-bars__col--empty': b.empty }">
      <div class="mini-bars__alert" :style="{ height: b.alert }"></div>
      <div class="mini-bars__ok" :style="{ height: b.ok }"></div>
    </div>
  </div>
</template>

<style scoped>
.mini-bars {
  display: flex;
  align-items: stretch;
  gap: 2px;
}

.mini-bars__col {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  min-width: 2px;
}

.mini-bars__col--empty {
  border-bottom: 1px solid var(--border-primary);
}

.mini-bars__ok {
  background: var(--primary-300);
  border-radius: 1px;
}

.mini-bars__alert {
  background: var(--warning-500);
  border-radius: 1px 1px 0 0;
}
</style>

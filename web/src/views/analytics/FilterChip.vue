<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";

export interface FilterOption {
  value: string;
  label: string;
}

const props = defineProps<{
  label: string;
  options: FilterOption[];
  plural: string;
}>();
const model = defineModel<string[]>({ required: true });

const open = ref(false);
const search = ref("");
const root = ref<HTMLElement | null>(null);
const searchInput = ref<HTMLInputElement | null>(null);

const SEARCH_FROM = 8;

// A value from the URL may be missing from this window's options; it still has to show and be removable.
const allOptions = computed<FilterOption[]>(() => {
  const known = new Set(props.options.map((o) => o.value));
  const extra = model.value.filter((v) => !known.has(v)).map((v) => ({ value: v, label: v }));
  return [...extra, ...props.options];
});

const visible = computed(() => {
  const q = search.value.trim().toLowerCase();
  if (!q) return allOptions.value;
  return allOptions.value.filter((o) => o.label.toLowerCase().includes(q) || o.value.toLowerCase().includes(q));
});

const summary = computed(() => {
  const n = model.value.length;
  if (n === 0) return "any";
  if (n <= 2) return model.value.map((v) => allOptions.value.find((o) => o.value === v)?.label ?? v).join(" · ");
  return `${n} ${props.plural}`;
});

function toggle(value: string) {
  const cur = model.value;
  model.value = cur.includes(value) ? cur.filter((v) => v !== value) : [...cur, value];
}

async function toggleOpen() {
  open.value = !open.value;
  search.value = "";
  if (open.value) {
    await nextTick();
    searchInput.value?.focus();
  }
}

function onDocClick(e: MouseEvent) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) open.value = false;
}
function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") open.value = false;
}
onMounted(() => document.addEventListener("click", onDocClick));
onBeforeUnmount(() => document.removeEventListener("click", onDocClick));
</script>

<template>
  <div ref="root" class="fchip" @keydown="onKey">
    <button
      type="button"
      class="fchip__button"
      :class="{ 'fchip__button--set': model.length > 0 }"
      :aria-expanded="open"
      aria-haspopup="true"
      @click="toggleOpen"
    >
      <span class="fchip__label">{{ label }}:</span>
      <span class="fchip__summary">{{ summary }}</span>
      <span class="mdi mdi-chevron-down" aria-hidden="true"></span>
    </button>
    <div v-if="open" class="fchip__menu" role="group" :aria-label="label">
      <input
        v-if="allOptions.length >= SEARCH_FROM"
        ref="searchInput"
        v-model="search"
        type="search"
        class="fchip__search"
        :placeholder="`Find a ${label.toLowerCase()}`"
        :aria-label="`Find a ${label.toLowerCase()}`"
      />
      <div class="fchip__options">
        <label v-for="o in visible" :key="o.value" class="fchip__option">
          <input type="checkbox" :checked="model.includes(o.value)" @change="toggle(o.value)" />
          <span>{{ o.label }}</span>
        </label>
        <p v-if="!visible.length" class="fchip__empty">
          {{ allOptions.length ? "No match" : "None in this period" }}
        </p>
      </div>
      <button v-if="model.length" type="button" class="fchip__clear" @click="model = []">Any {{ label.toLowerCase() }}</button>
    </div>
  </div>
</template>

<style scoped>
.fchip {
  position: relative;
}
.fchip__button {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 280px;
  padding: 5px 8px 5px 12px;
  border: 1px solid var(--border-primary);
  border-radius: 999px;
  background: var(--bg-primary);
  color: var(--text-secondary);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
}
.fchip__button:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.fchip__button--set {
  border-color: var(--primary-500);
  background: var(--primary-50);
  color: var(--info-text);
}
.fchip__label {
  font-weight: 500;
}
.fchip__summary {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fchip__menu {
  position: absolute;
  z-index: 20;
  top: calc(100% + 4px);
  left: 0;
  min-width: 220px;
  max-width: 340px;
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  background: var(--bg-secondary);
  border: 1px solid var(--border-input);
  border-radius: var(--radius);
  box-shadow: var(--shadow-lg);
}
.fchip__search {
  padding: 6px 8px;
  border: 1px solid var(--border-input);
  border-radius: var(--radius-sm);
  background: var(--bg-input);
  color: var(--text-primary);
  font: inherit;
  font-size: 13px;
}
.fchip__options {
  max-height: 260px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.fchip__option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--radius-sm);
  font-size: 13px;
  color: var(--text-secondary);
  cursor: pointer;
}
.fchip__option span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fchip__option:hover {
  background: var(--bg-hover);
}
.fchip__empty {
  margin: 0;
  padding: 6px 8px;
  font-size: 13px;
  color: var(--text-tertiary);
}
.fchip__clear {
  align-self: flex-start;
  padding: 4px 8px;
  border: 0;
  background: none;
  color: var(--info-text);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
}
</style>

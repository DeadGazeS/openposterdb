<script setup lang="ts">
import { computed, useId } from 'vue'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { ArrowDown, ArrowUp } from 'lucide-vue-next'
import type { ImageLayout, SideSlot } from '@/lib/layout'
import { fullFillOrder, layoutTotal } from '@/lib/layout'

const model = defineModel<ImageLayout>({ required: true })

const props = withDefaults(defineProps<{
  kind: string
  testPrefix?: string
}>(), {
  testPrefix: '',
})

const total = computed(() => layoutTotal(model.value))

function setSlot(side: 'top' | 'right' | 'bottom' | 'left', slot: SideSlot) {
  model.value = { ...model.value, [side]: slot }
}

// Unique per instance: several editors are mounted at once (one per kind
// tab, plus per-key forms), and shared ids made labels focus another
// editor's input.
const uid = useId()

// Counts are int fields server-side: an emptied box ('') or a stray value
// used to be sent as-is and fail the whole save with a 400.
function toCount(value: number | string): number {
  const n = Math.round(Number(value))
  return Number.isFinite(n) ? Math.min(10, Math.max(0, n)) : 0
}

function setField(side: 'top' | 'right' | 'bottom' | 'left', field: 'per_row' | 'rows' | 'start', value: number | string) {
  const cur = { ...model.value[side] }
  ;(cur as Record<string, unknown>)[field] = field === 'start' ? value : toCount(value)
  setSlot(side, cur)
}

function slotValue(side: 'top' | 'right' | 'bottom' | 'left'): SideSlot {
  return model.value[side]
}

// start anchor options depend on the side axis.
const horizontalStartOptions = [
  { value: 'l', label: 'Left' },
  { value: 'c', label: 'Centre' },
  { value: 'r', label: 'Right' },
]
const verticalStartOptions = [
  { value: 't', label: 'Top' },
  { value: 'c', label: 'Centre' },
  { value: 'b', label: 'Bottom' },
]

function startLabel(side: string): string {
  return side === 'top' || side === 'bottom' ? 'Start (left/centre/right)' : 'Start (top/centre/bottom)'
}

function sideLabel(side: string): string {
  return side.charAt(0).toUpperCase() + side.slice(1)
}

// Fill order: which side gets badges first (and, spread evenly, the extra one).
const fillOrder = computed(() => fullFillOrder(model.value.order))

function moveSide(index: number, delta: number) {
  const order = [...fillOrder.value]
  const to = index + delta
  if (to < 0 || to >= order.length) return
  ;[order[index], order[to]] = [order[to]!, order[index]!]
  model.value = { ...model.value, order }
}

const distribute = computed(() => (model.value.distribute === 'even' ? 'even' : 'order'))

function setDistribute(value: string) {
  const next: ImageLayout = { ...model.value }
  if (value === 'even') next.distribute = 'even'
  else delete next.distribute
  model.value = next
}
</script>

<template>
  <div class="max-w-sm space-y-2" :data-testid="testPrefix ? `${testPrefix}-layout-editor` : undefined">
    <p class="text-xs text-muted-foreground">
      {{ total }} ratings shown. Set badges-per-row and row count for each side.
    </p>

    <div class="grid grid-cols-2 gap-2">
      <template v-for="side in ['top', 'bottom', 'left', 'right'] as const" :key="side">
        <div class="rounded-md border p-2 space-y-1.5">
          <p class="text-xs font-semibold">{{ sideLabel(side) }}</p>
          <div class="space-y-1.5">
            <div class="flex items-center justify-between gap-2">
              <Label :for="`${uid}-${side}-per-row`" class="text-xs text-muted-foreground">Badges per row</Label>
              <Input
                :id="`${uid}-${side}-per-row`"
                :model-value="slotValue(side).per_row"
                type="number"
                min="0"
                max="10"
                class="h-8 w-14 px-2 text-xs text-right"
                :data-testid="`${testPrefix}-${side}-per-row`"
                @update:model-value="(v) => setField(side, 'per_row', v)"
              />
            </div>
            <div class="flex items-center justify-between gap-2">
              <Label :for="`${uid}-${side}-rows`" class="text-xs text-muted-foreground">Rows</Label>
              <Input
                :id="`${uid}-${side}-rows`"
                :model-value="slotValue(side).rows"
                type="number"
                min="0"
                max="10"
                class="h-8 w-14 px-2 text-xs text-right"
                :data-testid="`${testPrefix}-${side}-rows`"
                @update:model-value="(v) => setField(side, 'rows', v)"
              />
            </div>
          </div>
          <div class="space-y-1">
            <Label :for="`${uid}-${side}-start`" class="text-xs">{{ startLabel(side) }}</Label>
            <Select
              :model-value="slotValue(side).start"
              @update:model-value="(v) => setField(side, 'start', String(v))"
            >
              <SelectTrigger :id="`${uid}-${side}-start`" size="sm" class="w-full" :data-testid="`${testPrefix}-${side}-start`">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem
                  v-for="opt in (side === 'top' || side === 'bottom' ? horizontalStartOptions : verticalStartOptions)"
                  :key="opt.value"
                  :value="opt.value"
                >
                  {{ opt.label }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
      </template>
    </div>

    <div class="space-y-1">
      <Label :for="`${uid}-distribute`" class="text-xs">When there are fewer ratings than places</Label>
      <Select :model-value="distribute" @update:model-value="(v) => setDistribute(String(v))">
        <SelectTrigger :id="`${uid}-distribute`" size="sm" class="w-full" :data-testid="`${testPrefix}-distribute`">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="order">Fill each side before the next</SelectItem>
          <SelectItem value="even">Spread evenly over the sides</SelectItem>
        </SelectContent>
      </Select>
    </div>

    <div class="space-y-1" :data-testid="`${testPrefix}-fill-order`">
      <p class="text-xs">Fill order</p>
      <p class="text-xs text-muted-foreground">The first side gets the first ratings; spread evenly, it also gets the extra one.</p>
      <ol class="space-y-1">
        <li
          v-for="(side, i) in fillOrder"
          :key="side"
          class="flex items-center justify-between rounded-md border px-2 py-1 text-xs"
          :data-testid="`${testPrefix}-fill-order-${side}`"
        >
          <span>{{ i + 1 }}. {{ sideLabel(side) }}</span>
          <span class="flex gap-1">
            <button
              type="button"
              class="text-muted-foreground hover:text-foreground disabled:opacity-30"
              :disabled="i === 0"
              :aria-label="`Move ${sideLabel(side)} up`"
              :data-testid="`${testPrefix}-fill-order-${side}-up`"
              @click="moveSide(i, -1)"
            >
              <ArrowUp class="size-3.5" />
            </button>
            <button
              type="button"
              class="text-muted-foreground hover:text-foreground disabled:opacity-30"
              :disabled="i === fillOrder.length - 1"
              :aria-label="`Move ${sideLabel(side)} down`"
              :data-testid="`${testPrefix}-fill-order-${side}-down`"
              @click="moveSide(i, 1)"
            >
              <ArrowDown class="size-3.5" />
            </button>
          </span>
        </li>
      </ol>
    </div>
  </div>
</template>

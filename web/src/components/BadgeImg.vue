<script setup lang="ts">
import { ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { badgePreview } from '@/lib/api'

// A rating badge sample fetched with POST (params in the body) and shown from a
// blob URL, so the long colours JSON never goes into an <img src> URL. Like
// loading="lazy", nothing is fetched until the badge scrolls near the viewport.
const props = defineProps<{ params: Record<string, string> }>()

const el = ref<HTMLImageElement | null>(null)
const src = ref('')
const visible = ref(typeof IntersectionObserver === 'undefined')
let seq = 0
let observer: IntersectionObserver | null = null

function revoke() {
  if (src.value) URL.revokeObjectURL(src.value)
  src.value = ''
}

async function load() {
  const mine = ++seq
  try {
    const res = await badgePreview(props.params)
    if (!res.ok) throw new Error(String(res.status))
    const blob = await res.blob()
    if (mine !== seq) return
    revoke()
    src.value = URL.createObjectURL(blob)
  } catch {
    if (mine === seq) revoke()
  }
}

watch(
  [() => JSON.stringify(props.params), visible],
  () => {
    if (visible.value) void load()
  },
  { immediate: true },
)

onMounted(() => {
  if (visible.value || !el.value) return
  observer = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting)) {
      visible.value = true
      observer?.disconnect()
      observer = null
    }
  }, { rootMargin: '200px' })
  observer.observe(el.value)
})

onBeforeUnmount(() => {
  seq++
  observer?.disconnect()
  revoke()
})
</script>

<template>
  <img ref="el" :src="src || undefined" alt="" :class="src ? 'h-10 w-auto' : 'h-10 w-16 invisible'" />
</template>

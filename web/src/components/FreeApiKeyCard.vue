<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { toQueryParams } from '@/lib/api'
import {
  FREE_API_KEY,
  LANGUAGES,
  ALL_RATING_SOURCES,
  DEFAULT_RATINGS_ORDER,
  parseRatingsOrder,
  parseRatingsExclude,
  BADGE_STYLE_LABELS,
  BADGE_DIRECTION_LABELS,
  LABEL_STYLE_LABELS,
  BADGE_SHAPE_LABELS,
  POSTER_FIT_LABELS,
  DEFAULT_ARTWORK_ORDER,
  parseArtworkOrder,
  normalizeArtworkOrder,
} from '@/lib/constants'
import { idTypeExample, idTypeLabel, idTypeChoices, autoIdCandidates, AUTO_ID_TYPE } from '@/lib/idPlaceholders'
import RatingsOrderList from '@/components/RatingsOrderList.vue'
import ArtworkSourcesList from '@/components/ArtworkSourcesList.vue'
import LayoutEditor from '@/components/LayoutEditor.vue'
import type { ImageLayout } from '@/lib/layout'
import { parseLayout, layoutToJSON } from '@/lib/layout'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { ChevronRight, Loader2 } from 'lucide-vue-next'

const isOpen = ref(false)

const auth = useAuthStore()

// Server's global default render settings, so the form reflects what the free
// key actually produces rather than hardcoded frontend defaults. Loaded lazily
// (and cached) by the store; `defaults` stays null until it resolves, in which
// case every control gracefully falls back to its built-in default.
const defaults = computed(() => auth.freeKeyDefaults)

onMounted(() => {
  if (auth.freeApiKeyEnabled) auth.loadFreeKeyDefaults()
})

// Auto (the default) works the id type out from the id, as the admin fetch
// dialog does; a plain number is tried as TVDB, Kitsu, MAL in turn.
const idType = ref<string>(AUTO_ID_TYPE)
const imageType = ref<'poster' | 'logo' | 'backdrop' | 'landscape' | 'episode'>('poster')
const idValue = ref('tt0013442')
const lang = ref('any')
const imageSize = ref<'default' | 'small' | 'medium' | 'large' | 'verylarge'>('default')
const badgeStyle = ref('default')
const labelStyle = ref('default')
const textSize = ref('')
const badgeSizePct = ref('')
const logoSizePct = ref('')
const badgeShape = ref('default')
// Background opacity override for the badge (0-100%). Empty = use the loaded
// server default for the current image type; any entered value (including 0)
// is sent as an explicit `badge_alpha` override. Like the size-percent fields,
// a number-typed v-model may coerce the value, so the ref is string | number.
const badgeAlpha = ref<string | number>('')
const ratingsLimit = ref('default')
const badgeDirection = ref('default')
// Artwork source order: the server default unless "Custom artwork order" is
// ticked; then the list below is sent as ?artwork_order=.
const customArtworkOrder = ref(false)
const artworkOrder = ref(DEFAULT_ARTWORK_ORDER)
const defaultArtworkOrder = computed(() => normalizeArtworkOrder(defaults.value?.artwork_order))
watch(customArtworkOrder, (on) => {
  if (on) artworkOrder.value = defaultArtworkOrder.value
})
const textless = ref('default')
const posterFit = ref('default')
// Backdrop/landscape-only edge insets (percent of dimension). Empty = use the server
// default; any entered value (including 0) is sent as an explicit override.
// A number input's v-model yields a number (Vue coerces `type=number`), so the
// ref holds string | number and `insetParam` normalises both.
const edgeInsetX = ref<string | number>('')
const edgeInsetY = ref<string | number>('')
const ratingsOrderList = ref<string[]>(parseRatingsOrder(DEFAULT_RATINGS_ORDER))
// Baseline the user's order is compared against to decide whether to send a
// `ratings_order` override — the server's order once loaded, else the frontend default.
const baselineOrder = ref<string[]>(parseRatingsOrder(DEFAULT_RATINGS_ORDER))
const blur = ref('default')
const ratingsOrderChanged = computed(
  () => ratingsOrderList.value.join(',') !== baselineOrder.value.join(','),
)
const fetchError = ref('')
const fetchLoading = ref(false)
const resultUrl = ref('')
const resultImageType = ref<'poster' | 'logo' | 'backdrop' | 'landscape' | 'episode'>('poster')

const sizeOptions = computed(() => {
  if (imageType.value === 'backdrop' || imageType.value === 'landscape' || imageType.value === 'episode') {
    return [
      { value: 'default', label: 'Size: default' },
      { value: 'small', label: 'Small' },
      { value: 'medium', label: 'Medium' },
      { value: 'large', label: 'Large' },
    ]
  }
  return [
    { value: 'default', label: 'Size: default' },
    { value: 'medium', label: 'Medium' },
    { value: 'large', label: 'Large' },
    { value: 'verylarge', label: 'Very Large' },
  ]
})

// Rating sources to exclude from badges. Seeded from the server's exclusion list
// and editable via the checkboxes below; excluded sources are dimmed in the
// priority list. Sent as a `ratings_exclude` override only when changed.
const ratingsExcludeList = ref<string[]>([])
const excludeBaseline = ref<string[]>([])
const ratingsExcludeChanged = computed(
  () => ratingsExcludeList.value.join(',') !== excludeBaseline.value.join(','),
)

function isExcluded(key: string): boolean {
  return ratingsExcludeList.value.includes(key)
}
function toggleExclude(key: string, checked: boolean) {
  const set = new Set(ratingsExcludeList.value)
  if (checked) set.add(key)
  else set.delete(key)
  // Keep canonical source order so the emitted value is stable regardless of click order.
  ratingsExcludeList.value = ALL_RATING_SOURCES.map(s => s.key).filter(k => set.has(k))
}

// When the server defaults arrive, adopt the server's rating order and exclusion
// list as the new baselines. Only overwrite a list if the user hasn't edited it
// yet, so a slow fetch never clobbers an in-progress edit.
watch(defaults, (d) => {
  if (!d) return
  const serverOrder = parseRatingsOrder(d.ratings_order)
  if (!ratingsOrderChanged.value) ratingsOrderList.value = [...serverOrder]
  baselineOrder.value = serverOrder

  const serverExclude = parseRatingsExclude(d.ratings_exclude)
  if (!ratingsExcludeChanged.value) ratingsExcludeList.value = [...serverExclude]
  excludeBaseline.value = serverExclude
}, { immediate: true })

// --- Per-image-type server defaults reflected in the dropdown "default" labels ---

const typeDefaults = computed(() => {
  const d = defaults.value
  if (!d) return null
  switch (imageType.value) {
    case 'logo':
      return { badge_style: d.logo_badge_style, label_style: d.logo_label_style, text_size: d.logo_text_size, badge_size: d.logo_badge_size, logo_size: d.logo_logo_size, ratings_limit: d.logo_ratings_limit, badge_direction: null as string | null, badge_shape: d.logo_badge_shape, badge_alpha: d.logo_badge_alpha, layout: d.logo_layout }
    case 'backdrop':
      return { badge_style: d.backdrop_badge_style, label_style: d.backdrop_label_style, text_size: d.backdrop_text_size, badge_size: d.backdrop_badge_size, logo_size: d.backdrop_logo_size, ratings_limit: d.backdrop_ratings_limit, badge_direction: d.backdrop_badge_direction, badge_shape: d.backdrop_badge_shape, badge_alpha: d.backdrop_badge_alpha, layout: d.backdrop_layout }
    case 'landscape':
      return { badge_style: d.landscape_badge_style, label_style: d.landscape_label_style, text_size: d.landscape_text_size, badge_size: d.landscape_badge_size, logo_size: d.landscape_logo_size, ratings_limit: d.landscape_ratings_limit, badge_direction: d.landscape_badge_direction, badge_shape: d.landscape_badge_shape, badge_alpha: d.landscape_badge_alpha, layout: d.landscape_layout }
    case 'episode':
      return { badge_style: d.episode_badge_style, label_style: d.episode_label_style, text_size: d.episode_text_size, badge_size: d.episode_badge_size, logo_size: d.episode_logo_size, ratings_limit: d.episode_ratings_limit, badge_direction: d.episode_badge_direction, badge_shape: d.episode_badge_shape, badge_alpha: d.episode_badge_alpha, layout: d.episode_layout }
    default: // poster
      return { badge_style: d.poster_badge_style, label_style: d.poster_label_style, text_size: d.poster_text_size, badge_size: d.poster_badge_size, logo_size: d.poster_logo_size, ratings_limit: d.ratings_limit, badge_direction: d.poster_badge_direction, badge_shape: d.poster_badge_shape, badge_alpha: d.poster_badge_alpha, layout: d.poster_layout }
  }
})

// Badge placement: the editor starts from the server's layout for the current
// image type and `layout=` is sent only once it differs. A later server load
// or a type switch replaces the layout unless the user has edited it (the
// type-switch watcher below resets it unconditionally).
const serverLayout = computed(() => parseLayout(typeDefaults.value?.layout, imageType.value))
const layout = ref<ImageLayout>(serverLayout.value)
const layoutChanged = computed(() => layoutToJSON(layout.value) !== layoutToJSON(serverLayout.value))
watch(serverLayout, (next, prev) => {
  if (layoutToJSON(layout.value) === layoutToJSON(prev)) layout.value = next
})
function resetLayout() {
  layout.value = serverLayout.value
}

/** Build a "<base>: default (<resolved>)" label, or plain "<base>: default" until loaded. */
function annotate(base: string, value: string | null | undefined, map: Record<string, string>): string {
  if (value == null) return `${base}: default`
  return `${base}: default (${map[value] ?? value})`
}

const langDefaultLabel = computed(() =>
  defaults.value ? `Language: any (${defaults.value.lang})` : 'Language: any',
)
const ratingsLimitDefaultLabel = computed(() => {
  const limit = typeDefaults.value?.ratings_limit
  return limit == null ? 'Max badges: default' : `Max badges: default (${limit})`
})
const badgeStyleDefaultLabel = computed(() => annotate('Badge style', typeDefaults.value?.badge_style, BADGE_STYLE_LABELS))
const labelStyleDefaultLabel = computed(() => annotate('Label style', typeDefaults.value?.label_style, LABEL_STYLE_LABELS))
const textSizeDefaultLabel = computed(() => {
  const ts = typeDefaults.value?.text_size
  return ts == null ? 'Text size: default' : `Text size: default (${ts}%)`
})
const badgeSizeDefaultLabel = computed(() => {
  const bs = typeDefaults.value?.badge_size
  return bs == null ? 'Badge size: default' : `Badge size: default (${bs}%)`
})
const logoSizeDefaultLabel = computed(() => {
  const ls = typeDefaults.value?.logo_size
  return ls == null ? 'Logo size: default' : `Logo size: default (${ls}%)`
})
const badgeShapeDefaultLabel = computed(() => annotate('Badge shape', typeDefaults.value?.badge_shape, BADGE_SHAPE_LABELS))
// Pills always render horizontally, so the badge style choice has no effect.
// Covers both an explicit pill choice and 'default' resolving to a pill server default.
const badgeShapeIsPill = computed(() =>
  badgeShape.value === 'p' || (badgeShape.value === 'default' && typeDefaults.value?.badge_shape === 'p'),
)
// Placeholder for the opacity input: the loaded per-type server default, or the
// server's built-in 80% when the settings aren't available yet.
const badgeAlphaDefaultLabel = computed(() => {
  const a = typeDefaults.value?.badge_alpha
  return a == null ? 'default (80%)' : `default (${a}%)`
})
const badgeDirectionDefaultLabel = computed(() => annotate('Direction', typeDefaults.value?.badge_direction, BADGE_DIRECTION_LABELS))
const textlessDefaultLabel = computed(() =>
  defaults.value ? `Textless: default (${defaults.value.textless ? 'Yes' : 'No'})` : 'Textless: default',
)
const fitDefaultLabel = computed(() => annotate('Fit', defaults.value?.poster_fit, POSTER_FIT_LABELS))
const blurDefaultLabel = computed(() =>
  defaults.value ? `Blur: default (${defaults.value.episode_blur ? 'Yes' : 'No'})` : 'Blur: default',
)

// Switching image type re-applies that type's own defaults: each type carries
// its own server defaults (poster_badge_style vs logo_badge_style, etc.), so the
// per-type render controls reset to "default" and the dropdowns reflect the new
// type's settings rather than carrying over the previous type's overrides.
watch(imageType, (newType) => {
  const validValues = sizeOptions.value.map(o => o.value)
  if (!validValues.includes(imageSize.value)) {
    imageSize.value = 'default'
  }
  // Per-type render controls — reset on every switch so the form shows the
  // appropriate defaults for the newly selected image type.
  badgeStyle.value = 'default'
  labelStyle.value = 'default'
  textSize.value = ''
  badgeSizePct.value = ''
  logoSizePct.value = ''
  ratingsLimit.value = 'default'
  badgeDirection.value = 'default'
  badgeAlpha.value = ''
  resetLayout()
  // Controls that only exist for one type; clearing them keeps the query string
  // free of params the new type would ignore.
  textless.value = 'default'
  posterFit.value = 'default'
  edgeInsetX.value = ''
  edgeInsetY.value = ''
  blur.value = 'default'
  // The artwork order is one global default shared by every type, so it
  // persists across switches (episodes use only the sources with episode images).
  // Kitsu/MAL ids don't exist for logos and episodes: back to Auto.
  if (!idTypeChoices(newType).includes(idType.value)) idType.value = AUTO_ID_TYPE
})

// The id types a request tries: Auto's candidates, or the chosen type.
const idTypeCandidates = computed(() => {
  const id = idValue.value.trim()
  return idType.value === AUTO_ID_TYPE ? autoIdCandidates(id, imageType.value) : [idType.value]
})
// The type Auto matched on the last successful fetch ("Found as Kitsu"); cleared
// when the id, the id type or the image type changes.
const matchedIdType = ref('')
watch([idValue, idType, imageType], () => { matchedIdType.value = '' })
// The type shown in the curl example: the type Auto matched, else its first
// candidate (IMDb until the id says otherwise).
const curlIdType = computed(() => matchedIdType.value || (idTypeCandidates.value[0] ?? 'imdb'))

const apiBase = import.meta.env.VITE_API_URL || ''

// An edge-inset field is sent as an override only when non-empty; the value is
// clamped to the server's accepted 0–50 range. Accepts the string OR number a
// number-typed v-model may produce. Returns null to omit the param.
function insetParam(raw: string | number): string | null {
  const trimmed = String(raw).trim()
  if (trimmed === '') return null
  const n = Math.round(Number(trimmed))
  if (!Number.isFinite(n)) return null
  return String(Math.min(50, Math.max(0, n)))
}

onUnmounted(() => {
  if (resultUrl.value) URL.revokeObjectURL(resultUrl.value)
})

const idPlaceholder = computed(() => idTypeExample(idType.value).value)

const queryString = computed(() => {
  // Clamp helper: parse a numeric ref, return a clamped int within [min, max]
  // or undefined if the input is empty / non-numeric. Default value triggers
  // omission (no query param emitted).
  const clamp = (ref: unknown, min: number, max: number): number | undefined => {
    const s = String(ref).trim()
    if (s === '') return undefined
    const n = Math.round(Number(s))
    if (!Number.isFinite(n)) return undefined
    return Math.min(max, Math.max(min, n))
  }
  // Default-value omit helper.
  const setIf = (ref: unknown, def: string): string | undefined => {
    const s = String(ref)
    return s !== def ? s : undefined
  }

  const params: Record<string, string | number | undefined> = {}

  const langVal = lang.value === 'any' ? '' : lang.value
  if (langVal.trim()) params.lang = langVal.trim()
  const sizeVal = imageSize.value === 'default' ? '' : imageSize.value
  if (sizeVal) params.imageSize = sizeVal

  if (ratingsOrderChanged.value) params.ratings_order = ratingsOrderList.value.join(',')
  // Emit even when empty, so unchecking the server's exclusions clears them.
  if (ratingsExcludeChanged.value) params.ratings_exclude = ratingsExcludeList.value.join(',')

  params.badge_style = setIf(badgeStyle.value, 'default')
  params.label_style = setIf(labelStyle.value, 'default')
  params.text_size = clamp(textSize.value, 50, 400)
  params.badge_size = clamp(badgeSizePct.value, 50, 400)
  params.logo_size = clamp(logoSizePct.value, 50, 400)
  params.badge_shape = setIf(badgeShape.value, 'default')
  params.badge_alpha = clamp(badgeAlpha.value, 0, 100)
  params.ratings_limit = setIf(ratingsLimit.value, 'default')
  if (layoutChanged.value) params.layout = layoutToJSON(layout.value)

  if (imageType.value !== 'logo') params.badge_direction = setIf(badgeDirection.value, 'default')
  if (imageType.value !== 'episode' && customArtworkOrder.value) {
    const order = normalizeArtworkOrder(artworkOrder.value)
    if (order !== defaultArtworkOrder.value) params.artwork_order = order
  }
  if (imageType.value === 'poster') {
    params.textless = setIf(textless.value, 'default')
    params.fit = setIf(posterFit.value, 'default')
  }
  if (imageType.value === 'backdrop' || imageType.value === 'landscape') {
    const ex = insetParam(edgeInsetX.value)
    if (ex !== null) params.edge_inset_x = ex
    const ey = insetParam(edgeInsetY.value)
    if (ey !== null) params.edge_inset_y = ey
  }
  if (imageType.value === 'episode') params.blur = setIf(blur.value, 'default')

  return toQueryParams(params)
})

const curlExample = computed(() => {
  const id = idValue.value.trim() || idPlaceholder.value
  const ext = imageType.value === 'logo' ? 'png' : 'jpg'
  return `curl -o ${imageType.value}.${ext} "${window.location.origin}/${FREE_API_KEY}/${curlIdType.value}/${imageType.value}-default/${id}.${ext}${queryString.value}"`
})

const resultClass = computed(() => {
  if (resultImageType.value === 'logo') return 'max-w-[400px]'
  if (resultImageType.value === 'backdrop' || resultImageType.value === 'landscape' || resultImageType.value === 'episode') return 'max-w-[500px] rounded-lg shadow-lg'
  return 'max-w-[200px] rounded-lg shadow-lg'
})

// The server's reason for a failed image request: X-Error-Reason of an error
// image, else the error field of a JSON error body. Empty when there is none.
async function failureReason(res: Response): Promise<string> {
  const header = res.headers?.get('X-Error-Reason')
  if (header) return header
  if (res.ok) return ''
  try {
    const text = await res.text()
    try {
      const msg = JSON.parse(text)?.error
      return typeof msg === 'string' ? msg : ''
    } catch {
      return text.trim().length < 200 ? text.trim() : ''
    }
  } catch {
    return ''
  }
}

async function handleFetch() {
  const id = idValue.value.trim()
  if (!id) return

  fetchError.value = ''
  fetchLoading.value = true

  const prevUrl = resultUrl.value

  const ext = imageType.value === 'logo' ? 'png' : 'jpg'
  const types = idTypeCandidates.value
  if (types.length === 0) {
    fetchError.value = `Not a recognised id: ${id}. Use an IMDb id (tt…), a TMDb id (movie-…, series-…) or a number.`
    fetchLoading.value = false
    return
  }

  try {
    // Auto tries its candidates in turn: a not-found moves on, anything else
    // stops. A failure is a 200 error image whose X-Error-Status keeps the
    // status the failure would have had; 400/401/403/429 stay plain errors.
    const auto = idType.value === AUTO_ID_TYPE
    let res: Response | null = null
    let status = 0
    let matched = types[0]!
    const tried: string[] = []
    for (const t of types) {
      // Encoded: a typed id with ? # or / must not change the path or query.
      res = await fetch(`${apiBase}/${FREE_API_KEY}/${t}/${imageType.value}-default/${encodeURIComponent(id)}.${ext}${queryString.value}`)
      matched = t
      tried.push(t)
      status = Number(res.headers?.get('X-Error-Status')) || res.status
      if (status !== 404) break
    }
    if (!res) throw new Error('Not found — check the ID and try again')
    if (status === 404 || !res.ok || res.headers?.get('X-Error-Status')) {
      const reason = (await failureReason(res))
        || (status === 404 ? 'Not found — check the ID and try again' : `Server error (${status})`)
      // As in the admin fetch dialog: only a run of 404s is "not found"; another
      // failure stopped the walk at that type, and the types after it were not tried.
      throw new Error(!auto || types.length < 2
        ? reason
        : status === 404
          ? `Not found as ${tried.map(idTypeLabel).join(', ')}: ${reason}`
          : `${idTypeLabel(matched)} failed: ${reason}${tried.length < types.length ? ` (${types.slice(tried.length).map(idTypeLabel).join(', ')} not tried)` : ''}`)
    }
    const blob = await res.blob()
    matchedIdType.value = auto ? matched : ''
    resultImageType.value = imageType.value
    resultUrl.value = URL.createObjectURL(blob)
    if (prevUrl) URL.revokeObjectURL(prevUrl)
  } catch (e) {
    fetchError.value = e instanceof Error && e.message ? e.message : 'Failed to fetch — check the ID and try again'
    if (prevUrl) URL.revokeObjectURL(prevUrl)
    resultUrl.value = ''
    matchedIdType.value = ''
  } finally {
    fetchLoading.value = false
  }
}
</script>

<template>
  <div v-if="auth.freeApiKeyEnabled" class="rounded-lg border border-blue-500/30 bg-blue-500/5 p-4 space-y-3">
    <p class="text-sm font-medium">Free API Key Available</p>
    <p class="text-sm text-muted-foreground">
      Use the following key for poster serving (read-only, global defaults):
    </p>
    <code class="block text-sm font-mono bg-muted px-3 py-2 rounded select-all">{{ FREE_API_KEY }}</code>
    <Collapsible v-model:open="isOpen">
      <CollapsibleTrigger as-child>
        <button class="flex w-full items-center gap-2 text-sm font-medium text-muted-foreground hover:text-foreground transition-colors">
          <ChevronRight class="h-4 w-4 shrink-0 transition-transform duration-200" :class="{ 'rotate-90': isOpen }" />
          Try it out
        </button>
      </CollapsibleTrigger>
      <CollapsibleContent class="pt-3 space-y-3">
      <form class="flex flex-col gap-3" @submit.prevent="handleFetch">
        <!--
          The dynamic "default (resolved)" items are :key'd by their label so
          reka-ui re-registers the option's text when it changes — on a per-type
          switch or when the server defaults load after mount. Without this the
          closed trigger keeps the stale text reka-ui cached when the item first
          mounted (it only snapshots textContent once), so the summary shown on
          the trigger would lag the actual default for the selected image type.
        -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
          <Select v-model="imageSize">
            <SelectTrigger id="free-image-size" aria-label="Image size" class="bg-background">
              <SelectValue placeholder="Size: default" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="opt in sizeOptions" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </SelectItem>
            </SelectContent>
          </Select>
          <Select v-model="lang">
            <SelectTrigger id="free-lang" aria-label="Language" class="bg-background">
              <SelectValue placeholder="Language: any" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="any" :key="langDefaultLabel">{{ langDefaultLabel }}</SelectItem>
              <SelectItem v-for="l in LANGUAGES" :key="l.code" :value="l.code">
                {{ l.code }} - {{ l.name }}
              </SelectItem>
            </SelectContent>
          </Select>
          <Select v-model="ratingsLimit">
            <SelectTrigger id="free-ratings-limit" aria-label="Ratings limit" class="bg-background">
              <SelectValue placeholder="Max badges: default" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default" :key="ratingsLimitDefaultLabel">{{ ratingsLimitDefaultLabel }}</SelectItem>
              <SelectItem v-for="n in 11" :key="n - 1" :value="String(n - 1)">
                {{ n - 1 }} {{ n - 1 === 1 ? 'badge' : 'badges' }}
              </SelectItem>
            </SelectContent>
          </Select>
          <Select v-model="badgeStyle" :disabled="badgeShapeIsPill">
            <SelectTrigger id="free-badge-style" aria-label="Badge style" class="bg-background">
              <SelectValue placeholder="Badge style: default" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default" :key="badgeStyleDefaultLabel">{{ badgeStyleDefaultLabel }}</SelectItem>
              <SelectItem value="lr">Logo left · Number right</SelectItem>
              <SelectItem value="rl">Number left · logo right</SelectItem>
              <SelectItem value="tb">Logo top · Number bottom</SelectItem>
              <SelectItem value="bt">Number top · logo bottom</SelectItem>
            </SelectContent>
          </Select>
          <Select v-model="labelStyle">
            <SelectTrigger id="free-label-style" aria-label="Label style" class="bg-background">
              <SelectValue placeholder="Label style: default" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default" :key="labelStyleDefaultLabel">{{ labelStyleDefaultLabel }}</SelectItem>
              <SelectItem value="t">Text</SelectItem>
              <SelectItem value="i">White</SelectItem>
              <SelectItem value="o">Official</SelectItem>
              <SelectItem value="h">High Res</SelectItem>
            </SelectContent>
          </Select>
          <div class="flex items-center gap-2 flex-wrap">
            <Label for="free-text-size" class="text-xs text-muted-foreground shrink-0">Text size %</Label>
            <Input
              id="free-text-size"
              v-model="textSize"
              type="number"
              min="50"
              max="400"
              :placeholder="textSizeDefaultLabel"
              aria-label="Badge text size (percent, 50-400)"
              class="bg-background flex-1 min-w-[120px]"
            />
          </div>
          <div class="flex items-center gap-2 flex-wrap">
            <Label for="free-badge-size" class="text-xs text-muted-foreground shrink-0">Badge size %</Label>
            <Input
              id="free-badge-size"
              v-model="badgeSizePct"
              type="number"
              min="50"
              max="400"
              :placeholder="badgeSizeDefaultLabel"
              aria-label="Badge size (percent, 50-400)"
              class="bg-background flex-1 min-w-[120px]"
            />
          </div>
          <div class="flex items-center gap-2 flex-wrap">
            <Label for="free-logo-size" class="text-xs text-muted-foreground shrink-0">Logo size %</Label>
            <Input
              id="free-logo-size"
              v-model="logoSizePct"
              type="number"
              min="50"
              max="400"
              :placeholder="logoSizeDefaultLabel"
              aria-label="Rating logo size (percent, 50-400)"
              class="bg-background flex-1 min-w-[120px]"
            />
          </div>
          <Select v-model="badgeShape">
            <SelectTrigger id="free-badge-shape" aria-label="Badge shape" class="bg-background">
              <SelectValue placeholder="Badge shape: default" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default">{{ badgeShapeDefaultLabel }}</SelectItem>
              <SelectItem value="r">Rounded</SelectItem>
              <SelectItem value="p">Pill</SelectItem>
            </SelectContent>
          </Select>
          <div class="flex items-center gap-2 flex-wrap">
            <Label for="free-badge-alpha" class="text-xs text-muted-foreground shrink-0">Background opacity %</Label>
            <Input
              id="free-badge-alpha"
              v-model="badgeAlpha"
              type="number"
              min="0"
              max="100"
              :placeholder="badgeAlphaDefaultLabel"
              aria-label="Badge background opacity (percent, 0-100)"
              class="bg-background flex-1 min-w-[120px]"
            />
          </div>
          <div v-if="imageType !== 'episode'" class="sm:col-span-2 space-y-2" data-testid="free-artwork-order">
            <div class="flex items-center gap-2">
              <Checkbox
                id="free-custom-artwork-order"
                :model-value="customArtworkOrder"
                class="bg-background"
                data-testid="free-custom-artwork-order"
                @update:model-value="(v) => customArtworkOrder = !!v"
              />
              <Label for="free-custom-artwork-order" class="text-sm">Custom artwork order</Label>
            </div>
            <ArtworkSourcesList
              v-if="customArtworkOrder"
              v-model="artworkOrder"
              compact
              :fanart-available="defaults?.fanart_available ?? true"
              :tvdb-available="defaults?.tvdb_available ?? true"
            />
          </div>
          <template v-if="imageType === 'poster'">
            <Select v-model="textless">
              <SelectTrigger id="free-textless" aria-label="Textless" class="bg-background">
                <SelectValue placeholder="Textless: default" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="default" :key="textlessDefaultLabel">{{ textlessDefaultLabel }}</SelectItem>
                <SelectItem value="true">Yes</SelectItem>
                <SelectItem value="false">No</SelectItem>
              </SelectContent>
            </Select>
            <Select v-model="posterFit">
              <SelectTrigger id="free-fit" aria-label="Aspect ratio fit" class="bg-background">
                <SelectValue placeholder="Fit: default" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="default" :key="fitDefaultLabel">{{ fitDefaultLabel }}</SelectItem>
                <SelectItem value="native">Native (source ratio)</SelectItem>
                <SelectItem value="cover">Crop to 2:3</SelectItem>
                <SelectItem value="blur">Blur fill to 2:3</SelectItem>
                <SelectItem value="pad">Letterbox to 2:3</SelectItem>
              </SelectContent>
            </Select>
          </template>
          <template v-if="imageType !== 'logo'">
            <Select v-model="badgeDirection">
              <SelectTrigger id="free-badge-direction" aria-label="Badge direction" class="bg-background">
                <SelectValue placeholder="Direction: default" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="default" :key="badgeDirectionDefaultLabel">{{ badgeDirectionDefaultLabel }}</SelectItem>
                <SelectItem value="h">Horizontal</SelectItem>
                <SelectItem value="v">Vertical</SelectItem>
              </SelectContent>
            </Select>
          </template>
          <template v-if="imageType === 'backdrop' || imageType === 'landscape'">
            <div class="flex items-center gap-2 flex-wrap">
              <Label for="free-edge-inset-x" class="text-xs text-muted-foreground shrink-0">Horizontal inset %</Label>
              <Input
                id="free-edge-inset-x"
                v-model="edgeInsetX"
                type="number"
                min="0"
                max="50"
                :placeholder="`default (${(imageType === 'landscape' ? defaults?.landscape_edge_inset_x : defaults?.backdrop_edge_inset_x) ?? 0})`"
                aria-label="Backdrop and landscape horizontal edge inset (percent of width, left/right positions)"
                class="bg-background flex-1 min-w-[120px]"
              />
            </div>
            <div class="flex items-center gap-2 flex-wrap">
              <Label for="free-edge-inset-y" class="text-xs text-muted-foreground shrink-0">Vertical inset %</Label>
              <Input
                id="free-edge-inset-y"
                v-model="edgeInsetY"
                type="number"
                min="0"
                max="50"
                :placeholder="`default (${(imageType === 'landscape' ? defaults?.landscape_edge_inset_y : defaults?.backdrop_edge_inset_y) ?? 0})`"
                aria-label="Backdrop and landscape vertical edge inset (percent of height, top/bottom positions)"
                class="bg-background flex-1 min-w-[120px]"
              />
            </div>
          </template>
          <template v-if="imageType === 'episode'">
            <Select v-model="blur">
              <SelectTrigger id="free-blur" aria-label="Blur" class="bg-background">
                <SelectValue placeholder="Blur: default" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="default" :key="blurDefaultLabel">{{ blurDefaultLabel }}</SelectItem>
                <SelectItem value="true">Yes</SelectItem>
                <SelectItem value="false">No</SelectItem>
              </SelectContent>
            </Select>
          </template>
        </div>
        <div class="space-y-1 flex flex-col items-center">
          <p class="text-xs text-muted-foreground">Rating priority</p>
          <RatingsOrderList v-model="ratingsOrderList" :excluded="ratingsExcludeList" compact />
        </div>
        <div class="space-y-1 flex flex-col items-center">
          <p class="text-xs text-muted-foreground">Exclude ratings</p>
          <div class="grid grid-cols-2 gap-x-3 gap-y-1.5 max-w-sm w-full">
            <div
              v-for="source in ALL_RATING_SOURCES"
              :key="source.key"
              class="flex items-start gap-1.5 text-left"
            >
              <Checkbox
                :id="`free-exclude-${source.key}`"
                :model-value="isExcluded(source.key)"
                :aria-label="`Exclude ${source.label}`"
                class="bg-background shrink-0 mt-0.5"
                @update:model-value="(v) => toggleExclude(source.key, !!v)"
              />
              <Label
                :for="`free-exclude-${source.key}`"
                class="flex items-start gap-1.5 text-xs font-normal leading-snug cursor-pointer min-w-0"
              >
                <span
                  class="inline-block w-2 h-2 rounded-full shrink-0 mt-1"
                  :style="{ backgroundColor: source.color }"
                ></span>
                <span>{{ source.label }}</span>
              </Label>
            </div>
          </div>
        </div>
        <div class="space-y-1 flex flex-col items-center">
          <p class="text-xs text-muted-foreground">Badge placement</p>
          <LayoutEditor v-model="layout" :kind="imageType" test-prefix="free" class="w-full" />
          <button
            v-if="layoutChanged"
            type="button"
            class="text-xs text-muted-foreground underline hover:text-foreground"
            data-testid="free-layout-reset"
            @click="resetLayout"
          >
            Reset to default placement
          </button>
        </div>
        <code class="block text-xs font-mono bg-muted px-3 py-2 rounded text-muted-foreground break-all select-all">{{ curlExample }}</code>
        <div class="flex flex-wrap gap-2">
          <Select v-model="idType">
            <SelectTrigger id="free-id-type" aria-label="ID type" class="bg-background w-auto">
              <SelectValue placeholder="ID type" />
            </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="t in idTypeChoices(imageType)" :key="t" :value="t">{{ idTypeLabel(t) }}</SelectItem>
              </SelectContent>
          </Select>
          <Select v-model="imageType">
            <SelectTrigger id="free-image-type" aria-label="Image type" class="bg-background w-auto">
              <SelectValue placeholder="Image type" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="poster">Poster</SelectItem>
              <SelectItem value="logo">Logo</SelectItem>
              <SelectItem value="backdrop">Backdrop</SelectItem>
              <SelectItem value="landscape">Landscape</SelectItem>
              <SelectItem value="episode">Episode</SelectItem>
            </SelectContent>
          </Select>
          <div class="flex gap-2 flex-1 min-w-[200px]">
            <Input
              id="free-id-value"
              v-model="idValue"
              type="text"
              :placeholder="idPlaceholder"
              required
              class="flex-1 min-w-0 font-mono bg-background"
            />
            <Button type="submit" :disabled="fetchLoading" class="shrink-0">
              <Loader2 v-if="fetchLoading" class="h-4 w-4 animate-spin" />
              <span v-else>Fetch</span>
            </Button>
          </div>
        </div>
      </form>
      <p v-if="fetchError" class="text-sm text-destructive">{{ fetchError }}</p>
      <p v-else-if="matchedIdType && resultUrl" class="text-xs text-muted-foreground" data-testid="free-match-note">Found as {{ idTypeLabel(matchedIdType) }}</p>
      <div v-if="resultUrl" class="flex justify-center pt-2 overflow-hidden">
        <img
          :src="resultUrl"
          alt="Fetched result"
          :class="['w-full', resultClass]"
        />
      </div>
      </CollapsibleContent>
    </Collapsible>
  </div>
</template>

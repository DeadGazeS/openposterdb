<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Eye, EyeOff, Info } from 'lucide-vue-next'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'
import { ARTWORK_SOURCES, parseArtworkOrder } from '@/lib/constants'

/**
 * The artwork source list: reorder with the arrows, switch a source off with
 * the eye. The model is the `artwork_order` value ("t,f,v"): enabled sources in
 * order, disabled ones left out. A source that is off keeps its row, so it can
 * be switched on again. At least one usable source of TMDB, Fanart.tv and
 * TheTVDB stays on: Kitsu and MAL only have anime art.
 *
 * A source without a configured account (Fanart.tv, TheTVDB) is locked: it
 * can't be switched or moved and the walk skips it. It keeps its place in the
 * stored order, so a missing key doesn't change the image cache key.
 */
const model = defineModel<string>({ required: true })

const props = withDefaults(defineProps<{
  /** Whether a Fanart.tv account is configured. */
  fanartAvailable?: boolean
  /** Whether a TheTVDB account is configured. */
  tvdbAvailable?: boolean
  compact?: boolean
}>(), { fanartAvailable: true, tvdbAvailable: true })

// All five rows in display order. Rows that are off sit where the user left
// them while editing; when the value is loaded, Kitsu and MAL (off by default)
// head the list and the other disabled rows follow the enabled ones.
function initialRows(order: string): string[] {
  const enabledKeys = parseArtworkOrder(order)
  const disabled = ARTWORK_SOURCES.map(s => s.key as string).filter(k => !enabledKeys.includes(k))
  const animeOff = disabled.filter(k => k === 'k' || k === 'm')
  const otherOff = disabled.filter(k => k !== 'k' && k !== 'm')
  return [...animeOff, ...enabledKeys, ...otherOff]
}

const rows = ref<string[]>(initialRows(model.value))
const enabled = computed(() => new Set(parseArtworkOrder(model.value)))

// An outside change (reload, discard) rebuilds the rows; our own edits already
// produce the matching value, so they are left alone.
watch(model, (v) => {
  const mine = rows.value.filter(k => enabled.value.has(k)).join(',')
  if (mine !== parseArtworkOrder(v).join(',')) rows.value = initialRows(v)
})

function emitRows(next: string[], on: Set<string>) {
  rows.value = next
  model.value = next.filter(k => on.has(k)).join(',')
}

// Usable general sources (TMDB, Fanart.tv, TheTVDB) that are on: one of them
// must stay, or titles that aren't anime would get no artwork.
const generalOn = computed(() => [...enabled.value].filter(k => !isAnime(k) && !noAccount(k)))

function toggle(key: string) {
  if (noAccount(key)) return
  const on = new Set(enabled.value)
  if (on.has(key)) {
    if (isLastGeneral(key)) return // one of TMDB / Fanart.tv / TheTVDB stays on
    on.delete(key)
  } else {
    on.add(key)
  }
  emitRows(rows.value, on)
}

function isAnime(key: string): boolean {
  return key === 'k' || key === 'm'
}

function isLastGeneral(key: string): boolean {
  return generalOn.value.length === 1 && generalOn.value[0] === key
}

function move(from: number, to: number) {
  if (to < 0 || to >= rows.value.length) return
  if (noAccount(rows.value[from]!)) return
  const next = [...rows.value]
  next.splice(to, 0, ...next.splice(from, 1))
  emitRows(next, enabled.value)
}

function info(key: string) {
  return ARTWORK_SOURCES.find(s => s.key === key)!
}

function noAccount(key: string) {
  return (key === 'f' && !props.fanartAvailable) || (key === 'v' && !props.tvdbAvailable)
}

// The position among the sources the walk really asks (on and usable).
function position(key: string): number {
  return rows.value.filter(k => enabled.value.has(k) && !noAccount(k)).indexOf(key) + 1
}
</script>

<template>
  <TooltipProvider :delay-duration="150">
    <div class="space-y-1" data-testid="artwork-sources">
      <div class="flex items-center gap-1.5">
        <span class="text-sm font-medium">Artwork sources</span>
        <Tooltip>
          <TooltipTrigger as-child>
            <button type="button" class="text-muted-foreground hover:text-foreground" aria-label="More about artwork sources" data-testid="artwork-sources-info">
              <Info class="size-3.5" />
            </button>
          </TooltipTrigger>
          <TooltipContent class="max-w-sm text-left space-y-1.5" data-testid="artwork-sources-info-content">
            <p>The first source that has an image is used; otherwise the next one is tried.</p>
            <p><strong>Kitsu and MAL are only used for anime.</strong> They only have posters and backdrops; for logos and episode images they are skipped. A title requested by <code>kitsu:</code> or <code>mal:</code> id can use them directly. A title requested by IMDb, TMDB or TVDB id can only use them if the anime mapping list links it to a Kitsu / MAL id. MAL images come from AniList.</p>
            <p><strong>Episode images always come from TMDB.</strong> Fanart.tv, TheTVDB, Kitsu and MAL don't have them.</p>
            <p><strong>A source without a configured account is skipped.</strong></p>
          </TooltipContent>
        </Tooltip>
      </div>
      <div :class="compact ? 'space-y-0.5' : 'space-y-1'" class="max-w-sm">
        <div
          v-for="(key, index) in rows"
          :key="key"
          :data-testid="`artwork-source-${key}`"
          class="flex items-center gap-2 rounded border bg-background"
          :class="[compact ? 'px-1.5 py-1' : 'px-2 py-1.5', { 'opacity-40': !enabled.has(key) || noAccount(key) }]"
        >
          <span class="text-muted-foreground text-xs select-none w-4 text-right">{{ enabled.has(key) && !noAccount(key) ? position(key) : '' }}</span>
          <span class="text-sm flex-1" :class="{ 'line-through': !enabled.has(key) && !noAccount(key) }">
            {{ info(key).label }}
            <span v-if="info(key).note" class="text-xs text-muted-foreground">{{ info(key).note }}</span>
            <span v-if="noAccount(key)" class="text-xs text-muted-foreground" :data-testid="`artwork-no-key-${key}`">no key: skipped</span>
          </span>
          <button
            type="button"
            :data-testid="`artwork-eye-${key}`"
            :title="noAccount(key) ? 'No key configured' : isLastGeneral(key) ? 'TMDB, Fanart.tv or TheTVDB must stay on' : enabled.has(key) ? 'Switch off' : 'Switch on'"
            :aria-label="`Use ${info(key).label}`"
            :aria-pressed="enabled.has(key)"
            :disabled="noAccount(key) || isLastGeneral(key)"
            class="inline-flex items-center justify-center rounded border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-30 disabled:pointer-events-none transition-colors"
            :class="compact ? 'w-6 h-6 text-xs' : 'w-8 h-8'"
            @click="toggle(key)"
          >
            <Eye v-if="enabled.has(key)" class="size-4" aria-hidden="true" />
            <EyeOff v-else class="size-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            :data-testid="`artwork-up-${key}`"
            class="inline-flex items-center justify-center rounded border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-30 disabled:pointer-events-none"
            :class="compact ? 'w-6 h-6 text-xs' : 'w-8 h-8'"
            :disabled="index === 0 || noAccount(key)"
            title="Move up"
            :aria-label="`Move ${info(key).label} up`"
            @click="move(index, index - 1)"
          ><span aria-hidden="true">&uarr;</span></button>
          <button
            type="button"
            :data-testid="`artwork-down-${key}`"
            class="inline-flex items-center justify-center rounded border text-muted-foreground hover:text-foreground hover:bg-muted disabled:opacity-30 disabled:pointer-events-none"
            :class="compact ? 'w-6 h-6 text-xs' : 'w-8 h-8'"
            :disabled="index === rows.length - 1 || noAccount(key)"
            title="Move down"
            :aria-label="`Move ${info(key).label} down`"
            @click="move(index, index + 1)"
          ><span aria-hidden="true">&darr;</span></button>
        </div>
      </div>
    </div>
  </TooltipProvider>
</template>

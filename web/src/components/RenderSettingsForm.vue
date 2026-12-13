<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useSavedFlash } from '@/composables/useSavedFlash'
import { Loader2, Check } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import BadgeImg from '@/components/BadgeImg.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import RatingsOrderList from '@/components/RatingsOrderList.vue'
import InfoTip from '@/components/InfoTip.vue'
import ArtworkSourcesList from '@/components/ArtworkSourcesList.vue'
import { Input } from '@/components/ui/input'
import KindSettingsPanel from '@/components/KindSettingsPanel.vue'
import type { PreviewKind, PreviewParams, RenderSettings, SaveSettingsPayload, SourceColors } from '@/lib/settings'
import { LANGUAGES, ALL_RATING_SOURCES, parseArtworkOrder, normalizeArtworkOrder, RATING_COLOR_ROWS, SOURCE_BADGE_SAMPLES, parseRatingsOrder, parseRatingsExclude } from '@/lib/constants'
import type { ImageLayout } from '@/lib/layout'
import { parseLayout, layoutToJSON, layoutTotal } from '@/lib/layout'
import { colorsQuery } from '@/lib/api'



const props = withDefaults(defineProps<{
  settings: RenderSettings
  uid?: string
  showActions?: boolean
  loadSettings: () => Promise<RenderSettings | null>
  saveSettings: (s: SaveSettingsPayload) => Promise<string | null>
  resetSettings?: () => Promise<boolean>
  fetchPreview: (kind: PreviewKind, params: PreviewParams) => Promise<Response>
  tabKey?: string
}>(), {
  showActions: true,
  tabKey: 'tab',
})

// The backend's DefaultPosterBadgeStyle is 'd' (Auto) and legacy 'h' values
// still come back from older installs, but the poster badge-style select
// intentionally offers only the four concrete directions (no Auto option).
// Normalise those to 'lr' (the render path already treats 'd'/horizontal as
// lr) so a fresh install doesn't render the select blank. The other badge
// styles (logo/backdrop/episode) keep their valid tb/bt defaults untouched.
function normalizePosterBadgeStyle(value: string | undefined): string {
  return value === 'd' || value === 'h' || !value ? 'lr' : value
}

// The settings form's section is driven by a `?{tabKey}=` query param so the
// active view survives reloads, lands on the right tab when shared via link,
// and respects the back/forward buttons — replaces the previous localStorage
// approach so the URL itself is the source of truth.
//
// The query key is configurable via the `tabKey` prop so this component can
// be embedded inside a parent that also uses `?tab=` (e.g. the per-key
// settings panel inside the api-keys list) without the two layers
// overwriting each other.
type FormTab = 'image-settings' | 'rating-order' | 'rating-colours' | 'poster' | 'logo' | 'backdrop' | 'landscape' | 'episode'
const validFormTabs: FormTab[] = ['image-settings', 'rating-order', 'rating-colours', 'poster', 'logo', 'backdrop', 'landscape', 'episode']

const route = useRoute()
const router = useRouter()
const queryKey = computed(() => props.tabKey ?? 'tab')
const activeTab = computed<FormTab>({
  get() {
    const raw = route.query[queryKey.value]
    const q = Array.isArray(raw) ? raw[0] : raw
    return (validFormTabs as string[]).includes(q ?? '') ? (q as FormTab) : 'image-settings'
  },
  set(v) {
    const next = { ...route.query }
    next[queryKey.value] = v
    void router.replace({ query: next })
  },
})

// Artwork source list (RenderSettings.artwork_order, e.g. "t,f,v"): replaces the
// Fanart.tv checkbox, the Kitsu / MAL checkboxes, and the anime artwork select.
// Settings from a server that predates it still carry image_source only.
function artworkOrderOf(s: RenderSettings): string {
  return s.artwork_order || (s.image_source === 'f' ? 'f,t,v' : 't,f,v')
}
const editArtworkOrder = ref(artworkOrderOf(props.settings))
// Original language before English in the poster / logo language order.
const editOriginalLangFirst = ref(props.settings.original_lang_first ?? false)
// The Kitsu/MAL option only matters while one of them is on.
const animeSourceOn = computed(() => parseArtworkOrder(editArtworkOrder.value).some(k => k === 'k' || k === 'm'))
const editKitsuMalRound = ref<'top' | 'all' | 'last'>(props.settings.kitsu_mal_round ?? 'top')
// Title logo on textless posters (position auto/top/centre/bottom, width in % of the poster).
type TitleLogoPosition = 'auto' | 'top' | 'centre' | 'bottom'
const editTitleLogo = ref(props.settings.title_logo ?? false)
const editTitleLogoPosition = ref<TitleLogoPosition>(props.settings.title_logo_position ?? 'auto')
const editTitleLogoSize = ref(props.settings.title_logo_size ?? 70)
const editTitleLogoKitsuMal = ref(props.settings.title_logo_kitsu_mal ?? false)
const editLang = ref(props.settings.lang || 'en')
const editTextless = ref(props.settings.textless)
// Older servers read image_source; it follows the list (Fanart.tv ahead of TMDB and TheTVDB).
const editSource = computed(() => {
  const first = parseArtworkOrder(editArtworkOrder.value).find(k => k === 't' || k === 'f' || k === 'v')
  return first === 'f' ? 'f' : 't'
})
const editRatingsOrder = ref<string[]>(parseRatingsOrder(props.settings.ratings_order))
// Excluded sources are stored as only the explicitly-checked keys (unlike order,
// which is normalised to include every source).
const editRatingsExclude = ref<string[]>(parseRatingsExclude(props.settings.ratings_exclude))
const editPosterLayout = ref<ImageLayout>(parseLayout(props.settings.poster_layout, 'poster'))
const editPosterBadgeStyle = ref(normalizePosterBadgeStyle(props.settings.poster_badge_style))
const editLogoBadgeStyle = ref(props.settings.logo_badge_style || 'v')
const editBackdropBadgeStyle = ref(props.settings.backdrop_badge_style || 'v')
const editLandscapeBadgeStyle = ref(props.settings.landscape_badge_style || 'v')
const editPosterLabelStyle = ref(props.settings.poster_label_style || 'o')
const editLogoLabelStyle = ref(props.settings.logo_label_style || 'o')
const editBackdropLabelStyle = ref(props.settings.backdrop_label_style || 'o')
const editLandscapeLabelStyle = ref(props.settings.landscape_label_style || 'o')
const editPosterFit = ref(props.settings.poster_fit || 'native')
const editPosterTextSize = ref(props.settings.poster_text_size ?? 100)
const editLogoTextSize = ref(props.settings.logo_text_size ?? 100)
const editBackdropTextSize = ref(props.settings.backdrop_text_size ?? 100)
const editLandscapeTextSize = ref(props.settings.landscape_text_size ?? 100)
const editPosterBadgeWidth = ref(props.settings.poster_badge_width ?? 100)
const editPosterBadgeHeight = ref(props.settings.poster_badge_height ?? 100)
const editLogoBadgeWidth = ref(props.settings.logo_badge_width ?? 100)
const editLogoBadgeHeight = ref(props.settings.logo_badge_height ?? 100)
const editBackdropBadgeWidth = ref(props.settings.backdrop_badge_width ?? 100)
const editLandscapeBadgeWidth = ref(props.settings.landscape_badge_width ?? 100)
const editBackdropBadgeHeight = ref(props.settings.backdrop_badge_height ?? 100)
const editLandscapeBadgeHeight = ref(props.settings.landscape_badge_height ?? 100)
const editPosterLogoSize = ref(props.settings.poster_logo_size ?? 100)
const editLogoLogoSize = ref(props.settings.logo_logo_size ?? 100)
const editBackdropLogoSize = ref(props.settings.backdrop_logo_size ?? 100)
const editLandscapeLogoSize = ref(props.settings.landscape_logo_size ?? 100)
const editLogoLayout = ref<ImageLayout>(parseLayout(props.settings.logo_layout, 'logo'))
const editBackdropLayout = ref<ImageLayout>(parseLayout(props.settings.backdrop_layout, 'backdrop'))
const editLandscapeLayout = ref<ImageLayout>(parseLayout(props.settings.landscape_layout, 'landscape'))
const editBackdropEdgeInsetX = ref<number | ''>(props.settings.backdrop_edge_inset_x ?? 0)
const editLandscapeEdgeInsetX = ref<number | ''>(props.settings.landscape_edge_inset_x ?? 0)
const editBackdropEdgeInsetY = ref<number | ''>(props.settings.backdrop_edge_inset_y ?? 0)
const editLandscapeEdgeInsetY = ref<number | ''>(props.settings.landscape_edge_inset_y ?? 0)
const editEpisodeBadgeStyle = ref(props.settings.episode_badge_style || 'v')
const editEpisodeLabelStyle = ref(props.settings.episode_label_style || 'o')
const editEpisodeTextSize = ref(props.settings.episode_text_size ?? 100)
const editEpisodeBadgeWidth = ref(props.settings.episode_badge_width ?? 100)
const editEpisodeBadgeHeight = ref(props.settings.episode_badge_height ?? 100)
const editEpisodeLogoSize = ref(props.settings.episode_logo_size ?? 100)
const editEpisodeLayout = ref<ImageLayout>(parseLayout(props.settings.episode_layout, 'episode'))
const editEpisodeBlur = ref(props.settings.episode_blur ?? false)
const editEpisodeNumbering = ref<string>(props.settings.episode_numbering || 'tmdb')
const editSeasonsRenumbered = ref(props.settings.episode_seasons_renumbered ?? false)
const episodeNumberingIsTVDB = computed(() => editEpisodeNumbering.value.startsWith('tvdb-'))
// "Season numbers are renumbered" describes TheTVDB's seasons: off under TMDB.
watch(episodeNumberingIsTVDB, (tvdb) => {
  if (!tvdb) editSeasonsRenumbered.value = false
})
const savedSeasonsRenumbered = () => episodeNumberingIsTVDB.value && editSeasonsRenumbered.value
const editPosterBadgeShape = ref(props.settings.poster_badge_shape || 'r')
const editLogoBadgeShape = ref(props.settings.logo_badge_shape || 'r')
const editBackdropBadgeShape = ref(props.settings.backdrop_badge_shape || 'r')
const editLandscapeBadgeShape = ref(props.settings.landscape_badge_shape || 'r')
const editEpisodeBadgeShape = ref(props.settings.episode_badge_shape || 'r')
const editPosterBadgeAlpha = ref(props.settings.poster_badge_alpha ?? 80)
const editLogoBadgeAlpha = ref(props.settings.logo_badge_alpha ?? 80)
const editBackdropBadgeAlpha = ref(props.settings.backdrop_badge_alpha ?? 80)
const editLandscapeBadgeAlpha = ref(props.settings.landscape_badge_alpha ?? 80)
const editEpisodeBadgeAlpha = ref(props.settings.episode_badge_alpha ?? 80)
const editColors = ref<Record<string, SourceColors>>({ ...props.settings.colours })


const posterTotal = computed(() => layoutTotal(editPosterLayout.value))
const logoTotal = computed(() => layoutTotal(editLogoLayout.value))
const backdropTotal = computed(() => layoutTotal(editBackdropLayout.value))
const landscapeTotal = computed(() => layoutTotal(editLandscapeLayout.value))
const episodeTotal = computed(() => layoutTotal(editEpisodeLayout.value))

function applySettings(s: RenderSettings) {
  editArtworkOrder.value = artworkOrderOf(s)
  editOriginalLangFirst.value = s.original_lang_first ?? false
  editKitsuMalRound.value = s.kitsu_mal_round ?? 'top'
  editTitleLogo.value = s.title_logo ?? false
  editTitleLogoPosition.value = s.title_logo_position ?? 'auto'
  editTitleLogoSize.value = s.title_logo_size ?? 70
  editTitleLogoKitsuMal.value = s.title_logo_kitsu_mal ?? false
  editLang.value = s.lang || 'en'
  editTextless.value = s.textless
  editRatingsOrder.value = parseRatingsOrder(s.ratings_order)
  editRatingsExclude.value = parseRatingsExclude(s.ratings_exclude)
  editPosterLayout.value = parseLayout(s.poster_layout, 'poster')
  editPosterBadgeStyle.value = normalizePosterBadgeStyle(s.poster_badge_style)
  editLogoBadgeStyle.value = s.logo_badge_style || 'v'
  editBackdropBadgeStyle.value = s.backdrop_badge_style || 'v'
  editLandscapeBadgeStyle.value = s.landscape_badge_style || 'v'
  editPosterLabelStyle.value = s.poster_label_style || 'o'
  editLogoLabelStyle.value = s.logo_label_style || 'o'
  editBackdropLabelStyle.value = s.backdrop_label_style || 'o'
  editLandscapeLabelStyle.value = s.landscape_label_style || 'o'
  editPosterFit.value = s.poster_fit || 'native'
  editPosterTextSize.value = s.poster_text_size ?? 100
  editLogoTextSize.value = s.logo_text_size ?? 100
  editBackdropTextSize.value = s.backdrop_text_size ?? 100
  editLandscapeTextSize.value = s.landscape_text_size ?? 100
  editPosterBadgeWidth.value = s.poster_badge_width ?? 100
  editPosterBadgeHeight.value = s.poster_badge_height ?? 100
  editLogoBadgeWidth.value = s.logo_badge_width ?? 100
  editLogoBadgeHeight.value = s.logo_badge_height ?? 100
  editBackdropBadgeWidth.value = s.backdrop_badge_width ?? 100
  editLandscapeBadgeWidth.value = s.landscape_badge_width ?? 100
  editBackdropBadgeHeight.value = s.backdrop_badge_height ?? 100
  editLandscapeBadgeHeight.value = s.landscape_badge_height ?? 100
  editPosterLogoSize.value = s.poster_logo_size ?? 100
  editLogoLogoSize.value = s.logo_logo_size ?? 100
  editBackdropLogoSize.value = s.backdrop_logo_size ?? 100
  editLandscapeLogoSize.value = s.landscape_logo_size ?? 100
  editBackdropEdgeInsetX.value = s.backdrop_edge_inset_x ?? 0
  editLandscapeEdgeInsetX.value = s.landscape_edge_inset_x ?? 0
  editBackdropEdgeInsetY.value = s.backdrop_edge_inset_y ?? 0
  editLandscapeEdgeInsetY.value = s.landscape_edge_inset_y ?? 0
  editEpisodeBadgeStyle.value = s.episode_badge_style || 'v'
  editEpisodeLabelStyle.value = s.episode_label_style || 'o'
  editEpisodeTextSize.value = s.episode_text_size ?? 100
  editEpisodeBadgeWidth.value = s.episode_badge_width ?? 100
  editEpisodeBadgeHeight.value = s.episode_badge_height ?? 100
  editEpisodeLogoSize.value = s.episode_logo_size ?? 100
  editEpisodeBlur.value = s.episode_blur ?? false
  editEpisodeNumbering.value = s.episode_numbering || 'tmdb'
  editSeasonsRenumbered.value = s.episode_seasons_renumbered ?? false
  editPosterBadgeShape.value = s.poster_badge_shape || 'r'
  editLogoBadgeShape.value = s.logo_badge_shape || 'r'
  editBackdropBadgeShape.value = s.backdrop_badge_shape || 'r'
  editLandscapeBadgeShape.value = s.landscape_badge_shape || 'r'
  editEpisodeBadgeShape.value = s.episode_badge_shape || 'r'
  editPosterBadgeAlpha.value = s.poster_badge_alpha ?? 80
  editLogoBadgeAlpha.value = s.logo_badge_alpha ?? 80
  editBackdropBadgeAlpha.value = s.backdrop_badge_alpha ?? 80
  editLandscapeBadgeAlpha.value = s.landscape_badge_alpha ?? 80
  editEpisodeBadgeAlpha.value = s.episode_badge_alpha ?? 80
  editColors.value = { ...s.colours }
}

function setColor(sourceKey: string, attr: keyof SourceColors, value: string) {
  const cur = { ...editColors.value[sourceKey] }
  if (value === '') delete cur[attr]
  else cur[attr] = value
  editColors.value = { ...editColors.value, [sourceKey]: cur }
}

function borderEnabled(sourceKey: string): boolean {
  return !!(editColors.value[sourceKey]?.border)
}

function toggleBorder(sourceKey: string, on: boolean) {
  if (on) {
    setColor(sourceKey, 'border', editColors.value[sourceKey]?.border || '#ffffff')
  } else {
    setColor(sourceKey, 'border', '')
  }
}
const currentSettings = ref<RenderSettings>(props.settings)
const saving = ref(false)
const error = ref('')
const { active: showCheck, flash: flashSaved } = useSavedFlash()
let syncing = false

function editsSnapshot() {
  return {
    artwork_order: normalizeArtworkOrder(editArtworkOrder.value),
    original_lang_first: editOriginalLangFirst.value,
    kitsu_mal_round: editKitsuMalRound.value,
    title_logo: editTitleLogo.value,
    title_logo_position: editTitleLogoPosition.value,
    title_logo_size: coerceTitleLogoSize(editTitleLogoSize.value),
    title_logo_kitsu_mal: editTitleLogoKitsuMal.value,
    lang: editLang.value,
    textless: editTextless.value,
    ratings_order: editRatingsOrder.value.join(','),
    ratings_exclude: editRatingsExclude.value.join(','),
    poster_layout: layoutToJSON(editPosterLayout.value),
    poster_badge_style: editPosterBadgeStyle.value,
    logo_badge_style: editLogoBadgeStyle.value,
    backdrop_badge_style: editBackdropBadgeStyle.value,
    landscape_badge_style: editLandscapeBadgeStyle.value,
    poster_label_style: editPosterLabelStyle.value,
    logo_label_style: editLogoLabelStyle.value,
    backdrop_label_style: editBackdropLabelStyle.value,
    landscape_label_style: editLandscapeLabelStyle.value,
    poster_fit: editPosterFit.value,
    poster_text_size: editPosterTextSize.value,
    logo_text_size: editLogoTextSize.value,
    backdrop_text_size: editBackdropTextSize.value,
    landscape_text_size: editLandscapeTextSize.value,
    poster_badge_width: editPosterBadgeWidth.value,
    poster_badge_height: editPosterBadgeHeight.value,
    logo_badge_width: editLogoBadgeWidth.value,
    logo_badge_height: editLogoBadgeHeight.value,
    backdrop_badge_width: editBackdropBadgeWidth.value,
    landscape_badge_width: editLandscapeBadgeWidth.value,
    backdrop_badge_height: editBackdropBadgeHeight.value,
    landscape_badge_height: editLandscapeBadgeHeight.value,
    poster_logo_size: editPosterLogoSize.value,
    logo_logo_size: editLogoLogoSize.value,
    backdrop_logo_size: editBackdropLogoSize.value,
    landscape_logo_size: editLandscapeLogoSize.value,
    logo_layout: layoutToJSON(editLogoLayout.value),
    backdrop_layout: layoutToJSON(editBackdropLayout.value),
    landscape_layout: layoutToJSON(editLandscapeLayout.value),
    backdrop_edge_inset_x: editBackdropEdgeInsetX.value,
    landscape_edge_inset_x: editLandscapeEdgeInsetX.value,
    backdrop_edge_inset_y: editBackdropEdgeInsetY.value,
    landscape_edge_inset_y: editLandscapeEdgeInsetY.value,
    episode_badge_style: editEpisodeBadgeStyle.value,
    episode_label_style: editEpisodeLabelStyle.value,
    episode_text_size: editEpisodeTextSize.value,
      episode_badge_width: editEpisodeBadgeWidth.value,
      episode_badge_height: editEpisodeBadgeHeight.value,
    episode_logo_size: editEpisodeLogoSize.value,
    episode_layout: layoutToJSON(editEpisodeLayout.value),
    episode_blur: editEpisodeBlur.value,
    episode_numbering: editEpisodeNumbering.value,
    episode_seasons_renumbered: savedSeasonsRenumbered(),
    poster_badge_shape: editPosterBadgeShape.value,
    logo_badge_shape: editLogoBadgeShape.value,
    backdrop_badge_shape: editBackdropBadgeShape.value,
    landscape_badge_shape: editLandscapeBadgeShape.value,
    episode_badge_shape: editEpisodeBadgeShape.value,
    poster_badge_alpha: editPosterBadgeAlpha.value,
    logo_badge_alpha: editLogoBadgeAlpha.value,
    backdrop_badge_alpha: editBackdropBadgeAlpha.value,
    landscape_badge_alpha: editLandscapeBadgeAlpha.value,
    episode_badge_alpha: editEpisodeBadgeAlpha.value,
    colours: editColors.value,
  }
}



function settingsSnapshot(s: RenderSettings) {
  return {
    artwork_order: normalizeArtworkOrder(artworkOrderOf(s)),
    original_lang_first: s.original_lang_first ?? false,
    kitsu_mal_round: s.kitsu_mal_round ?? 'top',
    title_logo: s.title_logo ?? false,
    title_logo_position: s.title_logo_position ?? 'auto',
    title_logo_size: coerceTitleLogoSize(s.title_logo_size ?? 70),
    title_logo_kitsu_mal: s.title_logo_kitsu_mal ?? false,
    lang: s.lang || 'en',
    textless: s.textless,
    ratings_order: parseRatingsOrder(s.ratings_order).join(','),
    ratings_exclude: parseRatingsExclude(s.ratings_exclude).join(','),
    poster_layout: layoutToJSON(parseLayout(s.poster_layout, 'poster')),
    poster_badge_style: normalizePosterBadgeStyle(s.poster_badge_style),
    logo_badge_style: s.logo_badge_style || 'v',
    backdrop_badge_style: s.backdrop_badge_style || 'v',
    landscape_badge_style: s.landscape_badge_style || 'v',
    poster_label_style: s.poster_label_style || 'o',
    logo_label_style: s.logo_label_style || 'o',
    backdrop_label_style: s.backdrop_label_style || 'o',
    landscape_label_style: s.landscape_label_style || 'o',
    poster_fit: s.poster_fit || 'native',
    poster_text_size: s.poster_text_size ?? 100,
    logo_text_size: s.logo_text_size ?? 100,
    backdrop_text_size: s.backdrop_text_size ?? 100,
    landscape_text_size: s.landscape_text_size ?? 100,
    poster_badge_width: s.poster_badge_width ?? 100,
    poster_badge_height: s.poster_badge_height ?? 100,
    logo_badge_width: s.logo_badge_width ?? 100,
    logo_badge_height: s.logo_badge_height ?? 100,
    backdrop_badge_width: s.backdrop_badge_width ?? 100,
    landscape_badge_width: s.landscape_badge_width ?? 100,
    backdrop_badge_height: s.backdrop_badge_height ?? 100,
    landscape_badge_height: s.landscape_badge_height ?? 100,
    poster_logo_size: s.poster_logo_size ?? 100,
    logo_logo_size: s.logo_logo_size ?? 100,
    backdrop_logo_size: s.backdrop_logo_size ?? 100,
    landscape_logo_size: s.landscape_logo_size ?? 100,
    logo_layout: layoutToJSON(parseLayout(s.logo_layout, 'logo')),
    backdrop_layout: layoutToJSON(parseLayout(s.backdrop_layout, 'backdrop')),
    landscape_layout: layoutToJSON(parseLayout(s.landscape_layout, 'landscape')),
    backdrop_edge_inset_x: s.backdrop_edge_inset_x ?? 0,
    landscape_edge_inset_x: s.landscape_edge_inset_x ?? 0,
    backdrop_edge_inset_y: s.backdrop_edge_inset_y ?? 0,
    landscape_edge_inset_y: s.landscape_edge_inset_y ?? 0,
    episode_badge_style: s.episode_badge_style || 'v',
    episode_label_style: s.episode_label_style || 'o',
    episode_text_size: s.episode_text_size ?? 100,
    episode_badge_width: s.episode_badge_width ?? 100,
    episode_badge_height: s.episode_badge_height ?? 100,
    episode_logo_size: s.episode_logo_size ?? 100,
    episode_layout: layoutToJSON(parseLayout(s.episode_layout, 'episode')),
    episode_blur: s.episode_blur ?? false,
    episode_numbering: s.episode_numbering || 'tmdb',
    episode_seasons_renumbered: (s.episode_seasons_renumbered ?? false) && (s.episode_numbering || 'tmdb').startsWith('tvdb-'),
    poster_badge_shape: s.poster_badge_shape || 'r',
    logo_badge_shape: s.logo_badge_shape || 'r',
    backdrop_badge_shape: s.backdrop_badge_shape || 'r',
    landscape_badge_shape: s.landscape_badge_shape || 'r',
    episode_badge_shape: s.episode_badge_shape || 'r',
    poster_badge_alpha: s.poster_badge_alpha ?? 80,
    logo_badge_alpha: s.logo_badge_alpha ?? 80,
    backdrop_badge_alpha: s.backdrop_badge_alpha ?? 80,
    landscape_badge_alpha: s.landscape_badge_alpha ?? 80,
    episode_badge_alpha: s.episode_badge_alpha ?? 80,
    colours: s.colours ?? {},
  }
}

const dirty = computed(() => JSON.stringify(editsSnapshot()) !== JSON.stringify(settingsSnapshot(currentSettings.value)))

watch(() => props.settings, (s) => {
  syncing = true
  const before = JSON.stringify(editsSnapshot())
  currentSettings.value = s
  applySettings(s)
  nextTick(() => {
    syncing = false
    // External settings updates (react-query refetch, post-save reload) are
    // applied while `syncing` blocks the edit watchers, so previews would
    // otherwise stay on their stale render. Refresh them when the applied
    // values actually changed — including the Rating Colours badge gallery,
    // whose debounced watcher also bails out during `syncing`.
    if (JSON.stringify(editsSnapshot()) !== before) {
      updateAllPreviews()
      galleryParams.value = buildGalleryParams()
    }
  })
})

function revertEdits() {
  syncing = true
  const before = JSON.stringify(editsSnapshot())
  applySettings(currentSettings.value)
  nextTick(() => {
    syncing = false
    // Same rationale as the props.settings watcher: while `syncing` blocks the
    // edit watchers, the previews stay on their stale render. Refresh them when
    // reverting actually changed the edited values (discard / save failure).
    if (JSON.stringify(editsSnapshot()) !== before) {
      updateAllPreviews()
      galleryParams.value = buildGalleryParams()
    }
  })
}

// An emptied `v-model.number` input yields '' (and a partial entry can yield a
// non-integer); the backend types edge insets as a required i32, so send a clean,
// clamped integer to avoid a 400 mid-edit. Matches the server's 0–50 clamp.
function coerceInset(value: number | ''): number {
  const n = Number(value)
  return Number.isFinite(n) ? Math.min(50, Math.max(0, Math.round(n))) : 0
}

// The title logo width is 40-90 % of the poster; an emptied number input yields ''.
function coerceTitleLogoSize(value: number): number {
  return Number.isFinite(value) ? Math.min(90, Math.max(40, Math.round(value))) : 70
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  showCheck.value = false
  try {
    const err = await props.saveSettings({
      image_source: editSource.value,
      artwork_order: normalizeArtworkOrder(editArtworkOrder.value),
      original_lang_first: editOriginalLangFirst.value,
      kitsu_mal_round: editKitsuMalRound.value,
      title_logo: editTitleLogo.value,
      title_logo_position: editTitleLogoPosition.value,
      title_logo_size: coerceTitleLogoSize(editTitleLogoSize.value),
      title_logo_kitsu_mal: editTitleLogoKitsuMal.value,
      lang: editLang.value,
      textless: editTextless.value,
        ratings_order: editRatingsOrder.value.join(','),
      ratings_exclude: editRatingsExclude.value.join(','),
      poster_layout: JSON.parse(JSON.stringify(editPosterLayout.value)),
          poster_badge_style: editPosterBadgeStyle.value,
      logo_badge_style: editLogoBadgeStyle.value,
      backdrop_badge_style: editBackdropBadgeStyle.value,
      landscape_badge_style: editLandscapeBadgeStyle.value,
      poster_label_style: editPosterLabelStyle.value,
      logo_label_style: editLogoLabelStyle.value,
      backdrop_label_style: editBackdropLabelStyle.value,
      landscape_label_style: editLandscapeLabelStyle.value,
      poster_fit: editPosterFit.value,
      poster_text_size: editPosterTextSize.value,
      logo_text_size: editLogoTextSize.value,
      backdrop_text_size: editBackdropTextSize.value,
      landscape_text_size: editLandscapeTextSize.value,
      poster_badge_width: editPosterBadgeWidth.value,
      poster_badge_height: editPosterBadgeHeight.value,
      logo_badge_width: editLogoBadgeWidth.value,
      logo_badge_height: editLogoBadgeHeight.value,
      backdrop_badge_width: editBackdropBadgeWidth.value,
      landscape_badge_width: editLandscapeBadgeWidth.value,
      backdrop_badge_height: editBackdropBadgeHeight.value,
      landscape_badge_height: editLandscapeBadgeHeight.value,
      poster_logo_size: editPosterLogoSize.value,
      logo_logo_size: editLogoLogoSize.value,
      backdrop_logo_size: editBackdropLogoSize.value,
      landscape_logo_size: editLandscapeLogoSize.value,
      logo_layout: JSON.parse(JSON.stringify(editLogoLayout.value)),
      backdrop_layout: JSON.parse(JSON.stringify(editBackdropLayout.value)),
      landscape_layout: JSON.parse(JSON.stringify(editLandscapeLayout.value)),
      backdrop_edge_inset_x: coerceInset(editBackdropEdgeInsetX.value),
      landscape_edge_inset_x: coerceInset(editLandscapeEdgeInsetX.value),
      backdrop_edge_inset_y: coerceInset(editBackdropEdgeInsetY.value),
      landscape_edge_inset_y: coerceInset(editLandscapeEdgeInsetY.value),
        episode_badge_style: editEpisodeBadgeStyle.value,
      episode_label_style: editEpisodeLabelStyle.value,
      episode_text_size: editEpisodeTextSize.value,
    episode_badge_width: editEpisodeBadgeWidth.value,
    episode_badge_height: editEpisodeBadgeHeight.value,
      episode_logo_size: editEpisodeLogoSize.value,
      episode_layout: JSON.parse(JSON.stringify(editEpisodeLayout.value)),
      episode_blur: editEpisodeBlur.value,
      episode_numbering: editEpisodeNumbering.value,
      episode_seasons_renumbered: savedSeasonsRenumbered(),
      poster_badge_shape: editPosterBadgeShape.value,
      logo_badge_shape: editLogoBadgeShape.value,
      backdrop_badge_shape: editBackdropBadgeShape.value,
      landscape_badge_shape: editLandscapeBadgeShape.value,
      episode_badge_shape: editEpisodeBadgeShape.value,
      poster_badge_alpha: editPosterBadgeAlpha.value,
      logo_badge_alpha: editLogoBadgeAlpha.value,
      backdrop_badge_alpha: editBackdropBadgeAlpha.value,
      landscape_badge_alpha: editLandscapeBadgeAlpha.value,
      episode_badge_alpha: editEpisodeBadgeAlpha.value,
      colours: editColors.value,
    })
    if (err) {
      // Keep the edits: reverting threw away every unsaved change on every
      // tab, so the user couldn't fix the one bad value and retry.
      error.value = err
    } else {
      const updated = await props.loadSettings()
      if (updated) {
        syncing = true
        currentSettings.value = updated
        applySettings(updated)
        nextTick(() => { syncing = false })
      }
      flashSaved()
    }
  } catch {
    error.value = 'Failed to save'
  } finally {
    saving.value = false
  }
}

function discard() {
  error.value = ''
  revertEdits()
}

defineExpose({ save, discard, dirty, saving, showCheck, error })

async function handleReset() {
  if (!props.resetSettings) return
  saving.value = true
  error.value = ''
  showCheck.value = false
  try {
    const ok = await props.resetSettings()
    if (ok) {
      // Show the reset values (the result used to be thrown away).
      const updated = await props.loadSettings()
      if (updated) {
        syncing = true
        currentSettings.value = updated
        applySettings(updated)
        nextTick(() => { syncing = false })
      }
      flashSaved()
    } else {
      error.value = 'Failed to reset'
    }
  } catch {
    error.value = 'Failed to reset'
  } finally {
    saving.value = false
  }
}

// --- Preview state for poster, logo, backdrop, landscape, episode ---
interface PreviewState {
  src: string
  loading: boolean
  error: boolean
  size: { w: number; h: number } | null
  generation: number
}

function makePreviewState(): PreviewState {
  return { src: '', loading: false, error: false, size: null, generation: 0 }
}

// The preview <img> loaded (size null when it reports no dimensions) or failed.
function onPreviewLoad(state: PreviewState, size: { w: number; h: number } | null) {
  if (size) state.size = size
  state.loading = false
  state.error = false
}

function onPreviewError(state: PreviewState) {
  state.loading = false
  state.error = true
}

const posterPreview = ref<PreviewState>(makePreviewState())
const logoPreview = ref<PreviewState>(makePreviewState())
const backdropPreview = ref<PreviewState>(makePreviewState())
const landscapePreview = ref<PreviewState>(makePreviewState())
const episodePreview = ref<PreviewState>(makePreviewState())

async function fetchPreviewImage(
  state: PreviewState,
  fetcher: () => Promise<Response>,
) {
  state.loading = true
  state.error = false
  const generation = ++state.generation

  try {
    const res = await fetcher()
    if (generation !== state.generation) return
    if (!res.ok) {
      state.error = true
      state.loading = false
      return
    }
    const blob = await res.blob()
    if (generation !== state.generation) return
    if (state.src) URL.revokeObjectURL(state.src)
    state.src = URL.createObjectURL(blob)
  } catch {
    if (generation === state.generation) {
      state.error = true
      state.loading = false
    }
  }
}

let posterPreviewTimer: ReturnType<typeof setTimeout> | null = null
let logoPreviewTimer: ReturnType<typeof setTimeout> | null = null
let backdropPreviewTimer: ReturnType<typeof setTimeout> | null = null
let landscapePreviewTimer: ReturnType<typeof setTimeout> | null = null
let episodePreviewTimer: ReturnType<typeof setTimeout> | null = null

function updatePosterPreview() {
  void fetchPreviewImage(posterPreview.value, () => props.fetchPreview('poster', {
    ratingsLimit: posterTotal.value,
    ratingsOrder: editRatingsOrder.value.join(','),
    ratingsExclude: editRatingsExclude.value.join(','),
    badgeStyle: editPosterBadgeStyle.value,
    labelStyle: editPosterLabelStyle.value,
    badgeDirection: 'd',
    textSize: editPosterTextSize.value,
    layout: layoutToJSON(editPosterLayout.value),
    badgeShape: editPosterBadgeShape.value,
    badgeAlpha: editPosterBadgeAlpha.value,
    posterFit: editPosterFit.value,
    logoSize: editPosterLogoSize.value,
    badgeWidth: editPosterBadgeWidth.value,
    badgeHeight: editPosterBadgeHeight.value,
    colours: editColors.value,
  }))
}

function updateLogoPreview() {
  void fetchPreviewImage(logoPreview.value, () => props.fetchPreview('logo', {
    ratingsLimit: logoTotal.value,
    ratingsOrder: editRatingsOrder.value.join(','),
    ratingsExclude: editRatingsExclude.value.join(','),
    badgeStyle: editLogoBadgeStyle.value,
    labelStyle: editLogoLabelStyle.value,
    textSize: editLogoTextSize.value,
    layout: layoutToJSON(editLogoLayout.value),
    badgeShape: editLogoBadgeShape.value,
    badgeAlpha: editLogoBadgeAlpha.value,
    logoSize: editLogoLogoSize.value,
    badgeWidth: editLogoBadgeWidth.value,
    badgeHeight: editLogoBadgeHeight.value,
    colours: editColors.value,
  }))
}

function updateBackdropPreview() {
  void fetchPreviewImage(backdropPreview.value, () => props.fetchPreview('backdrop', {
    ratingsLimit: backdropTotal.value,
    ratingsOrder: editRatingsOrder.value.join(','),
    ratingsExclude: editRatingsExclude.value.join(','),
    badgeStyle: editBackdropBadgeStyle.value,
    labelStyle: editBackdropLabelStyle.value,
    badgeDirection: 'd',
    textSize: editBackdropTextSize.value,
    layout: layoutToJSON(editBackdropLayout.value),
    badgeShape: editBackdropBadgeShape.value,
    badgeAlpha: editBackdropBadgeAlpha.value,
    edgeInsetX: coerceInset(editBackdropEdgeInsetX.value),
    edgeInsetY: coerceInset(editBackdropEdgeInsetY.value),
    logoSize: editBackdropLogoSize.value,
    badgeWidth: editBackdropBadgeWidth.value,
    badgeHeight: editBackdropBadgeHeight.value,
    colours: editColors.value,
  }))
}
function updateLandscapePreview() {
  void fetchPreviewImage(landscapePreview.value, () => props.fetchPreview('landscape', {
    ratingsLimit: landscapeTotal.value,
    ratingsOrder: editRatingsOrder.value.join(','),
    ratingsExclude: editRatingsExclude.value.join(','),
    badgeStyle: editLandscapeBadgeStyle.value,
    labelStyle: editLandscapeLabelStyle.value,
    badgeDirection: 'd',
    textSize: editLandscapeTextSize.value,
    layout: layoutToJSON(editLandscapeLayout.value),
    badgeShape: editLandscapeBadgeShape.value,
    badgeAlpha: editLandscapeBadgeAlpha.value,
    edgeInsetX: coerceInset(editLandscapeEdgeInsetX.value),
    edgeInsetY: coerceInset(editLandscapeEdgeInsetY.value),
    logoSize: editLandscapeLogoSize.value,
    badgeWidth: editLandscapeBadgeWidth.value,
    badgeHeight: editLandscapeBadgeHeight.value,
    colours: editColors.value,
  }))
}

function updateEpisodePreview() {
  void fetchPreviewImage(episodePreview.value, () => props.fetchPreview('episode', {
    ratingsLimit: episodeTotal.value,
    ratingsOrder: editRatingsOrder.value.join(','),
    ratingsExclude: editRatingsExclude.value.join(','),
    badgeStyle: editEpisodeBadgeStyle.value,
    labelStyle: editEpisodeLabelStyle.value,
    badgeDirection: 'd',
    textSize: editEpisodeTextSize.value,
    layout: layoutToJSON(editEpisodeLayout.value),
    badgeShape: editEpisodeBadgeShape.value,
    badgeAlpha: editEpisodeBadgeAlpha.value,
    blur: editEpisodeBlur.value,
    logoSize: editEpisodeLogoSize.value,
    badgeWidth: editEpisodeBadgeWidth.value,
    badgeHeight: editEpisodeBadgeHeight.value,
    colours: editColors.value,
  }))
}

function updateAllPreviews() {
  updatePosterPreview()
  updateLogoPreview()
  updateBackdropPreview()
  updateLandscapePreview()
  updateEpisodePreview()
}

// Global settings: refresh all previews (order and exclude affect every type)
watch([editRatingsOrder, editRatingsExclude, editColors], () => {
  if (syncing) return
  if (posterPreviewTimer) clearTimeout(posterPreviewTimer)
  if (logoPreviewTimer) clearTimeout(logoPreviewTimer)
  if (backdropPreviewTimer) clearTimeout(backdropPreviewTimer)
  if (landscapePreviewTimer) clearTimeout(landscapePreviewTimer)
  if (episodePreviewTimer) clearTimeout(episodePreviewTimer)
  posterPreviewTimer = setTimeout(updatePosterPreview, 500)
  logoPreviewTimer = setTimeout(updateLogoPreview, 500)
  backdropPreviewTimer = setTimeout(updateBackdropPreview, 500)
  landscapePreviewTimer = setTimeout(updateLandscapePreview, 500)
  episodePreviewTimer = setTimeout(updateEpisodePreview, 500)
}, { deep: true })

// Poster-only settings
watch([editPosterLayout, editPosterBadgeStyle, editPosterLabelStyle, editPosterFit, editPosterTextSize, editPosterBadgeWidth, editPosterBadgeHeight, editPosterLogoSize, editPosterBadgeShape, editPosterBadgeAlpha], () => {
  if (syncing) return
  if (posterPreviewTimer) clearTimeout(posterPreviewTimer)
  posterPreviewTimer = setTimeout(updatePosterPreview, 500)
})

// Logo-only settings
watch([editLogoLayout, editLogoBadgeStyle, editLogoLabelStyle, editLogoTextSize, editLogoBadgeWidth, editLogoBadgeHeight, editLogoLogoSize, editLogoBadgeShape, editLogoBadgeAlpha], () => {
  if (syncing) return
  if (logoPreviewTimer) clearTimeout(logoPreviewTimer)
  logoPreviewTimer = setTimeout(updateLogoPreview, 500)
})

// Backdrop-only settings
watch([editBackdropLayout, editBackdropBadgeStyle, editBackdropLabelStyle, editBackdropTextSize, editBackdropBadgeWidth, editBackdropBadgeHeight, editBackdropLogoSize, editBackdropEdgeInsetX, editBackdropEdgeInsetY, editBackdropBadgeShape, editBackdropBadgeAlpha], () => {
  if (syncing) return
  if (backdropPreviewTimer) clearTimeout(backdropPreviewTimer)
  backdropPreviewTimer = setTimeout(updateBackdropPreview, 500)
})
// Landscape-only settings
watch([editLandscapeLayout, editLandscapeBadgeStyle, editLandscapeLabelStyle, editLandscapeTextSize, editLandscapeBadgeWidth, editLandscapeBadgeHeight, editLandscapeLogoSize, editLandscapeEdgeInsetX, editLandscapeEdgeInsetY, editLandscapeBadgeShape, editLandscapeBadgeAlpha], () => {
  if (syncing) return
  if (landscapePreviewTimer) clearTimeout(landscapePreviewTimer)
  landscapePreviewTimer = setTimeout(updateLandscapePreview, 500)
})

// Episode-only settings
watch([editEpisodeLayout, editEpisodeBadgeStyle, editEpisodeLabelStyle, editEpisodeTextSize, editEpisodeBadgeWidth, editEpisodeBadgeHeight, editEpisodeLogoSize, editEpisodeBlur, editEpisodeBadgeShape, editEpisodeBadgeAlpha], () => {
  if (syncing) return
  if (episodePreviewTimer) clearTimeout(episodePreviewTimer)
  episodePreviewTimer = setTimeout(updateEpisodePreview, 500)
})

// Initial preview on mount
updateAllPreviews()

// The badge previews in the "Rating Colours" rows mirror the poster preview's
// render params (colours, alpha, shape, label style, order) so live, unsaved
// changes show up there too. The serialised params are debounced so dragging a
// colour picker doesn't trigger a reload per event.
const galleryParams = ref<Record<string, string>>({})
let galleryTimer: ReturnType<typeof setTimeout> | null = null

function buildGalleryParams(): Record<string, string> {
  const p: Record<string, string> = {
    ratings_order: editRatingsOrder.value.join(','),
    ratings_exclude: editRatingsExclude.value.join(','),
    ratings_limit: String(posterTotal.value),
    badge_alpha: String(editPosterBadgeAlpha.value),
    badge_shape: editPosterBadgeShape.value,
    label_style: editPosterLabelStyle.value,
  }
  const colors = colorsQuery(editColors.value)
  if (colors) p.colours = colors
  return p
}

galleryParams.value = buildGalleryParams()

watch([editRatingsOrder, editRatingsExclude, editPosterLayout, editPosterBadgeAlpha, editPosterBadgeShape, editPosterLabelStyle, editColors], () => {
  if (syncing) return
  if (galleryTimer) clearTimeout(galleryTimer)
  galleryTimer = setTimeout(() => {
    galleryParams.value = buildGalleryParams()
  }, 300)
}, { deep: true })

function badgeParams(sourceKey: string, value: string): Record<string, string> {
  return { source: sourceKey, value, ...galleryParams.value }
}

// The badge API resolves source logos by their base key ("rt"/"rta"); the
// Rating Colours rows use one row per RT logo variant (rt_cf, rt_pos, …), so
// the variant key must be mapped back to the base key for the URL.
function baseSourceKey(row: { key: string }): string {
  if (row.key.startsWith('rta_')) return 'rta'
  if (row.key.startsWith('rt_')) return 'rt'
  return row.key
}

// Badge sample to show in a "Rating Colours" row. Rotten Tomatoes rows are one
// per logo variant (rt_cf, rt_pos, …), so each row shows only the sample whose
// label matches the variant named in its row label ("… · Certified Fresh" etc.)
// — e.g. the rt_cf row renders just the Certified Fresh badge. Non-RT rows have
// a single sample and are returned unchanged.
function badgeSamplesForRow(row: { key: string; label: string }): { value: string; label: string }[] {
  const base = row.key.startsWith('rta_') ? 'rta' : row.key.startsWith('rt_') ? 'rt' : row.key
  const samples = SOURCE_BADGE_SAMPLES[base] ?? []
  if (samples.length <= 1) return samples
  const variant = row.label.split(' · ').pop() ?? ''
  const match = samples.find(s => s.label.endsWith(`· ${variant}`))
  return match ? [match] : [samples[0]!]
}

// Close any open native colour picker when the user clicks outside it.
function onDocumentClick(e: MouseEvent) {
  const target = e.target as HTMLElement | null
  if (!target || target.closest('input[type="color"]')) return
  document.querySelectorAll('input[type="color"]').forEach((el) => (el as HTMLInputElement).blur())
}

onMounted(() => document.addEventListener('click', onDocumentClick))

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  if (galleryTimer) clearTimeout(galleryTimer)
  if (posterPreviewTimer) clearTimeout(posterPreviewTimer)
  if (logoPreviewTimer) clearTimeout(logoPreviewTimer)
  if (backdropPreviewTimer) clearTimeout(backdropPreviewTimer)
  if (landscapePreviewTimer) clearTimeout(landscapePreviewTimer)
  if (episodePreviewTimer) clearTimeout(episodePreviewTimer)
  if (posterPreview.value.src) URL.revokeObjectURL(posterPreview.value.src)
  if (logoPreview.value.src) URL.revokeObjectURL(logoPreview.value.src)
  if (backdropPreview.value.src) URL.revokeObjectURL(backdropPreview.value.src)
  if (landscapePreview.value.src) URL.revokeObjectURL(landscapePreview.value.src)
  if (episodePreview.value.src) URL.revokeObjectURL(episodePreview.value.src)
})

const inputId = (name: string) => props.uid ? `${name}-${props.uid}` : name

function isExcluded(key: string): boolean {
  return editRatingsExclude.value.includes(key)
}

function toggleExclude(key: string, checked: boolean) {
  const set = new Set(editRatingsExclude.value)
  if (checked) set.add(key)
  else set.delete(key)
  // Keep canonical source order so the saved value is stable regardless of click order.
  editRatingsExclude.value = ALL_RATING_SOURCES.map(s => s.key).filter(k => set.has(k))
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="showActions !== false" class="flex flex-wrap items-center gap-3">
      <span v-if="showCheck" class="flex items-center gap-1.5 text-sm text-green-500">
        <Check class="size-4" />
        Saved
      </span>
      <span v-if="error" class="text-sm text-destructive">{{ error }}</span>
      <Button size="sm" :disabled="saving" data-testid="save-settings-button" @click="save">
        <Loader2 v-if="saving" class="size-4 animate-spin mr-1" />
        Save
      </Button>
      <Button v-if="dirty" variant="outline" size="sm" :disabled="saving" data-testid="discard-settings-button" @click="discard">
        Discard changes
      </Button>
      <Button
        v-if="resetSettings && !currentSettings.is_default"
        variant="outline"
        size="sm"
        :disabled="saving"
        @click="handleReset"
      >
        Reset to defaults
      </Button>
    </div>

    <Tabs v-model="activeTab" :unmount-on-hide="false">
      <TabsList class="h-auto flex-wrap">
        <TabsTrigger value="image-settings" data-testid="form-tab-image-settings">Image Settings</TabsTrigger>
        <TabsTrigger value="rating-order" data-testid="form-tab-rating-order">Rating Order</TabsTrigger>
        <TabsTrigger value="rating-colours" data-testid="form-tab-rating-colours">Rating Colours</TabsTrigger>
        <TabsTrigger value="poster" data-testid="form-tab-poster">Poster</TabsTrigger>
        <TabsTrigger value="logo" data-testid="form-tab-logo">Logo</TabsTrigger>
        <TabsTrigger value="backdrop" data-testid="form-tab-backdrop">Backdrop</TabsTrigger>
        <TabsTrigger value="landscape" data-testid="form-tab-landscape">Landscape</TabsTrigger>
        <TabsTrigger value="episode" data-testid="form-tab-episode">Episode</TabsTrigger>
      </TabsList>

      <TabsContent value="image-settings" class="mt-3">
        <div class="rounded-md border p-4 space-y-3">
          <div class="flex items-center gap-2">
            <p class="text-sm font-semibold">Image Settings</p>
            <span
              v-if="resetSettings && currentSettings.is_default"
              class="text-xs bg-secondary text-secondary-foreground px-2 py-0.5 rounded"
            >
              Using defaults
            </span>
          </div>
          <p class="text-xs text-muted-foreground" data-testid="image-settings-hint">
            Shared by every image type: the language images are picked in, which sites the artwork comes from and in
            which order, and textless posters with the title's logo.
          </p>

    <!-- Image Settings: Language (always visible) -->
    <div class="space-y-1">
      <div class="flex items-center gap-3">
        <Label :for="inputId('lang')">Language</Label>
        <Select
          :model-value="editLang"
          @update:model-value="editLang = $event as string"
        >
          <SelectTrigger :id="inputId('lang')" class="max-w-50" data-testid="lang-select">
            <SelectValue placeholder="Select language" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="lang in LANGUAGES" :key="lang.code" :value="lang.code">
              {{ lang.code }} - {{ lang.name }}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>
      <p class="text-xs text-muted-foreground">Best effort — falls back to English if unavailable.</p>
    </div>

    <!-- Artwork sources: which site an image comes from, in which order -->
    <ArtworkSourcesList
      v-model="editArtworkOrder"
      :fanart-available="!!currentSettings.fanart_available"
      :tvdb-available="!!currentSettings.tvdb_available"
    />

    <div class="space-y-1">
      <div class="flex items-center gap-2">
        <Checkbox
          :id="inputId('original-lang-first')"
          :model-value="editOriginalLangFirst"
          data-testid="original-lang-first-checkbox"
          @update:model-value="(v) => editOriginalLangFirst = !!v"
        />
        <Label :for="inputId('original-lang-first')">Original language before English</Label>
        <InfoTip label="More about the language order" testid="original-lang-first-info">
          <p>Posters and logos: your language, then the title's original language, then English. Off: your language, English, original language.</p>
        </InfoTip>
      </div>
    </div>

    <div v-if="animeSourceOn" class="space-y-1" data-testid="kitsu-mal-round">
      <div class="flex flex-wrap items-center gap-2">
        <Label :for="inputId('kitsu-mal-round')">Kitsu / MAL language rounds</Label>
        <Select
          :model-value="editKitsuMalRound"
          @update:model-value="editKitsuMalRound = $event as 'top' | 'all' | 'last'"
        >
          <SelectTrigger :id="inputId('kitsu-mal-round')" class="w-72" data-testid="kitsu-mal-round-select">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="top">First round only when ranked first</SelectItem>
            <SelectItem value="all">Every round, wherever ranked</SelectItem>
            <SelectItem value="last">Last round only</SelectItem>
          </SelectContent>
        </Select>
        <InfoTip label="More about Kitsu and MAL language rounds" testid="kitsu-mal-round-info">
          <p>Kitsu and MAL posters have no language tag, so they cannot be matched to your language. Ranked first, they win whenever they have a poster. Below TMDB, Fanart.tv, or TheTVDB they wait for the last round, so a poster in your language from those sources wins. "Every round" lets them compete in each round at their list position; "Last round only" always puts them behind any language match.</p>
        </InfoTip>
      </div>
    </div>

    <div class="space-y-3">
      <div class="flex items-center gap-2">
        <Checkbox
          :id="inputId('textless')"
          :model-value="editTextless"
          data-testid="textless-checkbox"
          @update:model-value="(v) => editTextless = !!v"
        />
        <Label :for="inputId('textless')">Prefer textless posters</Label>
        <InfoTip label="More about textless posters" testid="textless-info">
          <p>Every source is asked for a poster without text first; a poster with text is only used when none has one. A request never fails because of it.</p>
          <p>Kitsu and MAL don't mark whether a poster has text. With the text check service running, OpenPosterDB checks their posters automatically, but stylised or very small titles may be missed.</p>
        </InfoTip>
      </div>
      <div v-if="currentSettings.text_check" class="pl-6 space-y-0.5 text-xs" data-testid="text-check-status">
        <p v-if="!currentSettings.text_check.enabled" class="text-muted-foreground" data-testid="text-check-off">
          Text check service: not configured. Kitsu/MAL posters are not checked for text.
        </p>
        <p v-else-if="!currentSettings.text_check.reachable" class="text-amber-600 dark:text-amber-500" data-testid="text-check-down">
          Text check service: not reachable. Kitsu/MAL posters are treated as unchecked.
        </p>
        <p v-else class="text-muted-foreground" data-testid="text-check-up">
          Text check service: running, AnimeText {{ currentSettings.text_check.animetext ? 'on' : 'off' }}.
        </p>
        <p v-if="currentSettings.text_check.enabled && currentSettings.text_check.reachable && currentSettings.text_check.outdated" class="text-amber-600 dark:text-amber-500" data-testid="text-check-outdated">
          The text check service runs a different check version than this app, so some of its results are not used. Rebuild it (<code>make up-ocr</code>).
        </p>
        <p v-if="currentSettings.text_check.enabled && currentSettings.text_check.slow" class="text-amber-600 dark:text-amber-500" data-testid="text-check-slow">
          The text check ran out of time in the last hour (OCR_MAX_SECONDS); those Kitsu/MAL posters stay unchecked. Give the OCR container more CPU.
        </p>
      </div>
      <div v-if="editTextless" class="ml-2 space-y-3 border-l pl-4" data-testid="title-logo-options">
        <div class="flex items-center gap-2">
          <Checkbox
            :id="inputId('title-logo')"
            :model-value="editTitleLogo"
            data-testid="title-logo-checkbox"
            @update:model-value="(v) => editTitleLogo = !!v"
          />
          <Label :for="inputId('title-logo')">Add title logo on textless posters</Label>
          <InfoTip label="More about the title logo" testid="title-logo-info">
            <p>The logo comes from the same sources and language order as normal logos and is only added when a textless poster was found. Auto puts it where the rating badges are not. It moves away from badges and shrinks to fit; with no room it is left out.</p>
          </InfoTip>
        </div>
        <div v-if="editTitleLogo" class="flex flex-wrap items-center gap-x-4 gap-y-2 pl-6">
          <div class="flex items-center gap-2">
            <Label :for="inputId('title-logo-position')">Position</Label>
            <Select
              :model-value="editTitleLogoPosition"
              @update:model-value="editTitleLogoPosition = $event as TitleLogoPosition"
            >
              <SelectTrigger :id="inputId('title-logo-position')" class="w-32" data-testid="title-logo-position-select">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="auto">Auto</SelectItem>
                <SelectItem value="top">Top</SelectItem>
                <SelectItem value="centre">Centre</SelectItem>
                <SelectItem value="bottom">Bottom</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div class="flex items-center gap-2">
            <Label :for="inputId('title-logo-size')">Size</Label>
            <Input
              :id="inputId('title-logo-size')"
              v-model.number="editTitleLogoSize"
              type="number"
              @change="editTitleLogoSize = coerceTitleLogoSize(editTitleLogoSize)"
              :min="40"
              :max="90"
              class="w-[80px]"
              data-testid="title-logo-size-input"
            />
            <span class="text-sm text-muted-foreground">% of width</span>
          </div>
        </div>
        <div v-if="editTitleLogo" class="flex items-center gap-2 pl-6">
          <Checkbox
            :id="inputId('title-logo-kitsu-mal')"
            :model-value="editTitleLogoKitsuMal"
            data-testid="title-logo-kitsu-mal-checkbox"
            @update:model-value="(v) => editTitleLogoKitsuMal = !!v"
          />
          <Label :for="inputId('title-logo-kitsu-mal')">Also on Kitsu/MAL posters</Label>
          <InfoTip label="More about Kitsu/MAL title logos" testid="title-logo-kitsu-mal-info">
            <p>Needs the text check service: only Kitsu/MAL posters it found free of text get the logo.</p>
          </InfoTip>
        </div>
      </div>
    </div>
        </div>
      </TabsContent>

      <TabsContent value="rating-order" class="mt-3">
        <div class="rounded-md border p-4 space-y-3">
          <p class="text-sm font-semibold">Rating Order</p>
          <p class="text-xs text-muted-foreground">Use the arrows to reorder. Higher items have priority. Use the eye to hide or show a rating source.</p>
          <RatingsOrderList
            v-model="editRatingsOrder"
            :excluded="editRatingsExclude"
            toggleable
            @toggle-exclude="(key) => toggleExclude(key, !isExcluded(key))"
          />
        </div>
      </TabsContent>

      <TabsContent value="rating-colours" class="mt-3">
        <div class="rounded-md border p-4 space-y-3">
          <p class="text-sm font-semibold">Rating Colours</p>
          <p class="text-xs text-muted-foreground">Customise each rating source's badge colours. The badge background opacity is set by the background-opacity sliders above.</p>
          <div class="space-y-1 text-xs text-muted-foreground">
            <span class="flex items-center gap-2">
              <span aria-hidden="true">-</span>
              Logo background — background behind the rating source logo
            </span>
            <span class="flex items-center gap-2">
              <span aria-hidden="true">-</span>
              Text background — background behind the rating number
            </span>
            <span class="flex items-center gap-2">
              <span aria-hidden="true">-</span>
              Border — outline around the badge (off by default)
            </span>
            <span class="flex items-center gap-2">
              <span aria-hidden="true">-</span>
              Text colour — colour of the rating number
            </span>
          </div>
          <div class="grid grid-cols-1 gap-x-4 gap-y-2">
            <div
              v-for="source in RATING_COLOR_ROWS"
              :key="source.key"
              class="flex items-start gap-2 pt-1"
            >
              <Label class="w-44 text-sm font-normal shrink-0">{{ source.label }}</Label>
              <div class="flex flex-wrap items-start gap-x-3 gap-y-2">
                <BadgeImg
                  v-for="sample in badgeSamplesForRow(source)"
                  :key="sample.value"
                  :params="badgeParams(baseSourceKey(source), sample.value)"
                  :aria-label="`${source.label} badge (${sample.label})`"
                  :title="`${source.label} badge — ${sample.label}`"
                />
              </div>
              <input
                type="color"
                :value="(editColors[source.key] && (editColors[source.key] as SourceColors).accent) || '#000000'"
                :aria-label="`${source.label} logo background`"
                :title="`${source.label} — logo background`"
                class="h-7 w-9 shrink-0 cursor-pointer rounded border border-input bg-transparent p-0.5"
                @input="setColor(source.key, 'accent', ($event.target as HTMLInputElement).value)"
              />
              <input
                type="color"
                :value="(editColors[source.key] && (editColors[source.key] as SourceColors).value) || '#000000'"
                :aria-label="`${source.label} text background`"
                :title="`${source.label} — text background`"
                class="h-7 w-9 shrink-0 cursor-pointer rounded border border-input bg-transparent p-0.5"
                @input="setColor(source.key, 'value', ($event.target as HTMLInputElement).value)"
              />
              <Checkbox
                :id="inputId(`border-${source.key}`)"
                :model-value="borderEnabled(source.key)"
                :aria-label="`${source.label} border on/off`"
                :title="`${source.label}: toggle border`"
                data-testid="border-toggle"
                @update:model-value="(v) => toggleBorder(source.key, !!v)"
              />
              <input
                type="color"
                :value="(editColors[source.key] && (editColors[source.key] as SourceColors).border) || '#ffffff'"
                :disabled="!borderEnabled(source.key)"
                :aria-label="`${source.label} border colour`"
                :title="`${source.label} border — outline around the badge`"
                class="h-7 w-9 shrink-0 cursor-pointer rounded border border-input bg-transparent p-0.5 disabled:cursor-not-allowed disabled:opacity-40"
                @input="setColor(source.key, 'border', ($event.target as HTMLInputElement).value)"
              />
              <input
                type="color"
                :value="(editColors[source.key] && (editColors[source.key] as SourceColors).text) || '#ffffff'"
                :aria-label="`${source.label} text colour`"
                :title="`${source.label} — text colour`"
                class="h-7 w-9 shrink-0 cursor-pointer rounded border border-input bg-transparent p-0.5"
                @input="setColor(source.key, 'text', ($event.target as HTMLInputElement).value)"
              />
            </div>
          </div>
        </div>
      </TabsContent>

      <TabsContent value="poster" class="mt-3">
        <KindSettingsPanel
          kind="poster"
          title="Poster"
          hint="Portrait 2:3 poster with rating badges. The artwork comes from the artwork source list; Fit decides how a poster of another shape fills the frame."
          :preview="posterPreview"
          @preview-load="onPreviewLoad(posterPreview, $event)"
          @preview-error="onPreviewError(posterPreview)"
          :uid="uid"
          :edit-layout="editPosterLayout"
          @update:edit-layout="editPosterLayout = $event"
          v-model:badge-style="editPosterBadgeStyle"
          v-model:label-style="editPosterLabelStyle"
          v-model:shape="editPosterBadgeShape"
          v-model:alpha="editPosterBadgeAlpha"
          v-model:text-size="editPosterTextSize"
          v-model:badge-width="editPosterBadgeWidth"
          v-model:badge-height="editPosterBadgeHeight"
          v-model:logo-size="editPosterLogoSize"
          v-model:fit="editPosterFit"
        />
      </TabsContent>

      <TabsContent value="logo" class="mt-3">
        <KindSettingsPanel
          kind="logo"
          title="Logo"
          hint="The title's transparent logo with rating badges, for apps that show the logo over their own background. Kitsu and MAL have no logos."
          :preview="logoPreview"
          @preview-load="onPreviewLoad(logoPreview, $event)"
          @preview-error="onPreviewError(logoPreview)"
          :uid="uid"
          :edit-layout="editLogoLayout"
          @update:edit-layout="editLogoLayout = $event"
          v-model:badge-style="editLogoBadgeStyle"
          v-model:label-style="editLogoLabelStyle"
          v-model:shape="editLogoBadgeShape"
          v-model:alpha="editLogoBadgeAlpha"
          v-model:text-size="editLogoTextSize"
          v-model:badge-width="editLogoBadgeWidth"
          v-model:badge-height="editLogoBadgeHeight"
          v-model:logo-size="editLogoLogoSize"
        />
      </TabsContent>

      <TabsContent value="backdrop" class="mt-3">
        <KindSettingsPanel
          kind="backdrop"
          title="Backdrop (movie/series)"
          hint="Wide 16:9 background with rating badges. Prefers a backdrop without text, so apps can show their own title over it."
          :preview="backdropPreview"
          @preview-load="onPreviewLoad(backdropPreview, $event)"
          @preview-error="onPreviewError(backdropPreview)"
          :uid="uid"
          :edit-layout="editBackdropLayout"
          @update:edit-layout="editBackdropLayout = $event"
          v-model:badge-style="editBackdropBadgeStyle"
          v-model:label-style="editBackdropLabelStyle"
          v-model:shape="editBackdropBadgeShape"
          v-model:alpha="editBackdropBadgeAlpha"
          v-model:text-size="editBackdropTextSize"
          v-model:badge-width="editBackdropBadgeWidth"
          v-model:badge-height="editBackdropBadgeHeight"
          v-model:logo-size="editBackdropLogoSize"
          v-model:edge-inset-x="editBackdropEdgeInsetX"
          v-model:edge-inset-y="editBackdropEdgeInsetY"
        />
      </TabsContent>

      <TabsContent value="landscape" class="mt-3">
        <KindSettingsPanel
          kind="landscape"
          title="Landscape (movie/series)"
          hint="Wide image for apps that show landscape tiles without a title of their own, such as AIOMetadata's Landscape URL Pattern. Prefers a backdrop with the title written on it, otherwise uses a plain backdrop."
          :preview="landscapePreview"
          @preview-load="onPreviewLoad(landscapePreview, $event)"
          @preview-error="onPreviewError(landscapePreview)"
          :uid="uid"
          :edit-layout="editLandscapeLayout"
          @update:edit-layout="editLandscapeLayout = $event"
          v-model:badge-style="editLandscapeBadgeStyle"
          v-model:label-style="editLandscapeLabelStyle"
          v-model:shape="editLandscapeBadgeShape"
          v-model:alpha="editLandscapeBadgeAlpha"
          v-model:text-size="editLandscapeTextSize"
          v-model:badge-width="editLandscapeBadgeWidth"
          v-model:badge-height="editLandscapeBadgeHeight"
          v-model:logo-size="editLandscapeLogoSize"
          v-model:edge-inset-x="editLandscapeEdgeInsetX"
          v-model:edge-inset-y="editLandscapeEdgeInsetY"
        />
      </TabsContent>

      <TabsContent value="episode" class="mt-3">
        <KindSettingsPanel
          kind="episode"
          title="Episode"
          hint="Episode still with rating badges, from TMDB, TheTVDB, or Kitsu in the artwork source order. Blur hides spoilers."
          :preview="episodePreview"
          @preview-load="onPreviewLoad(episodePreview, $event)"
          @preview-error="onPreviewError(episodePreview)"
          :uid="uid"
          :edit-layout="editEpisodeLayout"
          @update:edit-layout="editEpisodeLayout = $event"
          v-model:badge-style="editEpisodeBadgeStyle"
          v-model:label-style="editEpisodeLabelStyle"
          v-model:shape="editEpisodeBadgeShape"
          v-model:alpha="editEpisodeBadgeAlpha"
          v-model:text-size="editEpisodeTextSize"
          v-model:badge-width="editEpisodeBadgeWidth"
          v-model:badge-height="editEpisodeBadgeHeight"
          v-model:logo-size="editEpisodeLogoSize"
          v-model:blur="editEpisodeBlur"
        />
        <div class="mt-4 space-y-3" data-testid="episode-numbering">
          <div class="flex flex-wrap items-center gap-2">
            <Label :for="inputId('episode-numbering')">Episode numbers are counted by</Label>
            <Select v-model="editEpisodeNumbering">
              <SelectTrigger :id="inputId('episode-numbering')" class="w-72" data-testid="episode-numbering-select">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="tmdb">TMDB</SelectItem>
                <SelectItem value="tvdb-default" :disabled="!currentSettings.tvdb_available">TheTVDB: Aired order</SelectItem>
                <SelectItem value="tvdb-official" :disabled="!currentSettings.tvdb_available">TheTVDB: Official order</SelectItem>
                <SelectItem value="tvdb-dvd" :disabled="!currentSettings.tvdb_available">TheTVDB: DVD order</SelectItem>
                <SelectItem value="tvdb-absolute" :disabled="!currentSettings.tvdb_available">TheTVDB: Absolute order</SelectItem>
                <SelectItem value="tvdb-alternate" :disabled="!currentSettings.tvdb_available">TheTVDB: Alternate order</SelectItem>
                <SelectItem value="tvdb-regional" :disabled="!currentSettings.tvdb_available">TheTVDB: Regional order</SelectItem>
              </SelectContent>
            </Select>
            <InfoTip label="More about episode numbers" testid="episode-numbering-info">
              <p>How the season and episode numbers in your requests are counted. Set this to the source your app or addon takes its episode list from.</p>
              <p>An episode the chosen source doesn't have is looked up in the other one by the same numbers.</p>
            </InfoTip>
          </div>
          <p v-if="!currentSettings.tvdb_available" class="text-sm text-muted-foreground" data-testid="episode-numbering-no-key">
            TheTVDB numbering needs a TheTVDB key; without one, episodes are counted by TMDB.
          </p>
          <div v-if="episodeNumberingIsTVDB" class="flex items-center gap-2">
            <Checkbox
              :id="inputId('seasons-renumbered')"
              :model-value="editSeasonsRenumbered"
              data-testid="seasons-renumbered-checkbox"
              @update:model-value="(v) => editSeasonsRenumbered = !!v"
            />
            <Label :for="inputId('seasons-renumbered')">Season numbers are renumbered</Label>
            <InfoTip label="More about renumbered seasons" testid="seasons-renumbered-info">
              <p><strong>Off:</strong> a season with exactly the requested number is used. If there is none, the season at that position is used (season 2 = the second season). Fits apps that send TheTVDB's season numbers unchanged, and most others.</p>
              <p><strong>On:</strong> for shows whose seasons TheTVDB names by year (2015, 2016, …), the requested number is always the season's position: season 3 is the third season, whatever its name. Shows without year seasons are not affected. Turn this on if your app numbers year seasons 1, 2, 3, …</p>
            </InfoTip>
          </div>
        </div>
      </TabsContent>
    </Tabs>
  </div>
</template>

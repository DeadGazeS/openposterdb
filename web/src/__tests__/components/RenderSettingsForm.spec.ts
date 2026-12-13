import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import RenderSettingsForm from '@/components/RenderSettingsForm.vue'
import type { RenderSettings } from '@/lib/settings'
import { shadcnStubs, SelectStub } from '@/__tests__/stubs'

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} as Record<string, string | undefined> }),
  useRouter: () => ({ replace: vi.fn() }),
}))

vi.mock('@/lib/api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/api')>('@/lib/api')
  return actual
})

const defaultSettings: RenderSettings = {
  image_source: 't',
  lang: 'en',
  textless: false,
  fanart_available: true,
  tvdb_available: true,
  ratings_limit: 3,
  ratings_order: 'mal,imdb,lb,rt,rta,mc,tmdb,trakt',
  ratings_exclude: '',
  poster_layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 3, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
  logo_ratings_limit: 3,
  backdrop_ratings_limit: 3,
  landscape_ratings_limit: 3,
  poster_badge_style: 'h',
  logo_badge_style: 'h',
  backdrop_badge_style: 'v',
  landscape_badge_style: 'v',
  poster_label_style: 'i',
  logo_label_style: 'i',
  backdrop_label_style: 'i',
  landscape_label_style: 'i',
  poster_badge_direction: 'd',
  poster_fit: 'native',
  poster_text_size: 100,
  logo_text_size: 100,
  backdrop_text_size: 100,
  landscape_text_size: 100,
  poster_badge_size: 100,
  poster_badge_width: 100,
  poster_badge_height: 100,
  logo_badge_size: 100,
  logo_badge_width: 100,
  logo_badge_height: 100,
  backdrop_badge_size: 100,
  landscape_badge_size: 100,
  backdrop_badge_width: 100,
  landscape_badge_width: 100,
  backdrop_badge_height: 100,
  landscape_badge_height: 100,
  poster_logo_size: 100,
  logo_logo_size: 100,
  backdrop_logo_size: 100,
  landscape_logo_size: 100,
  logo_layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 5, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
  backdrop_layout: JSON.stringify({ top: { per_row: 5, rows: 1, start: 'r' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 0, rows: 0, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
  landscape_layout: JSON.stringify({ top: { per_row: 5, rows: 1, start: 'r' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 0, rows: 0, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
  backdrop_badge_direction: 'v',
  landscape_badge_direction: 'v',
  backdrop_edge_inset_x: 0,
  landscape_edge_inset_x: 0,
  backdrop_edge_inset_y: 0,
  landscape_edge_inset_y: 0,
  episode_ratings_limit: 1,
  episode_badge_style: 'v',
  episode_label_style: 'o',
  episode_text_size: 100,
  episode_badge_size: 100,
  episode_badge_width: 100,
  episode_badge_height: 100,
  episode_logo_size: 100,
  episode_layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 1, rows: 1, start: 't' }, bottom: { per_row: 0, rows: 0, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
  episode_badge_direction: 'v',
  episode_blur: false,
  poster_badge_shape: 'r',
  logo_badge_shape: 'r',
  backdrop_badge_shape: 'r',
  landscape_badge_shape: 'r',
  episode_badge_shape: 'r',
  poster_badge_alpha: 80,
  logo_badge_alpha: 80,
  backdrop_badge_alpha: 80,
  landscape_badge_alpha: 80,
  episode_badge_alpha: 80,
  use_kitsu: true,
  use_mal: true,
  anime_artwork: 'id',
}

function makeFetchPreview() {
  return vi.fn().mockResolvedValue({
    ok: true,
    blob: () => Promise.resolve(new Blob(['fake-jpeg'], { type: 'image/jpeg' })),
  })
}

function mountForm(overrides: Partial<RenderSettings> = {}, fetchPreview = makeFetchPreview()) {
  const settings = { ...defaultSettings, ...overrides }
  return mount(RenderSettingsForm, {
    props: {
      settings,
      loadSettings: vi.fn().mockResolvedValue(settings),
      saveSettings: vi.fn().mockResolvedValue(null),
      fetchPreview,
    },
    global: {
      plugins: [createPinia()],
      stubs: shadcnStubs,
    },
  })
}

describe('RenderSettingsForm', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('renders preview section', () => {
    const wrapper = mountForm()
    expect(wrapper.text()).toContain('Poster')
    expect(wrapper.find('img[alt="Poster preview"]').exists()).toBe(true)
  })

  it('calls fetchPreview on mount', async () => {
    const fetchPreview = makeFetchPreview()
    mountForm({}, fetchPreview)
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 3,
      ratingsOrder: 'mal,imdb,lb,rt,rta,mc,tmdb,trakt,mdblist,ebert',
      badgeStyle: 'lr',
      labelStyle: 'i',
      badgeDirection: 'd',
      textSize: 100,
      layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 3, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
      badgeShape: 'r',
      badgeAlpha: 80,
      posterFit: 'native',
      logoSize: 100,
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('calls fetchPreview with correct params for custom settings', async () => {
    const fetchPreview = makeFetchPreview()
    const layout = JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 5, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] })
    mountForm({ poster_layout: layout, ratings_order: 'imdb,rt,tmdb' }, fetchPreview)
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 5,
      ratingsOrder: expect.stringContaining('imdb'),
      textSize: 100,
      layout,
      badgeShape: 'r',
      badgeAlpha: 80,
      posterFit: 'native',
      logoSize: 100,
    }))
  })

  it('sets preview src from blob after fetch', async () => {
    const wrapper = mountForm()
    await flushPromises()

    const img = wrapper.find('img[alt="Poster preview"]')
    const src = img.attributes('src')
    expect(src).toBeTruthy()
    expect(src).toContain('blob:')
  })

  it('updates preview when layout changes', async () => {
    const fetchPreview = makeFetchPreview()
    const wrapper = mountForm({}, fetchPreview)
    await flushPromises()
    fetchPreview.mockClear()

    // Change the badges-per-row for the bottom side via the layout editor
    const perRowInput = wrapper.find('[data-testid="poster-bottom-per-row"]')
    await perRowInput.setValue(5)

    // Advance past preview debounce timer
    vi.advanceTimersByTime(500)
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 5,
      textSize: 100,
      layout: expect.stringContaining('"per_row":5'),
      logoSize: expect.any(Number),
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('shows loading state while preview loads', async () => {
    // Use a fetch that never resolves to keep loading state
    const fetchPreview = vi.fn().mockReturnValue(new Promise(() => {}))
    const wrapper = mountForm({}, fetchPreview)

    // previewLoading starts true on mount (updatePreview is called)
    const spinner = wrapper.find('.animate-spin')
    expect(spinner.exists()).toBe(true)

    // Image should be hidden while loading (v-show)
    const img = wrapper.find('img[alt="Poster preview"]')
    expect(img.isVisible()).toBe(false)
  })

  it('hides loading spinner and shows image after successful fetch', async () => {
    const wrapper = mountForm()
    await flushPromises()

    // After fetch resolves, trigger image load
    const img = wrapper.find('img[alt="Poster preview"]')
    await img.trigger('load')
    await flushPromises()

    // The preview lives on the form's "Images" sub-tab. jsdom reports the
    // tabpanel as display:none regardless of the active tab, so assert on the
    // meaningful bits: the blob src is set and the loading spinner is gone.
    // All four kind previews fetch on mount now; each needs its img 'load'
    // event (jsdom never fires it) to clear its spinner.
    for (const previewImg of wrapper.findAll('img[alt*="preview"]')) {
      await previewImg.trigger('load')
    }
    await flushPromises()
    expect(img.attributes('src')).toBeTruthy()
    expect(wrapper.find('.animate-spin').exists()).toBe(false)
  })

  it('describes every settings category', async () => {
    const wrapper = mountForm()
    await flushPromises()
    for (const id of ['image-settings-hint', 'poster-hint', 'logo-hint', 'backdrop-hint', 'landscape-hint', 'episode-hint']) {
      const hint = wrapper.find(`[data-testid="${id}"]`)
      expect(hint.exists(), id).toBe(true)
      expect(hint.text().length, id).toBeGreaterThan(20)
    }
    expect(wrapper.find('[data-testid="landscape-hint"]').text()).toContain('AIOMetadata')
  })

  it('shows no aspect ratio readout until the poster image loads', async () => {
    const wrapper = mountForm()
    await flushPromises()
    expect(wrapper.find('[data-testid="poster-aspect-ratio"]').exists()).toBe(false)
  })

  it('shows simplified aspect ratio and dimensions after the poster image loads', async () => {
    const wrapper = mountForm()
    await flushPromises()

    const img = wrapper.find('img[alt="Poster preview"]')
    Object.defineProperty(img.element, 'naturalWidth', { value: 500, configurable: true })
    Object.defineProperty(img.element, 'naturalHeight', { value: 750, configurable: true })
    await img.trigger('load')
    await flushPromises()

    const readout = wrapper.find('[data-testid="poster-aspect-ratio"]')
    expect(readout.exists()).toBe(true)
    expect(readout.text()).toBe('2:3 · 500×750')
  })

  it('shows Failed when the preview image itself fails to load, and clears it on the next load', async () => {
    const wrapper = mountForm()
    await flushPromises()

    const img = wrapper.find('img[alt="Poster preview"]')
    await img.trigger('error')
    await flushPromises()
    expect(wrapper.text()).toContain('Failed')

    Object.defineProperty(img.element, 'naturalWidth', { value: 500, configurable: true })
    Object.defineProperty(img.element, 'naturalHeight', { value: 750, configurable: true })
    await img.trigger('load')
    await flushPromises()
    expect(wrapper.text()).not.toContain('Failed')
    expect(wrapper.find('[data-testid="poster-aspect-ratio"]').text()).toBe('2:3 · 500×750')
  })

  it('shows error message when preview fetch fails', async () => {
    const fetchPreview = vi.fn().mockResolvedValue({ ok: false })
    const wrapper = mountForm({}, fetchPreview)
    await flushPromises()

    expect(wrapper.text()).toContain('Failed')
  })

  it('shows error message when preview fetch throws', async () => {
    const fetchPreview = vi.fn().mockRejectedValue(new Error('Network error'))
    const wrapper = mountForm({}, fetchPreview)
    await flushPromises()

    expect(wrapper.text()).toContain('Failed')
  })

  it('renders poster layout editor', () => {
    const wrapper = mountForm()
    expect(wrapper.find('[data-testid="poster-layout-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="poster-bottom-per-row"]').exists()).toBe(true)
  })

  it('calls fetchPreview with poster layout', async () => {
    const fetchPreview = makeFetchPreview()
    mountForm({}, fetchPreview)
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 3,
      textSize: 100,
      layout: expect.stringContaining('"bottom"'),
      logoSize: expect.any(Number),
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('marks Fanart.tv and TheTVDB as having no key when they are not available', () => {
    const wrapper = mountForm({ fanart_available: false, tvdb_available: false })
    expect(wrapper.find('[data-testid="artwork-no-key-f"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="artwork-no-key-v"]').exists()).toBe(true)
  })

  it('shows no no-key note when Fanart.tv and TheTVDB are available', () => {
    const wrapper = mountForm({ fanart_available: true, tvdb_available: true })
    expect(wrapper.find('[data-testid="artwork-source-f"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="artwork-no-key-f"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="artwork-no-key-v"]').exists()).toBe(false)
  })

  it('lists Fanart.tv first when the source is fanart', () => {
    const wrapper = mountForm({ image_source: 'f' })
    expect(wrapper.find('[data-testid="artwork-source-f"]').text()).toMatch(/^1Fanart/)
    expect(wrapper.find('[data-testid="artwork-source-t"]').text()).toMatch(/^2TMDB/)
  })

  it('language and textless are always enabled regardless of fanart checkbox', () => {
    const wrapper = mountForm({ image_source: 't' })
    expect((wrapper.find('[data-testid="textless-checkbox"]').element as HTMLInputElement).disabled).toBe(false)
    expect((wrapper.find('[data-testid="lang-select"]').element as HTMLInputElement).disabled).toBe(false)
  })

  it('defaults language to en when lang is empty', async () => {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const settings = { ...defaultSettings, image_source: 'f', lang: '' }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings,
        fetchPreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })

    // Toggle textless, then save via the Save button
    await wrapper.find('[data-testid="textless-checkbox"]').setValue(true)
    await flushPromises()
    await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
    await flushPromises()

    expect(saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ lang: 'en' }),
    )
  })

  // --- Artwork sources, language order, title logo ---

  function mountAndSave(over: Record<string, unknown> = {}) {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const settings = { ...defaultSettings, ...over } as RenderSettings
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings,
        fetchPreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    const save = async () => {
      await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
      await flushPromises()
    }
    return { wrapper, saveSettings, save }
  }

  it('names the source on its move buttons for screen readers', () => {
    const wrapper = mountForm()
    expect(wrapper.find('[data-testid="artwork-up-f"]').attributes('aria-label')).toBe('Move Fanart.tv up')
    expect(wrapper.find('[data-testid="artwork-down-f"]').attributes('aria-label')).toBe('Move Fanart.tv down')
  })

  it('starts with Kitsu and MAL off and TMDB, Fanart.tv, TheTVDB on', () => {
    const wrapper = mountForm()
    // A fixed name ("Use TMDB") with a pressed state that means "on".
    for (const key of ['t', 'f', 'v']) {
      expect(wrapper.find(`[data-testid="artwork-eye-${key}"]`).attributes('aria-pressed')).toBe('true')
    }
    for (const key of ['k', 'm']) {
      expect(wrapper.find(`[data-testid="artwork-eye-${key}"]`).attributes('aria-pressed')).toBe('false')
    }
    expect(wrapper.find('[data-testid="artwork-eye-k"]').attributes('aria-label')).toBe('Use Kitsu')
  })

  it('saves the artwork order with Kitsu switched on', async () => {
    const { wrapper, saveSettings, save } = mountAndSave()
    await wrapper.find('[data-testid="artwork-eye-k"]').trigger('click')
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({ artwork_order: 't,f,v,k' }))
  })

  it('shows the Kitsu / MAL round option only while Kitsu or MAL is on', async () => {
    const { wrapper } = mountAndSave()
    expect(wrapper.find('[data-testid="kitsu-mal-round"]').exists()).toBe(false)
    await wrapper.find('[data-testid="artwork-eye-k"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="kitsu-mal-round"]').exists()).toBe(true)
    await wrapper.find('[data-testid="artwork-eye-k"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="kitsu-mal-round"]').exists()).toBe(false)
  })

  it('saves a reordered list and keeps image_source in step', async () => {
    const { wrapper, saveSettings, save } = mountAndSave()
    await wrapper.find('[data-testid="artwork-up-f"]').trigger('click')
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({ artwork_order: 'f,t,v', image_source: 'f' }))
  })

  it('hides the eye of a source without a key; the server drops it on save', async () => {
    const { wrapper, saveSettings, save } = mountAndSave({ fanart_available: false, tvdb_available: true })
    const btn = (id: string) => wrapper.find(`[data-testid="${id}"]`).element as HTMLButtonElement
    expect(wrapper.find('[data-testid="artwork-eye-f"]').exists()).toBe(false)
    expect(btn('artwork-up-f').disabled).toBe(true)
    expect(btn('artwork-down-f').disabled).toBe(true)
    // Off for the walk: TheTVDB is the 2nd source asked, Fanart.tv has no number.
    expect(wrapper.find('[data-testid="artwork-source-v"]').text()).toMatch(/^2TheTVDB/)
    expect(wrapper.find('[data-testid="artwork-source-f"]').text()).not.toMatch(/^\d/)
    await wrapper.find('[data-testid="textless-checkbox"]').setValue(true)
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({ artwork_order: 't,f,v' }))
  })

  it('allows Kitsu and MAL alone: any combination can be saved', async () => {
    const { wrapper, saveSettings, save } = mountAndSave({ artwork_order: 'k,m,t' })
    const btn = (id: string) => wrapper.find(`[data-testid="${id}"]`).element as HTMLButtonElement
    expect(wrapper.find('[data-testid="artwork-eye-t"]').attributes('aria-disabled')).toBeUndefined()
    await wrapper.find('[data-testid="artwork-eye-t"]').trigger('click')
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({ artwork_order: 'k,m' }))
  })

  it('saves "none" when every source is off', async () => {
    const { wrapper, saveSettings, save } = mountAndSave({ artwork_order: 'k' })
    await wrapper.find('[data-testid="artwork-eye-k"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="artwork-none-warning"]').exists()).toBe(true)
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({ artwork_order: 'none' }))
  })

  // The rows of the artwork source list, top to bottom, with their eye state.
  function artworkRows(wrapper: ReturnType<typeof mount>) {
    return wrapper.findAll('[data-testid^="artwork-source-"]')
      .map((r) => r.attributes('data-testid')!.slice('artwork-source-'.length))
      .filter((k) => /^[a-z]$/.test(k))
      .map((k) => `${k}:${wrapper.find(`[data-testid="artwork-eye-${k}"]`).attributes('aria-pressed') ?? '-'}`)
  }

  it('Discard puts a reordered and toggled source list back as loaded', async () => {
    const { wrapper } = mountAndSave({ artwork_order: 't,f,v', fanart_available: true, tvdb_available: true })
    await flushPromises()
    const loaded = artworkRows(wrapper)
    expect(loaded).toHaveLength(5)
    await wrapper.find('[data-testid="artwork-up-f"]').trigger('click')
    await wrapper.find('[data-testid="artwork-eye-k"]').trigger('click')
    await wrapper.find('[data-testid="artwork-eye-v"]').trigger('click')
    await flushPromises()
    expect(artworkRows(wrapper)).not.toEqual(loaded)
    await wrapper.find('[data-testid="discard-settings-button"]').trigger('click')
    await flushPromises()
    expect(artworkRows(wrapper)).toEqual(loaded)
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(false)
  })

  it('Discard after switching a source on goes back to a loaded "none"', async () => {
    const { wrapper } = mountAndSave({ artwork_order: 'none', fanart_available: true, tvdb_available: true })
    await flushPromises()
    const loaded = artworkRows(wrapper)
    expect(loaded).toHaveLength(5)
    expect(loaded.every((r) => r.endsWith(':false'))).toBe(true)
    expect(wrapper.find('[data-testid="artwork-none-warning"]').exists()).toBe(true)
    await wrapper.find('[data-testid="artwork-eye-t"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="artwork-none-warning"]').exists()).toBe(false)
    await wrapper.find('[data-testid="discard-settings-button"]').trigger('click')
    await flushPromises()
    expect(artworkRows(wrapper)).toEqual(loaded)
    expect(wrapper.find('[data-testid="artwork-none-warning"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(false)
  })

  it('lets TMDB go off even when the only other source on has no key', () => {
    const wrapper = mountForm({ artwork_order: 't,f', fanart_available: false })
    expect(wrapper.find('[data-testid="artwork-eye-t"]').attributes('aria-disabled')).toBeUndefined()
  })

  it('offers an accessible info button for the artwork source explanation', () => {
    const wrapper = mountForm()
    const btn = wrapper.find('[data-testid="artwork-sources-info"]')
    expect(btn.exists()).toBe(true)
    expect(btn.element.tagName).toBe('BUTTON')
    expect(btn.attributes('aria-label')).toMatch(/^More about /)
  })

  it('shows "Season numbers are renumbered" only with TheTVDB numbering and saves both', async () => {
    let m = mountAndSave()
    expect(m.wrapper.find('[data-testid="episode-numbering"]').exists()).toBe(true)
    expect(m.wrapper.find('[data-testid="seasons-renumbered-checkbox"]').exists()).toBe(false)
    await m.save()
    expect(m.saveSettings).toHaveBeenCalledWith(expect.objectContaining({ episode_numbering: 'tmdb', episode_seasons_renumbered: false }))

    m = mountAndSave({ episode_numbering: 'tvdb-dvd' })
    await m.wrapper.find('[data-testid="seasons-renumbered-checkbox"]').setValue(true)
    await flushPromises()
    await m.save()
    expect(m.saveSettings).toHaveBeenCalledWith(expect.objectContaining({ episode_numbering: 'tvdb-dvd', episode_seasons_renumbered: true }))
  })

  // "Season numbers are renumbered" describes TheTVDB's seasons: under TMDB
  // numbering it is saved off, even when it was stored on.
  it('saves "Season numbers are renumbered" off under TMDB numbering', async () => {
    const m = mountAndSave({ episode_numbering: 'tmdb', episode_seasons_renumbered: true })
    await m.save()
    expect(m.saveSettings).toHaveBeenCalledWith(expect.objectContaining({ episode_numbering: 'tmdb', episode_seasons_renumbered: false }))
  })

  it('notes that TheTVDB numbering needs a TheTVDB key', () => {
    expect(mountForm({ tvdb_available: false }).find('[data-testid="episode-numbering-no-key"]').exists()).toBe(true)
    expect(mountForm({ tvdb_available: true }).find('[data-testid="episode-numbering-no-key"]').exists()).toBe(false)
  })

  it('saves the original-language option', async () => {
    const { wrapper, saveSettings, save } = mountAndSave()
    await wrapper.find('[data-testid="original-lang-first-checkbox"]').setValue(true)
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({ original_lang_first: true }))
  })

  it('shows the title logo options only for textless posters and saves them', async () => {
    const { wrapper, saveSettings, save } = mountAndSave()
    expect(wrapper.find('[data-testid="title-logo-options"]').exists()).toBe(false)
    await wrapper.find('[data-testid="textless-checkbox"]').setValue(true)
    await flushPromises()
    expect(wrapper.find('[data-testid="title-logo-options"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="title-logo-size-input"]').exists()).toBe(false)
    await wrapper.find('[data-testid="title-logo-checkbox"]').setValue(true)
    await flushPromises()
    await wrapper.find('[data-testid="title-logo-size-input"]').setValue('120')
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenCalledWith(expect.objectContaining({
      textless: true, title_logo: true, title_logo_position: 'auto', title_logo_size: 90,
    }))
  })

  it('offers and keeps the British "centre" title logo position', async () => {
    const { wrapper, saveSettings, save } = mountAndSave({ textless: true, title_logo: true, title_logo_position: 'centre' })
    await flushPromises()
    expect(wrapper.find('[data-testid="title-logo-options"]').text()).toContain('Centre')
    await save()
    expect(saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ title_logo_position: 'centre' }))
  })

  it('saves colour overrides as colours', async () => {
    const colours = { imdb: { accent: '#112233', value: '', border: '', text: '' } }
    const { saveSettings, save } = mountAndSave({ colours })
    await flushPromises()
    await save()
    const sent = saveSettings.mock.lastCall![0]
    expect(sent.colours).toEqual(colours)
    expect(sent).not.toHaveProperty('colors')
  })

  it('clamps a typed title logo size in the field, so what shows is what is saved', async () => {
    const { wrapper } = mountAndSave()
    await wrapper.find('[data-testid="textless-checkbox"]').setValue(true)
    await flushPromises()
    await wrapper.find('[data-testid="title-logo-checkbox"]').setValue(true)
    await flushPromises()
    const input = wrapper.find('[data-testid="title-logo-size-input"]')
    await input.setValue('120')
    await input.trigger('change')
    await flushPromises()
    expect((input.element as HTMLInputElement).value).toBe('90')
    await input.setValue('5')
    await input.trigger('change')
    await flushPromises()
    expect((input.element as HTMLInputElement).value).toBe('40')
  })

  it('saves "Also on Kitsu/MAL posters" (off by default, under the title logo option)', async () => {
    const { wrapper, saveSettings, save } = mountAndSave()
    await wrapper.find('[data-testid="textless-checkbox"]').setValue(true)
    await flushPromises()
    expect(wrapper.find('[data-testid="title-logo-kitsu-mal-checkbox"]').exists()).toBe(false)
    await wrapper.find('[data-testid="title-logo-checkbox"]').setValue(true)
    await flushPromises()
    const box = wrapper.find('[data-testid="title-logo-kitsu-mal-checkbox"]')
    expect(box.exists()).toBe(true)
    await save()
    expect(saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ title_logo_kitsu_mal: false }))
  })

  it('saves "Also on Kitsu/MAL posters" when switched on', async () => {
    const { wrapper, saveSettings, save } = mountAndSave({ textless: true, title_logo: true })
    await wrapper.find('[data-testid="title-logo-kitsu-mal-checkbox"]').setValue(true)
    await flushPromises()
    await save()
    expect(saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ title_logo_kitsu_mal: true }))
  })

  it('shows the text check status: off, down, running with AnimeText on/off, too slow', async () => {
    // No status in the response (older server): nothing shown.
    expect(mountForm().find('[data-testid="text-check-status"]').exists()).toBe(false)
    const off = mountForm({ text_check: { enabled: false, reachable: false, animetext: false } })
    expect(off.find('[data-testid="text-check-off"]').text()).toContain('not configured')
    const up = mountForm({ text_check: { enabled: true, reachable: true, animetext: true } })
    expect(up.find('[data-testid="text-check-up"]').text()).toContain('AnimeText on')
    expect(up.find('[data-testid="text-check-slow"]').exists()).toBe(false)
    const upNoAT = mountForm({ text_check: { enabled: true, reachable: true, animetext: false } })
    expect(upNoAT.find('[data-testid="text-check-up"]').text()).toContain('AnimeText off')
    const down = mountForm({ text_check: { enabled: true, reachable: false, animetext: false } })
    expect(down.find('[data-testid="text-check-down"]').text()).toContain('not reachable')
    const slow = mountForm({ text_check: { enabled: true, reachable: true, animetext: false, slow: true } })
    expect(slow.find('[data-testid="text-check-slow"]').text()).toContain('ran out of time')
    expect(up.find('[data-testid="text-check-outdated"]').exists()).toBe(false)
    const outdated = mountForm({ text_check: { enabled: true, reachable: true, animetext: false, outdated: true } })
    expect(outdated.find('[data-testid="text-check-outdated"]').text()).toContain('make up-ocr')
    expect(mountForm().find('[data-testid="textless-info"]').exists()).toBe(true)
  })

  // --- Exclude ratings (via the eye toggle in the rating order list) ---

  it('renders an eye toggle for every rating source', () => {
    const wrapper = mountForm()
    for (const key of ['imdb', 'tmdb', 'rt', 'rta', 'mc', 'trakt', 'lb', 'mal', 'mdblist', 'ebert']) {
      expect(wrapper.find(`[data-testid="exclude-${key}-eye"]`).exists()).toBe(true)
    }
  })

  it('initialises eye toggles from ratings_exclude', () => {
    const wrapper = mountForm({ ratings_exclude: 'rt' })
    expect(wrapper.find('[data-testid="exclude-rt-eye"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('[data-testid="exclude-imdb-eye"]').attributes('aria-pressed')).toBe('true')
  })

  it('toggling an eye saves ratings_exclude', async () => {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const settings = { ...defaultSettings, ratings_exclude: '' }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings,
        fetchPreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })

    await wrapper.find('[data-testid="exclude-rt-eye"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
    await flushPromises()

    expect(saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ ratings_exclude: 'rt' }),
    )
  })

  it('always passes auto badge direction to fetchPreview (direction no longer configurable)', async () => {
    const fetchPreview = makeFetchPreview()
    mountForm({ poster_badge_direction: 'v' }, fetchPreview)
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 3,
      badgeStyle: 'lr',
      labelStyle: 'i',
      badgeDirection: 'd',
      textSize: 100,
      layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 3, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
      badgeShape: 'r',
      badgeAlpha: 80,
      posterFit: 'native',
      logoSize: 100,
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('normalises the auto/legacy poster badge style to a valid select value', async () => {
    const fetchPreview = makeFetchPreview()
    const wrapper = mountForm({ poster_badge_style: 'd' }, fetchPreview)
    await flushPromises()

    // 'd' (Auto) isn't among the four select options (no Auto option is offered),
    // so it must load as 'lr' (horizontal) to keep the select from rendering blank
    // on a fresh install. Legacy 'h' normalises the same way. The native <select>
    // stub reads its value from the Select stub's modelValue prop.
    const posterSelect = wrapper.findAllComponents(SelectStub).find(c => c.find('[data-testid="poster-badge-style-select"]').exists())
    expect(posterSelect?.props('modelValue')).toBe('lr')

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 3,
      badgeStyle: 'lr',
      badgeAlpha: expect.any(Number),
      logoSize: expect.any(Number),
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  // --- Episode preview ---

  it('renders episode section when fetchEpisodePreview is provided', () => {
    const fetchEpisodePreview = makeFetchPreview()
    const settings = { ...defaultSettings }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings: vi.fn().mockResolvedValue(null),
        fetchPreview: makeFetchPreview(),
        fetchEpisodePreview,
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    expect(wrapper.text()).toContain('Episode')
    expect(wrapper.find('img[alt="Episode preview"]').exists()).toBe(true)
  })

  it('renders the episode section by default', () => {
    const wrapper = mountForm()
    expect(wrapper.find('img[alt="Episode preview"]').exists()).toBe(true)
  })

  it('calls fetchPreview for the episode on mount with episode settings', async () => {
    const fetchPreview = makeFetchPreview()
    const settings = { ...defaultSettings }
    mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings: vi.fn().mockResolvedValue(null),
        fetchPreview,
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('episode', expect.objectContaining({
      ratingsLimit: 1, // episode_ratings_limit
      badgeStyle: 'v', // episode_badge_style
      labelStyle: 'o', // episode_label_style
      textSize: 100, // episode_text_size
      badgeDirection: 'd', // no longer configurable
      blur: false, // episode_blur
      layout: expect.stringContaining('"right"'), // episode_layout
      badgeShape: 'r', // episode_badge_shape
      badgeAlpha: 80, // episode_badge_alpha
      logoSize: 100, // episode_logo_size
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('renders episode layout editor and blur controls', () => {
    const fetchEpisodePreview = makeFetchPreview()
    const settings = { ...defaultSettings }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings: vi.fn().mockResolvedValue(null),
        fetchPreview: makeFetchPreview(),
        fetchEpisodePreview,
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    expect(wrapper.find('[data-testid="episode-layout-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="episode-badge-style-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="episode-blur-checkbox"]').exists()).toBe(true)
  })

  // --- Backdrop edge inset ---

  function mountWithBackdrop(
    overrides: Partial<RenderSettings> = {},
    fetchPreview = makeFetchPreview(),
    saveSettings = vi.fn().mockResolvedValue(null),
  ) {
    const settings = { ...defaultSettings, ...overrides }
    return mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings,
        fetchPreview,
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
  }

  it('shows both edge-inset inputs', () => {
    const wrapper = mountWithBackdrop({})
    expect(wrapper.find('[data-testid="backdrop-edge-inset-x"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="backdrop-edge-inset-y"]').exists()).toBe(true)
  })

  it('passes edge insets to fetchBackdropPreview', async () => {
    const fetchBackdropPreview = makeFetchPreview()
    mountWithBackdrop({ backdrop_edge_inset_x: 12, backdrop_edge_inset_y: 7 }, fetchBackdropPreview)
    await flushPromises()

    expect(fetchBackdropPreview).toHaveBeenCalledWith('backdrop', expect.objectContaining({
      ratingsLimit: 5, // backdrop layout total (top 5x1)
      badgeStyle: 'v', // backdrop_badge_style
      labelStyle: 'i', // backdrop_label_style
      textSize: 100, // backdrop_text_size
      badgeDirection: 'd', // no longer configurable
      badgeShape: 'r', // backdrop_badge_shape
      badgeAlpha: 80, // backdrop_badge_alpha
      edgeInsetX: 12, // backdrop_edge_inset_x
      edgeInsetY: 7, // backdrop_edge_inset_y
      layout: expect.stringContaining('"top"'), // backdrop_layout
      logoSize: 100, // backdrop_logo_size
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('coerces a cleared edge-inset input to 0 in the preview fetch', async () => {
    const fetchBackdropPreview = makeFetchPreview()
    const wrapper = mountWithBackdrop({ backdrop_edge_inset_x: 10, backdrop_edge_inset_y: 10 }, fetchBackdropPreview)
    await flushPromises()
    fetchBackdropPreview.mockClear()

    // Clearing a v-model.number input emits '' (not 0). The preview fetch must
    // send the same clamped integer the save path sends via coerceInset.
    await wrapper.find('[data-testid="backdrop-edge-inset-x"]').setValue('')
    vi.advanceTimersByTime(500)
    await flushPromises()

    expect(fetchBackdropPreview).toHaveBeenCalledWith('backdrop', expect.objectContaining({
      ratingsLimit: 5, // backdrop layout total (top 5x1)
      badgeStyle: 'v', // backdrop_badge_style
      labelStyle: 'i', // backdrop_label_style
      textSize: 100, // backdrop_text_size
      badgeDirection: 'd', // no longer configurable
      badgeShape: 'r', // backdrop_badge_shape
      badgeAlpha: 80, // backdrop_badge_alpha
      edgeInsetX: 0, // edge_inset_x coerced from '' -> 0
      edgeInsetY: 10, // edge_inset_y unchanged
      layout: expect.stringContaining('"top"'), // backdrop_layout
      logoSize: 100, // backdrop_logo_size
      badgeWidth: 100,
      badgeHeight: 100,
    }))
  })

  it('editing a backdrop edge inset auto-saves the new value', async () => {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const wrapper = mountWithBackdrop({}, makeFetchPreview(), saveSettings)

    await wrapper.find('[data-testid="backdrop-edge-inset-y"]').setValue(15)
    await flushPromises()
    await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
    await flushPromises()

    expect(saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ backdrop_edge_inset_y: 15 }),
    )
  })

  // --- Landscape tab ---

  function landscapeSelect(wrapper: ReturnType<typeof mountWithBackdrop>) {
    return wrapper.findAllComponents(SelectStub).find(c => c.find('[data-testid="landscape-badge-style-select"]').exists())!
  }

  it('has a Landscape tab after Backdrop', () => {
    const wrapper = mountWithBackdrop({})
    const triggers = wrapper.findAll('[data-testid^="form-tab-"]').map(t => t.attributes('data-testid'))
    expect(triggers.indexOf('form-tab-landscape')).toBe(triggers.indexOf('form-tab-backdrop') + 1)
    expect(wrapper.find('[data-testid="form-tab-landscape"]').text()).toBe('Landscape')
    expect(wrapper.find('[data-testid="landscape-edge-inset-x"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="landscape-edge-inset-y"]').exists()).toBe(true)
  })

  it('changing the landscape badge style marks dirty and saves only landscape_badge_style', async () => {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const wrapper = mountWithBackdrop({}, makeFetchPreview(), saveSettings)
    await wrapper.find('[data-testid="form-tab-landscape"]').trigger('click')
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(false)

    landscapeSelect(wrapper).vm.$emit('update:modelValue', 'lr')
    await flushPromises()
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(true)

    await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
    await flushPromises()
    expect(saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({ landscape_badge_style: 'lr', backdrop_badge_style: 'v' }),
    )
  })

  it('reset restores the landscape defaults', async () => {
    const stored = { ...defaultSettings, landscape_badge_style: 'lr', landscape_edge_inset_x: 9 }
    const resetSettings = vi.fn().mockResolvedValue(true)
    const loadSettings = vi.fn().mockResolvedValue({ ...defaultSettings })
    const wrapper = mount(RenderSettingsForm, {
      props: { settings: stored, loadSettings, saveSettings: vi.fn().mockResolvedValue(null), resetSettings, fetchPreview: makeFetchPreview() },
      global: { plugins: [createPinia()], stubs: shadcnStubs },
    })
    expect(landscapeSelect(wrapper).props('modelValue')).toBe('lr')
    const reset = wrapper.findAll('button').find(b => b.text() === 'Reset to defaults')!
    await reset.trigger('click')
    await flushPromises()
    expect(resetSettings).toHaveBeenCalled()
    expect(landscapeSelect(wrapper).props('modelValue')).toBe('v')
    expect((wrapper.find('[data-testid="landscape-edge-inset-x"]').element as HTMLInputElement).value).toBe('0')
  })

  it('the landscape preview request uses kind landscape with the landscape values', async () => {
    const fetchPreview = makeFetchPreview()
    mountWithBackdrop({ landscape_edge_inset_x: 4, landscape_label_style: 'o' }, fetchPreview)
    await flushPromises()
    expect(fetchPreview).toHaveBeenCalledWith('landscape', expect.objectContaining({
      ratingsLimit: 5,
      labelStyle: 'o',
      edgeInsetX: 4,
    }))
  })

  it('is not dirty on fresh load (Discard hidden)', async () => {
    const settings = { ...defaultSettings, colours: { imdb: { accent: '#b4910f', value: '#000000c8', border: '', text: '#ffffff' } } }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings: vi.fn().mockResolvedValue(null),
        fetchPreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(false)
  })

  it('hides Discard after saving', async () => {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const settings = { ...defaultSettings }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings,
        fetchPreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    await flushPromises()

    await wrapper.find('[data-testid="textless-checkbox"]').setValue(true)
    await flushPromises()
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(true)

    await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="discard-settings-button"]').exists()).toBe(false)
  })

  // --- Badge width / height (per-axis badge scaling) ---

  it('renders badge width and height sliders (no single badge-size slider) for every kind', () => {
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings: { ...defaultSettings },
        loadSettings: vi.fn().mockResolvedValue(defaultSettings),
        saveSettings: vi.fn().mockResolvedValue(null),
        fetchPreview: makeFetchPreview(),
        fetchLogoPreview: makeFetchPreview(),
        fetchBackdropPreview: makeFetchPreview(),
        fetchEpisodePreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    for (const kind of ['poster', 'logo', 'backdrop', 'episode']) {
      expect(wrapper.find(`[data-testid="${kind}-badge-width-slider"]`).exists()).toBe(true)
      expect(wrapper.find(`[data-testid="${kind}-badge-height-slider"]`).exists()).toBe(true)
      expect(wrapper.find(`[data-testid="${kind}-badge-size-slider"]`).exists()).toBe(false)
    }
  })

  it('saves badge width and height and omits the legacy badge size', async () => {
    const saveSettings = vi.fn().mockResolvedValue(null)
    const settings = { ...defaultSettings }
    const wrapper = mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings,
        fetchPreview: makeFetchPreview(),
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })

    await wrapper.find('[data-testid="poster-badge-width-slider"]').setValue(130)
    await wrapper.find('[data-testid="poster-badge-height-slider"]').setValue(85)
    await flushPromises()
    await wrapper.find('[data-testid="save-settings-button"]').trigger('click')
    await flushPromises()

    expect(saveSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        poster_badge_width: 130,
        poster_badge_height: 85,
      }),
    )
    const payload = saveSettings.mock.calls[0]?.[0] as Record<string, unknown>
    expect(payload.poster_badge_size).toBeUndefined()
    expect(payload.episode_badge_size).toBeUndefined()
  })

  it('passes badge width and height to the preview fetch', async () => {
    const fetchPreview = makeFetchPreview()
    const settings = { ...defaultSettings, poster_badge_width: 120, poster_badge_height: 90 }
    mount(RenderSettingsForm, {
      props: {
        settings,
        loadSettings: vi.fn().mockResolvedValue(settings),
        saveSettings: vi.fn().mockResolvedValue(null),
        fetchPreview,
      },
      global: {
        plugins: [createPinia()],
        stubs: shadcnStubs,
      },
    })
    await flushPromises()

    expect(fetchPreview).toHaveBeenCalledWith('poster', expect.objectContaining({
      ratingsLimit: 3,
      logoSize: expect.any(Number),
      badgeWidth: 120,
      badgeHeight: 90,
    }))
  })
})

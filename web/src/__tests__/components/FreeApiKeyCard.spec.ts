import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises, VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import FreeApiKeyCard from '@/components/FreeApiKeyCard.vue'
import RatingsOrderList from '@/components/RatingsOrderList.vue'
import { useAuthStore } from '@/stores/auth'
import { DEFAULT_RATINGS_ORDER } from '@/lib/constants'
import { idTypeExample } from '@/lib/idPlaceholders'
import type { FreeKeyDefaults } from '@/lib/settings'

vi.mock('@/stores/auth', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/stores/auth')>()
  return actual
})

/** A full FreeKeyDefaults fixture; override individual fields per test. */
function makeDefaults(overrides: Partial<FreeKeyDefaults> = {}): FreeKeyDefaults {
  return {
    image_source: 't',
    lang: 'en',
    textless: false,
    ratings_limit: 3,
    ratings_order: DEFAULT_RATINGS_ORDER,
    ratings_exclude: '',
    poster_layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 3, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
    logo_ratings_limit: 5,
    backdrop_ratings_limit: 5,
    landscape_ratings_limit: 5,
    logo_layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 5, rows: 1, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
    poster_badge_style: 'tb',
    logo_badge_style: 'v',
    backdrop_badge_style: 'v',
    landscape_badge_style: 'v',
    poster_label_style: 'o',
    logo_label_style: 'o',
    backdrop_label_style: 'o',
    landscape_label_style: 'o',
    poster_badge_direction: 'd',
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
    poster_fit: 'native',
    poster_text_size: 100,
    logo_text_size: 100,
    backdrop_text_size: 100,
    landscape_text_size: 100,
    poster_badge_size: 100,
    logo_badge_size: 100,
    backdrop_badge_size: 100,
    landscape_badge_size: 100,
    poster_logo_size: 100,
    logo_logo_size: 100,
    backdrop_logo_size: 100,
    landscape_logo_size: 100,
    backdrop_layout: JSON.stringify({ top: { per_row: 5, rows: 1, start: 'r' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 0, rows: 0, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
    landscape_layout: JSON.stringify({ top: { per_row: 5, rows: 1, start: 'r' }, right: { per_row: 0, rows: 0, start: 'c' }, bottom: { per_row: 0, rows: 0, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
    backdrop_badge_direction: 'd',
    landscape_badge_direction: 'd',
    backdrop_edge_inset_x: 0,
    landscape_edge_inset_x: 0,
    backdrop_edge_inset_y: 0,
    landscape_edge_inset_y: 0,
    episode_ratings_limit: 3,
    episode_badge_style: 'v',
    episode_label_style: 'o',
    episode_text_size: 100,
    episode_badge_size: 100,
    episode_logo_size: 100,
    episode_layout: JSON.stringify({ top: { per_row: 0, rows: 0, start: 'c' }, right: { per_row: 1, rows: 1, start: 't' }, bottom: { per_row: 0, rows: 0, start: 'c' }, left: { per_row: 0, rows: 0, start: 'c' }, order: ['bottom', 'top', 'left', 'right'] }),
    episode_badge_direction: 'd',
    episode_blur: false,
    use_kitsu: true,
    use_mal: true,
    anime_artwork: 'id',
    ...overrides,
  }
}

const SelectStub = {
  name: 'Select',
  template: '<div data-stub="select"><slot /></div>',
  props: ['modelValue'],
  emits: ['update:modelValue'],
}

function mountCard(freeApiKeyEnabled = true, defaults: FreeKeyDefaults | null = makeDefaults()) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuthStore()
  auth.freeApiKeyEnabled = freeApiKeyEnabled
  // Pre-seed so the card's onMounted load short-circuits (no network in tests).
  // Pass `null` to exercise the fetch/fallback paths explicitly.
  if (defaults) auth.freeKeyDefaults = defaults

  return mount(FreeApiKeyCard, {
    global: {
      plugins: [pinia],
      stubs: {
        Select: SelectStub,
        SelectTrigger: { template: '<span :id="id"><slot /></span>', props: ['id', 'ariaLabel', 'class'] },
        SelectValue: { template: '<span>{{ placeholder }}</span>', props: ['placeholder'] },
        SelectContent: { template: '<span><slot /></span>' },
        SelectItem: { template: '<span><slot /></span>', props: ['value'] },
        Collapsible: { template: '<div><slot /></div>', props: ['open'] },
        CollapsibleTrigger: { template: '<div><slot /></div>', props: ['asChild'] },
        CollapsibleContent: { template: '<div><slot /></div>' },
        Input: {
          name: 'Input',
          // Mirror Vue's real v-model coercion: a `type="number"` input yields a
          // Number (the real shadcn Input wraps a native input, so the card's
          // refs receive numbers — string-only handling would break at runtime).
          template: '<input :id="id" :value="modelValue" :placeholder="placeholder" @input="onInput" />',
          props: ['modelValue', 'type', 'placeholder', 'required', 'id'],
          emits: ['update:modelValue'],
          methods: {
            onInput(e: Event) {
              const raw = (e.target as HTMLInputElement).value
              const val = this.type === 'number' && raw !== '' && !Number.isNaN(Number(raw)) ? Number(raw) : raw
              this.$emit('update:modelValue', val)
            },
          },
        },
        Button: {
          template: '<button :disabled="disabled" :type="type" @click="$emit(\'click\')"><slot /></button>',
          props: ['disabled', 'variant', 'size', 'type'],
        },
        Checkbox: {
          name: 'Checkbox',
          template: '<button type="button" role="checkbox" :id="id" :aria-checked="modelValue ? \'true\' : \'false\'" @click="$emit(\'update:modelValue\', !modelValue)" />',
          props: ['modelValue', 'id', 'ariaLabel'],
          emits: ['update:modelValue'],
        },
        Label: { template: '<label><slot /></label>', props: ['for'] },
        ChevronRight: { template: '<svg />' },
        Loader2: { template: '<svg />' },
      },
    },
  })
}

/**
 * Set a Select's value by finding its SelectTrigger via id,
 * then emitting on the parent Select component.
 */
async function setSelectById(wrapper: VueWrapper, triggerId: string, value: string) {
  const trigger = wrapper.find(`#${triggerId}`)
  if (!trigger.exists()) {
    throw new Error(`SelectTrigger with id="${triggerId}" not found`)
  }
  // Walk up to find the parent Select stub component
  const selectComponents = wrapper.findAllComponents(SelectStub)
  const parent = selectComponents.find(s => s.find(`#${triggerId}`).exists())
  if (!parent) {
    throw new Error(`Parent Select for trigger id="${triggerId}" not found`)
  }
  parent.vm.$emit('update:modelValue', value)
  await flushPromises()
}

/** Get the curl example code element (the last code element). */
function findCurlCode(wrapper: VueWrapper) {
  const codes = wrapper.findAll('code')
  return codes[codes.length - 1]!
}

describe('FreeApiKeyCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('renders nothing when freeApiKeyEnabled is false', () => {
    const wrapper = mountCard(false)
    expect(wrapper.text()).toBe('')
  })

  it('renders card with FREE_API_KEY code when enabled', () => {
    const wrapper = mountCard(true)
    expect(wrapper.text()).toContain('t0-free-rpdb')
    expect(wrapper.text()).toContain('Free API Key Available')
  })

  it('offers ratings-limit options up to 10 badges (one per rating source)', () => {
    const wrapper = mountCard(true)
    const ratingsSelect = wrapper
      .findAllComponents(SelectStub)
      .find((s) => s.find('#free-ratings-limit').exists())
    expect(ratingsSelect).toBeTruthy()
    const text = ratingsSelect!.text()
    expect(text).toContain('1 badge')
    expect(text).toContain('9 badges')
    expect(text).toContain('10 badges')
    // 10 is the backend max (validate_ratings_limit allows 0–10); don't offer more.
    expect(text).not.toContain('11 badges')
  })

  it('curlExample uses .jpg for poster and .png for logo', async () => {
    const wrapper = mountCard(true)
    expect(findCurlCode(wrapper).text()).toContain('.jpg')

    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(findCurlCode(wrapper).text()).toContain('.png')
  })

  it('sizeOptions excludes small for poster, includes small for backdrop', async () => {
    const wrapper = mountCard(true)
    // Default is poster — set "small" then switch imageType to trigger the watch
    await setSelectById(wrapper, 'free-image-size', 'small')
    // Switch imageType away to trigger the reset (small invalid for logo)
    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(findCurlCode(wrapper).text()).not.toContain('imageSize=small')

    // Switch to backdrop — "small" should be valid and persist
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    await setSelectById(wrapper, 'free-image-size', 'small')
    expect(findCurlCode(wrapper).text()).toContain('imageSize=small')
  })

  it('resets imageSize to default when switching imageType invalidates current size', async () => {
    const wrapper = mountCard(true)

    // Switch to backdrop
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    // Set size to small (valid for backdrop)
    await setSelectById(wrapper, 'free-image-size', 'small')
    expect(findCurlCode(wrapper).text()).toContain('imageSize=small')

    // Switch back to poster — "small" is invalid, should reset to default
    await setSelectById(wrapper, 'free-image-type', 'poster')
    expect(findCurlCode(wrapper).text()).not.toContain('imageSize=small')
  })

  it('handleFetch creates blob URL on success', async () => {
    const blobUrl = 'blob:http://localhost/fake'
    vi.spyOn(URL, 'createObjectURL').mockReturnValue(blobUrl)
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        blob: () => Promise.resolve(new Blob(['img'], { type: 'image/jpeg' })),
      }),
    )

    const wrapper = mountCard(true)
    const form = wrapper.find('form')
    await form.trigger('submit')
    await flushPromises()

    expect(URL.createObjectURL).toHaveBeenCalled()
    const img = wrapper.find('img[alt="Fetched result"]')
    expect(img.exists()).toBe(true)
    expect(img.attributes('src')).toBe(blobUrl)
  })

  // The image route answers a failure with a 200 error image; the status the
  // failure would have had is in X-Error-Status.
  const errorImage = (status: number, reason: string) => ({
    ok: true,
    status: 200,
    headers: new Headers({ 'X-Error-Status': String(status), 'X-Error-Reason': reason }),
    blob: () => Promise.resolve(new Blob(['err'])),
  })

  it('handleFetch shows "Not found" error for a not-found error image', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(errorImage(404, 'Title not found')),
    )

    const wrapper = mountCard(true)
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('Title not found')
  })

  it('handleFetch shows the server reason of a not-found, not a generic text', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(errorImage(404, 'No poster artwork available for this title')))
    const wrapper = mountCard(true)
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('No poster artwork available for this title')
    expect(wrapper.text()).not.toContain('check the ID')
  })

  it('handleFetch shows the error field of a non-OK JSON response', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: false,
      status: 400,
      headers: new Headers({ 'Content-Type': 'application/json' }),
      text: () => Promise.resolve('{"error":"invalid lang parameter"}'),
    }))
    const wrapper = mountCard(true)
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('invalid lang parameter')
    expect(wrapper.text()).not.toContain('Server error (400)')
  })

  it('handleFetch shows the reason of any other error image', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(errorImage(504, 'A provider did not answer in time, try again later')),
    )

    const wrapper = mountCard(true)
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('A provider did not answer in time')
    expect(wrapper.find('img[alt="Fetched result"]').exists()).toBe(false)
  })

  it('handleFetch shows generic error on network failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockRejectedValue(new TypeError('Failed to fetch')),
    )

    const wrapper = mountCard(true)
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.text()).toContain('Failed to fetch')
  })

  it('queryString includes lang, imageSize params when set', async () => {
    const wrapper = mountCard(true)

    await setSelectById(wrapper, 'free-lang', 'en')
    await setSelectById(wrapper, 'free-image-size', 'large')

    const curlText = findCurlCode(wrapper).text()
    expect(curlText).toContain('lang=en')
    expect(curlText).toContain('imageSize=large')
  })

  it('idPlaceholder changes per idType', async () => {
    const wrapper = mountCard(true)

    const getPlaceholder = () => wrapper.find('input#free-id-value').attributes('placeholder')
    expect(getPlaceholder()).toBe(idTypeExample('imdb').value)

    await setSelectById(wrapper, 'free-id-type', 'tmdb')
    expect(getPlaceholder()).toBe(idTypeExample('tmdb').value)

    await setSelectById(wrapper, 'free-id-type', 'tvdb')
    expect(getPlaceholder()).toBe(idTypeExample('tvdb').value)
  })

  it('resets poster-only controls when switching away from poster', async () => {
    const wrapper = mountCard(true)

    // Set poster-only controls and general image controls
    await setSelectById(wrapper, 'free-badge-direction', 'v')
    await wrapper.find('[data-testid="free-custom-artwork-order"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="artwork-up-f"]').trigger('click')
    await setSelectById(wrapper, 'free-textless', 'true')
    expect(findCurlCode(wrapper).text()).toContain('badge_direction=v')
    expect(findCurlCode(wrapper).text()).toContain('artwork_order=f%2Ct%2Cv')
    expect(findCurlCode(wrapper).text()).toContain('textless=true')

    // Switch to logo — poster-only controls should reset, source persists
    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(findCurlCode(wrapper).text()).not.toContain('badge_direction=')
    expect(findCurlCode(wrapper).text()).not.toContain('textless=')
    expect(findCurlCode(wrapper).text()).toContain('artwork_order=f%2Ct%2Cv')

    // Switch back to poster — poster-only controls at defaults, source still set
    await setSelectById(wrapper, 'free-image-type', 'poster')
    expect(findCurlCode(wrapper).text()).not.toContain('badge_direction=')
    expect(findCurlCode(wrapper).text()).not.toContain('textless=')
    expect(findCurlCode(wrapper).text()).toContain('artwork_order=f%2Ct%2Cv')
  })

  it('sends no artwork_order until a custom order differs from the default', async () => {
    const wrapper = mountCard(true)
    expect(findCurlCode(wrapper).text()).not.toContain('artwork_order')
    await wrapper.find('[data-testid="free-custom-artwork-order"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="artwork-sources"]').exists()).toBe(true)
    expect(findCurlCode(wrapper).text()).not.toContain('artwork_order')
    await wrapper.find('[data-testid="artwork-eye-k"]').trigger('click')
    expect(findCurlCode(wrapper).text()).toContain('artwork_order=t%2Cf%2Cv%2Ck')
  })

  it('hides the eye of a source the server has no key for', async () => {
    const wrapper = mountCard(true, makeDefaults({ fanart_available: false, tvdb_available: true }))
    await wrapper.find('[data-testid="free-custom-artwork-order"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="artwork-eye-f"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="artwork-no-key-f"]').exists()).toBe(true)
  })

  it('Auto is the default id type; the curl shows the type the id names', async () => {
    const wrapper = mountCard(true)
    expect(findCurlCode(wrapper).text()).toContain('/imdb/poster-default/tt0013442.jpg')
    await wrapper.find('input#free-id-value').setValue('movie-278')
    expect(findCurlCode(wrapper).text()).toContain('/tmdb/poster-default/movie-278.jpg')
  })

  it('Auto tries a plain number as TVDB, then Kitsu, then MAL', async () => {
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:x')
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(errorImage(404, 'Title not found'))
      .mockResolvedValueOnce({ ok: true, status: 200, headers: new Headers(), blob: () => Promise.resolve(new Blob(['img'])) })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = mountCard(true)
    await wrapper.find('input#free-id-value').setValue('13658')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(fetchMock.mock.calls.map(c => String(c[0]).split('/').slice(-3, -2)[0])).toEqual(['tvdb', 'kitsu'])
    expect(wrapper.find('img[alt="Fetched result"]').exists()).toBe(true)
  })

  it('Auto names the matched type and uses it in the curl until the id changes', async () => {
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:x')
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(errorImage(404, 'Title not found'))
      .mockResolvedValueOnce({ ok: true, status: 200, headers: new Headers(), blob: () => Promise.resolve(new Blob(['img'])) })
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = mountCard(true)
    await wrapper.find('input#free-id-value').setValue('13658')
    expect(findCurlCode(wrapper).text()).toContain('/tvdb/poster-default/13658.jpg')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(findCurlCode(wrapper).text()).toContain('/kitsu/poster-default/13658.jpg')
    expect(wrapper.find('[data-testid="free-match-note"]').text()).toBe('Found as Kitsu')
    await wrapper.find('input#free-id-value').setValue('13659')
    expect(findCurlCode(wrapper).text()).toContain('/tvdb/poster-default/13659.jpg')
    expect(wrapper.find('[data-testid="free-match-note"]').exists()).toBe(false)
  })

  it('Auto names every type it tried with the server reason when none has the id', async () => {
    const fetchMock = vi.fn().mockResolvedValue(errorImage(404, 'No poster artwork available for this title'))
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = mountCard(true)
    await wrapper.find('input#free-id-value').setValue('13658')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('Not found as TVDB, Kitsu, MAL: No poster artwork available for this title')
  })

  it('Auto stops at a failure that is not a not-found', async () => {
    const fetchMock = vi.fn().mockResolvedValue(errorImage(502, 'A provider could not be reached, try again later'))
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = mountCard(true)
    await wrapper.find('input#free-id-value').setValue('13658')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('A provider could not be reached')
  })

  it('resets per-type render overrides when switching image type', async () => {
    const wrapper = mountCard(true)

    // Override poster's per-type render settings away from their defaults.
    await setSelectById(wrapper, 'free-badge-style', 'lr')
    await setSelectById(wrapper, 'free-label-style', 't')
    await wrapper.find('input[aria-label*="Badge text size"]').setValue('150')
    await wrapper.find('input[aria-label*="Badge size"]').setValue('180')
    await wrapper.find('input[aria-label*="Rating logo size"]').setValue('120')
    await setSelectById(wrapper, 'free-ratings-limit', '7')
    // A global control (lang) that should survive the switch.
    await setSelectById(wrapper, 'free-lang', 'en')
    const posterCurl = findCurlCode(wrapper).text()
    expect(posterCurl).toContain('badge_style=lr')
    expect(posterCurl).toContain('label_style=t')
    expect(posterCurl).toContain('text_size=150')
    expect(posterCurl).toContain('badge_size=180')
    expect(posterCurl).toContain('logo_size=120')
    expect(posterCurl).toContain('ratings_limit=7')

    // Switching type re-applies the new type's defaults: per-type overrides drop,
    // the global lang persists.
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    const backdropCurl = findCurlCode(wrapper).text()
    expect(backdropCurl).not.toContain('badge_style=')
    expect(backdropCurl).not.toContain('label_style=')
    expect(backdropCurl).not.toContain('text_size=')
    expect(backdropCurl).not.toContain('badge_size=')
    expect(backdropCurl).not.toContain('logo_size=')
    expect(backdropCurl).not.toContain('ratings_limit=')
    expect(backdropCurl).toContain('lang=en')
  })

  // --- Episode support ---

  it('episode queryString includes badge_direction and blur', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'episode')
    await setSelectById(wrapper, 'free-badge-direction', 'v')
    await setSelectById(wrapper, 'free-blur', 'true')

    const curlText = findCurlCode(wrapper).text()
    expect(curlText).toContain('badge_direction=v')
    expect(curlText).toContain('blur=true')
  })

  // --- Backdrop edge inset support ---

  it('edge inset inputs appear only for backdrop image type', async () => {
    const wrapper = mountCard(true)
    const insetX = () => wrapper.find('input[aria-label*="horizontal edge inset"]')
    // Default poster — no edge inset inputs
    expect(insetX().exists()).toBe(false)

    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    expect(insetX().exists()).toBe(true)
    expect(wrapper.find('input[aria-label*="vertical edge inset"]').exists()).toBe(true)

    // Switch to logo — inputs disappear
    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(insetX().exists()).toBe(false)
  })

  it('backdrop queryString includes edge_inset_x/y when set', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    await wrapper.find('input[aria-label*="horizontal edge inset"]').setValue('12')
    await wrapper.find('input[aria-label*="vertical edge inset"]').setValue('7')

    const curl = findCurlCode(wrapper).text()
    expect(curl).toContain('edge_inset_x=12')
    expect(curl).toContain('edge_inset_y=7')
  })

  it('clamps backdrop edge inset to the accepted 0–50 range', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    await wrapper.find('input[aria-label*="horizontal edge inset"]').setValue('999')
    expect(findCurlCode(wrapper).text()).toContain('edge_inset_x=50')
  })

  it('resets backdrop edge insets when switching image type', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    await wrapper.find('input[aria-label*="horizontal edge inset"]').setValue('20')
    expect(findCurlCode(wrapper).text()).toContain('edge_inset_x=20')

    // Switch away and back — the override should have been cleared.
    await setSelectById(wrapper, 'free-image-type', 'episode')
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    expect(findCurlCode(wrapper).text()).not.toContain('edge_inset_x=')
  })

  // --- Landscape ---

  it('landscape builds the landscape-default URL, offers small, and sends edge insets', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'landscape')
    await wrapper.find('#free-id-value').setValue('tt0137523')
    expect(wrapper.find('input[aria-label*="horizontal edge inset"]').exists()).toBe(true)
    await wrapper.find('input[aria-label*="vertical edge inset"]').setValue('9')
    await setSelectById(wrapper, 'free-image-size', 'small')

    const curl = findCurlCode(wrapper).text()
    expect(curl).toContain('/imdb/landscape-default/tt0137523.jpg')
    expect(curl).toContain('edge_inset_y=9')
    expect(curl).toContain('imageSize=small')
    expect(curl).not.toContain('edge_inset_x=')
  })

  it('blur selector only appears for episode image type', async () => {
    const wrapper = mountCard(true)

    // Default is poster — no blur select
    expect(wrapper.find('#free-blur').exists()).toBe(false)

    // Switch to episode — blur should appear
    await setSelectById(wrapper, 'free-image-type', 'episode')
    expect(wrapper.find('#free-blur').exists()).toBe(true)

    // Switch to backdrop — blur should disappear
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    expect(wrapper.find('#free-blur').exists()).toBe(false)
  })

  it('switching from episode to logo resets blur', async () => {
    const wrapper = mountCard(true)

    await setSelectById(wrapper, 'free-image-type', 'episode')
    await setSelectById(wrapper, 'free-blur', 'true')
    expect(findCurlCode(wrapper).text()).toContain('blur=true')

    // Switch to logo — blur should reset
    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(findCurlCode(wrapper).text()).not.toContain('blur=')
  })

  it('episode uses .jpg extension in curl example', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'episode')

    const curlText = findCurlCode(wrapper).text()
    expect(curlText).toContain('episode-default/')
    expect(curlText).toContain('.jpg')
  })

  it('sizeOptions includes small for episode', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'episode')
    await setSelectById(wrapper, 'free-image-size', 'small')
    expect(findCurlCode(wrapper).text()).toContain('imageSize=small')
  })

  it('episode keeps badge_direction control', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'episode')

    expect(wrapper.find('#free-badge-direction').exists()).toBe(true)
  })

  it('backdrop keeps badge_direction control', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'backdrop')

    expect(wrapper.find('#free-badge-direction').exists()).toBe(true)
  })

  it('backdrop queryString includes badge_direction', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    await setSelectById(wrapper, 'free-badge-direction', 'h')

    const curlText = findCurlCode(wrapper).text()
    expect(curlText).toContain('badge_direction=h')
  })

  it('switching from backdrop to logo resets badge_direction', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    await setSelectById(wrapper, 'free-badge-direction', 'h')
    expect(findCurlCode(wrapper).text()).toContain('badge_direction=h')

    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(findCurlCode(wrapper).text()).not.toContain('badge_direction=')
  })

  it('episode does not show textless control', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'episode')

    expect(wrapper.find('#free-textless').exists()).toBe(false)
  })

  it('adds the poster fit override to the query and clears it for non-poster types', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-fit', 'cover')
    expect(findCurlCode(wrapper).text()).toContain('fit=cover')

    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(findCurlCode(wrapper).text()).not.toContain('fit=')
  })

  it('episode does not show fit control', async () => {
    const wrapper = mountCard(true)
    await setSelectById(wrapper, 'free-image-type', 'episode')

    expect(wrapper.find('#free-fit').exists()).toBe(false)
  })

  // --- Background opacity (badge_alpha) ---

  it('emits a badge_alpha override from the background opacity input', async () => {
    const wrapper = mountCard(true)
    const input = () => wrapper.find('input[aria-label*="background opacity"]')
    expect(input().exists()).toBe(true)
    await input().setValue('65')
    expect(findCurlCode(wrapper).text()).toContain('badge_alpha=65')
  })

  it('clamps background opacity to the accepted 0–100 range', async () => {
    const wrapper = mountCard(true)
    const input = () => wrapper.find('input[aria-label*="background opacity"]')
    await input().setValue('999')
    expect(findCurlCode(wrapper).text()).toContain('badge_alpha=100')
    await input().setValue('-5')
    expect(findCurlCode(wrapper).text()).toContain('badge_alpha=0')
  })

  it('omits badge_alpha when background opacity is left empty', async () => {
    const wrapper = mountCard(true)
    expect(findCurlCode(wrapper).text()).not.toContain('badge_alpha=')
  })

  it('clears badge_alpha when the background opacity input is emptied', async () => {
    const wrapper = mountCard(true)
    const input = () => wrapper.find('input[aria-label*="background opacity"]')
    await input().setValue('65')
    expect(findCurlCode(wrapper).text()).toContain('badge_alpha=65')
    await input().setValue('')
    expect(findCurlCode(wrapper).text()).not.toContain('badge_alpha=')
  })

  it('resets background opacity when switching image type', async () => {
    const wrapper = mountCard(true)
    const input = () => wrapper.find('input[aria-label*="background opacity"]')
    await input().setValue('65')
    expect(findCurlCode(wrapper).text()).toContain('badge_alpha=65')

    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    expect(findCurlCode(wrapper).text()).not.toContain('badge_alpha=')
  })

  it('annotates the opacity placeholder with the per-type server default', async () => {
    const wrapper = mountCard(true, makeDefaults({ poster_badge_alpha: 90 }))
    expect(wrapper.find('input[aria-label*="background opacity"]').attributes('placeholder')).toBe('default (90%)')

    // logo_badge_alpha is 80 in the fixture — the placeholder follows the type.
    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(wrapper.find('input[aria-label*="background opacity"]').attributes('placeholder')).toBe('default (80%)')
  })

  it('falls back to the built-in 80% opacity default without server settings', () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    const wrapper = mountCard(true, null)
    expect(wrapper.find('input[aria-label*="background opacity"]').attributes('placeholder')).toBe('default (80%)')
  })

  // --- Reflecting the server's global defaults ---

  /** Rating-priority row labels, in display order. */
  function orderLabels(wrapper: VueWrapper) {
    return wrapper.findComponent(RatingsOrderList).findAll('span.flex-1')
  }

  it('seeds the rating priority list from the server order', () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_order: 'tmdb,imdb,rt' }))
    const labels = orderLabels(wrapper)
    expect(labels[0]!.text()).toBe('TMDB')
    expect(labels[1]!.text()).toBe('IMDb')
  })

  it('annotates dropdown defaults with the server values', () => {
    const wrapper = mountCard(true, makeDefaults({
      poster_badge_style: 'tb',
      poster_label_style: 't',
      poster_text_size: 150,
      ratings_limit: 5,
      lang: 'de',
    }))
    const text = wrapper.text()
    expect(text).toContain('Badge style: default (Logo top · Number bottom)')
    expect(text).toContain('Label style: default (Text)')
    expect(wrapper.find('input#free-text-size').attributes('placeholder')).toContain('150%')
    expect(text).toContain('Max badges: default (5)')
    expect(text).toContain('Language: any (de)')
  })

  it('reflects per-image-type defaults when switching image type', async () => {
    const wrapper = mountCard(true, makeDefaults({ poster_badge_style: 'tb', logo_badge_style: 'lr' }))
    expect(wrapper.text()).toContain('Badge style: default (Logo top · Number bottom)')

    await setSelectById(wrapper, 'free-image-type', 'logo')
    expect(wrapper.text()).toContain('Badge style: default (Logo left · Number right)')
  })

  it('dims excluded sources in the priority list and pre-checks them', () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_exclude: 'rt' }))
    const rtLabel = orderLabels(wrapper).find(s => s.text() === 'Rotten Tomatoes (Critics)')
    expect(rtLabel?.classes()).toContain('line-through')
    // The exclude checkbox for rt is pre-checked from the server baseline.
    expect(wrapper.find('#free-exclude-rt').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('#free-exclude-imdb').attributes('aria-checked')).toBe('false')
  })

  it('does not send ratings_exclude when the selection matches the server baseline', () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_exclude: 'rt' }))
    expect(findCurlCode(wrapper).text()).not.toContain('ratings_exclude=')
  })

  it('excluding a source adds it to the curl and dims it in the list', async () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_exclude: '' }))
    await wrapper.find('#free-exclude-rt').trigger('click')
    await flushPromises()

    expect(findCurlCode(wrapper).text()).toContain('ratings_exclude=rt')
    const rtLabel = orderLabels(wrapper).find(s => s.text() === 'Rotten Tomatoes (Critics)')
    expect(rtLabel?.classes()).toContain('line-through')
  })

  it('unchecking a server exclusion emits an empty ratings_exclude override', async () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_exclude: 'rt' }))
    await wrapper.find('#free-exclude-rt').trigger('click')
    await flushPromises()

    // Empty value (trailing `=`) is required to override the server's exclusion.
    expect(findCurlCode(wrapper).text()).toContain('ratings_exclude=')
    expect(findCurlCode(wrapper).text()).not.toContain('ratings_exclude=rt')
  })

  it('does not send ratings_order when the list matches the server order', () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_order: 'tmdb,imdb,rt' }))
    expect(findCurlCode(wrapper).text()).not.toContain('ratings_order=')
  })

  it('sends ratings_order once the user reorders away from the server order', async () => {
    const wrapper = mountCard(true, makeDefaults({ ratings_order: 'tmdb,imdb,rt' }))
    // Move the second item (imdb) above tmdb — diverges from the server baseline.
    const upButtons = wrapper.findAll('button[title="Move up"]')
    await upButtons[1]!.trigger('click')
    await flushPromises()
    expect(findCurlCode(wrapper).text()).toContain('ratings_order=imdb%2Ctmdb')
  })

  it('falls back to built-in defaults when server settings are unavailable', () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    const wrapper = mountCard(true, null)
    const text = wrapper.text()
    expect(text).toContain('Badge style: default')
    expect(text).not.toContain('Badge style: default (')
    expect(findCurlCode(wrapper).text()).not.toContain('ratings_order=')
  })

  it('loads and reflects server defaults via the API on mount', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: () => Promise.resolve(makeDefaults({ poster_badge_style: 'lr', lang: 'fr' })),
      }),
    )
    const wrapper = mountCard(true, null)
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain('Badge style: default (Logo left · Number right)')
    expect(text).toContain('Language: any (fr)')
  })

  // --- Badge placement (layout=) ---

  /** The layout= value from the curl example, parsed, or null when absent. */
  function curlLayout(wrapper: VueWrapper) {
    const m = findCurlCode(wrapper).text().match(/[?&]layout=([^&"]+)/)
    return m ? JSON.parse(decodeURIComponent(m[1]!.replace(/\+/g, ' '))) : null
  }

  it('seeds the placement editor from the server layout and sends no layout by default', () => {
    const wrapper = mountCard(true)
    expect((wrapper.find('[data-testid="free-bottom-per-row"]').element as HTMLInputElement).value).toBe('3')
    expect(curlLayout(wrapper)).toBeNull()
    expect(wrapper.find('[data-testid="free-layout-reset"]').exists()).toBe(false)
  })

  it('sends the edited layout and can reset it', async () => {
    const wrapper = mountCard(true)
    await wrapper.find('[data-testid="free-top-per-row"]').setValue('2')
    await flushPromises()
    const sent = curlLayout(wrapper)
    expect(sent.top.per_row).toBe(2)
    expect(sent.bottom.per_row).toBe(3)

    await wrapper.find('[data-testid="free-layout-reset"]').trigger('click')
    await flushPromises()
    expect(curlLayout(wrapper)).toBeNull()
  })

  it('switching image type loads that type\'s server layout and drops the override', async () => {
    const wrapper = mountCard(true)
    await wrapper.find('[data-testid="free-bottom-rows"]').setValue('2')
    await flushPromises()
    expect(curlLayout(wrapper)).not.toBeNull()

    await setSelectById(wrapper, 'free-image-type', 'backdrop')
    expect(curlLayout(wrapper)).toBeNull()
    expect((wrapper.find('[data-testid="free-top-per-row"]').element as HTMLInputElement).value).toBe('5')
  })

  it('a late server load does not overwrite an edited layout', async () => {
    const pending: { resolve?: (v: unknown) => void } = {}
    vi.stubGlobal('fetch', vi.fn().mockReturnValue(new Promise((r) => { pending.resolve = r })))
    const wrapper = mountCard(true, null)
    await wrapper.find('[data-testid="free-left-per-row"]').setValue('1')
    await wrapper.find('[data-testid="free-left-rows"]').setValue('2')
    await flushPromises()

    pending.resolve!({ ok: true, json: () => Promise.resolve(makeDefaults()) })
    await flushPromises()
    const sent = curlLayout(wrapper)
    expect(sent.left).toMatchObject({ per_row: 1, rows: 2 })
  })
})

import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createRouter, createMemoryHistory } from 'vue-router'
import ImageListView from '@/components/ImageListView.vue'

const sampleResponse = {
  items: [
    {
      cache_key: 'imdb/tt0111161',
      release_date: '1994-09-23',
      created_at: 1710000000,
      updated_at: 1710100000,
      last_accessed: 1710200000,
    },
    {
      cache_key: 'tmdb/550',
      release_date: '1999-10-15',
      created_at: 1710000000,
      updated_at: 1710100000,
      last_accessed: 1710200000,
    },
  ],
  total: 2,
  page: 1,
  page_size: 50,
}

function makeMocks() {
  return {
    listFn: vi.fn(),
    metaFn: undefined as ((key: string) => Promise<Response>) | undefined,
    imageFn: vi.fn(),
    fetchFn: vi.fn(),
    deleteFn: vi.fn(),
    clearAllFn: vi.fn(),
  }
}

// The <dd> next to the breakdown's <dt>{label}</dt>.
function breakdownValue(wrapper: ReturnType<typeof mount>, label: string): string | undefined {
  const dt = wrapper.findAll('dt').find((d) => d.text() === label)
  return dt?.element.nextElementSibling?.textContent?.trim()
}

function mountView(mocks: ReturnType<typeof makeMocks>, kind: 'poster' | 'logo' | 'backdrop' | 'landscape' = 'poster') {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: { template: '<div />' } }],
  })
  return mount(ImageListView, {
    props: {
      kind,
      listFn: mocks.listFn,
      metaFn: mocks.metaFn,
      imageFn: mocks.imageFn,
      fetchFn: mocks.fetchFn,
      deleteFn: mocks.deleteFn,
      clearAllFn: mocks.clearAllFn,
    },
    global: {
      plugins: [createPinia(), router, [VueQueryPlugin, { queryClient }]],
      stubs: {
        Button: {
          template: '<button @click="$emit(\'click\', $event)" :disabled="disabled"><slot /></button>',
          props: ['disabled', 'variant', 'size', 'type'],
          emits: ['click'],
        },
        Skeleton: { template: '<div data-testid="skeleton" />' },
        Table: { template: '<table><slot /></table>' },
        TableHeader: { template: '<thead><slot /></thead>' },
        TableBody: { template: '<tbody><slot /></tbody>' },
        TableRow: { template: '<tr><slot /></tr>' },
        TableHead: { template: '<th><slot /></th>' },
        TableCell: { template: '<td><slot /></td>' },
        RefreshButton: {
          template: '<button @click="$emit(\'refresh\')">Refresh</button>',
          props: ['fetching'],
          emits: ['refresh'],
        },
        Dialog: { template: '<div v-if="open"><slot /></div>', props: ['open'] },
        DialogContent: { template: '<div><slot /></div>' },
        DialogHeader: { template: '<div><slot /></div>' },
        DialogTitle: { template: '<div><slot /></div>' },
        Input: {
          template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
          props: ['modelValue'],
          emits: ['update:modelValue'],
        },
        Download: { template: '<span />' },
        Loader2: { template: '<span />' },
        Eye: { template: '<span />' },
        Info: { template: '<span />' },
        Trash2: { template: '<span />' },
        ChevronRight: { template: '<span />' },
        ChevronUp: { template: '<span />' },
        ChevronDown: { template: '<span />' },
      },
    },
  })
}

describe('ImageListView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('shows skeletons while loading', () => {
    const mocks = makeMocks()
    mocks.listFn.mockReturnValue(new Promise(() => {}))
    const wrapper = mountView(mocks)
    expect(wrapper.findAll('[data-testid="skeleton"]').length).toBeGreaterThan(0)
  })

  it('renders list with parsed cache keys', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    expect(wrapper.text()).toContain('imdb')
    expect(wrapper.text()).toContain('tt0111161')
    expect(wrapper.text()).toContain('tmdb')
    expect(wrapper.text()).toContain('550')
    expect(wrapper.text()).toContain('23.09.1994')
  })

  it('shows empty state when no items', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ items: [], total: 0, page: 1, page_size: 50 }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    expect(wrapper.text()).toContain('No posters cached yet.')
  })

  it('shows total count and pagination info', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    expect(wrapper.text()).toContain('2 posters total')
    expect(wrapper.text()).toContain('Page 1 of 1')
  })

  it('has a refresh button', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const refreshButton = wrapper.findAll('button').find((b) => b.text().includes('Refresh'))
    expect(refreshButton).toBeDefined()
  })

  it('clears stale rows when a refresh returns an empty page (items: null)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })
    const wrapper = mountView(mocks)
    await flushPromises()
    expect(wrapper.text()).toContain('tt0111161')

    // After "Clear posters", older backends answered the refetch with
    // items: null — that used to throw in the groups computed and leave the
    // previous rows on screen.
    mocks.listFn.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ items: null, total: 0, page: 1, page_size: 50 }),
    })
    const refreshButton = wrapper.findAll('button').find((b) => b.text().includes('Refresh'))
    await refreshButton!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).not.toContain('tt0111161')
    expect(wrapper.text()).toContain('No posters cached yet.')
  })

  it('has a fetch button', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const fetchButton = wrapper.findAll('button').find((b) => b.text().includes('Fetch'))
    expect(fetchButton).toBeDefined()
  })

  it('opens fetch modal when fetch button is clicked', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Modal content should not be visible initially
    expect(wrapper.text()).not.toContain('Fetch Poster')

    const fetchButton = wrapper.findAll('button').find((b) => b.text().includes('Fetch'))
    await fetchButton!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Fetch Poster')
    expect(wrapper.text()).toContain('ID Type')
    expect(wrapper.text()).toContain('ID Value')
  })

  it('calls fetchFn on form submit', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve(sampleResponse),
    })
    mocks.fetchFn.mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(new Blob()),
    })
    mocks.imageFn.mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(new Blob()),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Open modal
    const fetchButton = wrapper.findAll('button').find((b) => b.text().includes('Fetch'))
    await fetchButton!.trigger('click')
    await flushPromises()

    // Fill in ID value
    const input = wrapper.find('input')
    await input.setValue('tt0111161')
    await flushPromises()

    // Submit form
    const form = wrapper.find('form')
    await form.trigger('submit')
    await flushPromises()

    expect(mocks.fetchFn).toHaveBeenCalledWith('imdb', 'tt0111161')
  })

  it('shows which source the artwork came from, "—" for older renders', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt1_x', release_date: null, created_at: 1, updated_at: 1, last_accessed: 1, title_key: 'a', artwork_source: 'f' },
          { cache_key: 'imdb/tt2_x', release_date: null, created_at: 1, updated_at: 1, last_accessed: 1, title_key: 'b', artwork_source: '' },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    const wrapper = mountView(mocks)
    await flushPromises()
    expect(wrapper.find('[data-testid="source-header"]').text()).toBe('Source')
    const cells = wrapper.findAll('[data-testid="source-cell"]').map(c => c.text())
    expect(cells).toEqual(['Fanart.tv', '—'])
  })

  it('shows which API key requested an image last', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt1_x', release_date: null, created_at: 1, updated_at: 1, last_accessed: 1, title_key: 'a', last_key_name: 'plex' },
          { cache_key: 'imdb/tt2_x', release_date: null, created_at: 1, updated_at: 1, last_accessed: 1, title_key: 'b', last_key_name: null },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    const wrapper = mountView(mocks)
    await flushPromises()
    expect(wrapper.find('[data-testid="last-key-header"]').text()).toBe('Last requested by')
    expect(wrapper.findAll('[data-testid="last-key-cell"]').map(c => c.text())).toEqual(['plex', '—'])
  })

  it('finds the source and key of a just-fetched image by its short key', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161_t_en@imc.sd.zm', release_date: null, created_at: 1, updated_at: 5, last_accessed: 1, title_key: 'a', artwork_source: 'f', last_key_name: 'Admin fetch' },
          { cache_key: 'imdb/tt01111610_t_en@imc.sd.zm', release_date: null, created_at: 1, updated_at: 9, last_accessed: 1, title_key: 'b', artwork_source: 't', last_key_name: 'other' },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    mocks.fetchFn.mockResolvedValue({ ok: true, status: 200, blob: () => Promise.resolve(new Blob()) })
    mocks.imageFn.mockResolvedValue({ ok: true, blob: () => Promise.resolve(new Blob()) })
    const wrapper = mountView(mocks)
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().includes('Fetch'))!.trigger('click')
    await flushPromises()
    await wrapper.find('input').setValue('tt0111161')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    // tt01111610 also starts with the short key but is another title.
    expect(wrapper.find('[data-testid="preview-artwork-source"]').text()).toBe('Artwork from Fanart.tv · last requested by Admin fetch')
  })

  it('looks up a fetched image that is not on the loaded page', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ items: [], total: 0, page: 1, page_size: 50 }),
    })
    mocks.metaFn = vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [{ cache_key: 'imdb/tt0111161_t_en@x', release_date: null, created_at: 1, updated_at: 5, last_accessed: 1, title_key: 'a', artwork_source: 'v', last_key_name: 'Admin fetch' }],
      }),
    })
    mocks.fetchFn.mockResolvedValue({ ok: true, status: 200, blob: () => Promise.resolve(new Blob()) })
    const wrapper = mountView(mocks)
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().includes('Fetch'))!.trigger('click')
    await flushPromises()
    await wrapper.find('input').setValue('tt0111161')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(mocks.metaFn).toHaveBeenCalledWith('imdb/tt0111161')
    expect(wrapper.find('[data-testid="preview-artwork-source"]').text()).toBe('Artwork from TheTVDB · last requested by Admin fetch')
  })

  describe('Auto id type', () => {
    async function openFetch(mocks: ReturnType<typeof makeMocks>, idValue: string) {
      mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })
      mocks.imageFn.mockResolvedValue({ ok: true, blob: () => Promise.resolve(new Blob()) })
      const wrapper = mountView(mocks)
      await flushPromises()
      await wrapper.findAll('button').find((b) => b.text().includes('Fetch'))!.trigger('click')
      await flushPromises()
      await wrapper.find('input').setValue(idValue)
      await wrapper.find('form').trigger('submit')
      await flushPromises()
      return wrapper
    }

    it('is the default and tries a plain number as TVDB, then Kitsu, then MAL', async () => {
      const mocks = makeMocks()
      const notFound = { ok: false, status: 404, text: () => Promise.resolve('{"error":"not found"}') }
      mocks.fetchFn
        .mockResolvedValueOnce(notFound)
        .mockResolvedValueOnce({ ok: true, status: 200, blob: () => Promise.resolve(new Blob()) })
      const wrapper = await openFetch(mocks, '81189')
      expect(mocks.fetchFn).toHaveBeenNthCalledWith(1, 'tvdb', '81189')
      expect(mocks.fetchFn).toHaveBeenNthCalledWith(2, 'kitsu', '81189')
      expect(mocks.fetchFn).toHaveBeenCalledTimes(2)
      expect(wrapper.find('[data-testid="fetch-match-note"]').text()).toBe('Found as Kitsu')
    })

    it('stops at an error that is not a 404', async () => {
      const mocks = makeMocks()
      mocks.fetchFn.mockResolvedValue({ ok: false, status: 502, text: () => Promise.resolve('{"error":"TVDB unreachable"}') })
      const wrapper = await openFetch(mocks, '81189')
      expect(mocks.fetchFn).toHaveBeenCalledTimes(1)
      expect(wrapper.text()).toContain('TVDB failed: TVDB unreachable (Kitsu, MAL not tried)')
      expect(wrapper.text()).not.toContain('Not found as')
    })

    it('names every type it tried when none has the id', async () => {
      const mocks = makeMocks()
      mocks.fetchFn.mockResolvedValue({ ok: false, status: 404, text: () => Promise.resolve('{"error":"not found"}') })
      const wrapper = await openFetch(mocks, '81189')
      expect(mocks.fetchFn).toHaveBeenCalledTimes(3)
      expect(wrapper.text()).toContain('Not found as TVDB, Kitsu, MAL')
    })

    it('the hint follows the kind: a logo tries a plain number as TVDB only', async () => {
      const mocks = makeMocks()
      mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })
      for (const [kind, has, hasNot] of [
        ['poster', 'tried as TVDB, then Kitsu, then MAL', null],
        ['logo', 'a plain number is TVDB', 'Kitsu'],
      ] as const) {
        const wrapper = mountView(mocks, kind)
        await flushPromises()
        await wrapper.findAll('button').find((b) => b.text().includes('Fetch'))!.trigger('click')
        await flushPromises()
        const hint = wrapper.find('[data-testid="fetch-auto-hint"]').text()
        expect(hint).toContain(has)
        if (hasNot) expect(hint).not.toContain(hasNot)
        wrapper.unmount()
      }
    })

    it('rejects an id that no type takes without a request', async () => {
      const mocks = makeMocks()
      const wrapper = await openFetch(mocks, 'not an id!')
      expect(mocks.fetchFn).not.toHaveBeenCalled()
      expect(wrapper.text()).toContain('Not a recognised id')
    })
  })

  async function openPurgeDialog(mocks: ReturnType<typeof makeMocks>) {
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [{ cache_key: 'imdb/tt0111161_t_de@imc', release_date: null, created_at: 1710000000, updated_at: 1710000000, last_accessed: 1710000000 }],
        total: 1,
        page: 1,
        page_size: 50,
      }),
    })
    mocks.deleteFn.mockResolvedValue({ ok: true, json: () => Promise.resolve({ ok: true }) })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Confirm dialogue is not shown until the row's purge button is clicked.
    expect(wrapper.text()).not.toContain('Purge poster')

    const purgeButton = wrapper.findAll('button').find((b) => b.attributes('aria-label') === 'Purge poster')
    expect(purgeButton).toBeDefined()
    await purgeButton!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Purge poster')
    return wrapper
  }

  it('purges the whole title via the "Entire title" button (bare title id)', async () => {
    const mocks = makeMocks()
    const wrapper = await openPurgeDialog(mocks)

    const titleButton = wrapper.findAll('button').find((b) => b.text().trim() === 'Entire title')
    await titleButton!.trigger('click')
    await flushPromises()

    // The full cache value carries a variant + ratings suffix; the title purge
    // targets the bare title id.
    expect(mocks.deleteFn).toHaveBeenCalledWith('imdb', 'tt0111161', 'title')
  })

  it('purges a single variant via the "This variant" button (full cache value)', async () => {
    const mocks = makeMocks()
    const wrapper = await openPurgeDialog(mocks)

    const variantButton = wrapper.findAll('button').find((b) => b.text().trim() === 'This variant')
    await variantButton!.trigger('click')
    await flushPromises()

    expect(mocks.deleteFn).toHaveBeenCalledWith('imdb', 'tt0111161_t_de@imc', 'variant')
  })

  it('clears every image of the kind via the header "Clear" button', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })
    mocks.clearAllFn.mockResolvedValue({ ok: true, json: () => Promise.resolve({ ok: true, meta_deleted: 2 }) })

    const wrapper = mountView(mocks)
    await flushPromises()

    // The header button opens the confirm dialogue (which adds a second "Clear posters" button).
    const trigger = wrapper.findAll('button').find((b) => b.text().trim() === 'Clear posters')
    expect(trigger).toBeDefined()
    await trigger!.trigger('click')
    await flushPromises()

    const confirmButtons = wrapper.findAll('button').filter((b) => b.text().trim() === 'Clear posters')
    expect(confirmButtons.length).toBe(2)
    await confirmButtons[confirmButtons.length - 1]!.trigger('click')
    await flushPromises()

    expect(mocks.clearAllFn).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Cleared 2 cached posters')
  })

  it('uses the singular noun when one image is cleared', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })
    mocks.clearAllFn.mockResolvedValue({ ok: true, json: () => Promise.resolve({ ok: true, meta_deleted: 1 }) })

    const wrapper = mountView(mocks)
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().trim() === 'Clear posters')!.trigger('click')
    await flushPromises()
    const confirm = wrapper.findAll('button').filter((b) => b.text().trim() === 'Clear posters')
    await confirm[confirm.length - 1]!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Cleared 1 cached poster.')
  })

  it('shows an error and keeps the dialogue open when clear fails', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })
    mocks.clearAllFn.mockResolvedValue({ ok: false, status: 500, text: () => Promise.resolve(JSON.stringify({ error: 'boom' })) })

    const wrapper = mountView(mocks)
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().trim() === 'Clear posters')!.trigger('click')
    await flushPromises()
    const confirm = wrapper.findAll('button').filter((b) => b.text().trim() === 'Clear posters')
    await confirm[confirm.length - 1]!.trigger('click')
    await flushPromises()

    expect(mocks.clearAllFn).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('boom')
    // Dialogue stays open (the confirm button is still present).
    expect(wrapper.findAll('button').filter((b) => b.text().trim() === 'Clear posters').length).toBe(2)
  })

  // --- 2026-08-11 Logos admin UI refresh -----------------------------------

  it('collapsed row reflects the active sort (first row by current sortBy)', async () => {
    const mocks = makeMocks()
    // Default sort is last_accessed DESC — both items have last_accessed: 0
    // so the stable-sort tie would pick imdb. Switch to "Last Updated" so
    // the active sort exercises a real field difference: tmdb has the larger
    // updated_at → tmdb becomes preferred.
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710000100, last_accessed: 0 },
          { cache_key: 'tmdb/550',         release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710000999, last_accessed: 0 },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    mocks.imageFn.mockResolvedValue({ ok: true, blob: () => Promise.resolve(new Blob()) })

    const wrapper = mountView(mocks)
    await flushPromises()

    const lastUpdatedBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Last Updated'))!.find('button')!
    await lastUpdatedBtn().trigger('click')
    await flushPromises()

    // After clicking "Last Updated" (sortBy=updated_at, sortDir=desc), tmdb
    // (updated_at: 1710000999) wins over imdb (updated_at: 1710000100).
    const body = wrapper.findAll('tbody tr')
    expect(body.length).toBeGreaterThan(0)
    expect(body[0]!.text()).toContain('tmdb')
    expect(body[0]!.text()).toContain('550')
  })

  it('flipping the active sort to ASC swaps the preferred row within a group', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710000100, last_accessed: 0 },
          { cache_key: 'tmdb/550',         release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710000999, last_accessed: 0 },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    mocks.imageFn.mockResolvedValue({ ok: true, blob: () => Promise.resolve(new Blob()) })

    const wrapper = mountView(mocks)
    await flushPromises()

    const lastUpdatedBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Last Updated'))!.find('button')!
    // First click: switch column → sortDir defaults to desc → tmdb preferred.
    await lastUpdatedBtn().trigger('click')
    await flushPromises()
    expect(wrapper.findAll('tbody tr')[0]!.text()).toContain('tmdb')

    // Second click on same column → flips to asc → imdb (smaller updated_at) preferred.
    await lastUpdatedBtn().trigger('click')
    await flushPromises()
    expect(wrapper.findAll('tbody tr')[0]!.text()).toContain('imdb')
  })

  it('passes sortBy and sortDir through to listFn on initial fetch', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })

    mountView(mocks)
    await flushPromises()

    expect(mocks.listFn).toHaveBeenCalledWith(1, 50, 'last_accessed', 'desc')
  })

  it('flips sort direction on a second click of the same header', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })

    const wrapper = mountView(mocks)
    await flushPromises()

    // The click listener is on the <button> inside the <th>, so click the button.
    const createdHeaderBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Created'))!.find('button')!

    // Default is last_accessed/desc; first click on Created switches column
    // (column switches default to desc), not a same-column flip.
    await createdHeaderBtn().trigger('click')
    await flushPromises()
    expect(mocks.listFn).toHaveBeenLastCalledWith(1, 50, 'created_at', 'desc')

    // Second click on the same column flips to asc.
    await createdHeaderBtn().trigger('click')
    await flushPromises()
    expect(mocks.listFn).toHaveBeenLastCalledWith(1, 50, 'created_at', 'asc')

    // Third click on the same column flips back to desc.
    await createdHeaderBtn().trigger('click')
    await flushPromises()
    expect(mocks.listFn).toHaveBeenLastCalledWith(1, 50, 'created_at', 'desc')
  })

  it('switches column and resets to desc when a different header is clicked', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })

    const wrapper = mountView(mocks)
    await flushPromises()

    const releaseHeaderBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Release Date'))!.find('button')!

    // Click Release Date — switches from last_accessed/desc to release_date/desc.
    await releaseHeaderBtn().trigger('click')
    await flushPromises()
    expect(mocks.listFn).toHaveBeenLastCalledWith(1, 50, 'release_date', 'desc')
  })

  it('Last Accessed header renders a clickable button and clicking it sets sortBy to last_accessed (defaulting to desc on first click from a different column)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Initial default: listFn called with last_accessed/desc.
    expect(mocks.listFn).toHaveBeenCalledWith(1, 50, 'last_accessed', 'desc')

    // Click Release Date first to leave the default column.
    const releaseBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Release Date'))!.find('button')!
    await releaseBtn().trigger('click')
    await flushPromises()
    expect(mocks.listFn).toHaveBeenLastCalledWith(1, 50, 'release_date', 'desc')

    // Now click Last Accessed — switches column, defaults to desc.
    const lastAccessedBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Last Accessed'))!.find('button')!
    expect(lastAccessedBtn().exists()).toBe(true)
    await lastAccessedBtn().trigger('click')
    await flushPromises()
    expect(mocks.listFn).toHaveBeenLastCalledWith(1, 50, 'last_accessed', 'desc')
  })

  it('Last Accessed header renders a chevron-down indicator when it is the active sort column', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Default sort is last_accessed/desc → the Last Accessed header button
    // renders the ChevronDown indicator. The lucide-vue-next stubs in the
    // test setup are not applied to the icon component (the actual lucide
    // SVG renders, with class "lucide-chevron-down"); assert against the
    // real SVG class name rather than the stubbed <span />.
    const lastAccessedHeader = wrapper.findAll('th').find((th) => th.text().includes('Last Accessed'))!
    const lastAccessedBtn = lastAccessedHeader.find('button')!
    expect(lastAccessedBtn.exists()).toBe(true)
    expect(lastAccessedBtn.find('svg.lucide-chevron-down').exists()).toBe(true)

    // The other sortable headers are inactive and have no chevron SVG.
    for (const label of ['Release Date', 'Created', 'Last Updated']) {
      const th = wrapper.findAll('th').find((t) => t.text().includes(label))!
      const btn = th.find('button')!
      expect(btn.find('svg').exists()).toBe(false)
    }
  })

  it('flipping direction reorders rows even when every row ties on the sort column (cache_key tiebreaker)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          // Same group; ALL sortable columns tie (same-second timestamps,
          // last_accessed 0). The direction-following cache_key tiebreaker is
          // the only thing that orders them — 'tmdb/550' > 'imdb/tt0111161'.
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Default sort last_accessed DESC, all ties → cache_key DESC → tmdb preferred.
    expect(wrapper.findAll('tbody tr')[0]!.text()).toContain('tmdb')

    // Click the active Last Accessed header → flips to ASC → cache_key ASC → imdb preferred.
    const lastAccessedBtn = () =>
      wrapper.findAll('th').find((th) => th.text().includes('Last Accessed'))!.find('button')!
    await lastAccessedBtn().trigger('click')
    await flushPromises()
    expect(wrapper.findAll('tbody tr')[0]!.text()).toContain('imdb')
  })

  it('sortable headers are standard black; the active one is bright grey and underlined', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })

    const wrapper = mountView(mocks)
    await flushPromises()

    const headerBtn = (label: string) =>
      wrapper.findAll('th').find((th) => th.text().includes(label))!.find('button')!
    const labelSpan = (btn: ReturnType<typeof headerBtn>) => btn.findAll('span')[0]!

    // Default: Last Accessed is the active column → bright grey + underlined label.
    expect(headerBtn('Last Accessed').classes()).toContain('text-zinc-500')
    expect(headerBtn('Last Accessed').classes()).toContain('dark:text-zinc-400')
    expect(labelSpan(headerBtn('Last Accessed')).classes()).toContain('underline')
    for (const label of ['Release Date', 'Created', 'Last Updated']) {
      expect(headerBtn(label).classes()).toContain('text-foreground')
      expect(headerBtn(label).classes()).not.toContain('text-muted-foreground')
      expect(headerBtn(label).classes()).not.toContain('text-zinc-500')
      expect(labelSpan(headerBtn(label)).classes()).not.toContain('underline')
    }

    // Click Created → it becomes the bright grey + underlined one; Last Accessed
    // returns to standard black without underline.
    await headerBtn('Created').trigger('click')
    await flushPromises()
    expect(headerBtn('Created').classes()).toContain('text-zinc-500')
    expect(labelSpan(headerBtn('Created')).classes()).toContain('underline')
    expect(headerBtn('Last Accessed').classes()).toContain('text-foreground')
    expect(headerBtn('Last Accessed').classes()).not.toContain('text-zinc-500')
    expect(labelSpan(headerBtn('Last Accessed')).classes()).not.toContain('underline')
  })

  it('clicking the collapsed row opens preview (does not toggle expand)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          // tmdb has strictly-higher updated_at AND last_accessed than imdb
          // (same group). Default sort is last_accessed DESC, so tmdb is the
          // collapsed-row preferred.
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 1710200000 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100999, last_accessed: 1710300000 },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    mocks.imageFn.mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(new Blob()),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const collapsedRow = wrapper.findAll('tbody tr')[0]!
    await collapsedRow.trigger('click')
    await flushPromises()

    // imageFn is called for the preferred row's key → preview opens.
    expect(mocks.imageFn).toHaveBeenCalledWith('tmdb/550')
    expect(wrapper.text()).toContain('tmdb/550')
    // imageFn was called exactly once (the chevron/+N click would NOT have
    // produced a preview).
    expect(mocks.imageFn).toHaveBeenCalledTimes(1)
  })

  it('clicking the chevron/+N cluster toggles expand without opening preview', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 1710200000 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100999, last_accessed: 1710200000 },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    mocks.imageFn.mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(new Blob()),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const expandBtn = wrapper.findAll('button').find((b) => b.attributes('aria-label') === 'Expand variants')!
    expect(expandBtn).toBeDefined()
    await expandBtn.trigger('click')
    await flushPromises()

    // imageFn NOT called — expand cluster must not propagate to row click.
    expect(mocks.imageFn).not.toHaveBeenCalled()
    // After expand, the cluster is re-labelled "Collapse variants".
    const collapseBtn = wrapper.findAll('button').find((b) => b.attributes('aria-label') === 'Collapse variants')
    expect(collapseBtn).toBeDefined()
  })

  it('an expanded group shares a darker background instead of a black line', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 1710200000 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100999, last_accessed: 1710200000 },
          { cache_key: 'imdb/tt0068646', release_date: '1972-03-14', created_at: 1710000000, updated_at: 1710100000, last_accessed: 1710200000 },
        ],
        total: 3, page: 1, page_size: 50,
      }),
    })
    const wrapper = mountView(mocks)
    await flushPromises()

    const grouped = () => wrapper.findAll('[data-testid="group-row"]')
    expect(grouped().filter((r) => r.attributes('data-expanded') === 'true')).toHaveLength(0)

    await wrapper.findAll('button').find((b) => b.attributes('aria-label') === 'Expand variants')!.trigger('click')
    await flushPromises()

    // The group's main row and its variant share the tint; the other title doesn't.
    const expanded = grouped().filter((r) => r.attributes('data-expanded') === 'true')
    expect(expanded).toHaveLength(2)
    for (const row of expanded) expect(row.classes()).toContain('bg-muted-foreground/20')
    // A gap in the page colour above and below the group keeps two expanded
    // neighbours apart.
    expect(expanded[0]!.classes()).toContain('border-t-8')
    expect(expanded[1]!.classes()).toContain('border-b-8')
    const other = grouped().filter((r) => r.attributes('data-expanded') !== 'true')
    expect(other).toHaveLength(1)
    expect(other[0]!.classes()).not.toContain('bg-muted-foreground/20')
    expect(other[0]!.classes()).not.toContain('border-t-8')
    expect(wrapper.html()).not.toContain('border-foreground')
  })

  // --- 2026-08-11 followup bug fixes (post-review) -------------------------

  it('renders "—" instead of "20676d ago" when last_accessed is 0 (never served)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // The collapsed row has 8 cells; the 5th (index 4, zero-based) is
    // "Last Accessed" (column order: expand, ID Type, ID Value, Release Date,
    // Last Accessed, Last Updated, Created, actions).
    const cells = wrapper.findAll('tbody tr')[0]!.findAll('td')
    expect(cells[7]!.text()).toBe('—')
  })

  it('Created / Last Updated render relativeTime of their OWN fields; Release Date renders dd.mm.yyyy', async () => {
    // Regression: the two columns were swapped (Created showed updated_at,
    // Last Updated showed created_at via formatDate). Distinct values here
    // make a swap fail the test. Release Date must be zero-padded dd.mm.yyyy.
    // Column order: 3 = Release Date, 4 = Last Accessed, 5 = Last Updated,
    // 6 = Created (furthest right per user spec).
    const now = Math.floor(Date.now() / 1000)
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: now - 3 * 3600, updated_at: now - 30 * 60, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const cells = wrapper.findAll('tbody tr')[0]!.findAll('td')
    expect(cells[5]!.text()).toBe('23.09.1994')
    expect(cells[7]!.text()).toBe('—')
    expect(cells[8]!.text()).toBe('30m ago')
    expect(cells[9]!.text()).toBe('3h ago')
  })

  it('expand button renders only the chevron (no count badge)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'tvdb/12345',      release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 3, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const expandBtn = wrapper.findAll('button').find((b) => b.attributes('aria-label') === 'Expand variants')!
    expect(expandBtn).toBeDefined()
    // The button's visible label is just the chevron — no "+N" or "more" text.
    expect(expandBtn.text()).not.toContain('+')
    expect(expandBtn.text()).not.toContain('more')
  })

  it('expanded variant rows have no eye icon in the first cell', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'tvdb/12345',      release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 3, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const expandBtn = wrapper.findAll('button').find((b) => b.attributes('aria-label') === 'Expand variants')!
    await expandBtn.trigger('click')
    await flushPromises()

    // No <svg> eye icon anywhere in the table — variant rows have empty first cells.
    expect(wrapper.findAll('svg.lucide-eye').length).toBe(0)
  })

  it('a solo row (no variants) renders no expand button and no chevron in the first cell', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          // Single item, different release dates → three separate groups, each with no others.
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'imdb/tt0111162', release_date: '1972-03-17',  created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          { cache_key: 'imdb/tt0111163', release_date: '1997-06-11',  created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 3, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // No expand-cluster button anywhere in the rendered tree.
    expect(wrapper.findAll('button[aria-label="Expand variants"]').length).toBe(0)
    expect(wrapper.findAll('button[aria-label="Collapse variants"]').length).toBe(0)

    // Each row's first cell is empty (no chevron either — the cluster is gated on others.length).
    const rows = wrapper.findAll('tbody tr')
    expect(rows.length).toBe(3)
    for (const row of rows) {
      const firstCell = row.findAll('td')[0]!
      expect(firstCell.text()).toBe('')
      // No <button> child at all.
      expect(firstCell.find('button').exists()).toBe(false)
    }
  })

  it('multi-row group renders the expand button; solo group does not (mixed fixture)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          // Group A: imdb + tmdb same release date → 1 variant beyond preferred.
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100999, last_accessed: 0 },
          { cache_key: 'tmdb/550',        release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
          // Group B: solo, different release date → 0 variants.
          { cache_key: 'imdb/tt0111162', release_date: '1972-03-17',  created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 3, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Exactly one Expand variants button (from the multi-row group). The solo
    // group's preferred row contributes no button (its cluster is gated off).
    expect(wrapper.findAll('button[aria-label="Expand variants"]').length).toBe(1)

    // Total rows: 2 preferred rows + 1 variant row (the multi-row group's
    // variant, hidden via v-show but still in the DOM).
    const rows = wrapper.findAll('tbody tr')
    expect(rows.length).toBe(3)

    // The cluster button is attached to exactly one preferred row — the
    // multi-row group's. Walk each row; only the one whose first cell
    // contains the Expand button is the multi-row preferred.
    const rowWithCluster = rows.filter(
      (r) => r.findAll('td')[0]!.find('button[aria-label="Expand variants"]').exists(),
    )
    expect(rowWithCluster.length).toBe(1)
  })

  it('groups rows by title_key (incl. a kitsu slug) and never merges different titles by coincidence', async () => {
    const mocks = makeMocks()
    const s = '_f_en@iaetk.slr.lh.dv'
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          // One title (Fairy Tail): slug, numeric Kitsu ids, MAL ids — no release dates.
          { cache_key: `kitsu/fairy-tail-2018${s}`, release_date: null, created_at: 1, updated_at: 1, last_accessed: 0, title_key: 'tmdb:series-46261' },
          { cache_key: `kitsu/13658${s}`, release_date: null, created_at: 1, updated_at: 1, last_accessed: 0, title_key: 'tmdb:series-46261' },
          { cache_key: `mal/35972${s}`, release_date: null, created_at: 1, updated_at: 1, last_accessed: 0, title_key: 'tmdb:series-46261' },
          // A different anime with identical settings and no release date:
          // the old heuristic merged it into the group above.
          { cache_key: `mal/1${s}`, release_date: null, created_at: 1, updated_at: 1, last_accessed: 0, title_key: 'mal:1' },
        ],
        total: 4, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    const expand = wrapper.findAll('button[aria-label="Expand variants"]')
    expect(expand.length).toBe(1)
    expect(expand[0]!.attributes('title')).toContain('2 more ids')

    // Collapsed: only each group's preferred row is visible. The unrelated
    // mal/1 must be its own visible row and the slug must sit inside the
    // Fairy Tail group (the old heuristic did the exact opposite).
    const visibleIds = wrapper.findAll('tbody tr')
      .filter((r) => !(r.attributes('style') ?? '').includes('display: none'))
      .map((r) => r.findAll('td')[2]!.text())
    expect(visibleIds).toHaveLength(2)
    expect(visibleIds).toContain('1')
    expect(visibleIds).not.toContain('fairy-tail-2018')
  })

  it('shows the stored title in the Title column, with the full name as tooltip and — when missing', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'kitsu/13658_f_en@i', release_date: '2018-10-07', created_at: 1, updated_at: 1, last_accessed: 2, title_key: 'tmdb:series-46261', title: 'Fairy Tail: Final Series' },
          { cache_key: 'imdb/tt0111161', release_date: '1994-09-23', created_at: 1, updated_at: 1, last_accessed: 1 },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })
    const wrapper = mountView(mocks)
    await flushPromises()

    expect(wrapper.find('thead').text()).toContain('Title')
    const titles = wrapper.findAll('[data-testid="title-cell"]')
    expect(titles.map((c) => c.text())).toEqual(['Fairy Tail: Final Series', '—'])
    expect(titles[0]!.attributes('title')).toBe('Fairy Tail: Final Series')
  })

  // --- 2026-08-11 short-id + more-info dialogue ---------------------------

  it('ID Value cell shows only the bare idValue (no variant + suffix tail)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          // Cache key with a logo variant + long settings tail. The ID Value
          // cell must stop at the first `_` or `@`, never rendering the tail.
          {
            cache_key: 'imdb/tt9813792_l_f_en@icatmk.stb.lh.ly45615199.ts155.bz90.bw120.bh70.shr.ba90.zm.colc9853ee4',
            release_date: '2026-01-01',
            created_at: 1710000000,
            updated_at: 1710100000,
            last_accessed: 0,
          },
          // Backdrop variant with no lang segment.
          {
            cache_key: 'tmdb/124364_b_f@imc.stb.lh',
            release_date: '2014-01-01',
            created_at: 1710000000,
            updated_at: 1710100000,
            last_accessed: 0,
          },
        ],
        total: 2, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Each row's 3rd cell (index 2) is ID Value — must be the short id only.
    const rows = wrapper.findAll('tbody tr')
    expect(rows.length).toBe(2)
    const idValueCells = rows.map((r) => r.findAll('td')[2]!)
    expect(idValueCells[0]!.text()).toBe('tt9813792')
    expect(idValueCells[1]!.text()).toBe('124364')
    // And the long tail must NOT leak into the ID Value cell text.
    for (const cell of idValueCells) {
      expect(cell.text()).not.toContain('@')
      expect(cell.text()).not.toContain('_l_')
      expect(cell.text()).not.toContain('stb')
    }
  })

  it('labels a _a_ cache variant as landscape', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'tmdb/124364_a_f@imc.stb.lh', release_date: '2014-01-01', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks, 'landscape')
    await flushPromises()
    await wrapper.findAll('button[aria-label="Show cache_key breakdown"]')[0]!.trigger('click')
    await flushPromises()

    expect(breakdownValue(wrapper, 'Kind')).toBe('landscape')
    expect(breakdownValue(wrapper, 'Preferred source')).toBe('fanart')
  })

  it('reads the .lg token of a landscape key as the language, not a label style', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt1_a_t@imc.lo.lgpt-BR.zmmedium', release_date: '2014-01-01', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks, 'landscape')
    await flushPromises()
    await wrapper.findAll('button[aria-label="Show cache_key breakdown"]')[0]!.trigger('click')
    await flushPromises()

    expect(breakdownValue(wrapper, 'Requested language')).toMatch(/^pt-BRlandscape: the requested language/)
    expect(breakdownValue(wrapper, 'Label style')).toMatch(/^oicon \/ text/)
  })

  it('clicking the Info button opens the more-info dialogue with the parsed breakdown', async () => {
    const mocks = makeMocks()
    const cacheKey = 'imdb/tt9813792_l_f_en@icatmk.stb.lh.ly45615199.ts155.bz90.bw120.bh70.shr.ba90.zm.colc9853ee4'
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: cacheKey, release_date: '2026-01-01', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()

    // Click the Info icon (aria-label "Show cache_key breakdown") in the
    // collapsed row.
    const infoBtn = wrapper.findAll('button[aria-label="Show cache_key breakdown"]')[0]!
    expect(infoBtn).toBeDefined()
    await infoBtn.trigger('click')
    await flushPromises()

    // Dialogue body is rendered. The Dialog stub renders its slot when open=true,
    // so the body text is visible.
    const text = wrapper.text()
    expect(text).toContain('imdb')           // idType
    expect(text).toContain('tt9813792')      // idValue
    expect(text).toContain('logo')           // variant kind
    expect(text).toContain('fanart')         // variant source
    expect(text).toContain('en')             // variant lang
    // Ratings chips: i=IMDb, c=RTC, a=RTA, m=MC, t=TMDB, k=Trakt
    expect(text).toContain('IMDb (i)')
    expect(text).toContain('Rotten Tomatoes Critics (c)')
    expect(text).toContain('Rotten Tomatoes Audience (a)')
    expect(text).toContain('Metacritic (m)')
    expect(text).toContain('TMDB (t)')
    expect(text).toContain('Trakt (k)')
    // Some of the setting labels:
    expect(text).toContain('Badge style')
    expect(text).toContain('Layout hash')
    expect(text).toContain('Badge size')
    expect(text).toContain('Badge shape')
    expect(text).toContain('Colours hash')
    // Setting values for the longer entries:
    expect(text).toContain('45615199')
    expect(text).toContain('c9853ee4')
  })

  it('the breakdown labels the artwork order, original language first, and title logo tokens, and reads a textless variant with a language', async () => {
    const mocks = makeMocks()
    const cacheKey = 'imdb/tt9813792_f_tl_de@im.slr.lo.ly45615199.shr.ba80.aokmtfv.olf.tlb55k.zm'
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: cacheKey, release_date: '2026-01-01', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })

    const wrapper = mountView(mocks)
    await flushPromises()
    await wrapper.findAll('button[aria-label="Show cache_key breakdown"]')[0]!.trigger('click')
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain('Artwork sources')
    expect(text).toContain('kmtfv')
    expect(text).toContain('Original language first')
    expect(text).toContain('Title logo')
    expect(text).toContain('b55k')
    // `_f_tl_de`: textless, language de (not language "tl").
    expect(text).toContain('Textless')
    expect(breakdownValue(wrapper, 'Language')).toBe('de')
    // The retired Kitsu / MAL toggles have no label any more.
    expect(text).not.toContain('Prefer Kitsu')
  })

  it.each([
    ['imdb/tt1_t_de_tl@im', 'de', 'yes'],
    ['imdb/tt1_t_tl@im', 'en', 'yes'],
    ['imdb/tt1_t_fr@im', 'fr', undefined],
    ['imdb/tt1@im', 'en', undefined],
  ])('the breakdown reads the TMDB poster variant of %s', async (cacheKey, lang, textless) => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [{ cache_key: cacheKey, release_date: '2026-01-01', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 }],
        total: 1, page: 1, page_size: 50,
      }),
    })
    const wrapper = mountView(mocks)
    await flushPromises()
    await wrapper.findAll('button[aria-label="Show cache_key breakdown"]')[0]!.trigger('click')
    await flushPromises()
    expect(breakdownValue(wrapper, 'Language')).toBe(lang)
    expect(breakdownValue(wrapper, 'Textless')).toBe(textless)
  })

  it('clicking the Info button does NOT trigger preview (click.stop)', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({
        items: [
          { cache_key: 'imdb/tt0111161_l_f_en@ir', release_date: '1994-09-23', created_at: 1710000000, updated_at: 1710100000, last_accessed: 0 },
        ],
        total: 1, page: 1, page_size: 50,
      }),
    })
    mocks.imageFn.mockResolvedValue({ ok: true, blob: () => Promise.resolve(new Blob()) })

    const wrapper = mountView(mocks)
    await flushPromises()

    const infoBtn = wrapper.findAll('button[aria-label="Show cache_key breakdown"]')[0]!
    await infoBtn.trigger('click')
    await flushPromises()

    // imageFn NOT called — Info button must not propagate to the row click.
    expect(mocks.imageFn).not.toHaveBeenCalled()
  })

  // A preview response arriving after the user moved on to another image must
  // not replace the newer preview, and its blob URL must be revoked.
  it('ignores a late preview response for a superseded row and revokes URLs', async () => {
    const mocks = makeMocks()
    mocks.listFn.mockResolvedValue({ ok: true, json: () => Promise.resolve(sampleResponse) })
    let resolveFirst: (v: unknown) => void = () => {}
    mocks.imageFn
      .mockImplementationOnce(() => new Promise((r) => { resolveFirst = r }))
      .mockResolvedValueOnce({ ok: true, blob: () => Promise.resolve(new Blob(['second'])) })
    let n = 0
    const created: string[] = []
    const revoke = vi.fn()
    vi.stubGlobal('URL', { ...URL, createObjectURL: vi.fn(() => { const u = `blob:${++n}`; created.push(u); return u }), revokeObjectURL: revoke })

    const wrapper = mountView(mocks)
    await flushPromises()
    const rows = wrapper.findAll('tbody tr.cursor-pointer')
    await rows[0]!.trigger('click') // first preview: still loading
    await rows[1]!.trigger('click') // second preview wins
    await flushPromises()
    resolveFirst({ ok: true, blob: () => Promise.resolve(new Blob(['first'])) })
    await flushPromises()

    expect(created).toEqual(['blob:1']) // the late first response never became a URL
    expect(wrapper.find('img').attributes('src')).toBe('blob:1')
    wrapper.unmount()
    expect(revoke).toHaveBeenCalledWith('blob:1')
    vi.unstubAllGlobals()
  })
})

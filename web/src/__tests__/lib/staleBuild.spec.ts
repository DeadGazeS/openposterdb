import { describe, it, expect, vi, beforeEach } from 'vitest'
import {
  isChunkLoadError,
  reloadForNewBuild,
  entryScript,
  checkForNewBuild,
  noteSignInAgain,
  takeSignInAgainNote,
} from '@/lib/staleBuild'

describe('isChunkLoadError', () => {
  it.each([
    'Failed to fetch dynamically imported module: http://x/assets/LoginView-old.js',
    'Importing a module script failed.',
    'error loading dynamically imported module: http://x/assets/a.js',
    'Unable to preload CSS for /assets/a.css',
  ])('recognises %s', (msg) => {
    expect(isChunkLoadError(new TypeError(msg))).toBe(true)
  })

  it('ignores other errors', () => {
    expect(isChunkLoadError(new Error('Request failed with status 500'))).toBe(false)
    expect(isChunkLoadError('nope')).toBe(false)
  })
})

const ORIGIN = 'http://localhost:3000'

describe('reloadForNewBuild', () => {
  const storage = new Map<string, string>()
  const fakeStorage = {
    getItem: (k: string) => storage.get(k) ?? null,
    setItem: (k: string, v: string) => void storage.set(k, v),
  }
  beforeEach(() => storage.clear())

  it('loads the target page fresh once', () => {
    const go = vi.fn()
    expect(reloadForNewBuild('/dashboard', { storage: fakeStorage, go, now: () => 1000, origin: ORIGIN })).toBe(true)
    expect(go).toHaveBeenCalledWith('/dashboard')
  })

  it('does not reload again within the guard window, so it cannot loop', () => {
    const go = vi.fn()
    reloadForNewBuild('/a', { storage: fakeStorage, go, now: () => 1000, origin: ORIGIN })
    expect(reloadForNewBuild('/a', { storage: fakeStorage, go, now: () => 5000, origin: ORIGIN })).toBe(false)
    expect(go).toHaveBeenCalledTimes(1)
  })

  it('reloads again after the guard window', () => {
    const go = vi.fn()
    reloadForNewBuild('/a', { storage: fakeStorage, go, now: () => 1000, origin: ORIGIN })
    expect(reloadForNewBuild('/a', { storage: fakeStorage, go, now: () => 1000 + 60_000, origin: ORIGIN })).toBe(true)
    expect(go).toHaveBeenCalledTimes(2)
  })

  it('never leaves the origin, even for a path that reads as protocol-relative', () => {
    const go = vi.fn()
    expect(reloadForNewBuild('//evil.example/x', { storage: fakeStorage, go, now: () => 1000, origin: ORIGIN })).toBe(false)
    expect(reloadForNewBuild('https://evil.example/x', { storage: fakeStorage, go, now: () => 1000, origin: ORIGIN })).toBe(false)
    expect(go).not.toHaveBeenCalled()
  })

  it('still reloads once, and guards the loop in memory, when storage throws', () => {
    const go = vi.fn()
    const broken = {
      getItem: () => {
        throw new Error('SecurityError')
      },
      setItem: () => {
        throw new Error('SecurityError')
      },
    }
    expect(reloadForNewBuild('/a', { storage: broken, go, now: () => 900_000, origin: ORIGIN })).toBe(true)
    expect(reloadForNewBuild('/a', { storage: broken, go, now: () => 901_000, origin: ORIGIN })).toBe(false)
    expect(go).toHaveBeenCalledTimes(1)
  })
})

describe('sign-in-again note', () => {
  it('is shown once after a reload ended a key session', () => {
    const storage = new Map<string, string>()
    const fake = {
      getItem: (k: string) => storage.get(k) ?? null,
      setItem: (k: string, v: string) => void storage.set(k, v),
      removeItem: (k: string) => void storage.delete(k),
    }
    expect(takeSignInAgainNote(fake)).toBe(false)
    noteSignInAgain(fake)
    expect(takeSignInAgainNote(fake)).toBe(true)
    expect(takeSignInAgainNote(fake)).toBe(false)
  })
})

describe('entryScript', () => {
  it('finds the module entry script of a built page', () => {
    const html =
      '<!doctype html><head><script type="module" crossorigin src="/assets/index-AbC123.js"></script>' +
      '<link rel="stylesheet" href="/assets/index-x.css"></head>'
    expect(entryScript(html)).toBe('/assets/index-AbC123.js')
  })

  it('returns null when there is none', () => {
    expect(entryScript('<html><body>maintenance</body></html>')).toBeNull()
  })
})

describe('checkForNewBuild', () => {
  const page = (src: string) => `<script type="module" crossorigin src="${src}"></script>`

  // Coming back to a tab never reloads it (that would drop unsaved edits);
  // the check only reports a newer build, and the next navigation loads it.
  it('reports a newer build on the server', async () => {
    const result = await checkForNewBuild({
      current: '/assets/index-old.js',
      fetchPage: async () => page('/assets/index-new.js'),
    })
    expect(result).toBe('stale')
  })

  it('reports the same build as current', async () => {
    const result = await checkForNewBuild({
      current: 'http://localhost:3000/assets/index-old.js',
      fetchPage: async () => page('/assets/index-old.js'),
    })
    expect(result).toBe('current')
  })

  it('reports unknown when the page cannot be fetched or names no script', async () => {
    const base = { current: '/assets/index-old.js' }
    expect(await checkForNewBuild({ ...base, fetchPage: async () => { throw new Error('offline') } })).toBe('unknown')
    expect(await checkForNewBuild({ ...base, fetchPage: async () => '<p>502</p>' })).toBe('unknown')
    expect(await checkForNewBuild({ current: null, fetchPage: async () => page('/assets/index-new.js') })).toBe('unknown')
  })
})

import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import type { RouteLocationNormalized } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const stale = vi.hoisted(() => ({
  isBuildStale: vi.fn(() => false),
  reloadForNewBuild: vi.fn(() => true),
  noteSignInAgain: vi.fn(),
}))

vi.mock('@/lib/staleBuild', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/staleBuild')>()),
  ...stale,
}))

vi.stubGlobal('sessionStorage', {
  getItem: vi.fn(() => null),
  setItem: vi.fn(),
  removeItem: vi.fn(),
})

const { staleBuildGuard, handleNavigationError } = await import('@/router/index')

const to = (fullPath: string) => ({ fullPath }) as RouteLocationNormalized

describe('staleBuildGuard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    stale.isBuildStale.mockReturnValue(false)
    stale.reloadForNewBuild.mockReturnValue(true)
  })

  it('lets navigation through while the build is current', () => {
    expect(staleBuildGuard(to('/admin/posters'))).toBe(true)
    expect(stale.reloadForNewBuild).not.toHaveBeenCalled()
  })

  // The reload waits for a navigation: leaving the page is when its state
  // goes anyway, so coming back to the tab can't drop unsaved edits.
  it('loads the target page fresh on the next navigation after a deploy', () => {
    stale.isBuildStale.mockReturnValue(true)
    expect(staleBuildGuard(to('/admin/posters'))).toBe(false)
    expect(stale.reloadForNewBuild).toHaveBeenCalledWith('/admin/posters')
  })

  it('keeps a key session (memory only) in the page', () => {
    stale.isBuildStale.mockReturnValue(true)
    useAuthStore().apiKeyToken = 'jwt-token'
    expect(staleBuildGuard(to('/individual-image-settings'))).toBe(true)
    expect(stale.reloadForNewBuild).not.toHaveBeenCalled()
  })

  it('navigates in the page when the loop guard refuses the reload', () => {
    stale.isBuildStale.mockReturnValue(true)
    stale.reloadForNewBuild.mockReturnValue(false)
    expect(staleBuildGuard(to('/admin/posters'))).toBe(true)
  })
})

describe('handleNavigationError', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  const chunkError = new TypeError('Failed to fetch dynamically imported module: http://x/assets/a.js')

  it('reloads the target on a chunk error', () => {
    handleNavigationError(chunkError, to('/admin'))
    expect(stale.reloadForNewBuild).toHaveBeenCalledWith('/admin')
    expect(stale.noteSignInAgain).not.toHaveBeenCalled()
  })

  it('leaves a note for the login page when the reload ends a key session', () => {
    useAuthStore().apiKeyToken = 'jwt-token'
    handleNavigationError(chunkError, to('/individual-image-settings'))
    expect(stale.noteSignInAgain).toHaveBeenCalled()
    expect(stale.reloadForNewBuild).toHaveBeenCalledWith('/individual-image-settings')
  })

  it('ignores other errors', () => {
    handleNavigationError(new Error('boom'), to('/admin'))
    expect(stale.reloadForNewBuild).not.toHaveBeenCalled()
  })
})

// A tab opened before a deploy still points at the old build's chunk files,
// which no longer exist. Loading one fails (the next page after logging in,
// for example), so the app loads the target page fresh, once, to pick up the
// new build instead of silently staying where it was.

const CHUNK_ERROR =
  /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module|Unable to preload CSS/i

const GUARD_KEY = 'opdb-stale-build-reload'
const GUARD_MS = 10_000
const SIGN_IN_AGAIN_KEY = 'opdb-updated-sign-in-again'

export function isChunkLoadError(err: unknown): boolean {
  return err instanceof Error && CHUNK_ERROR.test(err.message)
}

type GuardStorage = Pick<Storage, 'getItem' | 'setItem'>

// sessionStorage can throw on access (storage disabled, some privacy modes).
function sessionStore(): Storage | null {
  try {
    return window.sessionStorage
  } catch {
    return null
  }
}

// The loop guard lives in sessionStorage so it survives the reload; when that
// can't be used, a module variable still stops a loop within this page.
let memoryGuard = 0

function readGuard(storage: GuardStorage | null): number {
  if (storage) {
    try {
      return Number(storage.getItem(GUARD_KEY) ?? 0)
    } catch {
      // fall through to memory
    }
  }
  return memoryGuard
}

function writeGuard(storage: GuardStorage | null, now: number): void {
  memoryGuard = now
  try {
    storage?.setItem(GUARD_KEY, String(now))
  } catch {
    // memory guard only
  }
}

interface ReloadDeps {
  storage: GuardStorage | null
  go: (url: string) => void
  now: () => number
  origin: string
}

// Loads `path` fresh unless that already happened in the last few seconds
// (a chunk that is really broken must not reload the page forever). Only
// within this origin: a route path like "//host/x" would otherwise read as
// protocol-relative.
export function reloadForNewBuild(
  path: string,
  deps: ReloadDeps = {
    storage: sessionStore(),
    go: (u) => window.location.assign(u),
    now: () => Date.now(),
    origin: window.location.origin,
  },
): boolean {
  let target: URL
  try {
    target = new URL(path, deps.origin)
  } catch {
    return false
  }
  if (target.origin !== deps.origin) return false
  const last = readGuard(deps.storage)
  const now = deps.now()
  if (last && now - last < GUARD_MS) return false
  writeGuard(deps.storage, now)
  deps.go(target.pathname + target.search + target.hash)
  return true
}

type NoteStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

// A key session lives in memory only, so a reload ends it: the login page
// then says why the key is asked for again.
export function noteSignInAgain(storage: NoteStorage | null = sessionStore()): void {
  try {
    storage?.setItem(SIGN_IN_AGAIN_KEY, '1')
  } catch {
    // no note then
  }
}

export function takeSignInAgainNote(storage: NoteStorage | null = sessionStore()): boolean {
  try {
    if (!storage?.getItem(SIGN_IN_AGAIN_KEY)) return false
    storage.removeItem(SIGN_IN_AGAIN_KEY)
    return true
  } catch {
    return false
  }
}

// Each build's page names its own entry script (/assets/index-<hash>.js), so a
// different name on the server's page means a newer build is deployed.
export function entryScript(html: string): string | null {
  const tag = html.match(/<script\b[^>]*\btype="module"[^>]*>/i)?.[0]
  return tag?.match(/\bsrc="([^"]+)"/i)?.[1] ?? null
}

function scriptPath(src: string): string {
  try {
    return new URL(src, 'http://x').pathname
  } catch {
    return src
  }
}

interface BuildCheckDeps {
  current: string | null // this page's entry script
  fetchPage: () => Promise<string>
}

export type BuildCheck = 'current' | 'stale' | 'unknown'

export async function checkForNewBuild(deps: BuildCheckDeps): Promise<BuildCheck> {
  if (!deps.current) return 'unknown'
  let served: string | null
  try {
    served = entryScript(await deps.fetchPage())
  } catch {
    return 'unknown'
  }
  if (!served) return 'unknown'
  return scriptPath(served) === scriptPath(deps.current) ? 'current' : 'stale'
}

let buildStale = false

// True once a newer build was seen on the server: the router then loads the
// next page fresh (staleBuildGuard in router/index.ts).
export function isBuildStale(): boolean {
  return buildStale
}

const CHECK_EVERY_MS = 30_000

// When the tab comes back into view, check whether a newer build is deployed
// and remember it. The page itself is not reloaded here: that would drop any
// unsaved edits. The next navigation loads its target fresh instead, and the
// router's chunk-error reload is the fallback.
export function watchForNewBuild(): void {
  const current =
    document.querySelector<HTMLScriptElement>('script[type="module"][src]')?.getAttribute('src') ?? null
  let lastCheck = 0
  document.addEventListener('visibilitychange', () => {
    if (buildStale || document.visibilityState !== 'visible') return
    const now = Date.now()
    if (now - lastCheck < CHECK_EVERY_MS) return
    lastCheck = now
    void checkForNewBuild({
      current,
      fetchPage: async () => {
        const res = await fetch('/', { cache: 'no-store' })
        if (!res.ok) throw new Error(String(res.status))
        return res.text()
      },
    }).then((result) => {
      if (result === 'stale') buildStale = true
    })
  })
}

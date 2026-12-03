import { describe, it, expect } from 'vitest'
import { autoIdCandidates, autoIdHint, idTypeChoices, idTypeLabel, AUTO_ID_TYPE } from '@/lib/idPlaceholders'

describe('autoIdCandidates', () => {
  it('reads unambiguous forms from the id itself', () => {
    expect(autoIdCandidates('tt0111161', 'poster')).toEqual(['imdb'])
    expect(autoIdCandidates(' tt0111161 ', 'poster')).toEqual(['imdb'])
    expect(autoIdCandidates('episode-tt0903747-S1E1', 'episode')).toEqual(['imdb'])
    expect(autoIdCandidates('movie-278', 'poster')).toEqual(['tmdb'])
    expect(autoIdCandidates('series-1399', 'backdrop')).toEqual(['tmdb'])
    expect(autoIdCandidates('episode-1399-S1E1', 'episode')).toEqual(['tmdb', 'tvdb'])
  })

  it('tries a plain number as TVDB, Kitsu, MAL in that order', () => {
    expect(autoIdCandidates('81189', 'poster')).toEqual(['tvdb', 'kitsu', 'mal'])
  })

  it('leaves Kitsu and MAL out for logos and episodes (they have neither)', () => {
    expect(autoIdCandidates('81189', 'logo')).toEqual(['tvdb'])
    expect(autoIdCandidates('81189', 'episode')).toEqual(['tvdb'])
    expect(autoIdCandidates('fairy-tail-2018', 'logo')).toEqual([])
  })

  it('takes a slug for a Kitsu slug and rejects the rest', () => {
    expect(autoIdCandidates('fairy-tail-2018', 'poster')).toEqual(['kitsu'])
    expect(autoIdCandidates('', 'poster')).toEqual([])
    expect(autoIdCandidates('not an id!', 'poster')).toEqual([])
  })

  it('accepts only the forms the server takes (services.EffectiveIDType)', () => {
    // The server's tt check is case-sensitive: TT… is no IMDb id (as a poster
    // it can only be a Kitsu slug, as the server would read it).
    expect(autoIdCandidates('TT0111161', 'logo')).toEqual([])
    expect(autoIdCandidates('TT0111161', 'poster')).toEqual(['kitsu'])
    expect(autoIdCandidates('movie-abc', 'logo')).toEqual([])
    expect(autoIdCandidates('episode-1399', 'episode')).toEqual([])
    expect(autoIdCandidates('fairy-tail-', 'poster')).toEqual([])
    expect(autoIdCandidates('a--b', 'poster')).toEqual([])
    expect(autoIdCandidates('-tail', 'poster')).toEqual([])
  })
})

describe('id type choices', () => {
  it('offers Auto first, then the types the kind supports', () => {
    expect(idTypeChoices('poster')).toEqual([AUTO_ID_TYPE, 'imdb', 'tmdb', 'tvdb', 'kitsu', 'mal'])
    expect(idTypeChoices('logo')).toEqual([AUTO_ID_TYPE, 'imdb', 'tmdb', 'tvdb'])
    expect(idTypeLabel(AUTO_ID_TYPE)).toBe('Auto')
  })
})

describe('autoIdHint', () => {
  it('follows the candidate order of the kind', () => {
    expect(autoIdHint('poster')).toContain('a plain number is tried as TVDB, then Kitsu, then MAL')
    expect(autoIdHint('poster')).toContain('Kitsu slug')
    expect(autoIdHint('logo')).toContain('a plain number is TVDB')
    expect(autoIdHint('logo')).not.toContain('Kitsu')
    expect(autoIdHint('episode')).toContain('episode-<number>-S1E1 is tried as TMDb, then TVDB')
    expect(autoIdHint('episode')).toContain('a plain number is TVDB')
    expect(autoIdHint('episode')).not.toContain('MAL')
  })
})

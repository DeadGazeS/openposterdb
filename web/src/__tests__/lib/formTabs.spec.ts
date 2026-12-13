import { describe, it, expect } from 'vitest'
import { formTabFromQuery } from '@/lib/formTabs'

describe('formTabFromQuery', () => {
  it('reads a known tab', () => {
    expect(formTabFromQuery('landscape')).toBe('landscape')
    expect(formTabFromQuery('rating-colours')).toBe('rating-colours')
  })

  // Links saved before the British rename keep opening the colours tab.
  it('accepts the American rating-colors', () => {
    expect(formTabFromQuery('rating-colors')).toBe('rating-colours')
  })

  it('falls back to Image Settings', () => {
    expect(formTabFromQuery(undefined)).toBe('image-settings')
    expect(formTabFromQuery('nope')).toBe('image-settings')
  })
})

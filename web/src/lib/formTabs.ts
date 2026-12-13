// The settings form's tabs, as named in its `?tab=` query parameter.
export type FormTab =
  | 'image-settings'
  | 'rating-order'
  | 'rating-colours'
  | 'poster'
  | 'logo'
  | 'backdrop'
  | 'landscape'
  | 'episode'

export const FORM_TABS: FormTab[] = [
  'image-settings',
  'rating-order',
  'rating-colours',
  'poster',
  'logo',
  'backdrop',
  'landscape',
  'episode',
]

// Names used before, still accepted so saved links keep working.
const TAB_ALIASES: Record<string, FormTab> = { 'rating-colors': 'rating-colours' }

export function formTabFromQuery(q: string | null | undefined): FormTab {
  if (!q) return 'image-settings'
  if ((FORM_TABS as string[]).includes(q)) return q as FormTab
  return TAB_ALIASES[q] ?? 'image-settings'
}

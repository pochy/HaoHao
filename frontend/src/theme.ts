export type ColorTheme = {
  id: string
  label: string
}

export const colorThemeStorageKey = 'haohao.colorTheme'
export const defaultColorTheme = 'github-light'

export const colorThemes = [
  { id: 'one-dark-pro-light', label: 'One Dark Pro Light' },
  { id: 'one-dark-pro-dark', label: 'One Dark Pro Dark' },
  { id: 'github-light', label: 'GitHub Theme Light' },
  { id: 'github-dark', label: 'GitHub Theme Dark' },
  { id: 'dracula-light', label: 'Dracula Light' },
  { id: 'dracula-dark', label: 'Dracula Dark' },
  { id: 'tokyo-night-light', label: 'Tokyo Night Light' },
  { id: 'tokyo-night-dark', label: 'Tokyo Night Dark' },
  { id: 'ayu-light', label: 'Ayu Light' },
  { id: 'ayu-dark', label: 'Ayu Dark' },
  { id: 'gruvbox-light', label: 'Gruvbox Theme Light' },
  { id: 'gruvbox-dark', label: 'Gruvbox Theme Dark' },
  { id: 'catppuccin-light', label: 'Catppuccin Light' },
  { id: 'catppuccin-dark', label: 'Catppuccin Dark' },
  { id: 'monokai-light', label: 'Monokai Light' },
  { id: 'monokai-dark', label: 'Monokai Dark' },
  { id: 'nord-light', label: 'Nord Light' },
  { id: 'nord-dark', label: 'Nord Dark' },
] as const satisfies readonly ColorTheme[]

const colorThemeIds = new Set<string>(colorThemes.map((theme) => theme.id))

export function normalizeColorTheme(value: string | null | undefined): string {
  return value && colorThemeIds.has(value) ? value : defaultColorTheme
}

export function getStoredColorTheme(): string {
  if (typeof window === 'undefined') {
    return defaultColorTheme
  }
  return normalizeColorTheme(window.localStorage.getItem(colorThemeStorageKey))
}

export function applyColorTheme(themeID: string): string {
  const normalized = normalizeColorTheme(themeID)
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.colorTheme = normalized
  }
  return normalized
}

export function saveColorTheme(themeID: string): string {
  const normalized = applyColorTheme(themeID)
  if (typeof window !== 'undefined') {
    window.localStorage.setItem(colorThemeStorageKey, normalized)
  }
  return normalized
}

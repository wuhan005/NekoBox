// Pure locale detection helpers with no browser/vue-i18n dependencies so they can be unit tested in Node.

export const LOCALES = ['zh-CN', 'en', 'ja', 'ko'] as const

export type AppLocale = (typeof LOCALES)[number]

/** Also read by the inline script in index.html; keep them in sync. */
export const LOCALE_STORAGE_KEY = 'nekobox.lang'

/** Cookie read by the backend flamego/i18n middleware on same-origin requests. */
export const LOCALE_COOKIE = 'lang'

export function parseLocale(raw: string | null | undefined): AppLocale | null {
    return LOCALES.find((locale) => locale === raw) ?? null
}

/** Matches browser languages in order of preference, falling back to English if none is supported. */
export function detectLocale(languages: readonly string[]): AppLocale {
    for (const lang of languages) {
        if (!lang) continue
        const base = lang.toLowerCase().split('-')[0]
        if (base === 'zh') return 'zh-CN'
        const found = LOCALES.find((locale) => locale === base)
        if (found) return found
    }
    return 'en'
}

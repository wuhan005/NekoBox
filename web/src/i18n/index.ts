import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import {configure, defineRule} from 'vee-validate'
import {localize, setLocale as setVeeLocale} from '@vee-validate/i18n'
import {all as AllRules} from '@vee-validate/rules'
import zhCNVee from '@vee-validate/i18n/dist/locale/zh_CN.json'
import {createI18n} from 'vue-i18n'

import zhCN from '@/locales/zh-CN'
import {type AppLocale, detectLocale, LOCALE_COOKIE, LOCALE_STORAGE_KEY, parseLocale} from './detect'
import {setTranslator} from './translate'

export * from './detect'
export {t} from './translate'

type MessageSchema = typeof zhCN

declare module 'vue-i18n' {
    // eslint-disable-next-line @typescript-eslint/no-empty-object-type
    export interface DefineLocaleMessage extends MessageSchema {}
}

/** Language options always display their native names regardless of the active locale. */
export const LOCALE_OPTIONS: { value: AppLocale; label: string }[] = [
    {value: 'zh-CN', label: '简体中文'},
    {value: 'en', label: 'English'},
    {value: 'ja', label: '日本語'},
    {value: 'ko', label: '한국어'},
]

const DAYJS_LOCALES: Record<AppLocale, string> = {
    'zh-CN': 'zh-cn',
    en: 'en',
    ja: 'ja',
    ko: 'ko',
}

const VEE_LOCALES: Record<AppLocale, string> = {
    'zh-CN': 'zh_CN',
    en: 'en',
    ja: 'ja',
    ko: 'ko',
}

const localeLoaders = {
    en: () => Promise.all([
        import('@/locales/en'),
        import('@vee-validate/i18n/dist/locale/en.json'),
        import('dayjs/locale/en'),
    ]),
    ja: () => Promise.all([
        import('@/locales/ja'),
        import('@vee-validate/i18n/dist/locale/ja.json'),
        import('dayjs/locale/ja'),
    ]),
    ko: () => Promise.all([
        import('@/locales/ko'),
        import('@vee-validate/i18n/dist/locale/ko.json'),
        import('dayjs/locale/ko'),
    ]),
}

// Register vee-validate rules and default Simplified Chinese messages once at module load.
Object.keys(AllRules).forEach((rule) => {
    defineRule(rule, AllRules[rule])
})
configure({
    generateMessage: localize({
        zh_CN: zhCNVee,
    }),
})
setVeeLocale('zh_CN')

const loadedLocales = new Set<AppLocale>(['zh-CN'])
const pendingLocales = new Map<AppLocale, Promise<void>>()
let localeChange = 0

export function initialLocale(): AppLocale {
    try {
        const cached = parseLocale(localStorage.getItem(LOCALE_STORAGE_KEY))
        if (cached) return cached
    } catch {
        // Fall back to browser language detection if localStorage is unavailable.
    }
    return detectLocale(navigator.languages?.length ? navigator.languages : [navigator.language])
}

export const i18n = createI18n({
    legacy: false,
    locale: initialLocale(),
    fallbackLocale: 'zh-CN',
    messages: {
        'zh-CN': zhCN,
    } as Record<string, MessageSchema>,
})

setTranslator((key, params) => {
    const fn = i18n.global.t as (k: string, named?: Record<string, unknown>) => string
    return params ? fn(key, params) : fn(key)
})

export function currentLocale(): AppLocale {
    return parseLocale(i18n.global.locale.value) ?? 'zh-CN'
}

/** Loads a non-default locale bundle once; failed downloads can be retried. */
export function loadLocale(locale: AppLocale): Promise<void> {
    if (loadedLocales.has(locale) || locale === 'zh-CN') return Promise.resolve()
    let pending = pendingLocales.get(locale)
    if (!pending) {
        pending = localeLoaders[locale]()
            .then(([messages, veeMessages]) => {
                i18n.global.setLocaleMessage(locale, messages.default)
                // Object-form localize merges the dictionary without changing the active vee-validate locale.
                localize({[VEE_LOCALES[locale]]: veeMessages.default})
                loadedLocales.add(locale)
            })
            .finally(() => pendingLocales.delete(locale))
        pendingLocales.set(locale, pending)
    }
    return pending
}

/** Atomically applies all locale settings once the requested bundle is available. */
export async function applyLocale(locale: AppLocale, shouldCommit?: () => boolean): Promise<boolean> {
    const change = ++localeChange
    await loadLocale(locale)
    if (change !== localeChange || (shouldCommit && !shouldCommit())) return false
    i18n.global.locale.value = locale
    setVeeLocale(VEE_LOCALES[locale])
    dayjs.locale(DAYJS_LOCALES[locale])
    document.documentElement.lang = locale
    document.cookie = `${LOCALE_COOKIE}=${locale}; path=/; max-age=31536000; samesite=lax`
    return true
}

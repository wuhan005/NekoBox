import {watch} from 'vue'
import {api} from '@/api/client.ts'
import {
    type AppLocale,
    applyLocale,
    currentLocale,
    i18n,
    LOCALE_STORAGE_KEY,
    parseLocale,
    t,
} from '@/i18n'
import router from '@/router'
import {useAuthStore} from '@/store'
import {ToastSuccess} from '@/utils/notify.ts'

const ACCOUNT_SAVE_DELAY_MS = 300

// Incremented on every explicit local change so an earlier account fetch cannot overwrite it.
let localRevision = 0
let saveTimer: number | undefined

function persistLocalLocale(locale: AppLocale) {
    try {
        localStorage.setItem(LOCALE_STORAGE_KEY, locale)
    } catch {
        // Storage may be unavailable (e.g. private browsing); the choice still holds for this session.
    }
}

async function applyAndPersist(next: AppLocale) {
    await applyLocale(next)
    if (currentLocale() === next) {
        persistLocalLocale(next)
    }
}

/**
 * Switches the UI language, remembers it locally for guests and future visits,
 * and persists it to the signed-in user's account settings.
 */
export async function setLocalePreference(next: AppLocale, options: { notify?: boolean } = {}) {
    const authStore = useAuthStore()
    localRevision++
    await applyAndPersist(next)

    if (!authStore.isSignedIn || currentLocale() !== next) return

    window.clearTimeout(saveTimer)
    if (options.notify) {
        try {
            const {data} = await api.mine.updateMineLanguageSettings({language: next})
            ToastSuccess(data)
        } catch {
            // API errors are shown by the response interceptor; local choice remains active.
        }
        return
    }

    saveTimer = window.setTimeout(() => {
        if (!authStore.isSignedIn) return
        api.mine.updateMineLanguageSettings({language: next}, {silent: true}).catch(() => {
        })
    }, ACCOUNT_SAVE_DELAY_MS)
}

/** Applies a language returned by the backend (e.g. from sign-in), ignoring absent or invalid values. */
export async function applySavedLocale(raw: string | undefined) {
    const saved = parseLocale(raw)
    if (!saved) return
    await applyAndPersist(saved)
}

/** Loads the signed-in user's saved language, keeping the local choice if none is stored yet. */
async function syncAccountLocale() {
    const revision = localRevision
    try {
        const {data} = await api.mine.getMineLanguageSettings({silent: true})
        const saved = parseLocale(data.language)
        if (saved && revision === localRevision) {
            await applyAndPersist(saved)
        }
    } catch {
        // Keep the cached/detected language when account settings cannot be fetched.
    }
}

function syncDocumentTitle() {
    const titleKey = router.currentRoute.value.meta.titleKey as string | undefined
    if (titleKey) {
        document.title = `${t(titleKey)} - NekoBox`
    }
}

/**
 * Keeps locale synchronized across tabs, updates localized page titles on locale changes,
 * and loads the account's saved language whenever a session becomes active.
 */
export function setupLocale() {
    const authStore = useAuthStore()

    window.addEventListener('storage', (e) => {
        if (e.key !== LOCALE_STORAGE_KEY) return
        const next = parseLocale(e.newValue)
        if (next) void applyLocale(next).catch(() => {})
    })

    watch(() => i18n.global.locale.value, () => {
        syncDocumentTitle()
    })

    watch(
        () => (authStore.isSignedIn ? authStore.sessionID : ''),
        (sessionID) => {
            if (sessionID) void syncAccountLocale()
        },
        {immediate: true},
    )
}

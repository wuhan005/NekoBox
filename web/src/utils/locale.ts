import {ref, watch} from 'vue'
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

// Incremented on every explicit local/cross-tab change so an earlier account fetch cannot overwrite it.
let localRevision = 0
let saveTimer: number | undefined

interface SaveJob {
    locale: AppLocale
    sessionID: string
    notify: boolean
    waiters: Array<(saved: boolean) => void>
}

let saveInFlight = false
let pendingSave: SaveJob | null = null

/** True when the most recent account language save failed and can be retried for the active locale. */
export const languageSaveFailed = ref(false)

function activeSessionID(): string {
    const authStore = useAuthStore()
    return authStore.isSignedIn ? authStore.sessionID : ''
}

function persistLocalLocale(locale: AppLocale) {
    try {
        localStorage.setItem(LOCALE_STORAGE_KEY, locale)
    } catch {
        // Storage may be unavailable (e.g. private browsing); the choice still holds for this session.
    }
}

async function applyAndPersist(next: AppLocale, shouldCommit?: () => boolean): Promise<boolean> {
    const applied = await applyLocale(next, shouldCommit)
    if (!applied) return false
    persistLocalLocale(next)
    return true
}

function clearPendingSave(result: boolean) {
    if (!pendingSave) return
    const waiters = pendingSave.waiters
    pendingSave = null
    for (const resolve of waiters) resolve(result)
}

async function flushSaveQueue() {
    if (saveInFlight) return
    saveInFlight = true
    try {
        while (pendingSave) {
            const job = pendingSave
            pendingSave = null

            if (!job.sessionID || activeSessionID() !== job.sessionID || currentLocale() !== job.locale) {
                for (const resolve of job.waiters) resolve(false)
                continue
            }

            let saved = false
            try {
                const {data} = await api.mine.updateMineLanguageSettings(
                    {language: job.locale},
                    {silent: !job.notify},
                )
                saved = true
                const stillCurrent = activeSessionID() === job.sessionID && currentLocale() === job.locale && !pendingSave
                if (stillCurrent) {
                    languageSaveFailed.value = false
                    if (job.notify) ToastSuccess(data)
                }
            } catch {
                // API errors are displayed by the interceptor when notify is true; keep local choice active.
                if (activeSessionID() === job.sessionID && currentLocale() === job.locale && !pendingSave) {
                    languageSaveFailed.value = true
                }
            }

            for (const resolve of job.waiters) resolve(saved)
        }
    } finally {
        saveInFlight = false
    }
}

function enqueueSave(locale: AppLocale, sessionID: string, notify: boolean): Promise<boolean> {
    return new Promise<boolean>((resolve) => {
        if (pendingSave) {
            // Supersede any queued older choice so only the latest selection is sent next.
            const previousWaiters = pendingSave.waiters
            pendingSave = {
                locale,
                sessionID,
                notify: notify || pendingSave.notify,
                waiters: [resolve],
            }
            for (const prevResolve of previousWaiters) prevResolve(false)
        } else {
            pendingSave = {locale, sessionID, notify, waiters: [resolve]}
        }
        void flushSaveQueue()
    })
}

/**
 * Switches the UI language, remembers it locally for guests and future visits,
 * and persists it to the initiating signed-in user's account settings.
 * Returns whether the account save succeeded (or true when no save was needed).
 */
export async function setLocalePreference(next: AppLocale, options: { notify?: boolean } = {}): Promise<boolean> {
    const sessionID = activeSessionID()
    localRevision++
    const applied = await applyAndPersist(next)
    if (!applied) return false
    languageSaveFailed.value = false

    if (!sessionID || activeSessionID() !== sessionID || currentLocale() !== next) {
        return true
    }

    window.clearTimeout(saveTimer)
    if (options.notify) {
        return enqueueSave(next, sessionID, true)
    }

    saveTimer = window.setTimeout(() => {
        if (activeSessionID() !== sessionID || currentLocale() !== next) return
        void enqueueSave(next, sessionID, false)
    }, ACCOUNT_SAVE_DELAY_MS)
    return true
}

/** Retries saving the currently active locale to the signed-in account. */
export function retrySaveLocale(options: { notify?: boolean } = {notify: true}): Promise<boolean> {
    const sessionID = activeSessionID()
    if (!sessionID) {
        languageSaveFailed.value = false
        return Promise.resolve(true)
    }
    window.clearTimeout(saveTimer)
    return enqueueSave(currentLocale(), sessionID, options.notify ?? true)
}

/** Applies a language returned by the backend (e.g. from sign-in), ignoring absent or invalid values. */
export async function applySavedLocale(raw: string | undefined) {
    const saved = parseLocale(raw)
    if (!saved) return
    await applyAndPersist(saved)
}

/** Loads the signed-in user's saved language, keeping the local choice if none is stored yet. */
async function syncAccountLocale(sessionID: string) {
    const revision = localRevision
    const isStillOwner = () => activeSessionID() === sessionID && revision === localRevision
    try {
        const {data} = await api.mine.getMineLanguageSettings({silent: true})
        const saved = parseLocale(data.language)
        if (!saved || !isStillOwner()) return
        await applyAndPersist(saved, isStillOwner)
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
        if (!next) return
        const revision = ++localRevision
        void applyLocale(next, () => revision === localRevision)
            .then((applied) => {
                if (!applied) return
                window.clearTimeout(saveTimer)
                clearPendingSave(false)
                languageSaveFailed.value = false
            })
            .catch(() => {})
    })

    watch(() => i18n.global.locale.value, () => {
        syncDocumentTitle()
    })

    watch(
        () => (authStore.isSignedIn ? authStore.sessionID : ''),
        (sessionID) => {
            window.clearTimeout(saveTimer)
            clearPendingSave(false)
            languageSaveFailed.value = false
            if (sessionID) void syncAccountLocale(sessionID)
        },
        {immediate: true},
    )
}

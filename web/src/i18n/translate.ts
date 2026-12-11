// Lightweight translation entry decoupled from vue-i18n and path aliases.
// The implementation is registered by src/i18n/index.ts at startup.

type Translate = (key: string, params?: Record<string, unknown>) => string

let impl: Translate = (key) => key

export function setTranslator(fn: Translate) {
    impl = fn
}

export function t(key: string, params?: Record<string, unknown>): string {
    return params ? impl(key, params) : impl(key)
}

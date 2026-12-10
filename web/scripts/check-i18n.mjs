import assert from 'node:assert/strict'
import {readdirSync, readFileSync} from 'node:fs'
import {dirname, join, relative} from 'node:path'
import {fileURLToPath} from 'node:url'

import {detectLocale, LOCALES, parseLocale} from '../src/i18n/detect.ts'
import zhCN from '../src/locales/zh-CN.ts'
import en from '../src/locales/en.ts'
import ja from '../src/locales/ja.ts'
import ko from '../src/locales/ko.ts'

const WEB_ROOT = join(dirname(fileURLToPath(import.meta.url)), '..')
const SRC_ROOT = join(WEB_ROOT, 'src')

const dictionaries = {
    'zh-CN': zhCN,
    en,
    ja,
    ko,
}

function flatten(obj, prefix = '') {
    const out = new Map()
    for (const [k, v] of Object.entries(obj)) {
        const key = prefix ? `${prefix}.${k}` : k
        if (typeof v === 'string') {
            out.set(key, v)
        } else if (v && typeof v === 'object') {
            for (const [ck, cv] of flatten(v, key)) out.set(ck, cv)
        }
    }
    return out
}

function placeholders(str) {
    return [...str.matchAll(/\{([a-zA-Z0-9_]+)\}/g)].map((m) => m[1]).sort()
}

const errors = []

// 1. Check dictionary parity & placeholders across all 4 locales.
const base = flatten(zhCN)
const ALLOW_EMPTY = new Set(['zh-CN:legal.nonChineseNotice'])

for (const locale of LOCALES) {
    const map = flatten(dictionaries[locale])
    for (const [key, baseVal] of base) {
        if (!map.has(key)) {
            errors.push(`Missing key in ${locale}: ${key}`)
            continue
        }
        const val = map.get(key)
        if (val.trim() === '' && !ALLOW_EMPTY.has(`${locale}:${key}`)) {
            errors.push(`Empty translation in ${locale}: ${key}`)
        }
        const expectedVars = placeholders(baseVal)
        const actualVars = placeholders(val)
        if (JSON.stringify(expectedVars) !== JSON.stringify(actualVars)) {
            errors.push(`Placeholder mismatch in ${locale}:${key}: expected [${expectedVars}], got [${actualVars}]`)
        }
        // vue-i18n treats bare '@' as linked message syntax; literal '@' must be escaped as {'@'}.
        if (val.replaceAll("{'@'}", '').includes('@')) {
            errors.push(`Unescaped '@' in ${locale}:${key} (escape as {'@'})`)
        }
    }
    for (const key of map.keys()) {
        if (!base.has(key)) errors.push(`Extra key in ${locale}: ${key}`)
    }
}

// 2. Scan src/ for untranslated Chinese UI literals (excluding comments, locales/, content/, api.ts).
const ALLOWLIST = new Map([
    ['src/i18n/index.ts', ['简体中文', '日本語']],
])

function walk(dir) {
    const out = []
    for (const entry of readdirSync(dir, {withFileTypes: true})) {
        const full = join(dir, entry.name)
        if (entry.isDirectory()) {
            if (entry.name === 'locales' || entry.name === 'content') continue
            out.push(...walk(full))
        } else if (/\.(vue|ts)$/.test(entry.name) && full !== join(SRC_ROOT, 'api/api.ts')) {
            out.push(full)
        }
    }
    return out
}

function stripComments(source) {
    let out = ''
    let i = 0
    while (i < source.length) {
        if (source.startsWith('<!--', i)) {
            const end = source.indexOf('-->', i + 4)
            const stop = end === -1 ? source.length : end + 3
            for (let j = i; j < stop; j++) {
                if (source[j] === '\n') out += '\n'
            }
            i = stop
            continue
        }
        if (source.startsWith('/*', i)) {
            const end = source.indexOf('*/', i + 2)
            const stop = end === -1 ? source.length : end + 2
            for (let j = i; j < stop; j++) {
                if (source[j] === '\n') out += '\n'
            }
            i = stop
            continue
        }
        if (source.startsWith('//', i) && (i === 0 || source[i - 1] !== ':')) {
            const end = source.indexOf('\n', i + 2)
            if (end === -1) break
            out += '\n'
            i = end + 1
            continue
        }
        out += source[i]
        i++
    }
    return out
}

const HAN_RE = /\p{Script=Han}/u
for (const file of walk(SRC_ROOT)) {
    const rel = relative(WEB_ROOT, file)
    const allowed = ALLOWLIST.get(rel) ?? []
    const lines = stripComments(readFileSync(file, 'utf8')).split(/\r?\n/)
    for (let i = 0; i < lines.length; i++) {
        const line = lines[i]
        if (!HAN_RE.test(line)) continue
        let scrubbed = line
        for (const item of allowed) scrubbed = scrubbed.replaceAll(item, '')
        if (HAN_RE.test(scrubbed)) {
            errors.push(`${rel}:${i + 1}: untranslated Chinese text: ${line.trim()}`)
        }
    }
}

// 3. Verify pure locale detection helpers.
assert.equal(parseLocale('zh-CN'), 'zh-CN')
assert.equal(parseLocale('en'), 'en')
assert.equal(parseLocale('ja'), 'ja')
assert.equal(parseLocale('ko'), 'ko')
assert.equal(parseLocale('fr'), null)
assert.equal(parseLocale(null), null)
assert.equal(detectLocale(['zh-Hans-CN']), 'zh-CN')
assert.equal(detectLocale(['zh-TW']), 'zh-CN')
assert.equal(detectLocale(['en-US', 'zh-CN']), 'en')
assert.equal(detectLocale(['ja-JP']), 'ja')
assert.equal(detectLocale(['ko-KR']), 'ko')
assert.equal(detectLocale(['fr-FR', 'de-DE']), 'en')
assert.equal(detectLocale(['fr-FR', 'ja']), 'ja')
assert.equal(stripComments('a<!-- 注释\n换行 -->b\nc/* 块注释 */d // 行注释\nhttps://example.com'), 'a\nb\ncd \nhttps://example.com')

if (errors.length > 0) {
    for (const err of errors) console.error(err)
    console.error(`Frontend i18n check failed with ${errors.length} issue(s).`)
    process.exit(1)
}

console.log(`Frontend i18n check passed: ${LOCALES.length} locales, ${base.size} keys verified.`)

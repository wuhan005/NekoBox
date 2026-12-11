import assert from 'node:assert/strict'
import {readdirSync, readFileSync} from 'node:fs'
import {dirname, join, relative} from 'node:path'
import {fileURLToPath} from 'node:url'
import ts from 'typescript'
import {parse as parseSfc} from 'vue/compiler-sfc'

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
const ALLOW_EMPTY = new Set(['zh-CN:legal.nonChineseNotice', 'zh-CN:legal.fallbackNotice'])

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

function replaceRangesKeepingNewlines(source, ranges) {
    if (ranges.length === 0) return source
    ranges.sort((a, b) => a.pos - b.pos)
    let out = ''
    let pos = 0
    for (const range of ranges) {
        if (range.pos < pos) continue
        out += source.slice(pos, range.pos)
        for (let i = range.pos; i < range.end; i++) {
            if (source[i] === '\n') out += '\n'
        }
        pos = range.end
    }
    out += source.slice(pos)
    return out
}

function scriptKindFor(lang) {
    switch (lang) {
        case 'js':
            return ts.ScriptKind.JS
        case 'jsx':
            return ts.ScriptKind.JSX
        case 'tsx':
            return ts.ScriptKind.TSX
        default:
            return ts.ScriptKind.TS
    }
}

function stripTsComments(source, fileName = 'file.ts', lang = 'ts') {
    const sf = ts.createSourceFile(fileName, source, ts.ScriptTarget.Latest, false, scriptKindFor(lang))
    const ranges = []
    const seen = new Set()
    const collect = (list) => {
        if (!list) return
        for (const range of list) {
            if (!seen.has(range.pos)) {
                seen.add(range.pos)
                ranges.push({pos: range.pos, end: range.end})
            }
        }
    }
    const visit = (node) => {
        collect(ts.getLeadingCommentRanges(source, node.pos))
        collect(ts.getTrailingCommentRanges(source, node.end))
        for (const child of node.getChildren(sf)) visit(child)
    }
    visit(sf)
    return replaceRangesKeepingNewlines(source, ranges)
}

function stripCssComments(source, allowLineComments = false) {
    let out = ''
    let i = 0
    while (i < source.length) {
        const ch = source[i]
        if (ch === "'" || ch === '"') {
            const quote = ch
            out += ch
            i++
            while (i < source.length) {
                const c = source[i]
                out += c
                i++
                if (c === '\\' && i < source.length) {
                    out += source[i]
                    i++
                    continue
                }
                if (c === quote) break
            }
            continue
        }
        // Skip unquoted url(...) so protocols like url(https://...) are not treated as // comments.
        if (
            (ch === 'u' || ch === 'U') &&
            source.slice(i, i + 4).toLowerCase() === 'url(' &&
            (i === 0 || !/[a-zA-Z0-9_-]/.test(source[i - 1]))
        ) {
            out += source.slice(i, i + 4)
            i += 4
            while (i < source.length) {
                const c = source[i]
                out += c
                i++
                if (c === '\\' && i < source.length) {
                    out += source[i]
                    i++
                    continue
                }
                if (c === "'" || c === '"') {
                    const quote = c
                    while (i < source.length) {
                        const qc = source[i]
                        out += qc
                        i++
                        if (qc === '\\' && i < source.length) {
                            out += source[i]
                            i++
                            continue
                        }
                        if (qc === quote) break
                    }
                    continue
                }
                if (c === ')') break
            }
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
        if (allowLineComments && source.startsWith('//', i)) {
            const end = source.indexOf('\n', i + 2)
            if (end === -1) break
            out += '\n'
            i = end + 1
            continue
        }
        out += ch
        i++
    }
    return out
}

function stripTemplateComments(templateBlock) {
    if (!templateBlock.ast) return templateBlock.content
    const baseOffset = templateBlock.loc.start.offset
    const ranges = []
    const walkAst = (node) => {
        if (!node) return
        // NodeTypes.COMMENT === 3 in @vue/compiler-core.
        if (node.type === 3) {
            ranges.push({
                pos: node.loc.start.offset - baseOffset,
                end: node.loc.end.offset - baseOffset,
            })
            return
        }
        if (Array.isArray(node.children)) {
            for (const child of node.children) walkAst(child)
        }
    }
    walkAst(templateBlock.ast)
    return replaceRangesKeepingNewlines(templateBlock.content, ranges)
}

function extractScannableSections(source, relPath) {
    if (!relPath.endsWith('.vue')) {
        return {sections: [{startLine: 1, content: stripTsComments(source, relPath, 'ts')}], parseErrors: []}
    }
    const {descriptor, errors: parseErrors} = parseSfc(source, {filename: relPath})
    if (parseErrors.length > 0) {
        return {sections: [], parseErrors}
    }
    const sections = []
    if (descriptor.template) {
        sections.push({
            startLine: descriptor.template.loc.start.line,
            content: stripTemplateComments(descriptor.template),
        })
    }
    if (descriptor.script) {
        sections.push({
            startLine: descriptor.script.loc.start.line,
            content: stripTsComments(descriptor.script.content, relPath, descriptor.script.lang),
        })
    }
    if (descriptor.scriptSetup) {
        sections.push({
            startLine: descriptor.scriptSetup.loc.start.line,
            content: stripTsComments(descriptor.scriptSetup.content, relPath, descriptor.scriptSetup.lang),
        })
    }
    for (const style of descriptor.styles) {
        const allowLineComments = style.lang === 'less' || style.lang === 'scss' || style.lang === 'sass'
        sections.push({
            startLine: style.loc.start.line,
            content: stripCssComments(style.content, allowLineComments),
        })
    }
    for (const block of descriptor.customBlocks) {
        sections.push({
            startLine: block.loc.start.line,
            content: block.content,
        })
    }
    return {sections, parseErrors: []}
}

const HAN_RE = /\p{Script=Han}/u
for (const file of walk(SRC_ROOT)) {
    const rel = relative(WEB_ROOT, file)
    const allowed = ALLOWLIST.get(rel) ?? []
    const source = readFileSync(file, 'utf8')
    const {sections, parseErrors} = extractScannableSections(source, rel)
    for (const err of parseErrors) {
        errors.push(`${rel}: failed to parse Vue SFC: ${err.message}`)
    }
    for (const section of sections) {
        const lines = section.content.split(/\r?\n/)
        for (let i = 0; i < lines.length; i++) {
            const line = lines[i]
            if (!HAN_RE.test(line)) continue
            let scrubbed = line
            for (const item of allowed) scrubbed = scrubbed.replaceAll(item, '')
            if (HAN_RE.test(scrubbed)) {
                errors.push(`${rel}:${section.startLine + i}: untranslated Chinese text: ${line.trim()}`)
            }
        }
    }
}

// 3. Verify pure locale detection and comment-stripping helpers.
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
assert.equal(
    stripTsComments('const a = "image/*"; /* 注释 */ const b = /[\'"]/; // 行注释\nconst c = `${`嵌套`}尾巴`'),
    'const a = "image/*";  const b = /[\'"]/; \nconst c = `${`嵌套`}尾巴`',
)
assert.equal(
    stripCssComments('/* 注释 */\n.a { background: url(https://example.com/a.png); content: "中文"; } // 行注释', true),
    '\n.a { background: url(https://example.com/a.png); content: "中文"; } ',
)
assert.deepEqual(
    extractScannableSections(
        '<template>\n<!-- <script>注释</script> -->\n<!-- 多行\n注释 --><input accept="image/*"><button>提交</button>\n</template>\n<script setup lang="ts">\nconst re = /[\'"]/\n// 注释\nconst s = `${`a`}文案`\n</script>',
        'Test.vue',
    ),
    {
        sections: [
            {startLine: 1, content: '\n\n\n<input accept="image/*"><button>提交</button>\n'},
            {startLine: 6, content: '\nconst re = /[\'"]/\n\nconst s = `${`a`}文案`\n'},
        ],
        parseErrors: [],
    },
)

if (errors.length > 0) {
    for (const err of errors) console.error(err)
    console.error(`Frontend i18n check failed with ${errors.length} issue(s).`)
    process.exit(1)
}

console.log(`Frontend i18n check passed: ${LOCALES.length} locales, ${base.size} keys verified.`)

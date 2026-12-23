import {micromark} from 'micromark'
import {gfmStrikethrough, gfmStrikethroughHtml} from 'micromark-extension-gfm-strikethrough'

// Raw HTML in the source is escaped, so the result can be used with v-html.
// Single tildes are kept as text, since they often end a sentence in Chinese.
export function renderMarkdown(source: string): string {
    return micromark(source, {
        extensions: [gfmStrikethrough({singleTilde: false})],
        htmlExtensions: [gfmStrikethroughHtml()],
    })
}

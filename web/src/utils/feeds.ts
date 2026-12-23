import {loadGlobalConfig} from '@/utils/config.ts'

export interface ChangeLogItem {
    content: string;
    publishedAt: string;
}

async function fetchChangeLogs(suffix: string) {
    const {changeLogURL} = await loadGlobalConfig()
    if (!changeLogURL) return null
    return (await (await fetch(changeLogURL + suffix)).json()).data
}

export async function getLatestChangeLog(): Promise<ChangeLogItem | null> {
    return (await fetchChangeLogs('/latest'))?.latest ?? null
}

export async function getChangeLogs(): Promise<ChangeLogItem[]> {
    return (await fetchChangeLogs('?pageSize=100'))?.items ?? []
}

export async function getSponsors() {
    return await (await fetch('https://json.n3ko.cc/nekobox-sponsor/index.json')).json()
}

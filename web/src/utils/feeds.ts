import {loadGlobalConfig} from '@/utils/config.ts'

export interface ChangeLogItem {
    content: string;
    date: string;
}

export async function getChangeLogs(): Promise<{ data: ChangeLogItem[] }> {
    const {changeLogURL} = await loadGlobalConfig()
    if (!changeLogURL) return {data: []}
    return await (await fetch(changeLogURL)).json()
}

export async function getSponsors() {
    return await (await fetch('https://json.n3ko.cc/nekobox-sponsor/index.json')).json()
}

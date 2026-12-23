import {expect, type Page} from '@playwright/test';
import {test} from './coverage';
import {globalConfig, mockFrontend, respond} from './helpers';

test.use({timezoneId: 'Asia/Shanghai'});
test.beforeEach(mockFrontend);

test('the home page shows the latest change log', async ({page}) => {
    await page.goto('/');
    const card = page.locator('.uk-card');
    await expect(card.locator('.uk-article-meta')).toContainText('2026-11-07 12:00:00');
    await expect(card.locator('del')).toHaveText('Old');
    await expect(card.getByRole('link', {name: 'new', exact: true})).toHaveAttribute('href', 'https://example.com/new');
    await expect(card).not.toContainText('Earlier');
});

test('the change log page shows every change log', async ({page}) => {
    await page.goto('/change-logs');
    const logs = page.locator('.uk-description-list > div');
    await expect(logs.locator('dt')).toHaveText(['2026-11-07 12:00:00', '2026-11-06 12:00:00']);
    await expect(logs.first().locator('del')).toHaveText('Old');
    // Single tildes and raw HTML stay as text.
    await expect(logs.last().locator('dd')).toHaveText('Earlier~log~ <b>raw</b>');
    await expect(logs.last().locator('del, b')).toHaveCount(0);
});

for (const path of ['/', '/change-logs']) {
    for (const {name, mock} of [
        {
            name: 'the URL is empty',
            mock: (page: Page) => page.route('**/api/config', route => respond(route, {...globalConfig, changeLogURL: ''})),
        },
        {
            name: 'the API returns an error',
            mock: (page: Page) => page.route(url => url.href.startsWith(globalConfig.changeLogURL),
                route => route.fulfill({status: 404, json: {error: 404, msg: 'Not found'}})),
        },
    ]) {
        test(`${path} shows no change logs when ${name}`, async ({page}) => {
            const errors: Error[] = [];
            page.on('pageerror', error => errors.push(error));
            await mock(page);
            await page.goto(path, {waitUntil: 'networkidle'});
            await expect(page.locator('.uk-card')).toBeVisible();
            await expect(page.locator('.uk-article-meta, .uk-description-list > div')).toHaveCount(0);
            expect(errors).toEqual([]);
        });
    }
}

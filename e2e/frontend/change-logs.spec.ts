import {expect} from '@playwright/test';
import {test} from './coverage';
import {globalConfig, mockFrontend, respond} from './helpers';

test.beforeEach(mockFrontend);

for (const path of ['/', '/change-logs']) {
    test(`${path} loads change logs from the configured URL`, async ({page}) => {
        const request = page.waitForRequest(globalConfig.changeLogURL);
        await page.goto(path);
        await request;
        await expect(page.getByText('Test log')).toBeVisible();
    });

    test(`${path} shows no change logs when the URL is empty`, async ({page}) => {
        const errors: Error[] = [];
        page.on('pageerror', error => errors.push(error));
        await page.route('**/api/config', route => respond(route, {...globalConfig, changeLogURL: ''}));
        const response = page.waitForResponse('**/api/config');
        await page.goto(path);
        await response;
        await expect(page.locator('.uk-card')).toBeVisible();
        await expect(page.locator('.uk-article-meta, .uk-description-list > div')).toHaveCount(0);
        expect(errors).toEqual([]);
    });
}

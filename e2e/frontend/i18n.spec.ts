import {expect} from '@playwright/test';
import {test} from './coverage';
import {mockFrontend, mockFrontendRoutes, respond} from './helpers';

test('guest language switch persists across reloads and updates Accept-Language header and cookie', async ({page, baseURL}) => {
    const acceptLanguages: string[] = [];
    await mockFrontendRoutes({page, baseURL});
    page.on('request', req => {
        if (new URL(req.url()).pathname.startsWith('/api/')) {
            const header = req.headers()['accept-language'];
            if (header) acceptLanguages.push(header);
        }
    });

    await page.goto('/');
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
    await expect(page.locator('nav').getByRole('link', {name: '登录', exact: true})).toBeVisible();

    // Switch to Japanese via header language switcher while logged out.
    await page.locator('.language-switch-trigger').click();
    await page.getByRole('menuitemradio', {name: '日本語'}).click();

    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.locator('nav').getByRole('link', {name: 'ログイン', exact: true})).toBeVisible();
    await expect.poll(() => page.evaluate(() => localStorage.getItem('nekobox.lang'))).toBe('ja');
    await expect.poll(() => page.evaluate(() => document.cookie)).toContain('lang=ja');

    // Reloading remembers Japanese and sends Accept-Language: ja to API.
    acceptLanguages.length = 0;
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.locator('nav').getByRole('link', {name: 'ログイン', exact: true})).toBeVisible();
    await expect.poll(() => acceptLanguages.includes('ja')).toBe(true);
});

test('signing in applies the account language preference immediately', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.route('**/api/auth/sign-in', route => respond(route, {
        profile: {uid: 'alice', domain: 'alice', name: 'Alice', language: 'ko'},
        sessionID: 'test-session',
    }));
    await page.route('**/api/mine/settings/language', route => respond(route, {language: 'ko'}));

    await page.goto('/sign-in');
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
    await page.locator('input[name="email"]').fill('alice@example.com');
    await page.locator('input[name="password"]').fill('Password123!');
    await page.locator('button[type="submit"]').click();

    await expect(page).toHaveURL('/@alice');
    await expect(page.locator('html')).toHaveAttribute('lang', 'ko');
    await expect(page.locator('nav').getByRole('link', {name: '설정', exact: true})).toBeVisible();
    await expect.poll(() => page.evaluate(() => localStorage.getItem('nekobox.lang'))).toBe('ko');
});

test('restored session syncs account language and settings page updates it on server', async ({page, baseURL}) => {
    let savedLanguage: string | undefined = 'en';
    const updates: string[] = [];

    await mockFrontend({page, baseURL});
    await page.route('**/api/mine/settings/language', route => {
        if (route.request().method() === 'GET') {
            return respond(route, savedLanguage ? {language: savedLanguage} : {});
        }
        const body = route.request().postDataJSON() as {language: string};
        savedLanguage = body.language;
        updates.push(body.language);
        return respond(route, 'Language settings updated');
    });

    await page.goto('/settings');
    // Account had English saved, so UI switches to English on session restore.
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('tab', {name: 'Preferences', exact: true})).toBeVisible();

    // Change language to Japanese in Preferences tab.
    await page.getByRole('tab', {name: 'Preferences', exact: true}).click();
    await page.locator('#settings-language').selectOption('ja');

    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.getByRole('tab', {name: '環境設定', exact: true})).toBeVisible();
    await expect.poll(() => updates).toEqual(['ja']);

    // Signing out keeps the chosen language instead of jumping back.
    await page.getByRole('tab', {name: 'プロフィール', exact: true}).click();
    await page.getByRole('button', {name: 'ログアウト', exact: true}).click();
    await expect(page).toHaveURL('/');
    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.locator('nav').getByRole('link', {name: 'ログイン', exact: true})).toBeVisible();
});

test('legal document loads translated content when non-Chinese locale is active', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.addInitScript(() => localStorage.setItem('nekobox.lang', 'en'));

    await page.goto('/terms');
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('note')).toContainText('Simplified Chinese version shall prevail');
    await expect(page.locator('.legal-document h1').first()).toContainText('Terms of Service');
    await expect(page).toHaveTitle('Terms of Service - NekoBox');
});

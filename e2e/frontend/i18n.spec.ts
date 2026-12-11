import {expect} from '@playwright/test';
import {test} from './coverage';
import {mockFrontend, mockFrontendRoutes, respond} from './helpers';

async function selectDropdownOption(page: import('@playwright/test').Page, selector: string, label: string) {
    await page.locator(selector).click();
    await page.getByRole('option', {name: label, exact: true}).click();
}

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

    // Change language to Japanese in Preferences tab using the custom UkSelect dropdown.
    await page.getByRole('tab', {name: 'Preferences', exact: true}).click();
    await selectDropdownOption(page, '#settings-language', '日本語');

    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.getByRole('tab', {name: '環境設定', exact: true})).toBeVisible();
    await expect(page.locator('#settings-language')).toContainText('日本語');
    await expect.poll(() => updates).toEqual(['ja']);

    // Verify theme UkSelect supports keyboard navigation (ArrowDown + Enter).
    const themeSelect = page.locator('#settings-theme');
    await themeSelect.focus();
    await page.keyboard.press('ArrowDown');
    await expect(themeSelect).toHaveAttribute('aria-expanded', 'true');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await expect(themeSelect).toHaveAttribute('aria-expanded', 'false');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');

    // Signing out keeps the chosen language instead of jumping back.
    await page.getByRole('tab', {name: 'プロフィール', exact: true}).click();
    await page.getByRole('button', {name: 'ログアウト', exact: true}).click();
    await expect(page).toHaveURL('/');
    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.locator('nav').getByRole('link', {name: 'ログイン', exact: true})).toBeVisible();
});

test('legal document loads translated content and falls back cleanly on error', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.addInitScript(() => localStorage.setItem('nekobox.lang', 'en'));

    await page.goto('/terms');
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('note')).toContainText('Simplified Chinese version shall prevail');
    await expect(page.locator('.legal-document h1').first()).toContainText('Terms of Service');
    await expect(page).toHaveTitle('Terms of Service - NekoBox');

    // Simulate a failed translation chunk when navigating to Privacy Policy.
    await page.route('**/src/content/en/privacy.md*', route => route.abort('failed'));
    await page.getByRole('link', {name: 'Privacy Policy', exact: true}).click();
    await expect(page).toHaveURL('/privacy');
    await expect(page.getByRole('note')).toContainText('Failed to load the translated document');
    await expect(page.locator('.legal-document h1').first()).toContainText('隐私政策');
    await expect(page).toHaveTitle('Privacy Policy - NekoBox');
});

test('language switcher supports keyboard activation and restores focus appropriately', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.goto('/');

    const trigger = page.locator('.language-switch-trigger');
    await trigger.focus();
    await page.keyboard.press('Space');
    await expect(trigger).toHaveAttribute('aria-expanded', 'true');
    await expect(page.getByRole('menuitemradio', {name: 'English'})).toBeVisible();

    await page.keyboard.press('Escape');
    await expect(trigger).toHaveAttribute('aria-expanded', 'false');
    await expect(trigger).toBeFocused();

    await page.keyboard.press('Enter');
    await expect(trigger).toHaveAttribute('aria-expanded', 'true');
    await page.getByRole('menuitemradio', {name: 'English'}).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(trigger).toBeFocused();

    await trigger.click();
    await expect(trigger).toHaveAttribute('aria-expanded', 'true');
    await page.locator('nav').first().click();
    await expect(trigger).toHaveAttribute('aria-expanded', 'false');
    await expect(trigger).not.toBeFocused();
});

test('failed language save surfaces retry control, survives failed replacement bundle, and clears on retry or cross-tab sync', async ({page, baseURL}) => {
    let failSaves = true;
    const savedBodies: string[] = [];

    await mockFrontend({page, baseURL});
    await page.route('**/src/locales/ko.ts*', route => route.abort('failed'));
    await page.route('**/api/mine/settings/language', route => {
        if (route.request().method() === 'GET') {
            return respond(route, {language: 'en'});
        }
        const body = route.request().postDataJSON() as {language: string};
        savedBodies.push(body.language);
        if (failSaves) {
            return respond(route, {msg: 'save failed'}, 500);
        }
        return respond(route, 'Language settings updated');
    });

    await page.goto('/settings');
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await page.getByRole('tab', {name: 'Preferences', exact: true}).click();
    await selectDropdownOption(page, '#settings-language', '日本語');

    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    const retryButton = page.getByRole('button', {name: '再試行', exact: true});
    await expect(retryButton).toBeVisible();

    // Selecting an unloaded bundle that fails to download keeps Japanese active and preserves the retry prompt.
    await selectDropdownOption(page, '#settings-language', '한국어');
    await expect(page.locator('html')).toHaveAttribute('lang', 'ja');
    await expect(page.locator('#settings-language')).toContainText('日本語');
    await expect(retryButton).toBeVisible();

    // Retrying persists Japanese and clears the alert.
    failSaves = false;
    await retryButton.click();
    await expect(retryButton).toBeHidden();
    await expect.poll(() => savedBodies).toEqual(['ja', 'ja']);

    // Fail another save, then accept a cross-tab storage switch to English; failure state must clear.
    failSaves = true;
    await selectDropdownOption(page, '#settings-language', '简体中文');
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
    const zhRetryButton = page.getByRole('button', {name: '重试', exact: true});
    await expect(zhRetryButton).toBeVisible();

    await page.evaluate(() => {
        window.dispatchEvent(new StorageEvent('storage', {
            key: 'nekobox.lang',
            oldValue: 'zh-CN',
            newValue: 'en',
        }));
    });
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('button', {name: 'Retry', exact: true})).toBeHidden();
    await expect(zhRetryButton).toBeHidden();
});

test('stale account language bundle cannot commit after signing out', async ({page, baseURL}) => {
    let markRequested!: () => void;
    let releaseJaBundle: (() => void) | undefined;
    const jaBundleRequested = new Promise<void>(resolve => { markRequested = resolve; });

    await mockFrontend({page, baseURL});
    await page.route('**/api/mine/settings/language', route => respond(route, {language: 'ja'}));
    await page.route('**/src/locales/ja.ts*', async route => {
        markRequested();
        await new Promise<void>(done => { releaseJaBundle = done; });
        await route.continue();
    });

    try {
        await page.goto('/settings', {waitUntil: 'domcontentloaded'});
        await jaBundleRequested;
        await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');

        // Sign out before account A's Japanese locale bundle finishes downloading.
        await page.getByRole('button', {name: '退出登录', exact: true}).click();
        await expect(page).toHaveURL('/');

        // Releasing the delayed bundle must not mutate the signed-out UI or cookie.
        releaseJaBundle?.();
        await page.waitForTimeout(300);
        await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
        await expect.poll(() => page.evaluate(() => document.cookie)).not.toContain('lang=ja');
    } finally {
        releaseJaBundle?.();
    }
});

test('sign-in still completes if the saved locale bundle fails to download', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.route('**/src/locales/ko.ts*', route => route.abort('failed'));
    await page.route('**/api/auth/sign-in', route => respond(route, {
        profile: {uid: 'alice', domain: 'alice', name: 'Alice', language: 'ko'},
        sessionID: 'test-session',
    }));
    await page.route('**/api/mine/settings/language', route => respond(route, {language: 'ko'}));

    await page.goto('/sign-in');
    await page.locator('input[name="email"]').fill('alice@example.com');
    await page.locator('input[name="password"]').fill('Password123!');
    await page.locator('button[type="submit"]').click();

    await expect(page).toHaveURL('/@alice');
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
    await expect(page.locator('nav').getByRole('link', {name: '设置', exact: true})).toBeVisible();
});

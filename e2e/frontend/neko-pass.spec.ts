import {expect, type Page} from '@playwright/test';
import {test} from './coverage';
import {holdNextRequest, mockFrontend, mockFrontendRoutes, profile, respond} from './helpers';

const mockPassPlan = (page: Page, prices: Record<string, unknown>[]) =>
    page.route('**/api/subscription/plans/neko_pass', route => respond(route, {code: 'neko_pass', prices}));

test('Neko Pass shows the prices but no checkout before Creem is ready', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [
        {period: 'month', enabled: false, priceCents: 990, currency: 'CNY'},
        {period: 'year', enabled: false, priceCents: 9900, currency: 'CNY'},
    ]);

    await page.goto('/pass');
    await expect(page.getByText('头像旁挂上闪亮 NekoPass 徽标', {exact: true})).toBeVisible();
    await expect(page.getByText('提问箱留言、回复都能多图齐发', {exact: true})).toHaveCount(0);
    await expect(page.getByText('¥9.9', {exact: true})).toBeVisible();
    await expect(page.getByText('/ 月', {exact: true})).toBeVisible();
    await page.getByRole('button', {name: '年付'}).click();
    await expect(page.getByText('¥99', {exact: true})).toBeVisible();
    await expect(page.getByText('/ 年', {exact: true})).toBeVisible();
    await expect(page.getByText('即将上线，敬请期待', {exact: false})).toBeVisible();
    await expect(page.getByRole('button', {name: '即将上线'})).toBeDisabled();
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);
});

test('Neko Pass hides the period switch for a single price', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [{period: 'year', enabled: true, priceCents: 9900, currency: 'CNY'}]);

    await page.goto('/pass');
    await expect(page.getByText('¥99', {exact: true})).toBeVisible();
    await expect(page.getByRole('button', {name: '月付'})).toHaveCount(0);
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toBeVisible();
});

test('Neko Pass asks for a refresh when the plan fails to load', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await page.route('**/api/subscription/plans/neko_pass', route => route.fulfill({status: 500, body: '{}'}));

    await page.goto('/pass');
    await expect(page.getByText('暂时无法加载开通入口，请刷新页面重试。')).toBeVisible();
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);
});

test('Neko Pass sends visitors to sign in before checkout', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await mockPassPlan(page, [{period: 'month', enabled: true, priceCents: 990, currency: 'CNY'}]);

    await page.goto('/pass?checkout=returned');
    await expect(page.getByText('付款确认后，权益会自动开通。')).toBeVisible();
    await expect(page.getByRole('link', {name: '查看我的提问箱'})).toHaveCount(0);
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);
    await page.getByRole('link', {name: '登录后开通'}).click();
    await expect(page).toHaveURL('/sign-in?to=/pass');
});

test('Neko Pass restores checkout after a failed request', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [{period: 'month', enabled: true, priceCents: 990, currency: 'CNY'}]);
    const checkoutAPI = '**/api/subscription/checkout';
    const first = await holdNextRequest(page, checkoutAPI);
    const checkout = page.getByRole('button', {name: '开通 NekoPass'});
    const loading = page.getByRole('button', {name: '正在打开付款页面…'});

    await page.goto('/pass');
    await checkout.click();
    await expect(loading).toBeDisabled();
    const message = '暂时无法打开付款页面，请稍后再试';
    await (await first.request).fulfill({status: 502, json: {error: 502, msg: message}});
    await expect(page.getByText(message, {exact: true})).toBeVisible();
    await expect(page).toHaveURL('/pass');
    await expect(checkout).toBeEnabled();

    const retry = await holdNextRequest(page, checkoutAPI);
    const checkoutURL = 'https://checkout.creem.io/nekobox-retry';
    // A 204 keeps the pass page open for coverage collection after the navigation request.
    await page.route(checkoutURL, route => route.fulfill({status: 204}));
    const payment = page.waitForResponse(checkoutURL);
    await checkout.click();
    const request = await retry.request;
    expect(request.request().postDataJSON()).toEqual({code: 'neko_pass', period: 'month'});
    await respond(request, {url: checkoutURL});
    expect((await payment).status()).toBe(204);
});

test('Neko Pass opens Creem checkout and shows the badge on an eligible profile', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [
        {period: 'month', enabled: true, priceCents: 1250, currency: 'USD'},
        {period: 'year', enabled: false, priceCents: 9900, currency: 'USD'},
    ]);

    const checkoutURL = 'https://checkout.creem.io/nekobox-test';
    await page.route(checkoutURL, route => route.fulfill({body: 'Creem checkout'}));
    await page.route('**/api/subscription/checkout', route => {
        expect(route.request().method()).toBe('POST');
        expect(route.request().headers().authorization).toBe('Token test-session');
        expect(route.request().postDataJSON()).toEqual({code: 'neko_pass', period: 'month'});
        return respond(route, {url: checkoutURL});
    });

    await page.goto('/pass');
    await page.getByRole('button', {name: '年付'}).click();
    await expect(page.getByRole('button', {name: '即将上线'})).toBeDisabled();
    await page.getByRole('button', {name: '月付'}).click();
    await expect(page.getByText('US$12.5', {exact: true})).toBeVisible();
    await page.getByRole('button', {name: '开通 NekoPass'}).click();
    await expect(page).toHaveURL(checkoutURL);

    const extraFeature = {limit: 12, modes: ['compact', 'expanded']};
    let features: Record<string, unknown> = {avatar_badge: true, extra_feature: extraFeature};
    await page.route('**/api/users/alice/profile', route => respond(route, {...profile('alice'), features}));
    await page.goto('/pass?checkout=returned');
    await page.getByRole('link', {name: '查看我的提问箱'}).click();
    const badge = page.getByRole('img', {name: 'Neko Pass 会员'});
    await expect(badge).toBeVisible();
    await page.emulateMedia({colorScheme: 'light'});
    await expect(badge).toHaveCSS('background-color', 'rgb(91, 63, 197)');
    await page.emulateMedia({colorScheme: 'dark'});
    await expect(badge).toHaveCSS('background-color', 'rgb(199, 183, 255)');

    features = {avatar_badge: false, extra_feature: extraFeature};
    await page.reload();
    await expect(page.getByRole('heading', {name: 'Alice'})).toBeVisible();
    await expect(badge).toHaveCount(0);
});

test('the footer links to the original sponsor page', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await page.route('https://json.n3ko.cc/nekobox-sponsor/index.json', route => respond(route, [
        {content: '<tr><td>Test sponsor</td></tr>'},
    ]));

    await page.goto('/terms');
    await page.getByRole('link', {name: '我要打钱'}).click();
    await expect(page).toHaveURL('/sponsor');
    await expect(page.getByText('谢谢老板 Thanks♪(･ω･)ﾉ', {exact: true})).toBeVisible();
    await expect(page.getByRole('cell', {name: 'Test sponsor'})).toBeVisible();
});

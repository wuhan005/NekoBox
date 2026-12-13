import {expect, type Page} from '@playwright/test';
import {test} from './coverage';
import {holdNextRequest, mockFrontend, mockFrontendRoutes, profile, respond} from './helpers';

const mockPassPlan = (page: Page, prices: Record<string, unknown>[]) =>
    page.route('**/api/subscription/plans/neko_pass', route => respond(route, {code: 'neko_pass', prices}));

const formatLocalTime = (iso: string) => {
    const d = new Date(iso);
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

test('NekoPass shows the prices, duration stepper, and yearly value hint before Creem is ready', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [
        {period: 'month', enabled: false, priceCents: 990, currency: 'CNY', maxUnits: 12},
        {period: 'year', enabled: false, priceCents: 9900, currency: 'CNY', maxUnits: 1},
    ]);

    await page.goto('/pass');
    const heading = page.getByRole('heading', {name: 'NekoPass', exact: true});
    await expect(heading).toBeVisible();
    const badge = heading.locator('img');
    await expect(badge).toBeVisible();
    await expect(badge).toHaveJSProperty('naturalWidth', 48);
    await expect(badge).toHaveCSS('width', '28px');
    await expect(page.getByText('头像旁挂上闪亮的 NekoPass 徽标！', {exact: true})).toBeVisible();
    await expect(page.getByText('提问箱留言、回复支持带多张图片', {exact: true})).toBeVisible();
    await expect(page.getByText('¥9.9', {exact: true})).toBeVisible();
    await expect(page.getByText('/ 月', {exact: true})).toBeVisible();

    const decrease = page.getByRole('button', {name: '减少购买时长'});
    const increase = page.getByRole('button', {name: '增加购买时长'});
    await expect(decrease).toBeDisabled();
    await increase.click();
    await increase.click();
    await expect(decrease).toBeEnabled();
    await expect(page.getByText('¥29.7', {exact: true})).toBeVisible();
    await expect(page.getByText('/ 3 个月', {exact: true})).toBeVisible();
    // Clicking the already active period keeps the chosen duration.
    await page.getByRole('button', {name: '月付'}).click();
    await expect(page.getByText('¥29.7', {exact: true})).toBeVisible();

    // Stepping up to 10 months surfaces the yearly better-value hint; stepping to 12 disables +.
    for (let i = 0; i < 7; i++) await increase.click();
    await expect(page.getByText('¥99', {exact: true})).toBeVisible();
    await expect(page.getByText('/ 10 个月', {exact: true})).toBeVisible();
    await expect(page.getByText('年付 1 年仅需 ¥99，更划算', {exact: true})).toBeVisible();
    await increase.click();
    await increase.click();
    await expect(page.getByText('/ 12 个月', {exact: true})).toBeVisible();
    await expect(increase).toBeDisabled();
    await decrease.click();
    await expect(page.getByText('/ 11 个月', {exact: true})).toBeVisible();

    await page.getByRole('button', {name: '改选年付'}).click();
    await expect(page.getByText('¥99', {exact: true})).toBeVisible();
    await expect(page.getByText('/ 年', {exact: true})).toBeVisible();
    await expect(decrease).toHaveCount(0);
    await expect(increase).toHaveCount(0);

    await expect(page.getByText('即将上线，敬请期待', {exact: false})).toBeVisible();
    await expect(page.getByRole('button', {name: '即将上线'})).toBeDisabled();
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);
});

test('NekoPass hides the period switch for a single price', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [{period: 'year', enabled: true, priceCents: 9900, currency: 'CNY'}]);

    await page.goto('/pass');
    await expect(page.getByText('¥99', {exact: true})).toBeVisible();
    await expect(page.getByRole('button', {name: '月付'})).toHaveCount(0);
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toBeVisible();
});

test('NekoPass asks for a refresh when the plan fails to load', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await page.route('**/api/subscription/plans/neko_pass', route => route.fulfill({status: 500, body: '{}'}));

    await page.goto('/pass');
    await expect(page.getByText('暂时无法加载开通入口，请刷新页面重试。')).toBeVisible();
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);
});

test('NekoPass sends visitors to sign in before checkout', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await mockPassPlan(page, [{period: 'month', enabled: true, priceCents: 990, currency: 'CNY'}]);

    await page.goto('/pass?checkout=returned');
    await expect(page.getByText('付款确认后，权益会自动开通。')).toBeVisible();
    await expect(page.getByRole('link', {name: '查看我的提问箱'})).toHaveCount(0);
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);
    await page.getByRole('link', {name: '登录后开通'}).click();
    await expect(page).toHaveURL('/sign-in?to=/pass');
});

test('NekoPass restores checkout after a failed request', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [
        {period: 'month', enabled: true, priceCents: 990, currency: 'CNY'},
        {period: 'year', enabled: true, priceCents: 9900, currency: 'CNY'},
    ]);
    const checkoutAPI = '**/api/subscription/checkout';
    const first = await holdNextRequest(page, checkoutAPI);
    const checkout = page.getByRole('button', {name: '开通 NekoPass'});
    const loading = page.getByRole('button', {name: '正在打开付款页面…'});

    await page.goto('/pass');
    await checkout.click();
    await expect(loading).toBeDisabled();
    const yearly = page.getByRole('button', {name: '年付'});
    await expect(yearly).toBeDisabled();
    await expect(page.getByRole('button', {name: '月付'})).toBeDisabled();
    await expect(page.getByRole('button', {name: '增加购买时长'})).toBeDisabled();
    const message = '暂时无法打开付款页面，请稍后再试';
    await (await first.request).fulfill({status: 502, json: {error: 502, msg: message}});
    await expect(page.getByText(message, {exact: true})).toBeVisible();
    await expect(page).toHaveURL('/pass');
    await expect(checkout).toBeEnabled();
    await yearly.click();
    await expect(page.getByRole('button', {name: '增加购买时长'})).toHaveCount(0);

    const retry = await holdNextRequest(page, checkoutAPI);
    const checkoutURL = 'https://checkout.creem.io/nekobox-retry';
    // A 204 keeps the pass page open for coverage collection after the navigation request.
    await page.route(checkoutURL, route => route.fulfill({status: 204}));
    const payment = page.waitForResponse(checkoutURL);
    await checkout.click();
    const request = await retry.request;
    expect(request.request().postDataJSON()).toEqual({code: 'neko_pass', period: 'year', units: 1});
    await respond(request, {url: checkoutURL});
    expect((await payment).status()).toBe(204);
});

test('leaving NekoPass cancels a pending checkout without redirecting or showing an error', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [{period: 'month', enabled: true, priceCents: 990, currency: 'CNY'}]);
    const pending = await holdNextRequest(page, '**/api/subscription/checkout');
    const checkoutURL = 'https://checkout.creem.io/obsolete';
    let visited = false;
    await page.route(checkoutURL, route => {
        visited = true;
        return route.fulfill({status: 204});
    });

    await page.goto('/pass');
    await page.getByRole('button', {name: '开通 NekoPass'}).click();
    const held = await pending.request;
    await page.getByRole('navigation').getByText('设置', {exact: true}).click();
    await expect(page.locator('#name')).toHaveValue('Alice');
    await respond(held, {url: checkoutURL});
    await page.waitForLoadState('networkidle');
    expect(visited).toBe(false);
    await expect(page).toHaveURL('/settings');
    await expect(page.getByText('网络错误，请检查网络连接')).toHaveCount(0);
});

test('an expired session invalidates a pending checkout on the pass page', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [{period: 'month', enabled: true, priceCents: 990, currency: 'CNY'}]);
    const sessionCheck = await holdNextRequest(page, '**/api/mine/settings/language');
    const pending = await holdNextRequest(page, '**/api/subscription/checkout');
    const checkoutURL = 'https://checkout.creem.io/expired';
    await page.route(checkoutURL, route => route.fulfill({body: 'Expired checkout'}));
    await page.goto('/pass');
    await page.getByRole('button', {name: '开通 NekoPass'}).click();
    const held = await pending.request;
    await respond(await sessionCheck.request, null, 401);
    await expect(page.getByRole('link', {name: '登录后开通'})).toBeVisible();
    await respond(held, {url: checkoutURL});
    await page.waitForLoadState('networkidle');
    await expect(page).toHaveURL('/pass');
});

test('NekoPass opens Creem checkout and shows the badge on an eligible profile', async ({page, baseURL}) => {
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
        expect(route.request().postDataJSON()).toEqual({code: 'neko_pass', period: 'month', units: 3});
        return respond(route, {url: checkoutURL});
    });

    await page.goto('/pass');
    await page.getByRole('button', {name: '年付'}).click();
    await expect(page.getByRole('button', {name: '即将上线'})).toBeDisabled();
    await page.getByRole('button', {name: '月付'}).click();
    await expect(page.getByText('US$12.5', {exact: true})).toBeVisible();
    await page.getByRole('button', {name: '增加购买时长'}).click();
    await page.getByRole('button', {name: '增加购买时长'}).click();
    await expect(page.getByText('US$37.5', {exact: true})).toBeVisible();
    // Yearly is disabled while monthly is enabled, so the yearly tip stays hidden even above $99.
    for (let i = 0; i < 6; i++) await page.getByRole('button', {name: '增加购买时长'}).click();
    await expect(page.getByRole('button', {name: '改选年付'})).toHaveCount(0);
    for (let i = 0; i < 6; i++) await page.getByRole('button', {name: '减少购买时长'}).click();
    await page.getByRole('button', {name: '开通 NekoPass'}).click();
    await expect(page).toHaveURL(checkoutURL);

    const extraFeature = {limit: 12, modes: ['compact', 'expanded']};
    let features: Record<string, unknown> = {avatar_badge: true, extra_feature: extraFeature};
    await page.route('**/api/users/alice/profile', route => respond(route, {...profile('alice'), features}));
    await page.goto('/pass?checkout=returned');
    await page.getByRole('link', {name: '查看我的提问箱'}).click();
    const badge = page.getByRole('img', {name: 'NekoPass 会员'});
    for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({colorScheme});
        await expect(page.locator('html')).toHaveAttribute('data-theme', colorScheme);
        await expect(badge).toBeVisible();
        await expect(badge).toHaveJSProperty('naturalWidth', 48);
        await expect(badge).toHaveCSS('width', '30px');
    }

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

test('NekoPass purchase history page requires sign-in and supports sync, cancel, and delete', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.goto('/pass/orders');
    await expect(page).toHaveURL('/sign-in?to=/pass/orders');

    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [
        {period: 'month', enabled: true, priceCents: 990, currency: 'CNY', maxUnits: 12},
        {period: 'year', enabled: true, priceCents: 9900, currency: 'CNY', maxUnits: 1},
    ]);

    const pendingSyncOrder = {
        id: 'ord_pending_sync',
        planCode: 'neko_pass',
        period: 'month',
        units: 3,
        status: 'pending',
        currency: 'CNY',
        amountCents: 2970,
        checkoutUrl: 'https://checkout.creem.io/resume-sync',
        createdAt: '2026-12-13T10:05:00Z',
    };
    const pendingCancelOrder = {
        id: 'ord_pending_cancel',
        planCode: 'neko_pass',
        period: 'month',
        units: 1,
        status: 'pending',
        currency: 'CNY',
        amountCents: 990,
        checkoutUrl: 'https://checkout.creem.io/resume-cancel',
        createdAt: '2026-12-13T09:30:00Z',
    };
    const expiredOrder = {
        id: 'ord_expired',
        planCode: 'neko_pass',
        period: 'year',
        units: 1,
        status: 'expired',
        currency: 'CNY',
        amountCents: 9900,
        createdAt: '2026-12-12T10:00:00Z',
    };

    let syncedFromReturn = false;
    await page.route('**/api/subscription/orders', route => respond(route, {
        orders: [pendingSyncOrder, pendingCancelOrder, expiredOrder],
    }));
    await page.route('**/api/subscription/orders/ord_pending_sync/sync', route => {
        syncedFromReturn = true;
        return respond(route, {
            ...pendingSyncOrder,
            status: 'paid',
            checkoutUrl: undefined,
            paidAt: '2026-12-13T10:06:00Z',
            startsAt: '2026-12-13T10:06:00Z',
            endsAt: '2027-03-13T10:06:00Z',
        });
    });
    await page.route('**/api/subscription/orders/ord_pending_cancel/cancel', route => {
        expect(route.request().method()).toBe('POST');
        return respond(route, {
            ...pendingCancelOrder,
            status: 'canceled',
            checkoutUrl: undefined,
            canceledAt: '2026-12-13T10:07:00Z',
        });
    });
    await page.route('**/api/subscription/orders/ord_pending_cancel', route => {
        expect(route.request().method()).toBe('DELETE');
        return respond(route, '订单已删除');
    });

    await page.goto('/pass');
    await expect(page.getByText('ord_pending_sync')).toHaveCount(0);
    await page.getByRole('link', {name: '购买记录'}).click();
    await expect(page).toHaveURL('/pass/orders');
    await expect(page.getByRole('heading', {name: '购买记录'})).toBeVisible();

    const syncItem = page.locator('li', {hasText: 'ord_pending_sync'});
    const cancelItem = page.locator('li', {hasText: 'ord_pending_cancel'});
    const expiredItem = page.locator('li', {hasText: 'ord_expired'});

    await expect(syncItem.getByText('NekoPass · 3 个月', {exact: true})).toBeVisible();
    await expect(syncItem.getByText('ord_pending_sync', {exact: true})).toBeVisible();
    await expect(syncItem.getByText('下单时间')).toHaveCount(0);
    await expect(syncItem.getByText('有效期：')).toHaveCount(0);
    await expect(syncItem.getByRole('link', {name: '继续支付'})).toHaveAttribute('href', 'https://checkout.creem.io/resume-sync');
    await expect(expiredItem.getByText('未支付', {exact: true})).toBeVisible();
    await expect(expiredItem.getByText('有效期：')).toHaveCount(0);
    await expect(expiredItem.getByRole('button')).toHaveCount(0);

    const syncedValidity = `有效期：${formatLocalTime('2026-12-13T10:06:00Z')} 至 ${formatLocalTime('2027-03-13T10:06:00Z')}`;
    await syncItem.getByRole('button', {name: '刷新状态'}).click();
    await expect(syncItem.getByText('已支付', {exact: true})).toBeVisible();
    await expect(syncItem.getByText(syncedValidity, {exact: true})).toBeVisible();
    await expect(page.getByText('支付成功，NekoPass 已开通！', {exact: true})).toBeVisible();
    await expect(syncItem.getByRole('link', {name: '继续支付'})).toHaveCount(0);

    await cancelItem.getByRole('button', {name: '取消订单'}).click();
    await expect(cancelItem.getByText('已取消', {exact: true})).toBeVisible();
    await expect(cancelItem.getByRole('link', {name: '继续支付'})).toHaveCount(0);
    await expect(cancelItem.getByRole('button', {name: '取消订单'})).toHaveCount(0);

    await cancelItem.getByRole('button', {name: '删除'}).click();
    await expect(cancelItem).toHaveCount(0);
    await expect(syncItem).toBeVisible();
    await expect(expiredItem).toBeVisible();

    await page.getByRole('link', {name: '返回 NekoPass'}).click();
    await expect(page).toHaveURL('/pass');

    // Empty purchase history shows the empty state.
    await page.route('**/api/subscription/orders', route => respond(route, {orders: []}));
    await page.goto('/pass/orders');
    await expect(page.getByText('暂无购买记录', {exact: true})).toBeVisible();

    // Returning from checkout auto-syncs the latest pending order and shows the paid confirmation banner.
    syncedFromReturn = false;
    await page.route('**/api/subscription/orders', route => respond(route, {orders: [pendingSyncOrder]}));
    const syncDone = page.waitForResponse('**/api/subscription/orders/ord_pending_sync/sync');
    await page.goto('/pass?checkout=returned');
    await syncDone;
    expect(syncedFromReturn).toBe(true);
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toBeVisible();
    await expect(page.getByText('已为你开通 3 个月 NekoPass。', {exact: true})).toBeVisible();
    await expect(page.getByText(syncedValidity, {exact: true})).toBeVisible();
});

test('NekoPass shows a prominent activation confirmation when returning with a paid order', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [
        {period: 'month', enabled: true, priceCents: 990, currency: 'CNY', maxUnits: 12},
        {period: 'year', enabled: true, priceCents: 9900, currency: 'CNY', maxUnits: 1},
    ]);

    let listedOrders = false;
    await page.route('**/api/subscription/orders', route => {
        listedOrders = true;
        return respond(route, {orders: []});
    });

    const yearlyPaidOrder = {
        id: 'ord_yearly_paid',
        planCode: 'neko_pass',
        period: 'year',
        units: 1,
        status: 'paid',
        currency: 'CNY',
        amountCents: 9900,
        createdAt: '2026-12-13T10:05:00Z',
        paidAt: '2026-12-13T10:06:00Z',
        startsAt: '2026-12-13T10:06:00Z',
        endsAt: '2027-12-13T10:06:00Z',
    };
    const heldSync = await holdNextRequest(page, '**/api/subscription/orders/ord_yearly_paid/sync');

    await page.goto('/pass?checkout=returned&checkout_id=ch_1&order_id=ord_creem&request_id=ord_yearly_paid&signature=sig');
    await expect(page.getByRole('heading', {name: '正在确认支付结果…'})).toBeVisible();

    await respond(await heldSync.request, yearlyPaidOrder);
    expect(listedOrders).toBe(false);

    const banner = page.locator('.uk-alert-success');
    await expect(banner).toBeVisible();
    await expect(banner.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toBeVisible();
    await expect(banner.getByText('已为你开通 1 年 NekoPass。', {exact: true})).toBeVisible();
    await expect(banner.getByText(`有效期：${formatLocalTime(yearlyPaidOrder.startsAt)} 至 ${formatLocalTime(yearlyPaidOrder.endsAt)}`, {exact: true})).toBeVisible();
    await expect(banner.getByRole('link', {name: '查看我的提问箱'})).toHaveAttribute('href', '/@alice');
    await expect(banner.getByRole('link', {name: '查看购买记录'})).toHaveAttribute('href', '/pass/orders');

    for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({colorScheme});
        await expect(page.locator('html')).toHaveAttribute('data-theme', colorScheme);
        await expect(banner).toBeVisible();
    }

    await banner.getByRole('button', {name: '关闭提示'}).click();
    await expect(banner).toHaveCount(0);
    await expect(page).toHaveURL('/pass');

    // Webhook already fulfilled the latest order before redirecting back without request_id.
    let syncedPaidOrder = false;
    const webhookPaidOrder = {
        id: 'ord_webhook_paid',
        planCode: 'neko_pass',
        period: 'month',
        units: 2,
        status: 'paid',
        currency: 'CNY',
        amountCents: 1980,
        createdAt: '2026-12-13T11:00:00Z',
        paidAt: '2026-12-13T11:01:00Z',
    };
    await page.route('**/api/subscription/orders', route => respond(route, {orders: [webhookPaidOrder]}));
    await page.route('**/api/subscription/orders/ord_webhook_paid/sync', route => {
        syncedPaidOrder = true;
        return respond(route, webhookPaidOrder);
    });

    await page.goto('/pass?checkout=returned');
    await expect(banner.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toBeVisible();
    await expect(banner.getByText('已为你开通 2 个月 NekoPass。', {exact: true})).toBeVisible();
    expect(syncedPaidOrder).toBe(false);

    // Defensive parsing if a payment provider appends a second '?' to success_url.
    await page.route('**/api/subscription/orders/ord_embedded_paid/sync', route => respond(route, {
        ...webhookPaidOrder,
        id: 'ord_embedded_paid',
        units: 1,
        amountCents: 990,
    }));
    await page.goto('/pass?checkout=returned?checkout_id=ch_2&request_id=ord_embedded_paid');
    await expect(banner.getByText('已为你开通 1 个月 NekoPass。', {exact: true})).toBeVisible();
});

test('NekoPass handles delayed, failed, and unpaid checkout returns accurately', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await mockPassPlan(page, [{period: 'month', enabled: true, priceCents: 990, currency: 'CNY', maxUnits: 12}]);

    const delayedOrder = {
        id: 'ord_delayed_paid',
        planCode: 'neko_pass',
        period: 'month',
        units: 1,
        status: 'pending',
        currency: 'CNY',
        amountCents: 990,
        createdAt: '2026-12-13T12:00:00Z',
    };
    let delayedAttempts = 0;
    await page.route('**/api/subscription/orders/ord_delayed_paid/sync', route => {
        delayedAttempts++;
        return respond(route, delayedAttempts === 1
            ? delayedOrder
            : {...delayedOrder, status: 'paid', paidAt: '2026-12-13T12:00:02Z'});
    });

    await page.goto('/pass?checkout=returned&request_id=ord_delayed_paid');
    await expect(page.getByRole('heading', {name: '正在确认支付结果…'})).toBeVisible();
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toBeVisible();
    expect(delayedAttempts).toBe(2);

    // A temporary sync error falls back to the pending banner with a manual recheck button.
    let retryAttempts = 0;
    await page.route('**/api/subscription/orders/ord_retry_check/sync', route => {
        retryAttempts++;
        if (retryAttempts === 1) {
            return route.fulfill({status: 502, json: {error: 502, msg: 'Temporary error'}});
        }
        return respond(route, {...delayedOrder, id: 'ord_retry_check', status: 'paid', paidAt: '2026-12-13T12:01:00Z'});
    });

    await page.goto('/pass?checkout=returned&request_id=ord_retry_check');
    await expect(page.getByRole('heading', {name: '正在等待支付确认'})).toBeVisible();
    await expect(page.getByText('付款确认后，权益会自动开通。')).toBeVisible();
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toHaveCount(0);

    await page.getByRole('button', {name: '重新检查'}).click();
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toBeVisible();
    expect(retryAttempts).toBe(2);

    // Canceled or refunded orders must never claim payment succeeded.
    await page.route('**/api/subscription/orders/ord_canceled/sync', route => respond(route, {
        ...delayedOrder,
        id: 'ord_canceled',
        status: 'canceled',
        canceledAt: '2026-12-13T12:02:00Z',
    }));
    await page.goto('/pass?checkout=returned&request_id=ord_canceled');
    await expect(page.getByRole('heading', {name: '订单尚未完成支付'})).toBeVisible();
    await expect(page.getByText('当前订单状态为「已取消」，NekoPass 尚未开通。可前往购买记录查看详情。')).toBeVisible();
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toHaveCount(0);

    await page.route('**/api/subscription/orders/ord_refunded/sync', route => respond(route, {
        ...delayedOrder,
        id: 'ord_refunded',
        status: 'refunded',
        refundedAt: '2026-12-13T12:03:00Z',
    }));
    await page.goto('/pass?checkout=returned&request_id=ord_refunded');
    await expect(page.getByRole('heading', {name: '该订单已退款'})).toBeVisible();
    await expect(page.getByText('当前订单状态为「已退款」，NekoPass 尚未开通。可前往购买记录查看详情。')).toBeVisible();
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已开通！'})).toHaveCount(0);
});

test('NekoPass shows active membership status, renewal copy, and refreshes expiry after renewal', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    const prices = [
        {period: 'month', enabled: true, priceCents: 990, currency: 'CNY', maxUnits: 12},
        {period: 'year', enabled: true, priceCents: 9900, currency: 'CNY', maxUnits: 1},
    ];
    let membership = {
        period: 'month',
        startsAt: '2026-12-13T15:08:00Z',
        endsAt: '2027-01-13T15:08:00Z',
    };
    await page.route('**/api/subscription/plans/neko_pass', route => respond(route, {
        code: 'neko_pass', prices, membership,
    }));

    const checkoutURL = 'https://checkout.creem.io/nekobox-renew';
    await page.route(checkoutURL, route => route.fulfill({status: 204}));
    await page.route('**/api/subscription/checkout', route => {
        expect(route.request().postDataJSON()).toEqual({code: 'neko_pass', period: 'month', units: 3});
        return respond(route, {url: checkoutURL, orderId: 'ord_renew_3m'});
    });

    await page.goto('/pass');
    const initialExpiry = formatLocalTime(membership.endsAt);
    await expect(page.getByText('感谢你开通 NekoPass 支持 NekoBox', {exact: false})).toBeVisible();
    const membershipCard = page.locator('.pass-membership');
    await expect(membershipCard.getByText('NekoPass', {exact: true})).toBeVisible();
    await expect(membershipCard.getByText('已开通', {exact: true})).toBeVisible();
    await expect(membershipCard.getByText(`有效期至 ${initialExpiry}`, {exact: true})).toBeVisible();
    await expect(page.getByText('当前套餐')).toHaveCount(0);
    await expect(page.getByText('续费时长', {exact: true})).toBeVisible();
    await expect(page.getByText(`续费有效期将从 ${initialExpiry} 起叠加`, {exact: true})).toBeVisible();
    await expect(page.getByRole('button', {name: '开通 NekoPass'})).toHaveCount(0);

    await page.getByRole('button', {name: '增加购买时长'}).click();
    await page.getByRole('button', {name: '增加购买时长'}).click();
    const renewPayment = page.waitForResponse(checkoutURL);
    await page.getByRole('button', {name: '续费 NekoPass'}).click();
    expect((await renewPayment).status()).toBe(204);

    // Returning from renewal shows renewal confirmation and refreshes the card's extended expiry.
    const extendedEndsAt = '2027-04-13T15:08:00Z';
    const heldSync = await holdNextRequest(page, '**/api/subscription/orders/ord_renew_3m/sync');
    await page.goto('/pass?checkout=returned&request_id=ord_renew_3m');
    await expect(page.getByText(`有效期至 ${initialExpiry}`, {exact: true})).toBeVisible();

    membership = {...membership, endsAt: extendedEndsAt};
    await respond(await heldSync.request, {
        id: 'ord_renew_3m',
        planCode: 'neko_pass',
        period: 'month',
        units: 3,
        status: 'paid',
        currency: 'CNY',
        amountCents: 2970,
        createdAt: '2026-12-14T01:20:00Z',
        paidAt: '2026-12-14T01:21:00Z',
        startsAt: '2027-01-13T15:08:00Z',
        endsAt: extendedEndsAt,
    });

    const extendedExpiry = formatLocalTime(extendedEndsAt);
    await expect(page.getByRole('heading', {name: '支付成功，NekoPass 已续费！'})).toBeVisible();
    await expect(page.getByText('已为你续费 3 个月 NekoPass。', {exact: true})).toBeVisible();
    await expect(page.getByText(`有效期：${initialExpiry} 至 ${extendedExpiry}`, {exact: true})).toBeVisible();
    await expect(page.getByText(`有效期至 ${extendedExpiry}`, {exact: true})).toBeVisible();
    await expect(page.getByText(`续费有效期将从 ${extendedExpiry} 起叠加`, {exact: true})).toBeVisible();
});

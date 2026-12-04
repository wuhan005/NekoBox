import { expect, test } from '@playwright/test';
import { createHmac, randomUUID } from 'node:crypto';

test('Neko Pass lists the seeded plans before they are enabled for purchase', async ({ page }) => {
    await page.goto('/pass');
    await expect(page.getByText('¥9.9', {exact: true})).toBeVisible();
    await expect(page.getByRole('button', {name: '即将上线'})).toBeDisabled();
    await page.getByRole('button', {name: '年付'}).click();
    await expect(page.getByText('¥99', {exact: true})).toBeVisible();
    await expect(page.getByRole('button', {name: '即将上线'})).toBeDisabled();

    const missingPlan = await page.request.get('/api/subscription/plans/missing');
    expect(missingPlan.status()).toBe(404);
    const checkout = await page.request.post('/api/subscription/checkout', {data: {code: 'neko_pass', period: 'month'}});
    expect(checkout.status()).toBe(401);
});

test('Creem webhook authenticates and acknowledges checkout and refund deliveries', async ({ request }) => {
    const secret = 'e2e-webhook-secret';
    const sign = (body: string) => createHmac('sha256', secret).update(body).digest('hex');
    const webhook = (body: string, signature = sign(body)) => request.post('/api/webhook/creem', {
        data: Buffer.from(body),
        headers: {'content-type': 'application/json', 'creem-signature': signature},
    });
    const event = (eventType: string, object: unknown) => JSON.stringify({eventType, object});
    const orderID = `ord_e2e_${randomUUID()}`;
    const refund = (order: string, refundedAmount: number) => event('refund.created', {
        status: 'succeeded', transaction: {order, amount_paid: 990, refunded_amount: refundedAmount},
    });

    const fullRefund = refund(orderID, 990);
    expect((await webhook(fullRefund, 'not-hex')).status()).toBe(401);
    expect((await webhook(fullRefund, sign(refund(orderID, 250)))).status()).toBe(401);
    expect((await webhook(' '.repeat((1 << 20) + 1))).status()).toBe(400);
    expect((await webhook('{')).status()).toBe(400);
    expect((await webhook(event('subscription.active', {}))).status()).toBe(200);
    expect((await webhook(event('checkout.completed', []))).status()).toBe(400);
    expect((await webhook(event('checkout.completed', {status: 'pending'}))).status()).toBe(200);

    const productID = 'prod_e2e_unmapped';
    const userID = '42';
    const reference = `${userID}.${sign(`nekobox-account:${userID}:${productID}`)}`;
    const completedCheckout = (id: string) => event('checkout.completed', {
        status: 'completed',
        order: {id, product: productID, status: 'paid', created_at: '2026-01-31T12:00:00Z'},
        product: {id: productID, billing_type: 'onetime'},
        metadata: {nekobox_reference: reference},
    });
    expect((await webhook(completedCheckout(''))).status()).toBe(400);
    expect((await webhook(completedCheckout(orderID))).status()).toBe(500);

    expect((await webhook(event('refund.created', []))).status()).toBe(400);
    expect((await webhook(refund('', 990))).status()).toBe(400);
    expect((await webhook(refund(orderID, 250))).status()).toBe(200);
    expect((await webhook(fullRefund)).status()).toBe(200);
    expect((await webhook(fullRefund)).status()).toBe(200);
});

import {expect} from '@playwright/test';
import {test} from './coverage';
import {holdNextRequest, image, mockFrontend, mockFrontendRoutes, profile, respond} from './helpers';

const second = {...image, name: 'second.png'};

for (const {action, domain, path, endpoint, submit} of [
    {action: 'ask', domain: 'bob', path: '/@bob', endpoint: '/api/users/bob/questions', submit: '发送提问'},
    {action: 'answer', domain: 'alice', path: '/@alice/1', endpoint: '/api/mine/questions/1/answer', submit: '更新回答'},
]) {
    test(`Neko Pass members can ${action} with multiple images and retry in order`, async ({page, baseURL}) => {
        await mockFrontend({page, baseURL});
        await page.route(`**/api/users/${domain}/profile`, route => respond(route, {
            ...profile(domain), viewerImageLimit: 9,
        }));
        await page.goto(path);
        if (action === 'ask') await page.locator('textarea[name="content"]').fill('Two pictures');
        const picker = page.locator('input[name="images"]');
        await expect(picker).toHaveJSProperty('multiple', true);
        await picker.setInputFiles([image, {...image, name: 'remove.png'}, second]);
        await page.getByRole('button', {name: '移除图片 remove.png'}).click();
        const button = page.getByRole('button', {name: submit, exact: true});
        for (const status of [500, 200]) {
            const pending = await holdNextRequest(page, '**' + endpoint);
            await button.click();
            const route = await pending.request;
            await expect(picker).toBeDisabled();
            const body = route.request().postData()!;
            expect(body.match(/name="images\[\]"; filename="[^"]+"/g)).toEqual([
                'name="images[]"; filename="first-answer.png"',
                'name="images[]"; filename="second.png"',
            ]);
            await respond(route, 'Saved', status);
            await expect(button).toBeEnabled();
            await expect(picker).toBeEnabled();
            for (const file of [image, second]) {
                await expect(page.getByText(file.name, {exact: true})).toHaveCount(status === 500 ? 1 : 0);
            }
        }
    });
}

test('image limit rejects the entire excess selection and keeps the previous file', async ({page, baseURL}) => {
    await mockFrontend({page, baseURL});
    await page.route('**/api/users/bob/profile', route => respond(route, {...profile('bob'), viewerImageLimit: 2}));
    await page.goto('/@bob');
    const picker = page.locator('input[name="images"]');
    await picker.setInputFiles(image);
    await picker.setInputFiles([second, {...image, name: 'third.png'}]);
    await expect(page.getByText('每次最多只能上传 2 张图片')).toBeVisible();
    await expect(page.getByText(image.name, {exact: true})).toBeVisible();
    await expect(page.getByText(second.name, {exact: true})).toHaveCount(0);
});

test('a visitor cannot use the box owner’s multi-image benefit', async ({page, baseURL}) => {
    await mockFrontendRoutes({page, baseURL});
    await page.route('**/api/users/bob/profile', route => respond(route, {
        ...profile('bob'), features: {avatar_badge: true, max_images: 9}, viewerImageLimit: 1,
    }));
    await page.goto('/@bob');
    const picker = page.locator('input[name="images"]');
    await expect(picker).toHaveJSProperty('multiple', false);
    await picker.setInputFiles(image);
    await picker.setInputFiles(second);
    await expect(page.getByText(image.name, {exact: true})).toHaveCount(0);
    await expect(page.getByText(second.name, {exact: true})).toBeVisible();
});

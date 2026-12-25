// Nach npm run build mit Playwright und Chromium ausführen.
// Ein Admin legt in einer leeren Zentrale direkt den ersten Server an; ohne Admin-Recht zeigt
// „Neuer Host“ vor dem Speichern, in welchen Ordnern angelegt werden darf.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function open(browser, admin, managed, hosts) {
    const page = await browser.newPage({viewport: {width: 1360, height: 900}})
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => { throw e })
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(({admin, managed, hosts}) => {
        window.created = []
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
            CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin, groups: ['Zentrale-Betreiber'], account: 'Test'} : []),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: 'https://test', mode: 'central', hosts, folders: managed, managedFolders: managed}),
            CreateHost: async h => { window.created.push(h); return {...h, id: 7} },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, {admin, managed, hosts})
    await page.goto('http://raxoon.test/')
    return page
}

async function fill(page) {
    const drawer = page.locator('.fui-OverlayDrawer')
    await drawer.getByLabel('Name').fill('Testserver')
    await drawer.getByLabel('Adresse (IP oder DNS)').fill('192.0.2.2')
    return drawer
}

const host = {id: 1, name: 'Alt', ip: '192.0.2.1', tags: [], folder: 'Firma', connectionType: 'ssh'}

chromium.launch().then(async browser => {
    try {
        let page = await open(browser, true, [], [])
        await page.getByRole('button', {name: 'Ersten Server anlegen'}).click()
        let drawer = await fill(page)
        await drawer.getByRole('button', {name: 'Anlegen'}).click()
        await drawer.waitFor({state: 'detached'})
        assert.equal(await page.evaluate(() => window.created[0].folder), '')

        page = await open(browser, false, [], [host])
        await page.getByRole('button', {name: 'Neuer Host'}).first().click()
        drawer = await fill(page)
        await drawer.getByText('Du darfst noch in keinem Ordner Server anlegen.').waitFor()
        assert.ok(await drawer.getByRole('button', {name: 'Anlegen'}).isDisabled())

        page = await open(browser, false, ['Firma'], [host])
        await page.getByRole('button', {name: 'Neuer Host'}).first().click()
        drawer = await fill(page)
        const save = drawer.getByRole('button', {name: 'Anlegen'})
        const folder = drawer.getByRole('combobox', {name: 'Ordner'})
        assert.ok(await save.isDisabled(), 'ohne Ordner')
        await folder.fill('Fremd')
        assert.ok(await save.isDisabled(), 'fremder Ordner')
        await folder.fill('Firma\\Linux')
        assert.ok(await save.isEnabled(), 'Unterordner eines verwalteten Ordners')
        console.log('in Ordnung')
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

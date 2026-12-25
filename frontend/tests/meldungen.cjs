// Nach npm run build mit Playwright und Chromium ausführen.
// Meldungen dürfen weder Seitenleiste noch Seitenpanel verdecken und müssen sich wegklicken lassen.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

chromium.launch().then(async browser => {
    try {
        for (const width of [1000, 1360, 1900]) {
            const page = await browser.newPage({viewport: {width, height: 800}})
            page.setDefaultTimeout(6000)
            const errors = []
            page.on('pageerror', e => errors.push(e.message))
            await page.route('http://raxoon.test/**', route => {
                const name = new URL(route.request().url()).pathname
                return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
            })
            await page.addInitScript(() => {
                window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
                window.go = {main: {App: new Proxy({
                    GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
                    CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin: true, groups: [], account: 'Test'} : []),
                    LockState: async () => ({locked: false}),
                    StartPage: async () => 'hosts',
                    Version: async () => 'Test',
                    LoadHosts: async () => ({server: 'https://test', mode: 'central', hosts: [
                        {id: 1, name: 'Testserver', ip: '192.0.2.1', tags: [], folder: '', connectionType: 'ssh'}]}),
                    CreateHost: async () => { throw new Error('Dafür fehlt die Berechtigung (Verwalten)') },
                }, {get: (obj, key) => obj[key] || (async () => [])})}}
            })
            await page.goto('http://raxoon.test/')
            await page.getByText('Testserver').first().waitFor()

            await page.getByRole('button', {name: /Neuer Host|Host anlegen|^Neu$/}).first().click()
            const drawer = page.locator('.fui-OverlayDrawer')
            await drawer.getByLabel('Name').fill('Neu')
            await drawer.getByLabel('Adresse (IP oder DNS)').fill('192.0.2.2')
            const save = drawer.getByRole('button', {name: 'Anlegen'})
            const toast = page.locator('.fui-Toast')
            const fail = async () => {
                await save.click()
                await toast.getByText('Speichern fehlgeschlagen').waitFor()
                await page.waitForTimeout(600) // Einblenden abwarten
            }

            await fail()
            const t = await toast.boundingBox(), d = await drawer.boundingBox()
            assert.ok(t.x >= 0 && t.x + t.width <= d.x, `${width}: Meldung verdeckt das Seitenpanel`)
            if (process.env.BILDER) await page.screenshot({path: `${process.env.BILDER}/panel-${width}.png`})

            // X schließt, das Panel bleibt offen.
            await toast.locator('button[aria-label="Meldung schließen"]').click()
            await toast.waitFor({state: 'detached'})
            assert.equal(await drawer.count(), 1)

            // Klick auf die Meldung selbst lässt sie stehen, ein Klick daneben schließt sie.
            await fail()
            await toast.getByText('Speichern fehlgeschlagen').click()
            await page.waitForTimeout(600)
            assert.equal(await toast.count(), 1)
            await drawer.getByLabel('Name').click()
            await toast.waitFor({state: 'detached'})

            // Ohne Panel: unten rechts, weit weg von der Seitenleiste.
            await fail()
            await drawer.getByRole('button', {name: 'Schließen', exact: true}).click()
            await drawer.waitFor({state: 'detached'})
            await toast.waitFor({state: 'detached', timeout: 2000}) // auch der Klick auf das Panel-X räumt sie weg
            await page.getByRole('button', {name: /Neuer Host|Host anlegen|^Neu$/}).first().click()
            await drawer.getByLabel('Name').fill('Neu')
            await drawer.getByLabel('Adresse (IP oder DNS)').fill('192.0.2.2')
            await fail()
            await page.keyboard.press('Escape')
            await drawer.waitFor({state: 'detached'})
            const free = await toast.boundingBox()
            assert.ok(free.x > width / 2 && free.x + free.width <= width, `${width}: Meldung nicht unten rechts`)
            assert.ok(free.y > 400)
            if (process.env.BILDER) await page.screenshot({path: `${process.env.BILDER}/frei-${width}.png`})
            assert.deepEqual(errors, [])
            console.log(width, 'in Ordnung')
            await page.context().close()
        }
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

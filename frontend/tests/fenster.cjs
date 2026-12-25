// Nach npm run build mit Playwright und Chromium ausführen. BILDER=<Ordner> legt Bildschirmfotos ab.
// Verbinden, Neuer Host und Neuer Ordner stehen bei jeder Fensterbreite zuerst und vollständig da (Todo #2511).
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

chromium.launch().then(async browser => {
    try {
        for (const width of [900, 1100, 1300, 1920]) for (const wideNav of [false, true]) {
            const page = await browser.newPage({viewport: {width, height: 700}})
            page.setDefaultTimeout(6000)
            const errors = []
            page.on('pageerror', e => errors.push(e.message))
            await page.route('http://raxoon.test/**', route => {
                const name = new URL(route.request().url()).pathname
                return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
            })
            await page.addInitScript(wideNav => {
                if (wideNav) localStorage.setItem('termix-explorer.nav.compact', '0')
                window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
                window.go = {main: {App: new Proxy({
                    GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
                    CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin: true, groups: [], account: 'Test'} : []),
                    LockState: async () => ({locked: false}),
                    StartPage: async () => 'hosts',
                    Version: async () => 'Test',
                    LoadHosts: async () => ({server: 'https://test', mode: 'central', hosts: [1, 2, 3].map(id => (
                        {id, name: 'Testserver mit langem Namen ' + id, ip: '192.0.2.' + id, port: 22, username: 'administrator',
                            tags: ['produktion', 'tier1', 'standort-nord'], folder: 'Kunden / Beispiel / Linux', connectionType: 'ssh'}))}),
                }, {get: (obj, key) => obj[key] || (async () => [])})}}
            }, wideNav)
            await page.goto('http://raxoon.test/')
            await page.getByText('Testserver mit langem Namen 1').first().waitFor()
            const where = `${width}px${wideNav ? ', Navigation ausgeklappt' : ''}`

            const search = await page.getByPlaceholder('Filtern (Name, IP, Tag …)').boundingBox()
            for (const name of ['Verbinden', 'Neuer Host', 'Neuer Ordner']) {
                const button = page.getByRole('button', {name, exact: true})
                const b = await button.boundingBox()
                assert.ok(b.x >= 0 && b.x + b.width <= width && b.y + b.height <= search.y, `${where}: ${name} steht nicht oben und vollständig`)
                assert.ok(b.height < 40, `${where}: ${name} ist mehrzeilig`)
            }
            // Auch alle Symbolknöpfe und Filter liegen ganz im Fenster.
            for (const el of await page.locator('[role="toolbar"] button, [role="combobox"], [role="switch"]').all()) {
                if (!await el.isVisible()) continue
                const b = await el.boundingBox()
                assert.ok(b.x >= 0 && b.x + b.width <= width + 0.5, `${where}: Knopf oder Filter rechts abgeschnitten`)
            }
            // Die Tabelle darf breiter als das Fenster sein, muss sich dann aber bis zum letzten Feld schieben lassen.
            const tag = page.getByText('standort-nord').first()
            await tag.scrollIntoViewIfNeeded()
            const header = page.getByRole('columnheader', {name: 'Tags'})
            await header.scrollIntoViewIfNeeded()
            const h = await header.boundingBox()
            assert.ok(h.x + h.width <= width + 0.5, `${where}: Spalte Tags nicht erreichbar`)
            const hidden = await tag.evaluate(el => {
                const box = el.closest('[role="gridcell"]')
                return box.scrollWidth - box.clientWidth
            })
            console.log(where, 'in Ordnung', hidden > 1 ? `(Tags in der Zelle um ${hidden}px gekürzt)` : '')
            await header.evaluate(el => { let n = el; while (n) { n.scrollLeft = 0; n = n.parentElement } })
            if (process.env.BILDER) await page.screenshot({path: `${process.env.BILDER}/fenster-${width}${wideNav ? '-breit' : ''}.png`})
            // Andere Seiten: kein Bedienelement ragt aus dem Fenster.
            for (const tab of ['Sync', 'Verlauf', 'Zentrale verwalten', 'Mein Konto', 'Einstellungen']) {
                await page.getByRole('tab', {name: tab}).or(page.locator(`[role="tab"][title="${tab}"]`)).first().click()
                await page.waitForTimeout(400)
                const clipped = await page.locator('main button:visible, main input:visible').evaluateAll(list => list.filter(el => {
                    const b = el.getBoundingClientRect()
                    if (b.right <= window.innerWidth + 0.5) return false
                    for (let n = el.parentElement; n; n = n.parentElement) {
                        if (/auto|scroll/.test(getComputedStyle(n).overflowX) && n.scrollWidth > n.clientWidth) return false
                    }
                    return true
                }).map(el => el.textContent || el.getAttribute('aria-label') || el.tagName))
                assert.deepEqual(clipped, [], `${where}, ${tab}: abgeschnitten`)
                // Reiter brechen um und stehen alle ohne Schieben im Fenster.
                for (const t of await page.locator('main [role="tab"]:visible').all()) {
                    const b = await t.boundingBox()
                    assert.ok(b.x + b.width <= width + 0.5, `${where}, ${tab}: Reiter abgeschnitten`)
                }
                if (process.env.BILDER && width === 900) await page.screenshot({path: `${process.env.BILDER}/seite-${tab.replace(/ /g, '-')}${wideNav ? '-breit' : ''}.png`})
            }
            assert.deepEqual(errors, [])
            await page.context().close()
        }
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

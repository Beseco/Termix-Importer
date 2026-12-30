// Nach npm run build mit Node und Playwright (Chromium) ausführen.
// Ausfall der Zentrale: richtige Meldung je Grund, stiller Neuversuch ohne Störung.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function test(browser) {
    const page = await browser.newPage()
    page.setDefaultTimeout(8000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.clock.install()
    await page.addInitScript(() => {
        window.state = {mode: 'cache', cause: sessionStorage.getItem('cause') || 'unreachable', loads: 0, delay: 0}
        window.runtime = {EventsOnMultiple: () => () => {}}
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central'}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => {
                const s = window.state
                s.loads++
                if (s.delay) await new Promise(r => { s.release = r })
                const denied = s.mode === 'central-denied'
                return {
                    mode: s.mode, cause: s.cause, server: 'https://zentrale', savedAt: '2026-12-20T09:30:00Z',
                    notice: denied ? 'Dein Konto ist gesperrt' : 'Grundtext der Zentrale.',
                    hosts: denied ? [] : [{id: 1, name: 'Testserver', ip: '192.0.2.1', tags: [], folder: ''}],
                }
            },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    })
    await page.goto('http://raxoon.test/')
    const title = page.getByTestId('conn-title')
    const detail = page.getByTestId('conn-detail')
    const server = page.getByText('Testserver', {exact: true}).first()
    await server.waitFor()
    assert.match(await title.innerText(), /Offline-Kopie vom 20\.12\./)
    assert.equal(await detail.innerText(), 'Zentrale nicht erreichbar')

    // Stiller Neuversuch: die Liste und die Auswahl bleiben, nichts wird als „lädt“ angezeigt.
    await server.click()
    await page.evaluate(() => { window.state.delay = 1; window.state.before = window.state.loads })
    await page.clock.fastForward(61_000)
    await page.waitForFunction(() => window.state.loads > window.state.before)
    assert.equal(await page.getByRole('button', {name: 'Erneut verbinden'}).isEnabled(), true)
    assert.equal(await server.isVisible(), true)
    await page.evaluate(() => { window.state.delay = 0; window.state.release() })
    assert.equal(await page.getByRole('row', {selected: true}).filter({hasText: 'Testserver'}).count(), 1)

    for (const [cause, text] of [['certificate', 'Zertifikat der Zentrale geändert'], ['server', 'Zentrale meldet eine Störung']]) {
        await page.evaluate(c => sessionStorage.setItem('cause', c), cause)
        await page.reload()
        await server.waitFor()
        assert.equal(await detail.innerText(), text)
        if (cause === 'certificate') await page.getByText(/Zertifikat der Zentrale geändert – Stand von/).waitFor()
    }

    await page.evaluate(() => { window.state.mode = 'central-denied' })
    await page.getByRole('button', {name: 'Erneut verbinden'}).click()
    await page.getByText(/Dein Konto ist gesperrt/).waitFor()
    assert.equal(await title.innerText(), 'Zentrale · Zugriff abgelehnt')
    assert.equal(await page.getByText('Testserver', {exact: true}).count(), 0)
    assert.deepEqual(errors, [])
    console.log('Ausfall-Anzeige in Ordnung')
}

chromium.launch().then(async browser => {
    try { await test(browser) } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

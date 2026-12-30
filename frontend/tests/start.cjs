// Nach npm run build mit Playwright und Chromium ausführen. --messung misst nur den Start.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function open(browser, start = 'hosts') {
    const page = await browser.newPage()
    page.setDefaultTimeout(6000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    page.on('console', m => { if (m.type() === 'error') errors.push(m.text()) })
    // Beim Direktstart das Terminal gezielt zurückhalten, bis die Ladeanzeige sichtbar ist.
    let release
    const terminalReady = new Promise(resolve => { release = resolve })
    await page.route('http://raxoon.test/**', async route => {
        const name = new URL(route.request().url()).pathname
        if (start === 'hosts/open:1' && /SshTerminal-.*\.js$/.test(name)) await terminalReady
        await route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(start => {
        const events = {}
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (key, fn) => { events[key] = fn; return () => delete events[key] }}
        window.emit = (key, ...args) => events[key](...args)
        window.opens = 0
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
            CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin: true, groups: [], account: 'Test'} : []),
            LockState: async () => ({locked: false}),
            StartPage: async () => start,
            Version: async () => 'Test',
            LoadHosts: async () => ({server: 'https://test', mode: 'central', hosts: ['ssh', 'rdp'].map((connectionType, i) => ({
                id: i+1, name: 'Testserver'+i, ip: '192.0.2.1', tags: [], folder: '', connectionType, webEndpoints: [{id: 1}],
            }))}),
            SSHOpen: async sid => {
                window.opens++
                window.emit('ssh:data', sid, btoa('Erste Ausgabe'))
                return {ok: true}
            },
            RDPOpen: async sid => window.emit('rdp:attached', sid),
            RDPFocus: async () => { window.rdp = true },
            FilesOpen: async () => ({ok: true}),
            FilesList: async () => ({path: '/', entries: [{name: 'Dateitest'}]}),
            OpenWeb: async () => ({mode: 'tab', url: 'about:blank', title: 'Webtest'}),
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
        if (start === 'hosts') requestAnimationFrame(function measure() {
            if (document.body?.innerText.includes('Testserver0')) window.readyTime = performance.now()
            else requestAnimationFrame(measure)
        })
    }, start)
    if (start === 'hosts') {
        const session = await page.context().newCDPSession(page)
        await session.send('Emulation.setCPUThrottlingRate', {rate: 4})
    }
    await page.goto('http://raxoon.test/')
    return {page, errors, release}
}

chromium.launch().then(async browser => {
    try {
        for (let i = 0; !process.argv.includes('--fenster') && i < 3; i++) {
            const {page, errors} = await open(browser)
            await page.waitForFunction(() => window.readyTime)
            console.log(await page.evaluate(() => window.readyTime), 'ms')
            assert.deepEqual(errors, [])
            await page.context().close()
        }
        if (!process.argv.includes('--messung')) await sessions(browser)
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

async function sessions(browser) {
    for (const start of ['open:1', 'open:2', 'files:1', 'web:1']) {
        const {page, errors, release} = await open(browser, 'hosts/' + start)
        try {
            if (start === 'open:1') {
                await page.getByText('Lädt …', {exact: true}).first().waitFor()
                assert.equal(await page.evaluate(() => window.opens), 0)
                release()
                const terminal = page.locator('.xterm-rows')
                const focus = () => page.waitForFunction(() => document.activeElement.matches('.xterm-helper-textarea'))
                await terminal.getByText('Erste Ausgabe', {exact: false}).first().waitFor()
                await focus()
                for (const [tab, content] of [
                    ['Sync', 'Profile'], ['Verlauf', 'Noch keine Sync-Läufe.'],
                    ['Zentrale verwalten', 'Aus Termix übernehmen'], ['Mein Konto', 'Meine Gruppen'],
                    ['Einstellungen', 'Speicherort'],
                ]) {
                    await page.getByTitle(tab, {exact: true}).first().click()
                    await page.getByText(content, {exact: true}).first().waitFor()
                    assert.deepEqual(errors, [])
                }
                await page.getByTitle('Hosts', {exact: true}).first().click()
                await focus()
                await page.evaluate(() => window.emit('lock:changed', {locked: true, reason: 'manual'}))
                const lock = page.getByRole('dialog', {name: 'Raxoon gesperrt'})
                await lock.waitFor()
                await page.evaluate(() => window.emit('lock:changed', {locked: false}))
                await lock.waitFor({state: 'hidden'})
                await focus()
                assert.equal(await page.evaluate(() => window.opens), 1)
                assert.match(await terminal.textContent(), /Erste Ausgabe/)
            }
            if (start === 'open:2') await page.waitForFunction(() => window.rdp)
            if (start === 'files:1') await page.getByText('Dateitest').first().waitFor()
            if (start === 'web:1') await page.locator('iframe[title="about:blank"]').waitFor()
            assert.deepEqual(errors, [])
            console.log(start, 'in Ordnung')
        } catch (e) {
            console.error(errors, (await page.locator('body').innerText()).slice(-500))
            throw e
        } finally { await page.context().close() }
    }
}

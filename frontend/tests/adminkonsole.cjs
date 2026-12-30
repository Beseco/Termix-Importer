// Nach npm run build mit Playwright und Chromium ausführen: lokale Konsole als Administrator (Todo #2539).
// Windows ist hier nachgebaut. Optional: SHOTS=<Ordner> für Bildschirmfotos.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

const SMALL = {width: 1000, height: 640} // kleinstes Fenster von Raxoon
const ALL = [
    {id: 'powershell', name: 'PowerShell', path: 'a', admin: true},
    {id: 'pwsh', name: 'PowerShell 7', path: 'b', admin: false}, // liegt nicht im Programme-Ordner
    {id: 'cmd', name: 'Eingabeaufforderung', path: 'c', admin: true},
]

async function open(browser, {shells = ALL, viewport = {width: 1380, height: 900}} = {}) {
    const page = await browser.newPage({viewport})
    page.setDefaultTimeout(6000)
    page.errors = []
    page.on('pageerror', e => page.errors.push(e.stack))
    await page.route('http://raxoon.localhost/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(shells => {
        const on = {}
        window.fire = (name, ...args) => (on[name] ?? []).forEach(f => f(...args))
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (n, f) => {
            (on[n] ??= []).push(f)
            return () => { on[n] = on[n].filter(x => x !== f) }
        }, ClipboardGetText: async () => '', ClipboardSetText: async () => true}
        window.calls = []
        window.ended = []
        window.written = []
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'local', shareRoles: []}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: '', mode: 'local', folders: [], managedFolders: [], access: {}, hosts: [{
                id: 5, name: 'Leitstand', ip: '192.0.2.5', port: 22, username: '', folder: '', connectionType: 'ssh', tags: [], webEndpoints: []}]}),
            LoginInfo: async () => ({profile: '', found: false, canRemember: true, hint: ''}),
            LocalShells: async () => shells,
            LocalShellOpen: async (...a) => { window.calls.push(['normal', ...a]) },
            LocalShellOpenAdmin: (...a) => {
                window.calls.push(['admin', ...a])
                return new Promise(res => {
                    window.answer = res
                    window.fire('session:status', a[0], 'Bitte die Nachfrage von Windows bestätigen …', 150)
                })
            },
            SSHWrite: async (_, d) => { window.written.push(d) },
            SSHClose: async sid => {
                window.ended.push(sid)
                window.answer?.({ok: false, code: 'cancelled', message: 'Start abgebrochen'})
            },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, shells)
    await page.goto('http://raxoon.localhost/')
    await page.getByText('Leitstand', {exact: true}).first().waitFor()
    return page
}

const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `admin-${n}.png`)})
const menu = async (page, name) => {
    await page.getByRole('button', {name: 'Lokale Konsole öffnen'}).click()
    if (name) await page.getByRole('menuitem', {name, exact: true}).click()
}
const tab = page => page.getByRole('tab', {name: /Administrator: /})
const ask = page => page.getByText('Bitte die Nachfrage von Windows bestätigen …')

const tests = {
    async menueUndKennzeichnung(browser) {
        const page = await open(browser, {viewport: SMALL})
        await menu(page)
        const items = await page.getByRole('menuitem').allInnerTexts()
        assert.deepEqual(items.map(x => x.trim()), ['Lokale Konsole: PowerShell', 'Lokale Konsole: PowerShell 7', 'Lokale Konsole: Eingabeaufforderung',
            'Als Administrator: PowerShell', 'Als Administrator: Eingabeaufforderung'])
        await shot(page, 'menue')
        await page.getByRole('menuitem', {name: 'Als Administrator: Eingabeaufforderung'}).click()
        await ask(page).waitFor()
        await shot(page, 'nachfrage')
        await page.evaluate(() => window.answer({ok: true}))
        await ask(page).waitFor({state: 'detached'})
        const label = tab(page).getByText('Administrator: Eingabeaufforderung')
        assert.ok(await label.evaluate(e => e.scrollWidth <= e.clientWidth || e.textContent.startsWith('Administrator')), 'Kennzeichnung abgeschnitten')
        assert.match(await tab(page).getAttribute('title'), /mit Administratorrechten/)
        const calls = await page.evaluate(() => window.calls)
        assert.equal(calls.length, 1)
        assert.deepEqual([calls[0][0], calls[0][2]], ['admin', 'cmd'])
        await page.keyboard.type('x')
        assert.deepEqual(await page.evaluate(() => window.written), ['x'])
        await shot(page, 'tab')
        // Die normale Konsole trägt keine Kennzeichnung.
        await menu(page, 'Lokale Konsole: PowerShell')
        await page.getByRole('tab', {name: 'PowerShell (lokal)'}).waitFor()
        assert.equal(await tab(page).count(), 1)
        assert.equal(await page.evaluate(() => window.calls[1][0]), 'normal')
        return page
    },
    async abgelehnt(browser) {
        const page = await open(browser)
        await menu(page, 'Als Administrator: PowerShell')
        await ask(page).waitFor()
        await page.evaluate(() => window.answer({ok: false, code: 'declined', message: 'Die Windows-Nachfrage wurde abgelehnt'}))
        await page.getByText('Die Nachfrage von Windows wurde abgelehnt.', {exact: true}).waitFor()
        await tab(page).waitFor({state: 'detached'})
        assert.equal(await page.getByRole('tab', {name: 'Übersicht'}).getAttribute('aria-selected'), 'true')
        await shot(page, 'abgelehnt')
        return page
    },
    async abbrechen(browser) {
        const page = await open(browser)
        await menu(page, 'Als Administrator: PowerShell')
        await page.getByRole('button', {name: 'Abbrechen'}).click()
        await tab(page).waitFor({state: 'detached'})
        assert.ok(await page.evaluate(() => window.ended.includes(window.calls[0][1])))
        assert.equal(await page.getByText('wurde abgelehnt').count(), 0)
        return page
    },
    async fehlerUndEnde(browser) {
        const page = await open(browser)
        await menu(page, 'Als Administrator: PowerShell')
        await ask(page).waitFor()
        await page.evaluate(() => window.answer({ok: false, code: 'error', message: 'keine Antwort nach 20 Sekunden'}))
        await page.getByText('keine Antwort nach 20 Sekunden').waitFor()
        await page.getByRole('button', {name: 'Erneut versuchen'}).click()
        await ask(page).waitFor()
        await page.evaluate(() => window.answer({ok: true}))
        await ask(page).waitFor({state: 'detached'})
        await page.evaluate(() => window.fire('ssh:closed', window.calls[0][1], 'Sitzung beendet'))
        await page.getByRole('button', {name: 'Neu starten'}).click()
        await ask(page).waitFor()
        // Beim Neustart abgelehnt: Der Tab mit der alten Ausgabe bleibt.
        await page.evaluate(() => window.answer({ok: false, code: 'declined', message: 'Die Windows-Nachfrage wurde abgelehnt'}))
        await page.getByText('Konsole beendet: Die Windows-Nachfrage wurde abgelehnt').waitFor()
        assert.equal(await tab(page).count(), 1)
        return page
    },
    async schnellsuche(browser) {
        const page = await open(browser)
        await page.keyboard.press('Control+k')
        const box = page.getByRole('dialog', {name: 'Schnellsuche'})
        await box.getByText('Administrator: PowerShell', {exact: true}).waitFor()
        assert.equal(await box.getByText('Administrator: PowerShell 7').count(), 0)
        await box.getByRole('textbox').fill('powershell')
        await page.keyboard.press('Enter') // zuerst kommt die normale Konsole
        await page.getByRole('tab', {name: 'PowerShell (lokal)'}).waitFor()
        await page.keyboard.press('Control+Shift+k')
        await box.getByRole('textbox').fill('administrator eingabe')
        await page.keyboard.press('Enter')
        await tab(page).waitFor()
        assert.deepEqual(await page.evaluate(() => window.calls.map(c => [c[0], c[2]])), [['normal', 'powershell'], ['admin', 'cmd']])
        return page
    },
    async nichtAngeboten(browser) {
        const page = await open(browser, {shells: [ALL[1]]})
        await menu(page)
        assert.equal(await page.getByRole('menuitem').count(), 1)
        return page
    },
}

;(async () => {
    const browser = await chromium.launch()
    const failed = (await Promise.all(Object.entries(tests).map(async ([name, f]) => {
        try {
            const page = await f(browser)
            assert.deepEqual(page.errors, [])
            console.log('ok', name)
        } catch (e) {
            console.log('FEHLER', name, e.stack)
            return name
        }
    }))).filter(Boolean)
    await browser.close()
    process.exit(failed.length ? 1 : 0)
})()

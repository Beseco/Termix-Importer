// Nach npm run build mit Playwright und Chromium ausführen. SHOTS=<Ordner> für Bildschirmfotos.
// Update der Zentrale (Todo #2524): Paket wählen, Rückfrage, Fortschritt, Ergebnis und Meldungen; auch im kleinen Fenster.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

const STATE = {supported: true, version: '3.3.0', ready: true, busy: false, lastTime: '', lastFrom: '', lastTo: '', lastOk: false, lastMessage: ''}

async function open(browser, {width = 1300, state = {}, admin = true} = {}) {
    const page = await browser.newPage({viewport: {width, height: 860}})
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => { throw e })
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(o => {
        const listeners = {}
        window.fire = (name, ...a) => (listeners[name] || []).forEach(f => f(...a))
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (name, f) => {
            (listeners[name] ||= []).push(f)
            return () => { listeners[name] = listeners[name].filter(x => x !== f) }
        }}
        window.state = o.state
        window.started = []
        window.loggedIn = true
        const central = key => key === 'me' ? {account: 'chef', admin: o.admin, groups: []}
            : key === 'admin/targets' ? {folders: [], hosts: []}
                : key === 'admin/settings' ? {auth: 'passwort', defaultTier: 3, tiers: [], domain: '', connectDomain: ''} : []
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central', centralUrl: 'https://test', centralPin: 'x', shareRoles: []}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            CentralVersion: async () => ({version: window.state.version, outdated: false}),
            CentralAdmin: async (m, key) => {
                if (!window.loggedIn) throw 'Bitte an der Zentrale mit Konto und Passwort anmelden'
                return JSON.stringify(central(key))
            },
            LoadHosts: async () => window.loggedIn ? {server: 'https://test', mode: 'central', folders: [], managedFolders: [], hosts: [], access: {}}
                : {server: 'https://test', mode: 'central-login', loginMethod: 'passwort', account: 'chef', rememberDays: 0, folders: [], hosts: [], access: {}},
            CentralUpdateStatus: async () => window.state,
            CentralUpdateChoose: async () => {
                if (window.choice.error) throw window.choice.error
                return window.choice
            },
            CentralUpdateStart: v => {
                window.started.push(v)
                return new Promise((ok, no) => { window.finish = ok; window.abort = no })
            },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, {state: {...STATE, ...state}, admin})
    await page.goto('http://raxoon.test/')
    if (!admin) return page
    await page.getByRole('tab', {name: 'Zentrale verwalten'}).click()
    await page.getByRole('tab', {name: 'Aktualisieren'}).click()
    return page
}

const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `update-${n}.png`)})
const button = (page, name) => page.getByRole('button', {name, exact: true})
const CHOOSE = 'Update-Paket wählen…'
const OFFER = {file: 'raxoon-zentrale-update-3.4.0.rxu', version: '3.4.0', current: '3.3.0'}
const choose = async (page, choice) => {
    await page.evaluate(c => { window.choice = c }, choice)
    await button(page, CHOOSE).click()
}

async function fits(page) {
    const wide = await page.evaluate(() => [...document.querySelectorAll('button, input, [role=dialog], [role=alert], [role=progressbar], .fui-MessageBar, .fui-Caption1')]
        .filter(e => e.getClientRects().length && !e.closest('[role=tablist]') && e.getBoundingClientRect().right > innerWidth + 1).map(e => e.outerHTML.slice(0, 160)))
    assert.deepEqual(wide, [])
}

async function erfolgreich(browser, width) {
    const page = await open(browser, {width})
    await page.getByText('Die Zentrale läuft mit Version 3.3.0').waitFor()
    // Abgebrochene Dateiauswahl und abgelehnte Rückfrage starten nichts.
    await choose(page, {file: '', version: '', current: ''})
    await page.waitForTimeout(100)
    assert.equal(await page.getByRole('dialog').count(), 0)
    await choose(page, OFFER)
    const dlg = page.getByRole('dialog')
    await dlg.getByText('3.3.0 → 3.4.0').waitFor()
    await dlg.getByText(OFFER.file).waitFor()
    await fits(page)
    await shot(page, `frage-${width}`)
    await button(dlg, 'Abbrechen').click()
    assert.ok(!(await page.locator('body').innerText()).includes('undefined'))
    await dlg.waitFor({state: 'hidden'})
    assert.deepEqual(await page.evaluate(() => window.started), [])

    await choose(page, OFFER)
    await button(dlg, 'Jetzt aktualisieren').click()
    await dlg.waitFor({state: 'hidden'})
    await page.evaluate(() => window.fire('central:update', 42))
    await page.getByText('Paket wird hochgeladen … 42 %').waitFor()
    assert.ok(await button(page, CHOOSE).isDisabled())
    await page.evaluate(() => window.fire('central:update', 100))
    await page.getByText('Die Zentrale wechselt von 3.3.0 auf 3.4.0 …').waitFor()
    await fits(page)
    await shot(page, `wechsel-${width}`)
    // Ein anderes Register dazwischen verliert den Fortschritt nicht.
    await page.getByRole('tab', {name: 'Protokoll'}).click()
    await page.getByRole('tab', {name: 'Aktualisieren'}).click()
    await page.getByText('Die Zentrale wechselt von 3.3.0 auf 3.4.0 …').waitFor()
    await page.evaluate(() => {
        window.loggedIn = false
        window.state = {...window.state, version: '3.4.0'}
        window.finish({ok: true, version: '3.4.0', message: '', backup: '', loginNeeded: true})
    })
    await page.getByText('Durch den Neustart ist deine Anmeldung beendet').waitFor()
    await page.locator('.fui-MessageBar').getByText('Die Zentrale läuft jetzt mit Version 3.4.0').waitFor()
    await page.getByText('Zentrale verwalten · Version 3.4.0').waitFor()
    assert.equal(await page.getByRole('progressbar').count(), 0)
    await fits(page)
    await shot(page, `fertig-${width}`)
    await button(page, 'Neu anmelden').click()
    await page.getByText('Anmeldung an der Zentrale').waitFor()
    assert.deepEqual(await page.evaluate(() => window.started), ['3.4.0'])
    await page.close()
}

async function fehler(browser) {
    const page = await open(browser, {width: 700})
    // Abgelehntes Paket: Grund sichtbar, keine Rückfrage, danach geht es weiter.
    await choose(page, {error: 'Die Unterschrift des Update-Pakets ist ungültig. Es stammt nicht von uns oder wurde verändert. Es wurde nichts verändert.'})
    await page.getByText('Es stammt nicht von uns').waitFor()
    assert.equal(await page.getByRole('dialog').count(), 0)
    await shot(page, 'abgelehnt')
    // Rückkehr zur alten Fassung, angemeldet geblieben.
    await choose(page, OFFER)
    await button(page.getByRole('dialog'), 'Jetzt aktualisieren').click()
    await page.waitForFunction(() => window.finish)
    await page.evaluate(() => window.finish({ok: false, version: '3.3.0', message: 'Version 3.4.0 ist nicht richtig gestartet. Die bisherige Version 3.3.0 läuft mit den Daten von vor dem Update weiter.', backup: 'sicherungen/vor-update-3.4.0.sqlite', loginNeeded: false}))
    await page.getByText('ist nicht richtig gestartet').first().waitFor()
    await page.getByText('sicherungen/vor-update-3.4.0.sqlite').waitFor()
    assert.equal(await button(page, 'Neu anmelden').count(), 0)
    await fits(page)
    await shot(page, 'rueckkehr')
    // Zeitgrenze: Meldung statt endlosem Ladebalken.
    await choose(page, OFFER)
    await page.evaluate(() => { window.abort = null })
    await button(page.getByRole('dialog'), 'Jetzt aktualisieren').click()
    await page.waitForFunction(() => window.abort)
    await page.evaluate(() => window.abort('Die Zentrale hat sich in der erwarteten Zeit nicht zurückgemeldet.'))
    await page.locator('.fui-MessageBar').getByText('nicht zurückgemeldet').waitFor()
    assert.equal(await page.getByRole('progressbar').count(), 0)
    assert.ok(await button(page, CHOOSE).isEnabled())
    await page.close()
}

async function zustaende(browser) {
    for (const [state, text] of [
        [{supported: false, version: '', ready: false}, 'ist älter als 3.3'],
        [{ready: false}, 'kein Release-Schlüssel eingebaut'],
        [{busy: true}, 'Es läuft gerade ein Update'],
    ]) {
        const page = await open(browser, {width: 700, state})
        await page.getByText(text).waitFor()
        assert.ok(await button(page, CHOOSE).isDisabled(), text)
        await fits(page)
        await page.close()
    }
    const page = await open(browser, {state: {lastTime: '2026-12-26T10:00:00Z', lastFrom: '3.3.0', lastTo: '3.4.0', lastMessage: 'Das Update wurde unterbrochen.'}})
    await page.getByText('3.3.0 → 3.4.0: Das Update wurde unterbrochen.').waitFor()
    await page.close()
    const other = await open(browser, {admin: false})
    await other.waitForTimeout(500)
    assert.equal(await other.getByRole('tab', {name: 'Zentrale verwalten'}).count(), 0)
    await other.close()
}

(async () => {
    const browser = await chromium.launch()
    try {
        await Promise.all([erfolgreich(browser, 1300), erfolgreich(browser, 700), fehler(browser), zustaende(browser)])
    } finally {
        await browser.close()
    }
    console.log('Update der Zentrale (Oberfläche): ok')
})().catch(e => {
    console.error(e)
    process.exit(1)
})

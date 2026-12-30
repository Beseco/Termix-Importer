// Nach npm run build mit Playwright und Chromium ausführen. SHOTS=<Ordner> für Bildschirmfotos.
// Serveransicht (Todo #2523): Klick zeigt die Eckdaten, Doppelklick verbindet weiter, auch im kleinen Fenster.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

const HOST = {id: 7, name: 'web-01', ip: '192.0.2.7', port: 22, username: '', folder: 'Firma / Linux', connectionType: 'ssh',
    tags: ['tier2', 'anmeldung:Admin', 'produktion'], notes: 'Zeile eins\n<b>kein HTML</b>', webEndpoints: []}

async function open(browser, {width = 1400, mode = 'central', admin = true, manage = true, connect = true} = {}) {
    const page = await browser.newPage({viewport: {width, height: 860}})
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => { throw e })
    await page.clock.install()
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(({HOST, mode, admin, manage, connect}) => {
        const on = {}
        window.fire = (name, ...args) => (on[name] ?? []).forEach(f => f(...args))
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (n, f) => {
            (on[n] ??= []).push(f)
            return () => { on[n] = on[n].filter(x => x !== f) }
        }}
        window.calls = []
        const pending = name => (...a) => new Promise((resolve, reject) => window.calls.push({name, a, resolve, reject}))
        window.liveClosed = []
        const access = {connect, manage, tier: 2, account: connect ? 'T2-Muster' : '', reason: connect ? '' : 'Tier 2 – nur mit dem Konto T2-Muster verbindbar'}
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: mode, shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
            CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin, groups: [], account: 'Test'} : key === 'admin/targets' ? {folders: [], hosts: []} : []),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: 'https://test', mode, folders: ['Firma', 'Firma / Linux'], managedFolders: ['Firma'],
                hosts: [HOST, {...HOST, id: 8, name: 'web-02', ip: '192.0.2.8', tags: [], notes: '', username: 'root'},
                    {...HOST, id: 9, name: 'win-01', ip: '192.0.2.9', connectionType: 'rdp', port: 3389, tags: []}],
                access: mode === 'central' ? {7: access, 8: access, 9: access} : {}}),
            HostStatus: async () => ({7: {state: 'online', detail: ''}}),
            LoginInfo: async () => ({profile: 'Admin', found: true, canRemember: false, hint: ''}),
            HostHistory: async id => {
                window.history7 = (window.history7 ?? 0) + 1
                if (id !== 7) throw 'Not Found' // ältere Zentrale
                return {created: {by: 'mustermann', at: new Date(Date.now() - 3 * 86400e3).toISOString()}, changed: {by: 'musterfrau', at: new Date(Date.now() - 2 * 3600e3).toISOString()}, imported: false}
            },
            SSHOpen: pending('SSHOpen'), LiveOpen: pending('LiveOpen'), LiveRefresh: pending('LiveRefresh'),
            LiveClose: async sid => { window.liveClosed.push(sid) },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, {HOST, mode, admin, manage, connect})
    await page.goto('http://raxoon.test/')
    await row(page, 'web-01').waitFor()
    return page
}

const row = (page, name) => page.getByRole('row').filter({hasText: name})
const view = page => page.locator('aside[aria-label^="Ansicht"]')
const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `serveransicht-${n}.png`)})
const settle = page => page.clock.runFor(700)

const GB = 1024 ** 3
const OK = {ok: true, code: '', message: '', user: 'T2-Muster', fingerprint: ''}
const STATE = {os: 'Debian GNU/Linux 13 (trixie)', kernel: '6.12', arch: 'x86_64', hostname: '<img src=x>', uptime: 12 * 86400 + 3 * 3600, cpu: 42, cores: 4, load: [.5, .25, 1],
    memory: {total: 8 * GB, used: 4 * GB}, swap: {total: 2 * GB, used: 0},
    disks: [{mount: '/', type: 'ext4', total: 97 * GB, used: 39 * GB, percent: 43}, {mount: '/srv/ein sehr langer Pfad ohne Ende/' + 'x'.repeat(80), type: 'xfs', total: GB, used: GB, percent: 98}],
    networks: [{name: 'eth0', addresses: ['192.0.2.7', '2001:db8::7'], rx: 1229, tx: 0}], temperatures: [{name: 'coretemp Core 0', celsius: 44.8}]}

async function liveView(browser, o) {
    const page = await open(browser, o)
    await row(page, 'web-01').getByText('web-01').click()
    await settle(page)
    await view(page).getByRole('button', {name: 'Live-Zustand abfragen'}).click()
    return page
}

/** Wartet auf genau n Aufrufe und liefert die Werte des letzten. */
async function calls(page, name, n) {
    if (n) await page.waitForFunction(([name, n]) => window.calls.filter(c => c.name === name).length >= n, [name, n])
    const list = await page.evaluate(name => window.calls.filter(c => c.name === name).map(c => c.a), name)
    assert.equal(list.length, n, name)
    return list.at(-1)
}

async function answer(page, name, n, r) {
    await calls(page, name, n)
    await page.evaluate(([name, n, r]) => window.calls.filter(c => c.name === name)[n - 1].resolve(r), [name, n, r])
}

const tests = {
    async eckdaten(browser) {
        const page = await open(browser)
        await row(page, 'web-01').getByText('192.0.2.7').click()
        await settle(page)
        const v = view(page)
        const text = await v.innerText()
        for (const want of ['web-01', 'Erreichbar', 'SSH', '192.0.2.7:22', 'Firma / Linux', 'T2-Muster', 'Admin', 'tier2', 'produktion',
            'Zeile eins\n<b>kein HTML</b>', 'Erstellt von mustermann vor 3 Tagen', 'Geändert von musterfrau vor 2 Stunden']) assert.ok(text.includes(want), `fehlt: ${want}\n${text}`)
        await shot(page, 'eckdaten')
        // Ein Klick auf einen anderen Server wechselt die Ansicht und die Auswahl, statt beide auszuwählen.
        await row(page, 'web-02').getByText('192.0.2.8').click()
        await v.getByText('web-02').waitFor()
        await page.getByText('1 ausgewählt').waitFor()
        assert.equal(await v.getByTestId('verlauf').count(), 0)
        // Strg und Kästchen sammeln weiter mehrere.
        await row(page, 'win-01').getByText('192.0.2.9').click({modifiers: ['Control']})
        await page.getByText('2 ausgewählt').waitFor()
        await row(page, 'web-01').getByRole('checkbox').click()
        await page.getByText('3 ausgewählt').waitFor()
        assert.equal(await v.count(), 0)
        await row(page, 'web-01').getByText('192.0.2.7').click()
        await v.getByRole('button', {name: 'Ansicht schließen'}).click()
        assert.equal(await v.count(), 0)
    },
    async knoepfe(browser) {
        const page = await open(browser)
        // Aus dem Baum heraus.
        await page.getByRole('treeitem').filter({hasText: 'web-01'}).first().click()
        await settle(page)
        const v = view(page)
        await v.getByRole('button', {name: 'Bearbeiten'}).click()
        await page.getByRole('dialog').waitFor()
        await page.keyboard.press('Escape')
        await page.getByRole('dialog').waitFor({state: 'detached'})
        await v.getByRole('button', {name: 'Neuer Eintrag hier'}).click()
        await page.getByRole('dialog').waitFor()
        assert.ok((await page.getByRole('dialog').innerHTML()).includes('Firma / Linux'), 'Ordner nicht übernommen')
        await page.keyboard.press('Escape')
        await page.getByRole('dialog').waitFor({state: 'detached'})
        await v.getByRole('button', {name: 'Freigaben'}).click()
        await page.getByRole('dialog').waitFor()
        await page.keyboard.press('Escape')
        await page.getByRole('dialog').waitFor({state: 'detached'})
        await v.getByRole('button', {name: 'Sitzung öffnen'}).click()
        await page.waitForFunction(() => window.calls.some(c => c.name === 'SSHOpen' && c.a[1] === 7))
    },
    async rechte(browser) {
        const page = await open(browser, {admin: false, manage: false, connect: false})
        await row(page, 'web-01').getByText('192.0.2.7').click()
        await settle(page)
        const v = view(page)
        await v.getByText('nur mit dem Konto T2-Muster').waitFor()
        assert.ok(await v.getByRole('button', {name: 'Sitzung öffnen'}).isDisabled())
        assert.equal(await v.getByRole('button', {name: 'Bearbeiten'}).getAttribute('aria-disabled'), 'true')
        assert.equal(await v.getByRole('button', {name: 'Freigaben'}).count(), 0)
    },
    async einzelplatz(browser) {
        const page = await open(browser, {mode: 'local'})
        await row(page, 'web-01').getByText('192.0.2.7').click()
        await settle(page)
        await view(page).getByText('192.0.2.7:22').waitFor()
        assert.equal(await page.evaluate(() => window.history7), undefined)
        assert.equal(await view(page).getByRole('button', {name: 'Freigaben'}).count(), 0)
    },
    // Der zweite Klick eines Doppelklicks darf nie in der eben geöffneten Ansicht landen.
    async doppelklick(browser) {
        for (const width of [900, 1400]) {
            const page = await open(browser, {width})
            const b = await row(page, 'web-01').boundingBox()
            const x = Math.min(b.x + b.width, width) - 30, y = b.y + b.height / 2
            await page.clock.pauseAt(Date.now() + 60000) // auch auf einem langsamen Rechner ein echter Doppelklick
            await page.mouse.dblclick(x, y, {delay: 40})
            await page.clock.resume()
            await page.waitForFunction(() => window.calls.some(c => c.name === 'SSHOpen' && c.a[1] === 7))
        }
    },
    async kleinesFenster(browser) {
        const page = await open(browser, {width: 900})
        await row(page, 'web-01').getByText('web-01').click()
        await settle(page)
        for (const el of await view(page).locator('button:visible').all()) {
            const b = await el.boundingBox()
            assert.ok(b.x >= 0 && b.x + b.width <= 900.5, 'Knopf abgeschnitten')
        }
        assert.ok(await view(page).evaluate(el => el.scrollWidth <= el.clientWidth), 'Ansicht läuft seitlich über')
        await shot(page, 'klein')
        await view(page).getByRole('button', {name: 'Ansicht schließen'}).click()
        await row(page, 'web-02').getByText('web-02').click()
        await view(page).getByText('web-02').waitFor()
    },
    async live(browser) {
        for (const width of [1400, 900]) {
            const page = await liveView(browser, {width})
            const v = view(page)
            await answer(page, 'LiveOpen', 1, {login: {ok: false, code: 'auth-required', message: 'Bitte Passwort eingeben', user: 'T2-Muster', fingerprint: ''}})
            assert.equal(await v.getByLabel('Benutzer').inputValue(), 'T2-Muster')
            await v.getByLabel('Passwort', {exact: true}).fill('geheim')
            await v.getByRole('button', {name: 'Anmelden'}).click()
            await answer(page, 'LiveOpen', 2, {login: {ok: false, code: 'hostkey-unknown', message: '', user: 'T2-Muster', fingerprint: 'SHA256:abc'}})
            await v.getByText('SHA256:abc').waitFor()
            await v.getByRole('button', {name: 'Vertrauen und abfragen'}).click()
            assert.deepEqual((await calls(page, 'LiveOpen', 3)).slice(1, 5), [7, 'T2-Muster', 'geheim', 'SHA256:abc'])
            await answer(page, 'LiveOpen', 3, {login: OK, state: STATE})
            await v.getByText('Debian GNU/Linux 13 (trixie)').waitFor()
            const text = await v.innerText()
            for (const want of ['42 % · 4 Kerne', '50 % · 4 GB von 8 GB', '43 % · 39 GB von 97 GB', 'fast voll · 98 %', 'Empfang 1,2 KB/s · Senden 0 B/s', '192.0.2.7, 2001:db8::7',
                'coretemp Core 0', '45 °C', '12 Tage 3 Std.', '0,5 / 0,25 / 1', '<img src=x>']) assert.ok(text.includes(want), `fehlt: ${want}\n${text}`)
            assert.equal(await v.locator('img').count(), 0)
            assert.ok(await v.evaluate(el => el.scrollWidth <= el.clientWidth), 'Ansicht läuft seitlich über')
            // Nach fünf Sekunden die nächste Abfrage, nie zwei gleichzeitig.
            await page.clock.runFor(5100)
            await calls(page, 'LiveRefresh', 1)
            await page.clock.runFor(12000)
            await calls(page, 'LiveRefresh', 1)
            await answer(page, 'LiveRefresh', 1, {login: OK, state: {...STATE, cpu: 80, temperatures: [], swap: undefined}})
            await v.getByText('80 % · 4 Kerne').waitFor()
            assert.ok(!(await v.innerText()).includes('Temperaturen'))
            await v.getByRole('img', {name: /CPU-Verlauf/}).scrollIntoViewIfNeeded()
            await shot(page, `live-${width}`)
            // Gesperrt: Werte bleiben, die nächste Runde fragt wieder.
            await page.clock.runFor(5100)
            await answer(page, 'LiveRefresh', 2, {login: {ok: false, code: 'locked', message: 'Gesperrt'}})
            await page.clock.runFor(5100)
            await answer(page, 'LiveRefresh', 3, {login: {ok: false, code: 'closed', message: 'Die Verbindung zum Server wurde unterbrochen.'}})
            await v.getByText('wurde unterbrochen').waitFor()
            await page.clock.runFor(20000)
            await calls(page, 'LiveRefresh', 3)
            assert.equal(await v.getByRole('progressbar').count(), 0)
        }
    },
    // Verdeckt wird nicht gefragt; ein anderer Server oder Schließen beendet die Verbindung.
    async livePause(browser) {
        const page = await liveView(browser)
        const v = view(page)
        await answer(page, 'LiveOpen', 1, {login: OK, state: STATE})
        await v.getByText('42 %').waitFor()
        await v.getByRole('button', {name: 'Sitzung öffnen'}).click()
        await calls(page, 'SSHOpen', 1)
        await page.clock.runFor(30000)
        await calls(page, 'LiveRefresh', 0)
        await page.getByRole('tab', {name: 'Übersicht'}).click()
        await page.clock.runFor(5100)
        await calls(page, 'LiveRefresh', 1)
        const before = await page.evaluate(() => window.liveClosed.length)
        await row(page, 'web-02').getByText('web-02').click()
        await v.getByText('192.0.2.8').first().waitFor()
        assert.equal(await page.evaluate(() => window.liveClosed.length), before + 1)
        await v.getByRole('button', {name: 'Live-Zustand abfragen'}).waitFor()
        // Remote Desktop: kein Live-Zustand.
        await row(page, 'win-01').getByText('win-01').click()
        await v.getByText('192.0.2.9:3389').waitFor()
        assert.equal(await v.getByText('Live-Zustand').count(), 0)
    },
    // Nie ein endloser Ladekreis.
    async liveFehler(browser) {
        const page = await liveView(browser)
        const v = view(page)
        let n = 1
        for (const [code, message] of [['error', '192.0.2.7:22 nicht erreichbar'], ['timeout', '192.0.2.7:22 antwortet nicht (20 Sekunden gewartet).'],
            ['no-state', 'Den Live-Zustand gibt es nur für Linux-Server'], ['agent-locked', 'Der SSH-Agent (z. B. Bitwarden) hat 30 Sekunden lang nicht geantwortet.']]) {
            await answer(page, 'LiveOpen', n++, {login: {ok: false, code, message}})
            await v.getByText(message).waitFor()
            assert.equal(await v.getByRole('progressbar').count(), 0)
            assert.equal(await v.getByRole('button', {name: 'Mit Passwort anmelden'}).count(), code === 'agent-locked' ? 1 : 0)
            if (code === 'agent-locked') await shot(page, 'live-fehler')
            await v.getByRole('button', {name: 'Erneut versuchen'}).click()
        }
        // Raxoon sagt, worauf es wartet; bleibt jede Antwort aus, endet die Anzeige trotzdem.
        await calls(page, 'LiveOpen', n)
        const sid = (await calls(page, 'LiveOpen', n))[0]
        await page.evaluate(sid => window.fire('session:status', sid, 'Warte auf den SSH-Schlüssel …', 30), sid)
        await v.getByText('Warte auf den SSH-Schlüssel …').waitFor()
        await page.clock.runFor(46000)
        await v.getByText('keine Antwort auf den Verbindungsaufbau').waitFor()
        // Abbrechen, und die verspätete Antwort ändert nichts mehr.
        await v.getByRole('button', {name: 'Erneut versuchen'}).click()
        await calls(page, 'LiveOpen', n + 1)
        await v.getByRole('button', {name: 'Abbrechen'}).click()
        await answer(page, 'LiveOpen', n + 1, {login: OK, state: STATE})
        await v.getByRole('button', {name: 'Live-Zustand abfragen'}).waitFor()
        assert.equal(await v.getByText('Debian').count(), 0)
    },
}

chromium.launch().then(async browser => {
    try {
        const only = process.argv.slice(2)
        await Promise.all(Object.entries(tests).filter(([n]) => !only.length || only.includes(n)).map(async ([name, f]) => {
            try {
                await f(browser)
                console.log(name, 'in Ordnung')
            } catch (e) {
                if (process.env.SHOTS) for (const [i, pg] of browser.contexts().flatMap(c => c.pages()).entries()) await pg.screenshot({path: path.join(process.env.SHOTS, `fehler-${i}.png`)})
                e.message = `${name}: ${e.message}`
                throw e
            }
        }))
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

// Nach npm run build mit Playwright und Chromium ausführen: VNC-Tab (Todo #2533).
// Ohne Weiteres gegen einen nachgebauten Server in der Seite; mit VNC_BRIDGE=<host:port> zusätzlich gegen echte
// VNC-Server (siehe tools/test-vnc.sh). Optional: SHOTS=<Ordner> für Bildschirmfotos.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const net = require('node:net')
const path = require('node:path')

const SMALL = {width: 1000, height: 640} // kleinstes Fenster von Raxoon

async function open(browser, {host = {}, viewport = {width: 1380, height: 900}, fake = true} = {}) {
    const page = await browser.newPage({viewport})
    page.setDefaultTimeout(6000)
    page.errors = []
    page.on('pageerror', e => page.errors.push(e.stack))
    if (process.env.DEBUG) page.on('console', m => console.log(m.type(), m.text()))
    await page.route('http://raxoon.localhost/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(({host, fake}) => {
        const on = {}
        window.fire = (name, ...args) => (on[name] ?? []).forEach(f => f(...args))
        window.clip = 'vom PC'
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (n, f) => {
            (on[n] ??= []).push(f)
            return () => { on[n] = on[n].filter(x => x !== f) }
        }, ClipboardGetText: async () => window.clip, ClipboardSetText: async t => { window.clip = t }}
        window.opens = []
        window.answers = []
        window.vncClosed = 0
        window.sent = []
        window.parallel = 0
        const b64 = bytes => btoa(String.fromCharCode(...bytes))
        // Nachgebauter Server: Bild 64 × 48, ganz in einer Farbe.
        window.serverSends = bytes => window.fire('vnc:data', window.opens.at(-1)[0], b64(bytes))
        window.greet = () => {
            // Wie Raxoon: die Version als eigene Nachricht, sonst bleibt noVNC stehen.
            window.serverSends([...'RFB 003.008\n'].map(c => c.charCodeAt(0)))
            window.serverSends([1, 1, 0, 0, 0, 0, 0, 64, 0, 48, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0, 0, 0, 0, 4, 84, 101, 115, 116])
        }
        window.paint = (r, g, b) => window.serverSends([0, 0, 0, 1, 0, 0, 0, 0, 0, 64, 0, 48, 0, 0, 0, 0,
            ...Array.from({length: 64 * 48}, () => [r, g, b, 0]).flat()])
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test', appLock: true, externalSessions: true}),
            CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin: true, groups: [], account: 'Test'} : []),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: 'https://test', mode: 'central', folders: [], managedFolders: [], access: {5: {connect: true, manage: true}}, hosts: [{
                id: 5, name: 'Leitstand', ip: '192.0.2.5', port: 5900, username: '', folder: '', connectionType: 'vnc', tags: [], webEndpoints: [], ...host}]}),
            LoginInfo: async () => ({profile: '', found: false, canRemember: true, hint: ''}),
            VNCOpen: async (...a) => {
                window.opens.push(a)
                if (!fake) return window.realOpen(a[0], a[2])
                const r = window.answers.shift() ?? {ok: true}
                if (r.wait) return new Promise(res => { window.finish = res })
                if (r.ok) window.greet() // kommt noch vor der Antwort an
                return r
            },
            VNCWrite: async (sid, data) => {
                if (!fake) return window.realWrite(data)
                if (++window.parallel > 1) throw new Error('zwei Aufrufe gleichzeitig')
                await new Promise(r => setTimeout(r, 2))
                window.sent.push(...[...atob(data)].map(c => c.charCodeAt(0)))
                window.parallel--
            },
            VNCClose: async () => { window.vncClosed++; window.finish?.({ok: false, code: 'cancelled', message: 'Verbindung abgebrochen'}) },
            ConnectHost: async () => { throw new Error('VNC darf nicht über Termix gehen') },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, {host, fake})
    await page.goto('http://raxoon.localhost/')
    await page.getByText('Leitstand', {exact: true}).first().waitFor()
    return page
}

const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `vnc-${n}.png`)})
const start = page => page.getByText('Leitstand', {exact: true}).first().dblclick()
const canvas = page => page.locator('[data-vnc] canvas')
const pixel = page => canvas(page).evaluate(c => [...c.getContext('2d').getImageData(c.width / 2, c.height / 2, 1, 1).data.slice(0, 3)])
const until = async (f, what) => {
    for (let i = 0; i < 100; i++) {
        if (await f()) return
        await new Promise(r => setTimeout(r, 50))
    }
    throw new Error(`Nicht eingetreten: ${what}`)
}
const has = (page, bytes) => page.evaluate(b => (',' + window.sent.join(',') + ',').includes(',' + b.join(',') + ','), bytes)
const key = (down, sym) => [4, down, 0, 0, 0, 0, sym >> 8, sym & 255]
const chars = s => [...s].map(c => c.charCodeAt(0))
const bar = page => page.getByText('Nicht verschlüsselt: im Netz mitlesbar')

const tests = {
    async bildUndEingaben(browser) {
        const page = await open(browser, {viewport: SMALL})
        await start(page)
        await bar(page).waitFor()
        await page.evaluate(() => window.paint(200, 30, 10))
        await until(async () => (await pixel(page))[0] === 200, 'Bild')
        assert.deepEqual(await pixel(page), [200, 30, 10])
        const box = await canvas(page).boundingBox()
        assert.ok(box.x >= 0 && box.x + box.width <= SMALL.width && box.y + box.height <= SMALL.height && box.width > 300, JSON.stringify(box))
        for (const name of ['Zwischenablage senden', 'Strg+Alt+Entf']) {
            const b = await page.getByRole('button', {name}).boundingBox()
            assert.ok(b.x + b.width <= SMALL.width, name)
        }
        await page.keyboard.press('a')
        await until(() => has(page, [...key(1, 97), ...key(0, 97)]), 'Taste a')
        await page.keyboard.press('Tab') // bleibt in der Sitzung
        await until(() => has(page, key(1, 0xff09)), 'Tabulator')
        await page.keyboard.press('Control+k') // Schnellsuche nur mit Umschalt
        await until(() => has(page, key(1, 107)), 'Strg+K')
        assert.equal(await page.getByRole('dialog').count(), 0)
        await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2)
        await until(() => has(page, [5, 1, 0, 32, 0, 23]), 'Mausklick')
        await page.getByRole('button', {name: 'Strg+Alt+Entf'}).click()
        await until(() => has(page, key(1, 0xffff)), 'Entf')
        await shot(page, 'klein')
        return page
    },
    async zwischenablage(browser) {
        const page = await open(browser)
        await start(page)
        await bar(page).waitFor()
        await new Promise(r => setTimeout(r, 300))
        const cut = t => [6, 0, 0, 0, 0, 0, 0, t.length, ...chars(t)]
        assert.ok(!await has(page, chars('vom PC')), 'Die Zwischenablage ging ungefragt an den Server')
        await page.keyboard.press('Control+v')
        await until(() => has(page, cut('vom PC')), 'Einfügen')
        assert.ok(await page.evaluate(() => {
            const s = window.sent.join(',')
            return s.indexOf('6,0,0,0,0,0,0,6,118') < s.lastIndexOf('4,1,0,0,0,0,0,118')
        }), 'Der Text muss vor der Taste V ankommen')
        await page.evaluate(() => window.serverSends([3, 0, 0, 0, 0, 0, 0, 3, 120, 121, 122]))
        await until(() => page.evaluate(() => window.clip === 'xyz'), 'Text vom Server')
        await page.evaluate(() => { window.clip = 'neu' })
        await page.getByRole('button', {name: 'Zwischenablage senden'}).click()
        await until(() => has(page, cut('neu')), 'Knopf')
        // Ein Tab im Hintergrund ändert die Zwischenablage dieses PCs nicht.
        await page.getByRole('tab', {name: 'Übersicht'}).click()
        await page.evaluate(() => window.serverSends([3, 0, 0, 0, 0, 0, 0, 3, 98, 97, 100]))
        await new Promise(r => setTimeout(r, 200))
        assert.equal(await page.evaluate(() => window.clip), 'neu')
        return page
    },
    async sperre(browser) {
        const page = await open(browser)
        await start(page)
        await bar(page).waitFor()
        await page.evaluate(() => window.paint(200, 30, 10))
        await until(async () => (await pixel(page))[0] === 200, 'Bild')
        await page.evaluate(() => window.fire('lock:changed', {locked: true, reason: 'idle', method: 'hello', waitSecs: 0}))
        await page.getByRole('dialog', {name: 'Raxoon gesperrt'}).waitFor()
        assert.equal(await canvas(page).isVisible(), false, 'Das Bild ist trotz Sperre zu sehen')
        await shot(page, 'gesperrt')
        const n = await page.evaluate(() => window.sent.length)
        await page.keyboard.press('z')
        await page.mouse.click(700, 500)
        await page.evaluate(() => window.serverSends([3, 0, 0, 0, 0, 0, 0, 3, 98, 97, 100]))
        await new Promise(r => setTimeout(r, 200))
        assert.equal(await page.evaluate(() => window.sent.length), n, 'Eingaben trotz Sperre')
        assert.equal(await page.evaluate(() => window.clip), 'vom PC')
        await page.evaluate(() => window.fire('lock:changed', {locked: false}))
        await until(() => canvas(page).isVisible(), 'Bild nach dem Entsperren')
        await until(() => page.evaluate(() => !!document.activeElement.closest('[data-vnc]')), 'Tastatur nach dem Entsperren')
        await page.keyboard.press('y')
        await until(() => has(page, key(1, 121)), 'Eingaben nach dem Entsperren')
        return page
    },
    async anmeldung(browser) {
        const page = await open(browser, {viewport: SMALL, host: {jumpHostIds: [9]}})
        const say = (...r) => page.evaluate(r => window.answers.push(...r), r)
        await say({code: 'hostkey-unknown', fingerprint: 'SHA256:x', message: 'Sprunghost Bastion: Unbekannter Host-Schlüssel'},
            {code: 'auth-required', message: 'Der Server verlangt ein VNC-Passwort.'}, {code: 'auth-required', message: 'VNC-Passwort falsch'}, {ok: true})
        await start(page)
        await page.getByText('Mit dem Sprunghost Bastion wurde noch nie verbunden').waitFor()
        await page.getByRole('button', {name: 'Vertrauen und verbinden'}).click()
        await page.getByText('Der Server verlangt ein VNC-Passwort.').waitFor()
        await shot(page, 'anmeldung')
        const pw = page.getByLabel('VNC-Passwort')
        await pw.fill('falsch')
        await pw.press('Enter')
        await page.getByText('VNC-Passwort falsch').waitFor()
        assert.equal(await pw.inputValue(), '')
        await page.getByLabel(/Passwort merken/).check()
        await pw.fill('geheim')
        await pw.press('Enter')
        await page.getByText('Ab dem Sprung-Host nicht verschlüsselt').waitFor()
        assert.deepEqual(await page.evaluate(() => window.opens.map(o => o.slice(1))), [
            [5, '', '', false, false], [5, '', 'SHA256:x', false, false], [5, 'falsch', 'SHA256:x', true, false], [5, 'geheim', 'SHA256:x', true, true]])
        return page
    },
    async fehler(browser) {
        const page = await open(browser)
        await page.evaluate(() => window.answers.push({code: 'error', message: 'Server aus'}, {wait: true}, {ok: true}, {ok: true}))
        await start(page)
        await page.getByText('Server aus').waitFor()
        await shot(page, 'fehler')
        await page.getByRole('button', {name: 'Erneut versuchen'}).click()
        await page.evaluate(() => window.fire('session:status', window.opens[1][0], 'warte auf das Bild …', 20))
        await page.getByText('warte auf das Bild').waitFor()
        await page.getByRole('button', {name: 'Abbrechen'}).click()
        await page.getByText('Verbindung abgebrochen').waitFor()
        await page.getByRole('button', {name: 'Erneut versuchen'}).click()
        await bar(page).waitFor()
        await page.evaluate(() => window.fire('vnc:closed', window.opens[2][0], 'Netz unterbrochen'))
        await page.getByText('Netz unterbrochen').waitFor()
        assert.equal(await canvas(page).count(), 0, 'Altes Bild bleibt stehen')
        await page.getByRole('button', {name: 'Neu verbinden'}).click()
        await bar(page).waitFor()
        // Unlesbare Daten: Meldung statt eines eingefrorenen Bildes.
        await page.evaluate(() => window.serverSends([77, 77, 77, 77]))
        await page.getByText('konnte nicht gelesen werden').waitFor()
        const n = await page.evaluate(() => window.vncClosed)
        await page.getByLabel('Schließen', {exact: true}).first().click()
        await until(() => page.evaluate(n => window.vncClosed > n, n), 'Verbindung beim Schließen des Tabs beendet')
        return page
    },
    async ausDemSeitenpanel(browser) {
        const page = await open(browser)
        await page.getByText('Leitstand', {exact: true}).first().click({button: 'right'})
        await page.getByRole('menuitem', {name: 'Bearbeiten…'}).click()
        await page.getByRole('dialog').getByRole('button', {name: 'Verbinden'}).click()
        await until(() => page.evaluate(() => window.opens.length === 1), 'Tab aus dem Seitenpanel')
        return page
    },
}

// Echter Server hinter der Brücke TestBridge (internal/vnc/real_test.go).
async function real(browser, port, name) {
    const [bridge, bridgePort] = process.env.VNC_BRIDGE.split(':')
    const page = await open(browser, {fake: false})
    let sock
    await page.exposeFunction('realOpen', sid => new Promise(resolve => {
        sock = net.connect(Number(bridgePort), bridge, () => {
            sock.write(`${port} geheim12`.padEnd(64))
            resolve({ok: true})
        })
        const fire = d => page.evaluate(([s, b]) => window.fire('vnc:data', s, b), [sid, d.toString('base64')]).catch(() => {})
        let first = Buffer.alloc(0) // Raxoon schickt die Version allein, die Brücke klebt beides zusammen
        sock.on('data', d => {
            if (!first) return fire(d)
            first = Buffer.concat([first, d])
            if (first.length <= 12) return
            fire(first.subarray(0, 12))
            fire(first.subarray(12))
            first = null
        })
    }))
    await page.exposeFunction('realWrite', data => { sock.write(Buffer.from(data, 'base64')) })
    await page.evaluate(() => { window.clip = 'Text vom PC' })
    await start(page)
    await bar(page).waitFor()
    const white = () => canvas(page).evaluate(c => {
        const d = c.width && c.getContext('2d').getImageData(0, 0, 400, 250).data
        return d ? d.filter((v, i) => i % 4 === 0 && v > 200).length : 0
    })
    await until(async () => await white() > 50000, `${name}: Fenster des Servers im Bild`)
    const box = await canvas(page).boundingBox()
    const scale = box.width / await canvas(page).evaluate(c => c.width)
    const at = (x, y) => [box.x + x * scale, box.y + y * scale]
    await page.mouse.move(...at(200, 200))
    await new Promise(r => setTimeout(r, 300))
    await page.keyboard.type('Hallo Raxoon', {delay: 15})
    await page.keyboard.press('Enter')
    if (port === 5901) {
        await page.keyboard.press('Shift+Insert')
        await new Promise(r => setTimeout(r, 700)) // der Server holt den Text erst ab
        await page.keyboard.press('Enter')
        await new Promise(r => setTimeout(r, 500))
        await page.mouse.dblclick(...at(10, 8)) // das Wort „Hallo“ auf dem Server markieren
        await until(() => page.evaluate(() => window.clip === 'Hallo'), `${name}: markierter Text auf diesem PC`)
    }
    await new Promise(r => setTimeout(r, 500))
    await shot(page, `echt-${port}`)
    return page
}

chromium.launch().then(async browser => {
    try {
        const all = Object.entries(tests)
        if (process.env.VNC_BRIDGE) {
            for (const [port, name] of [[5901, 'TigerVNC'], [5903, 'x11vnc']]) all.push([name, b => real(b, port, name)])
        }
        const res = await Promise.allSettled(all.map(async ([n, f]) => {
            try {
                const page = await f(browser)
                assert.deepEqual(page.errors, [])
            } catch (e) {
                for (const [i, p] of browser.contexts().flatMap(c => c.pages()).entries()) await shot(p, `rest-${i}`)
                throw new Error(`${n}: ${e.stack}`)
            }
        }))
        const bad = res.filter(r => r.status === 'rejected')
        if (bad.length) throw new Error(bad.map(r => r.reason.message).join('\n\n'))
        console.log(`ok (${all.length})`)
    } finally {
        await browser.close()
    }
    process.exit(0) // Verbindungen zur Brücke sind noch offen
}).catch(e => { console.error(e.message); process.exit(1) })

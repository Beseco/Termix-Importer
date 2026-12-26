// Nach npm run build mit Playwright und Chromium ausführen.
// Verbinden mit Anmeldeprofil (Todo #2521): Abfrage erscheint sofort, auch vor einem offenen Seitenpanel;
// Raxoon sagt, worauf es wartet; nichts dreht sich endlos. Optional: SHOTS=<Ordner> für Bildschirmfotos.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

let viewport
async function open(browser, type = 'ssh') {
    const page = await browser.newPage({viewport})
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => { throw e })
    await page.clock.install()
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(type => {
        const on = {}
        window.fire = (name, ...args) => (on[name] ?? []).forEach(f => f(...args))
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (n, f) => {
            (on[n] ??= []).push(f)
            return () => { on[n] = on[n].filter(x => x !== f) }
        }}
        const host = {id: 76, name: 'termix', ip: '192.168.10.21', port: type === 'rdp' ? 3389 : 22, username: '', folder: 'Proxmox',
            connectionType: type, tags: ['anmeldung:Supertux'], webEndpoints: []}
        window.calls = []
        window.sshClosed = 0
        // Jeder Aufruf bleibt offen, bis der Test ihn beantwortet.
        const pending = (...a) => new Promise((resolve, reject) => window.calls.push({a, resolve, reject}))
        window.answer = r => window.calls.at(-1).resolve(r)
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
            CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin: true, groups: [], account: 'Test'} : []),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: 'https://test', mode: 'central', hosts: [host], folders: ['Proxmox'], managedFolders: ['Proxmox'],
                access: {76: {connect: true, manage: true}}}),
            GetLoginProfiles: async () => [{name: 'Supertux', user: 'tux', method: 'ask', allowSave: false}],
            LoginInfo: async () => ({profile: 'Supertux', found: true, canRemember: false, hint: 'Profil „Supertux“: Das Passwort wird bei jeder Verbindung abgefragt.'}),
            SSHOpen: pending, RDPOpen: pending, FilesOpen: pending,
            SSHClose: async () => { window.sshClosed++ },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, type)
    await page.goto('http://raxoon.test/')
    await page.getByText('termix', {exact: true}).first().waitFor()
    return page
}

const calls = (page, n) => page.waitForFunction(n => window.calls.length === n, n)
const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `verbinden-${viewport.width}-${n}.png`)})
const start = page => page.getByText('termix', {exact: true}).first().dblclick()
const ask = {ok: false, code: 'auth-required', message: 'Profil „Supertux“: Das Passwort wird bei jeder Verbindung abgefragt.', user: 'tux', fingerprint: ''}

const tests = {
    async abfrage(browser) {
        const page = await open(browser)
        await start(page)
        await calls(page, 1)
        await page.evaluate(r => window.answer(r), ask)
        assert.equal(await page.getByLabel('Benutzer').inputValue(), 'tux')
        await page.getByLabel('Passwort', {exact: true}).fill('geheim')
        await page.getByRole('button', {name: 'Verbinden', exact: true}).last().click()
        await calls(page, 2)
        // Neuer Server: Nach der Frage zum Fingerabdruck wird das Passwort nicht noch einmal verlangt.
        await page.evaluate(() => window.answer({ok: false, code: 'hostkey-unknown', message: 'Unbekannt', fingerprint: 'SHA256:x', user: 'tux'}))
        await page.getByRole('button', {name: 'Vertrauen und verbinden'}).click()
        await calls(page, 3)
        assert.deepEqual(await page.evaluate(() => window.calls[2].a.slice(2, 5)), ['tux', 'geheim', 'SHA256:x'])
        await page.evaluate(r => window.answer({...r, message: 'Benutzer oder Passwort falsch'}), ask)
        await page.getByText('Benutzer oder Passwort falsch').waitFor()
        assert.equal(await page.getByLabel('Passwort', {exact: true}).inputValue(), '')
        await shot(page, 'falsch')
    },
    async panel(browser) {
        const page = await open(browser)
        await start(page)
        await calls(page, 1)
        // Seitenpanel öffnen, während der Aufbau läuft: wie auf dem Bild des Users.
        await page.getByText('termix', {exact: true}).first().click({button: 'right'})
        await page.getByRole('menuitem', {name: 'Bearbeiten…'}).click()
        await page.getByText('Host bearbeiten').waitFor()
        await page.evaluate(r => window.answer(r), ask)
        const pw = page.getByRole('dialog').getByLabel('Passwort', {exact: true})
        await pw.waitFor()
        const front = await pw.evaluate(e => {
            const b = e.getBoundingClientRect()
            return e.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2))
        })
        assert.ok(front, 'Die Passwortabfrage liegt nicht im Vordergrund')
        await shot(page, 'panel')
        await pw.fill('geheim')
        await pw.press('Enter')
        await calls(page, 2)
        await page.evaluate(() => window.answer({ok: true}))
        await page.getByText('Host bearbeiten').waitFor() // das Panel mit seinen Eingaben bleibt offen
    },
    async warten(browser) {
        const page = await open(browser)
        await start(page)
        await calls(page, 1)
        await page.evaluate(() => window.fire('session:status', window.calls[0].a[0], 'Bitte in Bitwarden auf „Autorisieren“ klicken. Die Frage erscheint im Bitwarden-Fenster. Es kann hinter Raxoon oder im Infobereich neben der Uhr liegen …', 60))
        await page.getByText('Bitte in Bitwarden auf „Autorisieren“ klicken').waitFor()
        await shot(page, 'bitwarden')
        await page.getByRole('button', {name: 'Abbrechen'}).click()
        assert.equal(await page.evaluate(() => window.sshClosed), 1)
        await page.evaluate(() => window.answer({ok: false, code: 'agent-locked', message: 'Bitwarden antwortet nicht', user: 'tux', fingerprint: ''}))
        await page.getByText('SSH-Schlüssel nicht verfügbar').waitFor()
        await shot(page, 'schluessel')
        await page.getByRole('button', {name: 'Mit Passwort anmelden'}).click()
        await page.getByLabel('Passwort', {exact: true}).waitFor()
    },
    async nieEndlos(browser) {
        const page = await open(browser)
        await start(page)
        await calls(page, 1)
        // Wartet Raxoon auf den User, gilt keine Grenze …
        await page.evaluate(() => window.fire('session:status', '', 'Bitte die Rückfrage beantworten', 0))
        await page.clock.fastForward(300000)
        await page.getByText('Bitte die Rückfrage beantworten').waitFor()
        // … sonst endet der Ladekreis auch dann, wenn nie eine Antwort kommt.
        await page.evaluate(() => window.fire('session:status', '', 'Verbinde', 20))
        await page.clock.fastForward(36000)
        await page.getByRole('button', {name: 'Erneut versuchen'}).click()
        await calls(page, 2)
        await page.evaluate(() => window.calls[1].reject('kaputt'))
        await page.getByText('kaputt').waitFor()
    },
    async rdp(browser) {
        const page = await open(browser, 'rdp')
        await start(page)
        await calls(page, 1)
        await page.evaluate(() => window.calls[0].reject('auth-required:tux'))
        assert.equal(await page.getByLabel('Benutzer').inputValue(), 'tux')
        await page.getByLabel('Kennwort').fill('geheim')
        await page.getByRole('button', {name: 'Verbinden', exact: true}).last().click()
        await calls(page, 2)
        assert.deepEqual(await page.evaluate(() => window.calls[1].a.slice(5, 7)), ['tux', 'geheim'])
        await page.evaluate(() => window.fire('rdp:closed', window.calls[1].a[0], 'Verbindung nicht möglich'))
        await page.getByRole('button', {name: 'Neu verbinden'}).waitFor()
    },
}

chromium.launch().then(async browser => {
    try {
        for (viewport of [{width: 1380, height: 985}, {width: 1000, height: 640}]) { // zweites: kleinstes Fenster von Raxoon
            const res = await Promise.allSettled(Object.entries(tests).map(([n, f]) => f(browser).catch(e => { throw new Error(`${n}: ${e.stack}`) })))
            const bad = res.filter(r => r.status === 'rejected')
            if (bad.length) throw new Error(`Fenster ${viewport.width}: ` + bad.map(r => r.reason.message).join('\n\n'))
        }
        console.log('ok')
    } finally {
        await browser.close()
    }
}).catch(e => { console.error(e.message); process.exit(1) })

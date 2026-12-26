// Nach npm run build mit Playwright und Chromium ausführen. SHOTS=<Ordner> für Bildschirmfotos.
// Team-Zugänge (Todo #2542): pflegen, am Server auswählen, Serveransicht und Meldungen beim Verbinden; auch im kleinen Fenster.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

const PEM = '-----BEGIN OPENSSH PRIVATE KEY-----\nTESTGEHEIM\n-----END OPENSSH PRIVATE KEY-----'

async function open(browser, {width = 1300, mode = 'central', admin = true, state = 'an', old = false, start = 'hosts', usable = true, external = false} = {}) {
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
        window.calls = []
        window.released = false
        const h = (id, name, type, port, tags = []) => ({id, name, ip: '192.0.2.' + id, port, username: 'eigener', folder: 'Netz', connectionType: type, tags, webEndpoints: []})
        const hosts = [h(1, 'sw-01', 'ssh', 22, ['anmeldung:Netz']), h(2, 'win-01', 'rdp', 3389), h(3, 'bild-01', 'vnc', 5900), h(4, 'web-01', 'ssh', 22)]
        const team = o.usable ? {id: 5, name: 'Switche', kind: 'password', usable: true, username: 'admin'}
            : {id: 5, name: 'Switche', kind: 'password', usable: false, reason: 'Du bist in keiner Gruppe, die diesen Team-Zugang benutzen darf.'}
        const access = {}
        for (const x of hosts) access[x.id] = {connect: true, manage: true, tier: 3, account: 'muster', ...(x.id < 4 ? {credential: team} : {})}
        window.creds = [{id: 5, name: 'Switche', kind: 'password', username: 'admin', tier: 0, usable: o.usable, groups: [2], hosts: [1, 2, 3]},
            {id: 6, name: 'Linux-Schlüssel', kind: 'key', username: 'root', tier: 3, usable: o.usable, keyType: 'Ed25519', fingerprint: 'SHA256:' + 'x'.repeat(43), groups: [], hosts: []}]
        const central = async (method, key, body) => {
            window.calls.push([method, key, body && JSON.parse(body)])
            if (key === 'me') return {account: 'muster', admin: o.admin, groups: ['Netzteam']}
            if (key === 'groups') return [{id: 1, name: 'Alle Kollegen', admin: false, adGroup: '', members: [], builtin: true}, {id: 2, name: 'Netzteam', admin: false, adGroup: '', members: []}]
            if (key === 'users') return ['erster', 'zweiter'].map((account, i) => ({id: i + 1, account, display: '', source: 'lokal', hasPassword: true}))
            if (key === 'admin/targets') return {folders: [], hosts: hosts.map(x => ({id: x.id, name: x.name, ip: x.ip, folder: 'Netz', tier: 3}))}
            if (key === 'admin/settings') return {auth: 'passwort', defaultTier: 3, tiers: [{tier: 0, pattern: 'T0-{name}', sees: [0]}, {tier: 2, pattern: 'T2-{name}', sees: []}, {tier: 3, pattern: '{name}', sees: [3, 2]}], domain: '', connectDomain: ''}
            if (!key.startsWith('credentials')) return []
            if (o.old) throw 'Zentrale antwortet mit Fehler 404'
            const id = Number(key.split('/')[1])
            const {secret, passphrase, ...rest} = body ? JSON.parse(body) : {}
            if (method === 'POST') window.creds.push({id: 9, usable: false, ...rest})
            if (method === 'PUT') Object.assign(window.creds.find(c => c.id === id), rest)
            if (method === 'DELETE') window.creds = window.creds.filter(c => c.id !== id)
            return {status: {state: o.state, message: o.state === 'an' ? '' : 'Team-Zugänge sind ausgeschaltet: Der Zentrale fehlt der Hauptschlüssel.'},
                credentials: window.creds.filter(c => o.admin || c.usable)}
        }
        const failed = {ok: false, code: 'team-login', message: 'Team-Zugang „Switche“ für „sw-01“: Die Zentrale ist nicht erreichbar. Ohne sie gibt es keinen Team-Zugang.', teamHost: 1, user: '', fingerprint: ''}
        const connect = name => async (...a) => {
            window.calls.push([name, ...a])
            return window.own ? {ok: false, code: 'auth-required', message: 'Anmeldung fehlgeschlagen', user: 'eigener', fingerprint: ''} : failed
        }
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: o.mode, centralUrl: 'https://test', centralPin: 'x', shareRoles: [], openExternal: o.external, externalSessions: o.external}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            CentralVersion: async () => ({version: '3.3.0', outdated: false}),
            CentralAdmin: async (...a) => JSON.stringify(await central(...a)),
            LoadHosts: async () => ({server: 'https://test', mode: o.mode, folders: ['Netz'], managedFolders: ['Netz'], hosts, access: o.mode === 'central' ? access : o.mode === 'cache' ? access : {}}),
            GetLoginProfiles: async () => [{name: 'Netz', user: '', method: 'password', allowSave: true}],
            LoginInfo: async () => ({profile: '', found: true, canRemember: true, hint: ''}),
            HostHistory: async () => ({imported: false}),
            SaveHost: async (...a) => { window.calls.push(['SaveHost', ...a]) },
            CreateHost: async h => { window.calls.push(['CreateHost', h]); return {...h, id: 8} },
            SetHostTeamLogin: async (...a) => { window.calls.push(['SetHostTeamLogin', ...a]) },
            HostHasTeamLogin: async id => { window.calls.push(['HostHasTeamLogin', id]); return !window.released },
            UseOwnLogin: async (...a) => { window.calls.push(['UseOwnLogin', ...a]); window.own = true },
            SSHOpen: connect('SSHOpen'), FilesOpen: connect('FilesOpen'), VNCOpen: connect('VNCOpen'),
            LiveOpen: async (...a) => ({login: await connect('LiveOpen')(...a)}),
            RDPOpen: async (...a) => {
                window.calls.push(['RDPOpen', ...a])
                if (window.rdpRuns) return
                if (window.own) throw 'auth-required:eigener'
                throw 'team-login:2:Team-Zugang „Switche“ für „win-01“: Du bist in keiner Gruppe, die diesen Team-Zugang benutzen darf.'
            },
            ConnectHost: async id => { window.calls.push(['ConnectHost', id]); return 'ssh' },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, {mode, admin, state, old, start, usable, external})
    await page.goto('http://raxoon.test/')
    if (start === 'admin') await page.getByRole('tab', {name: 'Zentrale verwalten'}).click()
    return page
}

const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `team-${n}.png`)})
const button = (page, name) => page.getByRole('button', {name, exact: true})
const calls = (page, name) => page.evaluate(n => window.calls.filter(c => c[0] === n), name)
const sent = (page, method) => page.evaluate(m => window.calls.filter(c => c[0] === m && String(c[1]).startsWith('credentials')).at(-1), method)
const row = (page, name) => page.getByRole('row').filter({has: page.getByText(name, {exact: true})})
const view = page => page.getByRole('complementary', {name: /^Ansicht /})

/** Nichts ragt seitlich aus dem Fenster (Tabellen dürfen in ihrem Rahmen scrollen). */
async function fits(page) {
    const wide = await page.evaluate(() => [...document.querySelectorAll('textarea, button, input, [role=dialog], [role=combobox], [role=alert]')]
        .filter(e => e.getClientRects().length && !e.closest('table') && !e.closest('[role=tablist]') && e.getBoundingClientRect().right > innerWidth + 1).map(e => e.outerHTML.slice(0, 160)))
    assert.deepEqual(wide, [])
}

async function pflegen(browser, width) {
    const page = await open(browser, {width, start: 'admin'})
    await page.getByRole('tab', {name: 'Team-Zugänge'}).click()
    await page.getByText('Linux-Schlüssel').waitFor()
    await page.getByText('sw-01, win-01, bild-01').waitFor()
    await page.getByText('Niemand – bitte Gruppe wählen').waitFor()
    await row(page, 'Switche').getByText('Tier 0', {exact: true}).waitFor()
    await fits(page)
    await shot(page, `liste-${width}`)
    // Anlegen: Schlüssel mit Passphrase, mit Gruppe.
    await button(page, 'Team-Zugang anlegen').click()
    const dlg = page.getByRole('dialog')
    assert.ok(await button(dlg, 'Anlegen').isDisabled())
    await dlg.getByLabel('Name', {exact: false}).first().fill('Firewalls')
    assert.equal(await dlg.getByLabel('Passwort', {exact: false}).last().getAttribute('type'), 'password')
    await dlg.getByText('Ohne Gruppe kann sich niemand').waitFor()
    await dlg.getByRole('radio', {name: 'SSH-Schlüssel'}).check()
    await dlg.getByLabel('Privater SSH-Schlüssel').fill(PEM)
    await dlg.getByLabel('Passphrase des Schlüssels').fill('phrase')
    await dlg.getByLabel('Benutzername am Gerät').fill('root')
    // Der Tier ist sichtbar vorgewählt und bestimmt, welche Konten den Zugang benutzen können.
    const tier = dlg.getByRole('combobox', {name: 'Tier (Schutzstufe)'})
    assert.equal(await tier.innerText(), 'Tier 3')
    await dlg.getByText('Nur Konten wie name können').waitFor()
    await tier.click()
    await page.getByRole('option', {name: 'Tier 0'}).click()
    await dlg.getByText('Nur Konten wie T0-name können').waitFor()
    await dlg.getByText('Netzteam', {exact: true}).click()
    assert.ok(!await dlg.getByRole('checkbox', {name: 'Alle Kollegen'}).isChecked())
    await fits(page)
    await shot(page, `anlegen-${width}`)
    await button(dlg, 'Anlegen').click()
    await row(page, 'Firewalls').waitFor()
    assert.deepEqual((await sent(page, 'POST'))[2], {name: 'Firewalls', kind: 'key', username: 'root', secret: PEM, passphrase: 'phrase', groups: [2], tier: 0})
    // Bearbeiten: Der Inhalt erscheint nie wieder; leer = bleibt.
    await row(page, 'Firewalls').getByTitle('Bearbeiten oder ersetzen').click()
    await dlg.getByText('Der Inhalt wird nie angezeigt').waitFor()
    assert.equal(await dlg.getByLabel('Neuer privater SSH-Schlüssel').inputValue(), '')
    assert.ok(!(await page.content()).includes('TESTGEHEIM'))
    await button(dlg, 'Speichern').click()
    await dlg.waitFor({state: 'detached'})
    assert.equal((await sent(page, 'PUT'))[2].secret, '')
    assert.equal((await sent(page, 'PUT'))[2].tier, 0)
    // Von Schlüssel auf Passwort: Dann muss ein neuer Wert her.
    await row(page, 'Firewalls').getByTitle('Bearbeiten oder ersetzen').click()
    await dlg.getByRole('radio', {name: 'Passwort'}).check()
    assert.ok(await button(dlg, 'Speichern').isDisabled())
    await button(dlg, 'Abbrechen').click()
    // Löschen erst nach Rückfrage; sie nennt die betroffenen Server.
    await row(page, 'Switche').getByTitle('Löschen').click()
    await page.getByText('3 Server verlieren damit den Team-Zugang: sw-01, win-01, bild-01').waitFor()
    await fits(page)
    await button(page, 'Abbrechen').click()
    assert.equal(await sent(page, 'DELETE'), undefined)
    await row(page, 'Switche').getByTitle('Löschen').click()
    await button(page, 'Endgültig löschen').click()
    await row(page, 'Switche').waitFor({state: 'detached'})
    assert.equal((await sent(page, 'DELETE'))[1], 'credentials/5')
}

/** Öffnet den Server-Dialog über die Serveransicht. */
async function edit(page, name) {
    await row(page, name).getByText(name).click()
    await page.waitForTimeout(700) // die Ansicht lässt kurz Klicks durch
    await view(page).getByRole('button', {name: 'Bearbeiten'}).click()
    await page.getByText('Host bearbeiten').waitFor()
}
const field = page => page.getByRole('combobox', {name: 'Team-Zugang'})

const tests = {
    // Ein Klick auf den Namen trifft genau diese Gruppe bzw. diesen Benutzer, nie den ersten der Liste.
    async auswahl(browser) {
        const page = await open(browser, {start: 'admin'})
        await button(page, 'Benutzer anlegen').click()
        await page.getByRole('dialog').getByText('Netzteam', {exact: true}).click()
        assert.ok(await page.getByRole('checkbox', {name: 'Netzteam'}).isChecked())
        await button(page, 'Abbrechen').click()
        await page.getByRole('tab', {name: /^Gruppen/}).click()
        await button(page, 'Gruppe anlegen').click()
        await page.getByRole('dialog').getByText('zweiter', {exact: true}).click()
        assert.ok(await page.getByRole('checkbox', {name: 'zweiter'}).isChecked())
        assert.ok(!await page.getByRole('checkbox', {name: 'erster'}).isChecked())
    },
    pflegen: b => pflegen(b, 1300),
    pflegenKlein: b => pflegen(b, 480),
    async ausgeschaltet(browser) {
        let page = await open(browser, {start: 'admin', state: 'aus'})
        await page.getByRole('tab', {name: 'Team-Zugänge'}).click()
        await page.getByText('fehlt der Hauptschlüssel').waitFor()
        assert.ok(await button(page, 'Team-Zugang anlegen').isDisabled())
        page = await open(browser, {start: 'admin', old: true})
        await page.getByRole('tab', {name: 'Team-Zugänge'}).click()
        await page.getByText('ab Zentrale 3.3').waitFor()
        assert.equal(await page.getByRole('progressbar').count(), 0)
    },
    async server(browser) {
        for (const width of [1300, 900]) {
            const page = await open(browser, {width, admin: false})
            await edit(page, 'web-01')
            await field(page).click()
            await page.getByRole('option', {name: /Linux-Schlüssel/}).click()
            await page.getByText('geht der Anmeldung darunter vor').waitFor()
            await fits(page)
            await shot(page, `server-${width}`)
            await button(page, 'Speichern').click()
            await page.waitForFunction(() => window.calls.some(c => c[0] === 'SetHostTeamLogin'))
            assert.deepEqual(await calls(page, 'SetHostTeamLogin'), [['SetHostTeamLogin', 4, 6]])
        }
        // Ziel geändert, und die Zentrale hat die Zuordnung gelöst: Das sagt Raxoon.
        const page = await open(browser, {admin: false, usable: false})
        await page.evaluate(() => { window.released = true })
        await edit(page, 'sw-01')
        assert.match(await field(page).innerText(), /Switche/)
        await button(page, 'Speichern').click()
        await page.getByText('Team-Zugang gelöst').waitFor()
        assert.deepEqual(await calls(page, 'SetHostTeamLogin'), [])
        // Ein SSH-Schlüssel steht für Remote Desktop nicht zur Wahl.
        const rdp = await open(browser)
        await edit(rdp, 'win-01')
        await field(rdp).click()
        await rdp.getByRole('option', {name: 'Keiner'}).waitFor()
        assert.equal(await rdp.getByRole('option', {name: /Linux-Schlüssel/}).count(), 0)
    },
    async ansicht(browser) {
        for (const width of [1300, 900]) {
            const page = await open(browser, {width})
            await row(page, 'sw-01').getByText('sw-01').click()
            await view(page).getByText('Gilt beim Verbinden, vor Anmeldeprofil und eigenem Konto.').waitFor()
            const text = await view(page).innerText()
            assert.ok(text.includes('Switche (Passwort)') && text.includes('admin') && text.includes('Netz (nur bei eigener Anmeldung)'), text)
            await shot(page, `ansicht-${width}`)
        }
        const page = await open(browser, {usable: false})
        await row(page, 'sw-01').getByText('sw-01').click()
        await view(page).getByText('Für dich nicht nutzbar: Du bist in keiner Gruppe').waitFor()
        const off = await open(browser, {mode: 'cache'})
        await row(off, 'sw-01').getByText('sw-01').click()
        await view(off).getByText('Nur mit Verbindung zur Zentrale nutzbar.').waitFor()
    },
    // Mit Termix oder am Einzelplatz gibt es nichts davon.
    async ohneZentrale(browser) {
        for (const mode of ['termix', 'local']) {
            const page = await open(browser, {mode})
            await edit(page, 'sw-01')
            await page.getByText('Art der Anmeldung').waitFor()
            assert.equal(await page.getByText('Team-Zugang').count(), 0)
            assert.deepEqual((await page.evaluate(() => window.calls)).filter(c => String(c[1]).startsWith('credentials')), [])
        }
    },
    async verbinden(browser) {
        for (const [width, external] of [[1300, false], [900, true]]) { // auch mit eigenen Fenstern: als Tab
            const page = await open(browser, {width, external})
            await row(page, 'sw-01').getByText('sw-01').dblclick()
            await page.getByText('Team-Zugang nicht nutzbar').waitFor()
            await page.getByText('Ohne sie gibt es keinen Team-Zugang').waitFor()
            assert.equal(await page.getByRole('progressbar').count(), 0)
            await fits(page)
            await shot(page, `meldung-${width}`)
            await button(page, 'Erneut versuchen').click()
            await page.waitForFunction(() => window.calls.filter(c => c[0] === 'SSHOpen').length === 2)
            await button(page, 'Mit eigener Anmeldung').click()
            await page.locator('input[type=password]').waitFor()
            const own = await calls(page, 'UseOwnLogin'), ssh = await calls(page, 'SSHOpen')
            assert.deepEqual(own, [['UseOwnLogin', ssh[0][1], 1]])
            assert.equal(ssh.length, 3)
            assert.deepEqual(await calls(page, 'ConnectHost'), [])
        }
    },
    async liveZustand(browser) {
        const page = await open(browser)
        await row(page, 'sw-01').getByText('sw-01').click()
        await page.waitForTimeout(700)
        await button(page, 'Live-Zustand abfragen').click()
        await page.getByText('Team-Zugang nicht nutzbar').waitFor()
        await button(page, 'Mit eigener Anmeldung').click()
        await view(page).locator('input[type=password]').waitFor()
        assert.equal((await calls(page, 'UseOwnLogin'))[0][2], 1)
    },
    async rdpUndVnc(browser) {
        const page = await open(browser)
        await row(page, 'win-01').getByText('win-01').dblclick()
        await page.getByText('Du bist in keiner Gruppe').waitFor()
        assert.equal(await page.getByText('team-login').count(), 0)
        await shot(page, 'rdp')
        // Abgelehnt: Die Meldung kommt erst mit dem Ende der Sitzung.
        await page.evaluate(() => { window.rdpRuns = true })
        await button(page, 'Neu verbinden').click()
        await page.waitForFunction(() => window.calls.filter(c => c[0] === 'RDPOpen').length === 2)
        const sid = (await calls(page, 'RDPOpen'))[1][1]
        await page.evaluate(sid => window.fire('rdp:closed', sid, 'Verbindung nicht möglich', 2), sid)
        await page.getByText('Angemeldet wurde mit dem Team-Zugang').waitFor()
        await page.evaluate(() => { window.rdpRuns = false })
        await button(page, 'Mit eigener Anmeldung').click()
        await page.locator('input[type=password]').waitFor()
        assert.deepEqual(await calls(page, 'UseOwnLogin'), [['UseOwnLogin', sid, 2]])

        const v = await open(browser)
        await row(v, 'bild-01').getByText('bild-01').dblclick()
        await v.getByText('Team-Zugang nicht nutzbar').waitFor()
        await button(v, 'Mit eigener Anmeldung').click()
        await v.getByLabel('VNC-Passwort').waitFor()
    },
}

chromium.launch().then(async browser => {
    try {
        const only = process.argv.slice(2)
        const res = await Promise.allSettled(Object.entries(tests).filter(([n]) => !only.length || only.includes(n)).map(async ([name, f]) => {
            try {
                await f(browser)
                console.log(name, 'in Ordnung')
            } catch (e) {
                e.message = `${name}: ${e.message}`
                throw e
            }
        }))
        for (const r of res) if (r.status === 'rejected') {
            console.error(r.reason)
            process.exitCode = 1
        }
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

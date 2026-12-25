// Nach npm run build mit Playwright und Chromium ausführen. SHOTS=<Ordner> für Bildschirmfotos.
// SSH-Schlüssel im Anmeldeprofil (Todo #2538): hinterlegen, ersetzen, entfernen, Fehler; auch im kleinen Fenster.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

const PEM = '-----BEGIN OPENSSH PRIVATE KEY-----\nTESTGEHEIM\n-----END OPENSSH PRIVATE KEY-----'

async function open(browser, {width = 1300, profiles = [{name: 'Linux', user: 'tux', domain: '', method: 'key', allowSave: true, hasSecret: false}]} = {}) {
    const page = await browser.newPage({viewport: {width, height: 860}})
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => { throw e })
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(profiles => {
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
        window.profiles = profiles
        window.calls = []
        const copy = x => JSON.parse(JSON.stringify(x))
        const host = {id: 7, name: 'web-01', ip: '192.0.2.7', port: 22, username: '', folder: 'Firma', connectionType: 'ssh', tags: ['anmeldung:Linux'], webEndpoints: []}
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'termix', shareRoles: []}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: 'https://test', mode: 'termix', folders: ['Firma'], managedFolders: [], hosts: [host], access: {}}),
            CountRememberedHostPasswords: async () => 0,
            GetLoginProfiles: async () => copy(window.profiles),
            SaveLoginProfiles: async list => { window.calls.push(['save', copy(list)]); window.profiles = copy(list); return copy(list) },
            PickLoginKeyFile: async () => 'C:\\Users\\tux\\.ssh\\' + 'ein-sehr-langer-name-'.repeat(6) + 'id_rsa',
            SetLoginKey: async (name, text, file, pass) => {
                window.calls.push(['key', name, text, file, pass])
                if (pass !== 'phrase') throw 'Die Passphrase passt nicht zu diesem Schlüssel'
                Object.assign(window.profiles.find(p => p.name === name), {hasSecret: true, keyId: 'a1', keyType: 'RSA 4096', keyFingerprint: 'SHA256:' + 'x'.repeat(43)})
            },
            DeleteLoginKey: async name => {
                window.calls.push(['delete', name])
                Object.assign(window.profiles.find(p => p.name === name), {hasSecret: false, keyId: '', keyType: '', keyFingerprint: ''})
            },
            SSHOpen: async () => ({ok: false, code: window.sshCode, message: 'Meldung zum Schlüssel', user: 'tux', fingerprint: ''}),
            LoginInfo: async () => ({profile: 'Linux', found: true, canRemember: false, hint: ''}),
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, profiles)
    await page.goto('http://raxoon.test/')
    return page
}

const account = page => page.getByRole('tab', {name: 'Mein Konto'}).click()
const last = page => page.evaluate(() => window.calls.at(-1))
const shot = (page, n) => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `schluessel-${n}.png`)})
const button = (page, name) => page.getByRole('button', {name, exact: true})

/** Nichts ragt seitlich aus dem Fenster. */
async function fits(page) {
    const wide = await page.evaluate(() => [...document.querySelectorAll('main *, textarea, button, input')]
        .filter(e => e.getClientRects().length && e.getBoundingClientRect().right > innerWidth + 1).map(e => e.outerHTML.slice(0, 120)))
    assert.deepEqual(wide, [])
}

async function hinterlegen(browser, width) {
    const page = await open(browser, {width})
    await account(page)
    await page.getByText('Kein Schlüssel gespeichert').waitFor()
    assert.ok(await button(page, 'Schlüssel speichern').isDisabled())
    // Einfügen, falsche Passphrase: Meldung, Eingaben bleiben.
    await page.getByLabel('Privater SSH-Schlüssel').fill(PEM)
    await page.getByLabel('Passphrase des Schlüssels').fill('falsch')
    assert.equal(await page.getByLabel('Passphrase des Schlüssels').getAttribute('type'), 'password')
    await button(page, 'Schlüssel speichern').click()
    await page.getByText('Die Passphrase passt nicht').waitFor()
    await fits(page)
    await shot(page, `fehler-${width}`)
    await page.getByLabel('Passphrase des Schlüssels').fill('phrase')
    await button(page, 'Schlüssel speichern').click()
    await page.getByText('Schlüssel gespeichert', {exact: true}).waitFor()
    assert.deepEqual(await last(page), ['key', 'Linux', PEM, '', 'phrase'])
    await page.getByText('RSA 4096').waitFor()
    await page.getByText('SHA256:xxx').waitFor()
    await fits(page)
    await shot(page, `gespeichert-${width}`)
    // Danach ist vom Schlüssel nichts mehr in der Seite, auch nicht beim Ersetzen.
    await button(page, 'Ersetzen').click()
    assert.equal(await page.getByLabel('Privater SSH-Schlüssel').inputValue(), '')
    assert.equal(await page.getByLabel('Passphrase des Schlüssels').inputValue(), '')
    assert.ok(!(await page.content()).includes('TESTGEHEIM'))
    // Ersetzen aus einer Datei: Nur der Pfad geht an Raxoon.
    await button(page, 'Datei wählen…').click()
    await page.getByText('id_rsa').waitFor()
    await fits(page)
    await page.getByLabel('Passphrase des Schlüssels').fill('phrase')
    await button(page, 'Schlüssel speichern').click()
    await button(page, 'Ersetzen').waitFor()
    const c = await last(page)
    assert.ok(c[2] === '' && c[3].endsWith('id_rsa'), String(c))
    // Entfernen erst nach Rückfrage.
    await button(page, 'Entfernen').click()
    await button(page, 'Abbrechen').click()
    assert.equal((await last(page))[0], 'key')
    await button(page, 'Entfernen').click()
    await button(page, 'Ja, entfernen').click()
    await page.getByText('Kein Schlüssel gespeichert').waitFor()
    assert.deepEqual(await last(page), ['delete', 'Linux'])
}

const tests = {
    gross: browser => hinterlegen(browser, 1300),
    klein: browser => hinterlegen(browser, 480),
    async regeln(browser) {
        const page = await open(browser, {profiles: [
            {name: 'Linux', user: 'tux', domain: '', method: 'key', allowSave: true, hasSecret: true, keyId: 'a1', keyType: 'Ed25519', keyFingerprint: 'SHA256:abc'},
            {name: 'Agent', user: 'x', domain: '', method: 'agent', allowSave: false, hasSecret: false}]})
        await account(page)
        await page.getByText('Ed25519').waitFor()
        // Umbenennen: erst speichern; die Kennung des Schlüssels geht mit.
        await page.getByLabel('Name', {exact: false}).first().fill('Linux neu')
        await page.getByText('dann kann der Schlüssel hinterlegt werden').waitFor()
        await button(page, 'Profile speichern').click()
        await page.getByText('Ed25519').waitFor()
        const saved = (await last(page))[1][0]
        assert.ok(saved.name === 'Linux neu' && saved.keyId === 'a1', JSON.stringify(saved))
        // Speichern verbieten: Warnung, dass der Schlüssel gelöscht wird, und keine Eingabe mehr.
        await page.getByLabel('SSH-Schlüssel darf auf diesem PC gespeichert werden').click()
        await page.getByText('wird der hinterlegte SSH-Schlüssel gelöscht').waitFor()
        assert.equal(await button(page, 'Ersetzen').count(), 0)
        await page.getByLabel('SSH-Schlüssel darf auf diesem PC gespeichert werden').click()
        // Vom SSH-Agenten auf „in Raxoon gespeichert“: Speichern ist dann gleich erlaubt.
        await page.getByLabel('Anmeldeart').nth(1).click()
        await page.getByRole('option', {name: 'SSH-Schlüssel (in Raxoon gespeichert)'}).click()
        assert.ok(await page.getByLabel('SSH-Schlüssel darf auf diesem PC gespeichert werden').nth(1).isChecked())
        // Ein Schlüssel am ersten Profil lässt ungespeicherte Änderungen am zweiten stehen.
        await button(page, 'Entfernen').click()
        await button(page, 'Ja, entfernen').click()
        await page.getByText('Änderungen an den Anmeldeprofilen sind noch nicht gespeichert').waitFor()
        assert.equal(await page.getByLabel('SSH-Schlüssel darf auf diesem PC gespeichert werden').count(), 2)
    },
    async verbinden(browser) {
        for (const [code, title] of [['key-rejected', 'SSH-Schlüssel abgelehnt'], ['key-missing', 'SSH-Schlüssel nicht verfügbar']]) {
            const page = await open(browser)
            await page.evaluate(c => { window.sshCode = c }, code)
            await page.getByText('web-01', {exact: true}).first().dblclick()
            await page.getByText(title).waitFor()
            await page.getByText('Meldung zum Schlüssel').waitFor()
            await button(page, 'Nochmal versuchen').waitFor()
            await shot(page, code)
            await button(page, 'Mit Passwort anmelden').click()
            await page.locator('input[type=password]').waitFor()
        }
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
                e.message = `${name}: ${e.message}`
                throw e
            }
        }))
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

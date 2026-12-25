// Nach npm run build mit Playwright und Chromium ausführen.
// Sync-Seite: Anmeldeprofil pro Ordner in beiden Betriebsarten; mit Zentrale keine Termix-Zugangsdaten
// und überall „Zentrale“ als Ziel. Optional: SHOTS=<Ordner> legt Bildschirmfotos ab.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function open(browser, hostSource) {
    const page = await browser.newPage({viewport: {width: 1360, height: 1000}})
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => { throw e })
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(hostSource => {
        let profile = {
            id: 'p1', name: 'PVE-03', sourceType: 'proxmox', source: {host: 'pve', port: 8006, user: 'root@pam'},
            folderMapping: {Proxmox: 'Proxmox', Web: 'Server / Web'}, defaultFolder: '', credLinux: '', credWindows: '',
            credByFolder: {}, tags: [], shareRoles: [], orphanPolicy: 'keep', folderOnCreate: true,
            loginProfile: 'Tier 3', profileByFolder: {}, lastRun: '',
        }
        window.saved = []
        window.asked = []
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
        const host = {id: 0, name: 'web', ip: '192.0.2.2', folder: 'Proxmox', connectionType: 'ssh', tags: ['anmeldung:Supertux']}
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource, shareRoles: [], centralPin: 'test', centralUrl: 'https://test', termixUrl: 'https://t', apiKey: 'x'}),
            CentralAdmin: async (_, key) => JSON.stringify(key === 'me' ? {admin: false, groups: [], account: 'Test'} : []),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'sync',
            Version: async () => 'Test',
            CLICommand: async () => 'Raxoon.exe sync "PVE-03"',
            LoadHosts: async () => ({server: 'https://test', mode: hostSource, hosts: [], folders: ['Proxmox'], managedFolders: []}),
            ListProfiles: async () => [profile],
            SaveProfile: async p => { window.saved.push(p); return profile = p },
            GetLoginProfiles: async () => [{name: 'Supertux'}, {name: 'Tier 3'}],
            ListCredentials: async () => { window.asked.push('credentials'); return [{id: 1, name: 'Admin'}] },
            ListRoles: async () => { window.asked.push('roles'); return [] },
            ServerSyncStatus: async () => ({state: 'none'}),
            SourceTypes: async () => [{id: 'proxmox', label: 'Proxmox VE'}],
            PreviewSync: async () => ({profileId: 'p1', target: 't', folders: ['Proxmox'], counts: {create: 1},
                items: [{action: 'create', key: 'k', desired: host, credential: '', changes: []}]}),
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, hostSource)
    await page.goto('http://raxoon.test/')
    await page.getByRole('tab', {name: 'Regeln'}).click()
    return page
}

chromium.launch().then(async browser => {
    try {
        for (const central of [true, false]) {
            const page = await open(browser, central ? 'central' : 'termix')
            const shot = n => process.env.SHOTS && page.screenshot({path: path.join(process.env.SHOTS, `sync-${central ? 'zentrale' : 'termix'}-${n}.png`)})
            const box = page.getByRole('combobox', {name: 'Anmeldeprofil für Proxmox'})
            assert.equal(await box.getAttribute('placeholder'), 'Standard (Tier 3)')
            // Keine Auswahlbox ragt in die nächste Spalte.
            const cells = await page.locator('table').first().locator('.fui-Combobox').evaluateAll(els => els.map(e => {
                const b = e.getBoundingClientRect(), c = e.closest('td').getBoundingClientRect()
                return b.left >= c.left && b.right <= c.right + 1
            }))
            assert.deepEqual(cells, cells.map(() => true), 'Auswahlboxen überlappen')
            await box.click()
            await page.getByRole('option', {name: 'Supertux'}).click()
            await shot('regeln')
            await page.getByRole('button', {name: 'Speichern'}).click()
            await page.waitForFunction(() => window.saved.length === 1)
            assert.deepEqual(await page.evaluate(() => window.saved[0].profileByFolder), {Proxmox: 'Supertux'})
            assert.equal(await page.getByText('Credential').count() > 0, !central)
            assert.equal(await page.getByText('Neue Hosts teilen mit').count(), central ? 0 : 1)
            await page.getByText(central ? 'Ordner in der Zentrale' : 'Ordner in Termix', {exact: true}).waitFor()

            await page.getByRole('tab', {name: 'Vorschau'}).click()
            await page.getByRole('button', {name: /Quelle abfragen/}).click()
            await page.getByRole('cell', {name: 'Supertux'}).waitFor()
            await shot('vorschau')
            await page.getByRole('button', {name: /übernehmen/}).click()
            await page.getByText(central ? 'Änderungen in die Zentrale übernehmen?' : 'Änderungen nach Termix übernehmen?').waitFor()
            if (central) {
                assert.equal(await page.locator('main, #root').first().getByText(/Termix/).count(), 0, 'Termix im Zentrale-Modus')
                assert.deepEqual(await page.evaluate(() => window.asked), [])
            }
            await page.close()
        }
        console.log('ok')
    } finally {
        await browser.close()
    }
}).catch(e => { console.error(e); process.exit(1) })

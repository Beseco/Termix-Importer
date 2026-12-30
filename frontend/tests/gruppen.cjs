// Nach npm run build mit Playwright und Chromium ausführen.
// „Alle Kollegen“ ist als eingebaute Gruppe gekennzeichnet; Bearbeiten und Löschen sind
// ausgegraut, beim Benutzer ist die Mitgliedschaft fest angehakt.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

chromium.launch().then(async browser => {
    try {
        const page = await browser.newPage({viewport: {width: 1360, height: 900}})
        page.setDefaultTimeout(6000)
        page.on('pageerror', e => { throw e })
        await page.route('http://raxoon.test/**', route => {
            const name = new URL(route.request().url()).pathname
            return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
        })
        await page.addInitScript(() => {
            const data = {
                me: {admin: true, groups: ['Alle Kollegen'], account: 'Test'},
                users: [{id: 1, account: 'Neu', display: '', source: 'lokal', hasPassword: true}],
                groups: [{id: 1, name: 'Alle Kollegen', admin: false, adGroup: '', members: [1], builtin: true},
                    {id: 2, name: 'Server-Team', admin: false, adGroup: '', members: [], builtin: false}],
                'admin/targets': {folders: [], hosts: []},
                'admin/settings': {auth: 'passwort', tiers: []},
            }
            window.calls = []
            window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
            window.go = {main: {App: new Proxy({
                GetSettings: async () => ({hostSource: 'central', shareRoles: [], centralPin: 'test', centralUrl: 'https://test'}),
                CentralAdmin: async (method, key) => {
                    if (method !== 'GET') window.calls.push(method + ' ' + key)
                    return JSON.stringify(method === 'GET' ? data[key] ?? [] : {id: 1})
                },
                LockState: async () => ({locked: false}),
                StartPage: async () => 'hosts',
                Version: async () => 'Test',
                LoadHosts: async () => ({server: 'https://test', mode: 'central', hosts: [], folders: []}),
            }, {get: (obj, key) => obj[key] || (async () => [])})}}
        })
        await page.goto('http://raxoon.test/')
        await page.getByRole('tab', {name: 'Zentrale verwalten'}).click()
        await page.getByRole('tab', {name: /Gruppen/}).click()
        const row = page.getByRole('row').filter({hasText: 'Alle Kollegen'})
        await row.getByText('automatisch – alle Benutzer').waitFor()
        for (const b of await row.getByRole('button').all()) assert.ok(await b.isDisabled(), 'eingebaute Gruppe änderbar')
        const other = page.getByRole('row').filter({hasText: 'Server-Team'})
        for (const b of await other.getByRole('button').all()) assert.ok(await b.isEnabled(), 'normale Gruppe gesperrt')

        await page.getByRole('tab', {name: /Benutzer/}).click()
        await page.getByRole('row').filter({hasText: 'Neu'}).getByRole('button', {name: 'Bearbeiten'}).click()
        const dialog = page.getByRole('dialog')
        const box = dialog.getByRole('checkbox', {name: /Alle Kollegen/})
        assert.ok(await box.isChecked() && await box.isDisabled(), 'Haken muss fest sein')
        await dialog.getByRole('button', {name: 'Speichern'}).click()
        await dialog.waitFor({state: 'detached'})
        assert.deepEqual(await page.evaluate(() => window.calls), ['PUT users/1'])
        console.log('in Ordnung')
    } finally { await browser.close() }
}).catch(e => { console.error(e); process.exit(1) })

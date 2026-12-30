// Windows-Dateidialog durch die Wails-Testantwort ersetzen.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

;(async () => {
    const browser = await chromium.launch()
    try {
        const page = await browser.newPage({viewport: {width: 1000, height: 640}})
        page.setDefaultTimeout(6000)
        await page.route('http://raxoon.localhost/**', route => {
            const name = new URL(route.request().url()).pathname
            return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
        })
        await page.addInitScript(() => {
            window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
            window.calls = 0
            window.go = {main: {App: new Proxy({
                GetSettings: async () => ({hostSource: 'local', shareRoles: []}),
                LockState: async () => ({locked: false}),
                StartPage: async () => 'hosts',
                Version: async () => 'Test',
                LoadHosts: async () => ({mode: 'local', folders: [], managedFolders: [], access: {}, hosts: []}),
                SaveErrorReport: async () => ++window.calls > 1,
            }, {get: (obj, key) => obj[key] || (async () => [])})}}
        })
        await page.goto('http://raxoon.localhost/')
        await page.locator('[title="Einstellungen"]').first().click()
        await page.getByRole('tab', {name: 'Programm'}).click()
        await page.getByText(/Servernamen, Adressen und Benutzernamen/).waitFor()
        const button = page.getByRole('button', {name: 'Fehlerbericht speichern'})
        assert.equal(await page.evaluate(() => window.calls), 0)
        await button.click()
        const success = page.getByText('Fehlerbericht gespeichert')
        assert.equal(await success.count(), 0)
        await button.click()
        await success.first().waitFor()
        assert.equal(await page.evaluate(() => window.calls), 2)
    } finally {
        await browser.close()
    }
})()

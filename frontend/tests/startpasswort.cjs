// Nach npm run build mit Node und Playwright (Chromium) ausführen.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function test(browser) {
    const page = await browser.newPage()
    page.setDefaultTimeout(8000)
    page.on('pageerror', e => console.error(e.message))
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(() => {
        let mode = sessionStorage.getItem('mode') || 'central-login'
        window.runtime = {EventsOnMultiple: () => () => {}}
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central'}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({
                mode, account: 'Test', server: 'https://zentrale', loginMethod: 'passwort',
                hosts: mode === 'central' ? [{id: 1, name: 'Testserver', ip: '192.0.2.1', tags: [], folder: ''}] : [],
            }),
            CentralLogin: async () => { mode = 'central-password' },
            CentralLogout: async () => { mode = 'central-login' },
            CentralChangePassword: async (old, next) => {
                if (old !== 'Startpasswort1' || next !== 'EigenesPasswort2') throw Error('Eingaben falsch')
                mode = 'central'
            },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    })
    await page.goto('http://raxoon.test/')
    const field = label => page.getByLabel(label, {exact: true})
    const click = name => page.getByRole('button', {name, exact: true}).click()
    await field('Passwort').fill('Startpasswort1')
    await click('Anmelden')
    await page.getByText('Eigenes Passwort festlegen').waitFor()
    await page.getByText('Passwort ändern erforderlich').waitFor()
    assert.equal(await field('Startpasswort').count(), 0)
    const next = field('Neues Passwort')
    await next.fill('kurz')
    await page.getByText('Bitte mindestens 10 Zeichen eingeben.').waitFor()
    await next.fill('Startpasswort1')
    await page.getByText(/Bitte ein anderes Passwort/).waitFor()
    await next.fill('EigenesPasswort2')
    const repeat = field('Neues Passwort wiederholen')
    await repeat.fill('falsch')
    await page.getByText(/stimmen nicht überein/).waitFor()
    await repeat.fill('EigenesPasswort2')
    await click('Passwort speichern')
    await page.getByText('Testserver', {exact: true}).first().waitFor()
    await page.evaluate(() => sessionStorage.setItem('mode', 'central-password'))
    await page.reload()
    await field('Startpasswort').waitFor()
    await field('Startpasswort').fill('FalschesPasswort')
    await next.fill('EigenesPasswort2')
    await repeat.fill('EigenesPasswort2')
    await click('Passwort speichern')
    await page.getByText(/Eingaben falsch/).waitFor()
    await click('Abmelden')
    await field('Passwort').waitFor()
}

chromium.launch().then(async browser => {
    try { await test(browser) } finally { await browser.close() }
})

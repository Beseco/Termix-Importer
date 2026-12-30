// Nach npm run build mit Node und Playwright (Chromium) ausführen.
// „Angemeldet bleiben“: Häkchen nur, wenn Raxoon es anbietet; Vorgabe und Abmelden in der Verwaltung.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function open(browser, days, policy) {
    const page = await browser.newPage({viewport: {width: 1360, height: 900}})
    page.setDefaultTimeout(8000)
    page.on('pageerror', e => console.error(e.message))
    await page.route('http://raxoon.test/**', route => {
        const name = new URL(route.request().url()).pathname
        return route.fulfill({path: path.join(__dirname, '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(([days, policy]) => {
        let mode = policy ? 'central' : 'central-login'
        window.calls = []
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: () => () => {}}
        const answers = {
            me: {account: 'chef', admin: true, groups: [], login: 'passwort', policy},
            users: [{id: 7, account: 'mustermann', display: '', source: 'lokal', hasPassword: true}],
            'admin/settings': {auth: 'passwort', tiers: [], defaultTier: 3},
            'admin/targets': {folders: [], hosts: []},
        }
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'central', centralUrl: 'https://zentrale', centralPin: 'test', shareRoles: []}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts',
            Version: async () => 'Test',
            LoadHosts: async () => ({mode, account: 'Test', server: 'https://zentrale', loginMethod: 'passwort', rememberDays: days,
                hosts: mode === 'central' ? [{id: 1, name: 'Testserver', ip: '192.0.2.1', tags: [], folder: ''}] : []}),
            CentralLogin: async (...a) => { window.calls.push(a); mode = 'central' },
            CentralAdmin: async (m, p, b) => {
                if (m !== 'GET') { window.calls.push([m, p, b]); return '' }
                return JSON.stringify(answers[p] ?? [])
            },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    }, [days, policy])
    await page.goto('http://raxoon.test/')
    if (policy) await page.getByRole('tab', {name: 'Zentrale verwalten'}).click()
    return page
}

const calls = page => page.evaluate(() => window.calls)

async function login(browser) {
    for (const [days, tick] of [[7, true], [7, false], [0, false]]) {
        const page = await open(browser, days)
        await page.getByLabel('Passwort', {exact: true}).fill('geheim')
        const box = page.getByLabel(/Angemeldet bleiben/)
        assert.equal(await box.count(), days ? 1 : 0)
        if (days) assert.equal(await box.isChecked(), false)
        if (tick) await box.check()
        if (tick && process.env.BILD) await page.screenshot({path: process.env.BILD + '-anmeldung.png'})
        await page.getByRole('button', {name: 'Anmelden', exact: true}).click()
        await page.getByText('Testserver', {exact: true}).first().waitFor()
        assert.deepEqual(await calls(page), [['Test', 'geheim', tick]])
        await page.close()
    }
}

async function admin(browser) {
    const page = await open(browser, 7, {appLockRequired: true, appLockMaxIdleMinutes: 5, rememberDays: 7})
    await page.getByTitle('Anmeldungen beenden').click()
    await page.getByRole('button', {name: 'Anmeldungen beenden', exact: true}).last().click()
    await page.waitForFunction(() => window.calls.length === 1)
    assert.deepEqual((await calls(page))[0].slice(0, 2), ['DELETE', 'users/7/sessions'])
    await page.getByRole('tab', {name: 'Vorgaben'}).click()
    const days = page.getByLabel(/Angemeldet bleiben/)
    assert.equal(await days.inputValue(), '7')
    const save = page.getByRole('button', {name: 'Speichern', exact: true})
    await days.fill('91')
    assert.equal(await save.isDisabled(), true)
    await days.fill('3')
    if (process.env.BILD) await page.screenshot({path: process.env.BILD + '-vorgaben.png'})
    await save.click()
    await page.waitForFunction(() => window.calls.length === 2)
    assert.deepEqual(JSON.parse((await calls(page))[1][2]), {appLockRequired: true, appLockMaxIdleMinutes: 5, rememberDays: 3})
    // Eine ältere Zentrale kennt die Vorgabe nicht: kein Feld, nichts mitschicken.
    const old = await open(browser, 0, {appLockRequired: false, appLockMaxIdleMinutes: 0})
    await old.getByRole('tab', {name: 'Vorgaben'}).click()
    await old.getByRole('button', {name: 'Speichern', exact: true}).click()
    await old.waitForFunction(() => window.calls.length === 1)
    assert.equal(await old.getByLabel(/Angemeldet bleiben/).count(), 0)
    assert.equal('rememberDays' in JSON.parse((await calls(old))[0][2]), false)
}

chromium.launch().then(async browser => {
    try { await Promise.all([login(browser), admin(browser)]) } finally { await browser.close() }
    console.log('angemeldetbleiben: ok')
})

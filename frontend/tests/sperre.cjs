// Nach npm run build mit Playwright und Chromium ausführen: App-Sperre über offener Sitzung und Dialogen.
const {chromium} = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')

async function open(browser) {
    const page = await browser.newPage()
    page.setDefaultTimeout(6000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    page.on('console', m => { if (m.type() === 'error') errors.push(m.text()) })
    let release
    const editorReady = new Promise(resolve => { release = resolve })
    const state = {hold: false, requested: false, errors}
    await page.route('http://raxoon.test/**', async route => {
        const name = new URL(route.request().url()).pathname
        if (/HostEditor-.*\.js$/.test(name)) {
            state.requested = true
            if (state.hold) await editorReady
        }
        await route.fulfill({path: path.join(__dirname, process.env.DIST || '../dist', name === '/' ? 'index.html' : name)})
    })
    await page.addInitScript(() => {
        const events = {}
        window.runtime = {OnFileDrop() {}, OnFileDropOff() {}, EventsOnMultiple: (key, fn) => { events[key] = fn; return () => delete events[key] }}
        window.emit = (key, ...args) => events[key](...args)
        window.opens = 0
        window.unlocks = []
        window.typed = ''
        window.go = {main: {App: new Proxy({
            GetSettings: async () => ({hostSource: 'local', shareRoles: [], appLock: true}),
            LockState: async () => ({locked: false}),
            StartPage: async () => 'hosts/open:1',
            Version: async () => 'Test',
            LoadHosts: async () => ({server: '', mode: 'local', hosts: [{
                id: 1, name: 'Testserver', ip: '192.0.2.1', port: 22, tags: [], folder: '', connectionType: 'ssh', webEndpoints: [],
            }]}),
            SSHOpen: async () => { window.opens++; return {ok: true} },
            SSHWrite: async (_, data) => { window.typed += data },
            Unlock: async () => { window.unlocks.push('hello') },
            UnlockWithPassword: async () => { window.unlocks.push('kennwort') },
        }, {get: (obj, key) => obj[key] || (async () => [])})}}
    })
    await page.goto('http://raxoon.test/')
    await inTerminal(page)
    return {page, state, release}
}

const inTerminal = page => page.waitForFunction(() => document.activeElement.matches('.xterm-helper-textarea'))
const typed = page => page.evaluate(() => window.typed)
const lockScreen = page => page.getByRole('dialog', {name: 'Raxoon gesperrt'})
const editor = page => page.getByRole('dialog').filter({has: page.getByRole('textbox', {name: 'Name'})})

async function lock(page) {
    await page.evaluate(() => window.emit('lock:changed', {locked: true, reason: 'idle', method: 'hello', waitSecs: 0}))
    await lockScreen(page).waitFor()
}

async function unlock(page) {
    await page.evaluate(() => window.emit('lock:changed', {locked: false}))
    await lockScreen(page).waitFor({state: 'hidden'})
}

// Nichts außer dem Sperrbildschirm ist zu sehen, anzuklicken oder per Tastatur erreichbar.
async function sealed(page) {
    const before = await typed(page)
    const open = await page.evaluate(() => [...document.body.children].filter(el => el.id !== 'lock-layer' && el.tagName !== 'SCRIPT'
        && !(el.inert && getComputedStyle(el).opacity === '0' && getComputedStyle(el).visibility === 'hidden')).length)
    assert.equal(open, 0, 'Teile der Oberfläche sind trotz Sperre erreichbar')
    const inLock = () => page.evaluate(() => {
        const layer = document.querySelector('#lock-layer')
        const el = document.activeElement
        return el === document.body || layer.contains(el)
    })
    const points = await page.evaluate(() => {
        const out = []
        for (let x = 5; x < innerWidth; x += 40) for (let y = 5; y < innerHeight; y += 40)
            if (!document.elementFromPoint(x, y)?.closest('#lock-layer')) out.push([x, y])
        return out
    })
    assert.deepEqual(points, [], 'Etwas liegt über dem Sperrbildschirm')
    assert.ok(await inLock(), 'Fokus liegt hinter dem Sperrbildschirm')
    await page.keyboard.type('rm -rf x')
    await page.keyboard.press('Escape')
    await page.keyboard.press('Control+k')
    for (let i = 0; i < 6; i++) {
        await page.keyboard.press('Tab')
        assert.ok(await inLock(), 'Tab führt hinter den Sperrbildschirm')
        await page.keyboard.type('y')
    }
    assert.equal(await typed(page), before, 'Eingaben kamen trotz Sperre in der Sitzung an')
}

const tests = {
    async 'Terminal mit Fokus'(page) {
        await page.keyboard.type('ab')
        assert.equal(await typed(page), 'ab')
        await lock(page)
        await sealed(page)
        await unlock(page)
        await inTerminal(page)
        await page.keyboard.type('cd')
        assert.equal(await typed(page), 'abcd')
    },
    async 'Enter entsperrt genau einmal'(page) {
        await lock(page)
        await page.keyboard.press('Enter')
        await page.waitForFunction(() => window.unlocks.length)
        const password = page.getByRole('button', {name: 'Windows-Kennwort'})
        await page.waitForFunction(() => !document.querySelector('#lock-layer button:disabled'))
        await password.focus()
        await page.keyboard.press('Enter')
        await page.waitForFunction(() => window.unlocks.length > 1)
        assert.deepEqual(await page.evaluate(() => window.unlocks), ['hello', 'kennwort'])
    },
    async 'Offener Dialog'(page) {
        await edit(page)
        const name = editor(page).getByRole('textbox', {name: 'Name'})
        await name.fill('Neuer Name')
        await lock(page)
        await sealed(page)
        assert.equal(await page.locator('[role=dialog] input').first().isVisible(), false)
        await unlock(page)
        await name.waitFor()
        assert.equal(await name.inputValue(), 'Neuer Name')
        await page.waitForFunction(() => document.activeElement.value === 'Neuer Name')
        await page.keyboard.type('!')
        assert.match(await name.inputValue(), /!/)
        assert.equal(await typed(page), '')
    },
    async 'Dialog lädt erst nach dem Sperren fertig'(page, state, release) {
        state.hold = true
        await edit(page)
        while (!state.requested) await page.waitForTimeout(20)
        await lock(page)
        release()
        await page.waitForFunction(() => document.querySelector('[role=dialog] input'))
        await sealed(page)
        await unlock(page)
        await editor(page).waitFor()
        await page.waitForFunction(() => document.activeElement.closest('[role=dialog]'))
        await page.keyboard.type('x')
        assert.equal(await typed(page), '')
    },
}

async function edit(page) {
    await page.getByTitle(/^Testserver — /).first().click({button: 'right'})
    await page.getByRole('menuitem', {name: /Bearbeiten/}).click()
}

chromium.launch().then(async browser => {
    let failed = 0
    for (const [name, run] of Object.entries(tests)) {
        const {page, state, release} = await open(browser)
        try {
            await run(page, state, release)
            assert.equal(await page.evaluate(() => window.opens), 1, 'Sitzung wurde neu aufgebaut')
            assert.deepEqual(state.errors, [])
            console.log(name, 'in Ordnung')
        } catch (e) {
            failed++
            console.error(name, 'FEHLER', e.message, state.errors)
        } finally { await page.close() }
    }
    await browser.close()
    process.exit(failed ? 1 : 0)
}).catch(e => { console.error(e); process.exit(1) })

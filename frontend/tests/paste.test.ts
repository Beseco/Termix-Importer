// Läuft mit: node --test frontend/tests/paste.test.ts
import test from 'node:test'
import assert from 'node:assert/strict'
import {pasteText, sanitizePaste} from '../src/lib/paste.ts'

const block = '{\nlsb_release -d; uname -r\nsudo -u www-data php occ setupchecks | grep -E \'✗|⚠\'\n} > /tmp/nc-2404.txt 2>&1\r\nclear\r\ncat /tmp/nc-2404.txt'

test('Text geht unverändert (inkl. Unicode) an term.paste', () => {
    const got: string[] = []
    assert.equal(pasteText({paste: s => got.push(s)}, block), true)
    assert.deepEqual(got, [block])
    assert.ok(got[0].includes('✗|⚠'))
})

test('leere Zwischenablage ruft paste nicht auf', () => {
    const got: string[] = []
    assert.equal(pasteText({paste: s => got.push(s)}, ''), false)
    assert.equal(pasteText({paste: s => got.push(s)}, null), false)
    assert.equal(got.length, 0)
})

test('Ende-Signal von Bracketed Paste wird entfernt', () => {
    assert.equal(sanitizePaste('a\x1b[201~rm -rf x\x1b[200~b'), 'arm -rf xb')
})

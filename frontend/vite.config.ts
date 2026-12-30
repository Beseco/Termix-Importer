import {defineConfig} from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react(), {
    name: 'startgroesse',
    generateBundle(_, bundle) {
      // Auch statisch importierte gemeinsame Skripte zählen zum Start.
      const seen = new Set<string>()
      let bytes = 0
      function count(name: string) {
        const chunk = bundle[name]
        if (!chunk || chunk.type !== 'chunk' || seen.has(name)) return
        seen.add(name)
        bytes += new TextEncoder().encode(chunk.code).length
        chunk.imports.forEach(count)
      }
      for (const chunk of Object.values(bundle)) {
        if (chunk.type === 'chunk' && chunk.isEntry) count(chunk.fileName)
      }
      if (!bytes || bytes > 960_000) this.error(`Startskripte: ${bytes} Byte (maximal 960000 erwartet)`)
    },
  }],
})

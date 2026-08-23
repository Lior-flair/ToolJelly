import fs from 'node:fs'
import path from 'node:path'
const root = path.dirname(new URL(import.meta.url).pathname.replace(/^\/(.:)/, '$1'))
fs.mkdirSync(path.join(root, 'dist'), { recursive: true })
fs.copyFileSync(path.join(root, 'src', 'scanner.mjs'), path.join(root, 'dist', 'scanner.mjs'))
fs.mkdirSync(path.join(root, '..', 'internal', 'api', 'scanner'), { recursive: true })
fs.copyFileSync(path.join(root, 'src', 'scanner.mjs'), path.join(root, '..', 'internal', 'api', 'scanner', 'scanner.mjs'))

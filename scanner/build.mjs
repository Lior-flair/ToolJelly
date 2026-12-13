import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
const root = path.dirname(fileURLToPath(import.meta.url))
fs.mkdirSync(path.join(root, 'dist'), { recursive: true })
fs.copyFileSync(path.join(root, 'src', 'scanner.mjs'), path.join(root, 'dist', 'scanner.mjs'))
fs.mkdirSync(path.join(root, '..', 'internal', 'api', 'scanner'), { recursive: true })
fs.copyFileSync(path.join(root, 'src', 'scanner.mjs'), path.join(root, '..', 'internal', 'api', 'scanner', 'scanner.mjs'))

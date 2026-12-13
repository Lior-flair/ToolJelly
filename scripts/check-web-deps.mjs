import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

// Exit 1 means the installed tree needs npm ci. Invalid project files are fatal.
function checkDependencies() {
  const read = path => JSON.parse(readFileSync(path, 'utf8'))
  const lock = read('package-lock.json').packages
  const manifest = read('package.json')
  for (const group of ['dependencies', 'devDependencies']) {
    for (const [name, spec] of Object.entries(manifest[group] ?? {})) {
      if (lock[''][group]?.[name] !== spec) throw new Error('Update package-lock.json for ' + name)
    }
  }
  for (const [folder, pkg] of Object.entries(lock)) {
    const nativeTool = folder.endsWith('/@esbuild/win32-x64') || folder.endsWith('/@rollup/rollup-win32-x64-msvc')
    if (!folder || (pkg.optional && !nativeTool)) continue
    const file = join(folder, 'package.json')
    try {
      if (read(file).version !== pkg.version) return false
    } catch {
      return false
    }
  }
  return ['vue-tsc', 'vite'].every(tool => existsSync(join('node_modules', '.bin', tool + '.cmd')))
}

try {
  if (!checkDependencies()) process.exitCode = 1
} catch (error) {
  console.error(error.message)
  process.exitCode = 2
}

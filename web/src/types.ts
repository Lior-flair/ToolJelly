export interface Server {
  id: number
  ip: string
  port: number
  username: string
  createdAt: string
}

export interface NginxBlock {
  file: string
  index: number
  listenPort: number
  rootPath: string
  hasProxy: boolean
  raw: string
}

export interface NginxConfigFile {
  path: string
  content: string
}

export interface Server {
  id: number
  name: string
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
  htmlProject: boolean
  projectTitle?: string
  titlePath?: string
}

export interface NginxConfigFile {
  path: string
  content: string
}

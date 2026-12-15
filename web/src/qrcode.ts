import { t } from './i18n'
// Port of the project's jquery-qrcode 0.18.0 drawing rules (Lars Jung).
import qrcode from 'qrcode-generator'

export const defaults = {
  text: 'https://larsjung.de/jquery-qrcode/', size: 400, radius: 50, quiet: 1,
  version: 6, level: 'H' as 'L' | 'M' | 'Q' | 'H', render: 'canvas',
  fill: '#14213b', background: '#f7faff', mode: 2, scale: 11, x: 50, y: 50,
  label: 'jQuery.qrcode', font: 'Ubuntu Mono', color: '#075ec9',
}
type Options = typeof defaults

qrcode.stringToBytes = text => Array.from(new TextEncoder().encode(text))

export function encode(text: string, level: Options['level'], min: number) {
  if (!text.trim()) throw new Error(t('请输入文字或链接'))
  if (text.length > 2953) throw new Error(t('内容过长，请缩短后重试'))
  for (let version = min; version <= 40; version++) {
    const matrix = qrcode(version as TypeNumber, level)
    matrix.addData(text)
    try {
      matrix.make()
      return matrix
    } catch (e) {
      if (!String(e).includes('overflow')) throw e
    }
  }
  throw new Error(t('内容过长，请缩短内容或降低纠错等级'))
}

function overlay(ctx: CanvasRenderingContext2D, s: Options, image?: HTMLImageElement) {
  if (!s.mode || !s.scale || s.render === 'div') return
  const isImage = s.mode >= 3
  if (isImage && !image) throw new Error(t('请选择图片'))
  const height = s.scale / 100
  ctx.font = 'bold ' + height * s.size + 'px ' + (s.font || 'sans-serif')
  const width = isImage && image
    ? height * image.naturalWidth / image.naturalHeight
    : ctx.measureText(s.label).width / s.size
  const x = (1 - width) * s.x / 100
  const y = (1 - height) * s.y / 100
  if (isImage && image) ctx.drawImage(image, x*s.size, y*s.size, width*s.size, height*s.size)
  else {
    ctx.fillStyle = s.color
    ctx.fillText(s.label, x*s.size, (y + height*.75)*s.size)
  }
  const strip = s.mode === 1 || s.mode === 3
  return { left: strip ? 0 : x-.01, right: strip ? 1 : x+width+.01, top: y-.01, bottom: y+height+.01 }
}

// Round exposed corners only. Fill the inner arc wherever three neighbors meet.
function tile(ctx: CanvasRenderingContext2D, dark: (x:number,y:number)=>boolean,
              x:number, y:number, unit:number, radius:number) {
  const filled = dark(x,y)
  const left=x*unit, top=y*unit
  if (!radius) {
    if (filled) ctx.rect(left,top,unit,unit)
    return
  }
  const right=left+unit, bottom=top+unit
  const n=dark(x,y-1), e=dark(x+1,y), s=dark(x,y+1), w=dark(x-1,y)
  if (filled) {
    ctx.roundRect(left,top,unit,unit,[
      n||w ? 0 : radius, n||e ? 0 : radius,
      s||e ? 0 : radius, s||w ? 0 : radius,
    ])
    return
  }
  function inner(a:number,b:number,dx:number,dy:number) {
    ctx.moveTo(a+dx,b)
    ctx.lineTo(a,b)
    ctx.lineTo(a,b+dy)
    ctx.arcTo(a,b,a+dx,b,radius)
  }
  if (n && w && dark(x-1,y-1)) inner(left,top,radius,radius)
  if (n && e && dark(x+1,y-1)) inner(right,top,-radius,radius)
  if (s && w && dark(x-1,y+1)) inner(left,bottom,radius,-radius)
  if (s && e && dark(x+1,y+1)) inner(right,bottom,-radius,-radius)
}

export function draw(canvas: HTMLCanvasElement, matrix: QRCode, s: Options, image?: HTMLImageElement) {
  const count = matrix.getModuleCount() + 2*s.quiet
  const div = s.render === 'div'
  const unit = div ? Math.floor(s.size / count) : s.size / count
  if (!unit) throw new Error(t('请增大二维码尺寸'))
  canvas.width = canvas.height = s.size
  const ctx = canvas.getContext('2d')!
  ctx.fillStyle = s.background
  ctx.fillRect(0,0,s.size,s.size)
  const blank = overlay(ctx,s,image)
  const dark = (x:number,y:number) => {
    if (x<s.quiet || y<s.quiet || x>=count-s.quiet || y>=count-s.quiet) return false
    if (blank && (x+1)/count >= blank.left && x/count <= blank.right &&
        (y+1)/count >= blank.top && y/count <= blank.bottom) return false
    return matrix.isDark(y-s.quiet,x-s.quiet)
  }
  const offset = Math.floor((s.size-count*unit)/2)
  const cells: {left:string,top:string}[] = []
  if (div) ctx.translate(offset,offset)
  ctx.fillStyle = s.fill
  ctx.beginPath()
  for (let y=0; y<count; y++) {
    for (let x=0; x<count; x++) {
      tile(ctx,dark,x,y,unit,div ? 0 : s.radius*unit/100)
      if (div && dark(x,y)) cells.push({left: offset+x*unit+'px', top: offset+y*unit+'px'})
    }
  }
  ctx.fill()
  return { cells, unit, png: canvas.toDataURL() }
}

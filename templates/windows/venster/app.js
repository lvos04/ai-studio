'use strict'
const element = (id) => document.getElementById(id)
const session = location.hash.slice(1)
history.replaceState(null, '', '/')
let restore = false
let expected = ''
let part = ''
let locked = false
const file = element('file'),
  resume = element('resume'),
  phrase = element('phrase')
const inspect = element('inspect'),
  action = element('action'),
  next = element('next')
const state = element('state'),
  error = element('error')

async function send(route, values) {
  const r = await fetch('/' + route, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-LDS-Proef': session },
    body: JSON.stringify(values),
    credentials: 'omit',
    cache: 'no-store',
    redirect: 'error',
  })
  if (r.status === 204) return {}
  if (r.status === 403) throw Error('Open de proef opnieuw vanaf het programma.')
  const result = await r.json()
  if (!r.ok) throw Error(result.fout || 'De controle is geweigerd.')
  return result
}
function download(name, data) {
  const b = atob(data),
    bytes = new Uint8Array(b.length)
  for (let i = 0; i < bytes.length; i++) bytes[i] = b.charCodeAt(i)
  const url = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}
async function encode(input) {
  if (!input.files.length) return undefined
  const f = input.files[0]
  if (!f.size || f.size > 525312)
    throw Error('Kies een gevuld proefbestand van maximaal 512 KiB plus kopgegevens.')
  const b = new Uint8Array(await f.arrayBuffer())
  let text = ''
  for (let i = 0; i < b.length; i += 16384) text += String.fromCharCode(...b.subarray(i, i + 16384))
  return btoa(text)
}
function update() {
  const ok = phrase.value.trim().length >= 12
  for (const x of [element('sample'), element('create'), element('return'), file, resume, phrase])
    x.disabled = locked
  inspect.disabled = locked || !file.files.length || (restore && !ok)
  action.disabled = next.disabled = locked || !ok || !expected
}
function clean() {
  expected = part = ''
  element('plan').hidden = true
  element('passbox').hidden = !restore
  next.hidden = true
  inspect.hidden = action.hidden = false
  state.textContent = ''
  error.hidden = true
  update()
}
function switchMode(isRestore) {
  restore = isRestore
  element('create').setAttribute('aria-pressed', String(!restore))
  element('return').setAttribute('aria-pressed', String(restore))
  element('heading').textContent = restore ? '1 · Selecteer de back-up' : '1 · Selecteer de proefgegevens'
  element('sample').hidden = restore
  element('extra').hidden = !restore
  element('fileName').textContent = restore ? 'Versleutelde back-up' : 'Proefset in JSON'
  file.accept = restore ? '.lds' : '.json'
  phrase.value = resume.value = file.value = ''
  clean()
}
async function use(fn) {
  if (locked) return
  error.hidden = true
  state.textContent = 'Even controleren…'
  locked = true
  update()
  try {
    await fn()
  } catch (e) {
    error.textContent = e.name === 'Error' ? e.message : 'De lokale proef is niet meer bereikbaar.'
    error.hidden = false
    state.textContent = ''
  } finally {
    locked = false
    update()
  }
}
function facts(p) {
  const stats = element('stats')
  stats.replaceChildren()
  for (const [text, value] of [
    ['Kijkhistorie', p.historie],
    ['Seerr', p.aanvragen],
    ['MediaGuard', p.koppelingen],
    ['Dubbel', p.dubbel],
  ]) {
    const cell = document.createElement('div'),
      count = document.createElement('b')
    count.textContent = String(value)
    cell.append(count, text)
    stats.append(cell)
  }
  expected = p.sha256
  element('digest').textContent = expected
  element('passbox').hidden = element('plan').hidden = false
  element('details').textContent =
    p.aantal + ' unieke vermeldingen. Er is niets naar een dienst geschreven.'
}
async function data() {
  return {
    bestand: await encode(file),
    hervatten: part || (await encode(resume)),
    wachtzin: phrase.value,
    verwacht: expected,
  }
}
element('create').onclick = () => switchMode(false)
element('return').onclick = () => switchMode(true)
file.onchange = resume.onchange = clean
phrase.oninput = () => {
  if (restore) clean()
  else update()
}
element('sample').onclick = () =>
  use(async () => {
    const r = await send('voorbeeld', {})
    download('proefset.json', r.bestand)
    state.textContent = 'Kies het voorbeeldbestand om de controle te starten.'
  })
inspect.onclick = () =>
  use(async () => {
    const r = await send(restore ? 'controle' : 'analyse', await data())
    facts(r.plan)
    action.hidden = false
    state.textContent = restore
      ? 'Herstelbaar vanaf ' + r.positie + ' van ' + r.plan.aantal + '.'
      : 'Kies een eigen wachtzin en bewaar die los van de back-up.'
    action.textContent = restore
      ? r.positie
        ? 'Herstel afronden'
        : 'Herstel starten'
      : 'Versleutelde back-up downloaden'
  })
action.onclick = next.onclick = () =>
  use(async () => {
    const r = await send(restore ? 'herstel' : 'bewaar', await data())
    if (r.hervatten) {
      part = r.hervatten
      inspect.hidden = action.hidden = true
      next.hidden = false
      download('tussenstand.deel', part)
      state.textContent =
        r.positie +
        ' van ' +
        r.plan.aantal +
        ' verwerkt. Het versleutelde hervatbestand kan met dezelfde back-up in een nieuwe sessie worden geopend.'
    } else {
      download(restore ? 'hersteld.json' : 'mediaproef.lds', r.bestand)
      phrase.value = ''
      expected = part = ''
      state.textContent = restore
        ? 'Controlegetal bevestigd. De herstelde proefset is beschikbaar.'
        : 'Back-up versleuteld en aangeboden voor download.'
      action.hidden = next.hidden = true
      inspect.hidden = false
      element('passbox').hidden = !restore
      element('plan').hidden = true
    }
  })
element('stop').onclick = () =>
  use(async () => {
    await send('stop', {})
    file.value = resume.value = phrase.value = ''
    part = expected = ''
    element('active').hidden = true
    element('stop').hidden = true
    document.querySelector('h1').textContent = 'Proef afgesloten'
    document.querySelector('h1 + p').textContent = 'Je kunt dit venster sluiten.'
  })
switchMode(false)
if (!/^[a-zA-Z0-9_-]{43}$/.test(session)) {
  element('active').hidden = element('stop').hidden = true
  document.querySelector('h1 + p').textContent = 'Start het programma opnieuw voor een eigen lokale sessie.'
}

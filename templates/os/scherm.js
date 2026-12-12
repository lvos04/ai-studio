const get = (id) => document.getElementById(id)
let busy = false
let revision = 0
async function stuur(key, code = '') {
  if (busy) return
  busy = true
  try {
    const response = await fetch('/invoer', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ key, code }),
    })
    if (!response.ok) throw Error('Toegang geweigerd of verbinding verlopen.')
    const previous = get('beeld').src
    get('beeld').src = URL.createObjectURL(await response.blob())
    await get('beeld').decode()
    if (previous) URL.revokeObjectURL(previous)
    get('beeld').dataset.revision = String(++revision)
    get('login').hidden = true
    get('screen').hidden = false
    get('status').textContent = ''
  } catch (e) {
    get('status').textContent = e.message
  } finally {
    busy = false
  }
}
get('login').onsubmit = (e) => {
  e.preventDefault()
  stuur('koppel', get('code').value)
  get('code').value = ''
}
document.querySelectorAll('[data-key]').forEach((el) => {
  el.onclick = () => stuur(el.dataset.key)
})
document.addEventListener('keydown', (e) => {
  if (get('screen').hidden || e.repeat) return
  const key = { ArrowLeft: 'left', ArrowRight: 'right', Enter: 'ret', Escape: 'esc' }[e.key]
  if (key) {
    e.preventDefault()
    stuur(key)
  }
})

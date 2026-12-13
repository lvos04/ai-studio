'use strict'
const een = (s) => document.querySelector(s)
const alle = (s) => Array.from(document.querySelectorAll(s))
const zoek = een('#zoek')
const keuze = een('#filter')
const popup = een('dialog')
let deel = 'eisen'
let fotos = []
let index = 0

function toon() {
  let n = 0
  const filter = zoek.value.trim().toLocaleLowerCase('nl')
  const rows = alle('#' + deel + ' [data-rij]')
  for (const row of rows) {
    const tekst = (row.textContent + ' ' + (row.dataset.zoek || '')).toLocaleLowerCase('nl')
    row.hidden =
      !tekst.includes(filter) || (deel === 'eisen' && keuze.value && keuze.value !== row.dataset.status)
    if (!row.hidden) n++
  }
  een('#leeg').hidden = n !== 0
  een('#aantal').textContent = n + ' van ' + rows.length
  fotos = alle('.beeld:not([hidden])')
}
function kies(id, status = '', spring = true) {
  const panel = document.getElementById(id)
  if (!panel || panel.tagName !== 'SECTION') return
  deel = id
  keuze.hidden = id !== 'eisen'
  keuze.value = status
  zoek.value = ''
  for (const knop of alle('nav button'))
    knop.setAttribute('aria-pressed', String(knop.dataset.kies === deel))
  for (const s of alle('section')) {
    s.hidden = s.id !== id
    if (s.hidden) s.querySelector('video')?.pause()
  }
  toon()
  if (spring) {
    een('nav button[aria-pressed="true"]').focus({ preventScroll: true })
    if (een('nav').getBoundingClientRect().top < 0) een('nav').scrollIntoView()
  }
}
function foto(i) {
  index = (i + fotos.length) % fotos.length
  const bron = fotos[index].querySelector('img')
  const doel = een('#groot')
  doel.src = bron.src
  doel.alt = bron.alt
  een('#foto-titel').textContent = bron.alt
  een('#nummer').textContent = index + 1 + ' / ' + fotos.length
  een('.foto').classList.remove('zoom')
  een('#zoom').textContent = 'Ware grootte'
  if (!popup.open) popup.showModal()
}
for (const knop of alle('[data-kies]'))
  knop.addEventListener('click', () => kies(knop.dataset.kies, knop.dataset.select))
for (const knop of alle('.beeld')) knop.addEventListener('click', () => foto(fotos.indexOf(knop)))
zoek.addEventListener('input', toon)
keuze.addEventListener('change', toon)
een('#wis').addEventListener('click', () => {
  kies(deel)
  zoek.focus()
})
een('#sluit').addEventListener('click', () => popup.close())
een('#terug').addEventListener('click', () => foto(index - 1))
een('#verder').addEventListener('click', () => foto(index + 1))
een('#zoom').addEventListener('click', () => {
  const groot = een('.foto').classList.toggle('zoom')
  een('#zoom').textContent = groot ? 'Passend' : 'Ware grootte'
})
popup.addEventListener('keydown', (e) => {
  if (e.key === 'ArrowRight') foto(index + 1)
  if (e.key === 'ArrowLeft') foto(index - 1)
})
popup.addEventListener('close', () => een('#groot').removeAttribute('src'))
kies('eisen', '', false)

import test from 'node:test'
import assert from 'node:assert/strict'
import { loadCategoryMode, saveCategoryMode } from './budgetView.js'

const store = new Map()
globalThis.localStorage = {
  getItem: (name) => store.get(name) ?? null,
  setItem: (name, value) => store.set(name, String(value)),
}

test('category mode defaults to chosen and is remembered per workspace', () => {
  localStorage.setItem('hubby-workspace-id', 1)
  assert.equal(loadCategoryMode(), 'chosen')
  saveCategoryMode('all')
  assert.equal(loadCategoryMode(), 'all')
  localStorage.setItem('hubby-workspace-id', 2)
  assert.equal(loadCategoryMode(), 'chosen')
})

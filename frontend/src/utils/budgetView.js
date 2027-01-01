// Preferensi tampilan kategori disimpan per ruang, di perangkat ini.
const key = () => `hubby-budget-category-mode:${localStorage.getItem('hubby-workspace-id') || 1}`

export const loadCategoryMode = () => (localStorage.getItem(key()) === 'all' ? 'all' : 'chosen')
export const saveCategoryMode = (mode) => localStorage.setItem(key(), mode)

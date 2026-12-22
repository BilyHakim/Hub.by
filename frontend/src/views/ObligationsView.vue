<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  ArrowLeft, BadgeCheck, CalendarDays, CreditCard, HandCoins, Pencil,
  CalendarClock, Plus, ReceiptText, RotateCcw, Save, Trash2, WalletCards, X,
} from '@lucide/vue'
import MoneyInput from '../components/MoneyInput.vue'
import { api } from '../services/api'
import { defaultFirstDueDate, sortByDue, summarizeDue, summarizePeriod } from '../utils/obligationDue'

const loading = ref(true)
const saving = ref(false)
const items = ref([])
const accounts = ref([])
const formError = ref('')
const paymentError = ref('')
const filter = ref('debt')
const showForm = ref(false)
const nameInput = ref(null)
let formTrigger = null
const paymentItem = ref(null)
const editingID = ref(null)
const deductBalance = ref(true)
const fundingAccountID = ref('')
const today = () => new Date().toISOString().slice(0, 10)
const blank = () => ({ type: filter.value, name: '', platform: '', originalAmount: 0, installmentCount: 3, startDate: today(), firstDueDate: defaultFirstDueDate(today()), notes: '' })
const form = reactive(blank())
const payment = reactive({ amount: 0, paidAt: today(), notes: '', sources: [] })
const currency = (value = 0) => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value)
const filtered = computed(() => sortByDue(items.value.filter((item) => item.type === filter.value)))
const debts = computed(() => items.value.filter((item) => item.type === 'debt'))
const receivables = computed(() => items.value.filter((item) => item.type === 'receivable'))
const total = (list, field) => list.reduce((sum, item) => sum + Number(item[field] || 0), 0)
const due = computed(() => summarizeDue(debts.value))
const periodBill = computed(() => summarizePeriod(debts.value))
const monthLabel = new Intl.DateTimeFormat('id-ID', { month: 'long', year: 'numeric', timeZone: 'Asia/Jakarta' }).format(new Date())
const dateLabel = (value) => new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric' }).format(new Date(`${value}T00:00:00`))
const totalDebt = computed(() => total(debts.value, 'remainingAmount'))
const totalReceivable = computed(() => total(receivables.value, 'remainingAmount'))
const completedCount = computed(() => items.value.filter((item) => item.remainingAmount === 0).length)
const paymentAccounts = computed(() => accounts.value.filter((account) => ['cash', 'bank', 'ewallet'].includes(account.kind)))
const needsFundingAccount = computed(() => !editingID.value && form.type === 'receivable' && deductBalance.value)
const existingFundingAccount = computed(() => accounts.value.find((account) => account.id === fundingAccountID.value))
const sourceTotal = computed(() => payment.sources.reduce((sum, source) => sum + Number(source.amount || 0), 0))
const paymentDifference = computed(() => Number(payment.amount) - sourceTotal.value)
const canSavePayment = computed(() => Number.isSafeInteger(Number(payment.amount)) && Number(payment.amount) > 0 &&
  Number(payment.amount) <= Number(paymentItem.value?.remainingAmount) && paymentDifference.value === 0 &&
  payment.sources.length > 0 && payment.sources.every((source) => source.accountId && Number.isSafeInteger(Number(source.amount)) && Number(source.amount) > 0) &&
  new Set(payment.sources.map((source) => Number(source.accountId))).size === payment.sources.length)

watch(showForm, async (open) => {
  if (open) formTrigger = document.activeElement
  await nextTick()
  if (open) nameInput.value?.focus()
  else formTrigger?.focus()
})

// The due date follows the start date until it is set by hand.
watch(() => form.startDate, (start, previous) => {
  if (!form.firstDueDate || form.firstDueDate === defaultFirstDueDate(previous)) form.firstDueDate = defaultFirstDueDate(start)
})

function setPaymentAmount(amount) {
  payment.amount = amount
  if (payment.sources.length === 1) payment.sources[0].amount = amount
}
function addPaymentSource() {
  const account = paymentAccounts.value.find((account) => !payment.sources.some((source) => Number(source.accountId) === account.id))
  if (account) payment.sources.push({ accountId: account.id, amount: Math.max(0, paymentDifference.value) })
}
function removePaymentSource(index) {
  payment.sources.splice(index, 1)
  if (payment.sources.length === 1) payment.sources[0].amount = payment.amount
}

async function load() {
  loading.value = true
  try {
    const [obligations, paymentAccounts] = await Promise.all([api.obligations(), api.accounts()])
    items.value = obligations || []
    accounts.value = paymentAccounts || []
  } finally { loading.value = false }
}
function openCreate() {
  editingID.value = null
  deductBalance.value = true
  fundingAccountID.value = ''
  formError.value = ''
  Object.assign(form, blank())
  showForm.value = true
}
function openEdit(item) {
  editingID.value = item.id
  fundingAccountID.value = item.fundingAccountId || ''
  formError.value = ''
  Object.assign(form, {
    type: item.type, name: item.name, platform: item.platform,
    originalAmount: item.originalAmount, installmentCount: item.installmentCount,
    startDate: item.startDate, notes: item.notes,
    firstDueDate: item.firstDueDate || defaultFirstDueDate(item.startDate),
  })
  showForm.value = true
}
async function save() {
  if (saving.value || (needsFundingAccount.value && !fundingAccountID.value)) return
  formError.value = ''
  saving.value = true
  try {
    const payload = { ...form, originalAmount: Number(form.originalAmount), installmentCount: Number(form.installmentCount) }
    if (payload.type !== 'debt') delete payload.firstDueDate
    if (needsFundingAccount.value) payload.fundingAccountId = fundingAccountID.value
    if (editingID.value) await api.updateObligation(editingID.value, payload)
    else await api.createObligation(payload)
    showForm.value = false
    await load()
  } catch (error) {
    formError.value = error.message || 'Catatan gagal disimpan.'
  } finally { saving.value = false }
}
function openPayment(item) {
  paymentItem.value = item
  payment.amount = item.dueThisMonth || Math.min(item.expectedInstallment, item.remainingAmount)
  payment.paidAt = today()
  payment.notes = ''
  payment.sources = [{ accountId: paymentAccounts.value[0]?.id || '', amount: payment.amount }]
  paymentError.value = ''
}
async function savePayment() {
  if (saving.value || !canSavePayment.value) return
  paymentError.value = ''
  saving.value = true
  try {
    await api.createObligationPayment(paymentItem.value.id, {
      ...payment,
      amount: Number(payment.amount),
      sources: payment.sources.map((source) => ({ accountId: Number(source.accountId), amount: Number(source.amount) })),
    })
    paymentItem.value = null
    await load()
  } catch (error) {
    paymentError.value = error.message || 'Pembayaran gagal disimpan.'
  } finally { saving.value = false }
}
async function undoLast(item) {
  if (!item.lastPaymentId || !window.confirm(`Batalkan pembayaran terakhir untuk ${item.name}?`)) return
  await api.deleteObligationPayment(item.lastPaymentId)
  await load()
}
async function remove(item) {
  if (!window.confirm(`Hapus ${item.type === 'debt' ? 'utang' : 'piutang'} ${item.name} beserta histori pembayarannya?`)) return
  await api.deleteObligation(item.id)
  await load()
}
function switchFilter(value) {
  filter.value = value
}
function handleWorkspaceChange() {
  showForm.value = false
  paymentItem.value = null
  load()
}
onMounted(() => {
  load()
  window.addEventListener('hubby:workspace-changed', handleWorkspaceChange)
})
onBeforeUnmount(() => window.removeEventListener('hubby:workspace-changed', handleWorkspaceChange))
</script>

<template>
  <section class="page planning-detail-page obligations-page">
    <RouterLink class="back-link" to="/finance/modules"><ArrowLeft :size="16" /> Kembali ke perencanaan</RouterLink>
    <div class="page-heading compact">
      <div><p class="eyebrow">Komitmen keuangan</p><h1>Utang & piutang</h1><p>Pantau paylater, cicilan, pinjaman, dan uang yang akan diterima dari berbagai pihak.</p></div>
      <button class="primary-button" @click="openCreate"><Plus :size="17" />Tambah catatan</button>
    </div>

    <div class="obligation-summary" :class="{ shimmer: loading }">
      <article class="panel due-this-month">
        <span class="debt"><CalendarClock :size="20" /></span>
        <div>
          <small>Harus dibayar bulan ini ({{ monthLabel }})</small>
          <strong>{{ due ? currency(due.amount) : 'Belum tersedia' }}</strong>
          <em v-if="!due">Server perlu diperbarui untuk menghitung jatuh tempo.</em>
          <em v-else-if="due.overdue" class="late">{{ due.count }} tagihan, termasuk {{ currency(due.overdue) }} lewat jatuh tempo</em>
          <em v-else-if="due.count">{{ due.count }} tagihan belum dibayar</em>
          <em v-else>Tidak ada tagihan tersisa bulan ini.</em>
        </div>
      </article>
      <article class="panel period-bill">
        <span class="debt"><CalendarDays :size="20" /></span>
        <div>
          <small>Cicilan periode ini<template v-if="periodBill?.start"> ({{ dateLabel(periodBill.start) }} sampai {{ dateLabel(periodBill.end) }})</template></small>
          <strong>{{ periodBill ? currency(periodBill.amount) : 'Belum tersedia' }}</strong>
          <em v-if="!periodBill">Server perlu diperbarui untuk menghitung periode.</em>
          <em v-else-if="periodBill.amount">Sudah dibayar {{ currency(periodBill.paid) }}, sisa {{ currency(periodBill.amount - periodBill.paid) }}</em>
          <em v-else>Tidak ada cicilan di periode ini.</em>
        </div>
      </article>
      <article class="panel"><span class="debt"><CreditCard :size="20" /></span><div><small>Sisa seluruh utang</small><strong>{{ currency(totalDebt) }}</strong><em>{{ debts.length }} kontrak</em></div></article>
      <article class="panel"><span class="receivable"><HandCoins :size="20" /></span><div><small>Piutang belum diterima</small><strong>{{ currency(totalReceivable) }}</strong><em>{{ receivables.length }} catatan</em></div></article>
      <article class="panel"><span class="done"><BadgeCheck :size="20" /></span><div><small>Sudah lunas</small><strong>{{ completedCount }}</strong><em>dari {{ items.length }} catatan</em></div></article>
    </div>

    <div class="obligation-tabs">
      <button :class="{ active: filter === 'debt' }" @click="switchFilter('debt')">Utang <span>{{ debts.length }}</span></button>
      <button :class="{ active: filter === 'receivable' }" @click="switchFilter('receivable')">Piutang <span>{{ receivables.length }}</span></button>
    </div>

    <div class="obligation-grid" :class="{ shimmer: loading }">
      <article v-for="item in filtered" :key="item.id" class="panel obligation-card" :class="{ completed: item.remainingAmount === 0 }">
        <div class="obligation-heading">
          <span :class="item.type"><CreditCard v-if="item.type === 'debt'" :size="19" /><HandCoins v-else :size="19" /></span>
          <div><h2>{{ item.name }}</h2><p>{{ item.platform || (item.type === 'debt' ? 'Tanpa platform' : 'Tanpa nama pihak') }}</p></div>
          <div class="obligation-actions">
            <button title="Edit" @click="openEdit(item)"><Pencil :size="14" /></button>
            <button class="danger" title="Hapus" @click="remove(item)"><Trash2 :size="14" /></button>
          </div>
        </div>
        <div class="obligation-amounts">
          <div><small>Sudah {{ item.type === 'debt' ? 'dibayar' : 'diterima' }}</small><strong>{{ currency(item.paidAmount) }}</strong></div>
          <div><small>Sisa</small><strong>{{ currency(item.remainingAmount) }}</strong></div>
        </div>
        <div class="progress-track"><span :style="{ width: `${Math.min(item.progress, 100)}%` }" /></div>
        <div class="obligation-progress-label"><span>{{ item.progress.toFixed(1) }}%</span><span>{{ item.paymentCount }}/{{ item.installmentCount }} pembayaran</span></div>
        <p v-if="item.type === 'debt' && item.remainingAmount > 0 && item.nextDueDate" class="obligation-due" :class="{ late: item.overdueAmount > 0 }">
          <CalendarClock :size="15" />
          <span v-if="item.overdueAmount > 0">Lewat jatuh tempo sejak {{ dateLabel(item.nextDueDate) }}. Bayar {{ currency(item.dueThisMonth) }} bulan ini.</span>
          <span v-else-if="item.dueThisMonth > 0">Bayar {{ currency(item.dueThisMonth) }} paling lambat {{ dateLabel(item.nextDueDate) }}.</span>
          <span v-else>Jatuh tempo berikutnya {{ dateLabel(item.nextDueDate) }}.</span>
        </p>
        <div class="obligation-meta">
          <span><ReceiptText :size="14" />{{ currency(item.expectedInstallment) }} / cicilan</span>
          <span><CalendarDays :size="14" />Mulai {{ item.startDate }}</span>
        </div>
        <div class="obligation-card-footer">
          <button v-if="item.remainingAmount > 0" class="primary-button" @click="openPayment(item)">
            <WalletCards :size="15" />Catat {{ item.type === 'debt' ? 'pembayaran' : 'penerimaan' }}
          </button>
          <span v-else class="obligation-paid"><BadgeCheck :size="16" />Lunas</span>
          <button v-if="item.lastPaymentId" class="undo-payment" title="Batalkan pembayaran terakhir" @click="undoLast(item)"><RotateCcw :size="14" />Urungkan terakhir</button>
        </div>
      </article>
      <div v-if="!loading && !filtered.length" class="panel empty-module obligation-empty">
        Belum ada {{ filter === 'debt' ? 'utang' : 'piutang' }} yang dicatat.
      </div>
    </div>

    <div v-if="showForm" class="modal-backdrop" @click.self="showForm = false">
      <div class="modal obligation-modal" role="dialog" aria-modal="true" aria-labelledby="obligation-form-title" @keydown.esc="showForm = false">
        <button class="modal-close" aria-label="Tutup formulir" @click="showForm = false"><X :size="22" /></button>
        <p class="eyebrow">Utang & piutang</p><h2 id="obligation-form-title">{{ editingID ? 'Edit catatan' : 'Tambah catatan' }}</h2>
        <form class="calculator-form" @submit.prevent="save">
          <div class="type-switch">
            <button type="button" :class="{ active: form.type === 'debt' }" @click="form.type = 'debt'">Utang</button>
            <button type="button" :class="{ active: form.type === 'receivable' }" @click="form.type = 'receivable'">Piutang</button>
          </div>
          <div class="compact-form-grid">
            <label>Nama<input ref="nameInput" v-model.trim="form.name" required placeholder="Contoh: PayLater laptop"></label>
            <label>Platform / pihak<input v-model.trim="form.platform" placeholder="Contoh: ShopeePayLater"></label>
          </div>
          <label>Nilai awal<MoneyInput v-model="form.originalAmount" /></label>
          <label v-if="!editingID && form.type === 'receivable'" class="checkbox funding-option">
            <input v-model="deductBalance" type="checkbox">
            Kurangi saldo rekening
          </label>
          <label v-if="needsFundingAccount">Rekening sumber
            <select v-model="fundingAccountID" required>
              <option disabled value="">Pilih rekening</option>
              <option v-for="account in paymentAccounts" :key="account.id" :value="account.id">
                {{ account.name }} · {{ currency(account.balance) }}
              </option>
            </select>
          </label>
          <p v-if="needsFundingAccount && !loading && !paymentAccounts.length" class="form-error">Tambahkan rekening kas, bank, atau e-wallet untuk mengurangi saldo.</p>
          <p v-if="editingID && existingFundingAccount" class="payment-caption">
            <template v-if="form.type === 'receivable'">Perubahan nilai awal menyesuaikan saldo {{ existingFundingAccount.name }}.</template>
            <template v-else>Mengubah catatan menjadi utang mengembalikan nilai awal piutang ke {{ existingFundingAccount.name }}.</template>
          </p>
          <div class="compact-form-grid">
            <label>Jumlah cicilan<input v-model.number="form.installmentCount" type="number" min="1" max="360" required></label>
            <label>Tanggal mulai<input v-model="form.startDate" type="date" required></label>
          </div>
          <label v-if="form.type === 'debt'">Jatuh tempo pertama
            <input v-model="form.firstDueDate" type="date" :min="form.startDate" required>
          </label>
          <p v-if="form.type === 'debt'" class="payment-caption">Cicilan berikutnya jatuh tempo pada tanggal yang sama setiap bulan.</p>
          <div class="tenor-shortcuts"><span>Tenor cepat:</span><button v-for="tenor in [1,3,6,9,12]" :key="tenor" type="button" @click="form.installmentCount = tenor">{{ tenor }}×</button></div>
          <label>Catatan<input v-model.trim="form.notes" placeholder="Opsional"></label>
          <p v-if="formError" class="form-error" role="alert">{{ formError }}</p>
          <button class="primary-button full-button" :disabled="saving || (needsFundingAccount && !fundingAccountID)"><Save :size="16" />{{ saving ? 'Menyimpan...' : 'Simpan catatan' }}</button>
        </form>
      </div>
    </div>

    <div v-if="paymentItem" class="modal-backdrop" @click.self="paymentItem = null">
      <div class="modal payment-modal">
        <button class="modal-close" @click="paymentItem = null"><X :size="22" /></button>
        <p class="eyebrow">{{ paymentItem.type === 'debt' ? 'Pembayaran cicilan' : 'Penerimaan piutang' }}</p>
        <h2>{{ paymentItem.name }}</h2>
        <p class="payment-caption">Sisa saat ini {{ currency(paymentItem.remainingAmount) }}</p>
        <form class="calculator-form" @submit.prevent="savePayment">
          <label>Nominal total<MoneyInput :model-value="payment.amount" @update:model-value="setPaymentAmount" /></label>
          <label>Tanggal<input v-model="payment.paidAt" type="date" required></label>
          <div v-for="(source, index) in payment.sources" :key="index" class="payment-source">
          <label>{{ paymentItem.type === 'debt' ? 'Sumber dana' : 'Rekening penerima' }} {{ payment.sources.length > 1 ? index + 1 : '' }}
            <select v-model="source.accountId" required>
              <option disabled value="">Pilih rekening</option>
              <option v-for="account in paymentAccounts" :key="account.id" :value="account.id" :disabled="payment.sources.some((other, otherIndex) => otherIndex !== index && Number(other.accountId) === account.id)">
                {{ account.name }} · {{ currency(account.balance) }}
              </option>
            </select>
          </label>
          <label v-if="payment.sources.length > 1">Nominal dari dompet ini<MoneyInput v-model="source.amount" /></label>
          <button v-if="payment.sources.length > 1" type="button" class="undo-payment" @click="removePaymentSource(index)"><Trash2 :size="14" />Hapus sumber</button>
          </div>
          <button v-if="payment.sources.length < paymentAccounts.length" type="button" class="undo-payment" @click="addPaymentSource"><Plus :size="15" />{{ paymentItem.type === 'debt' ? 'Tambah sumber dana' : 'Tambah rekening penerima' }}</button>
          <p v-if="payment.sources.length > 1" class="payment-caption" aria-live="polite">
            Total rincian {{ currency(sourceTotal) }}.
            <template v-if="paymentDifference > 0">Kurang {{ currency(paymentDifference) }}.</template>
            <template v-else-if="paymentDifference < 0">Lebih {{ currency(-paymentDifference) }}.</template>
            <template v-else>Nominal sudah sesuai.</template>
          </p>
          <p v-if="Number(payment.amount) > paymentItem.remainingAmount" class="form-error">Nominal melebihi sisa utang/piutang.</p>
          <p v-if="!paymentAccounts.length" class="form-error">Tambahkan rekening kas, bank, atau e-wallet terlebih dahulu.</p>
          <label>Catatan<input v-model.trim="payment.notes" placeholder="Contoh: Cicilan ke-2"></label>
          <p v-if="paymentError" class="form-error">{{ paymentError }}</p>
          <button class="primary-button full-button" :disabled="saving || !canSavePayment"><Save :size="16" />{{ saving ? 'Menyimpan...' : 'Simpan pembayaran' }}</button>
        </form>
      </div>
    </div>
  </section>
</template>

<style scoped>
.obligation-summary {
  grid-template-columns: repeat(6, 1fr);
}
.obligation-summary article {
  grid-column: span 2;
}
.obligation-summary .due-this-month,
.obligation-summary .period-bill {
  grid-column: span 3;
}
/* The two bill totals are what the page is checked for, so they outweigh the other figures. */
.obligation-summary .due-this-month {
  border-color: #d9b4ae;
}
.obligation-summary .due-this-month strong,
.obligation-summary .period-bill strong {
  font-size: 22px;
}
.obligation-summary .late,
.obligation-due.late {
  color: #8f463f;
}
.obligation-due {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  margin: 12px 0 0;
  font-size: 11px;
  line-height: 1.5;
}
.obligation-due svg {
  flex: none;
}
@media (max-width: 760px) {
  .obligation-summary article,
  .obligation-summary .due-this-month,
  .obligation-summary .period-bill {
    grid-column: 1 / -1;
  }
}
.obligation-modal {
  max-height: calc(100dvh - 40px);
  overflow-y: auto;
}
.funding-option {
  min-height: 44px;
  justify-self: start;
  cursor: pointer;
}
.funding-option input {
  width: 18px;
  height: 18px;
  margin: 0 4px 0 0;
}
.funding-option input:focus-visible {
  outline: 2px solid var(--sage);
  outline-offset: 2px;
}
.payment-source {
  display: grid;
  gap: 12px;
  padding: 12px;
  border: 1px solid var(--border, #e5e7eb);
  border-radius: 12px;
}
</style>

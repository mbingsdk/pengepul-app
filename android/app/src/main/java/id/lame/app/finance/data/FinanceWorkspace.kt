package id.lame.app.finance.data

import id.lame.app.finance.*

data class FinanceOperationStatus(val intent: FinanceIntent, val outbox: FinanceOutbox, val receipt: FinanceReceipt?, val issues: List<FinanceIssue>)
data class FinanceSupplierDetail(val supplier: FinanceSupplier, val position: FinancePositionCache?, val history: List<FinanceEffect>, val advances: List<FinanceAdvanceCache>)
data class FinanceWorkspace(val access: FinanceAccess, val scopes: Set<String>, val suppliers: List<FinanceSupplier>,
    val positions: List<FinancePositionCache>, val operations: List<FinanceOperationStatus>, val draft: FinanceDraft?, val detail: FinanceSupplierDetail?)

fun financeAmount(text: String): Long = text.takeIf { it.matches(Regex("[0-9]+")) }?.toLongOrNull()?.takeIf { it > 0 }
    ?: throw FinanceFault("INVALID_AMOUNT")

fun paymentNeedsCreditConfirmation(draft: FinanceDraft, position: FinancePositionCache?, pending: Boolean): Boolean =
    draft.kind == "PAYMENT" && (position == null || pending || financeAmount(draft.amount) > position.payable)

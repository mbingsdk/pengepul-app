package id.pengepul.app.weighing.domain

import id.pengepul.app.weighing.data.WeighingCorrection
import id.pengepul.app.weighing.data.WeighingEntry
import java.math.BigDecimal
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.UUID

const val MAX_ENTRIES = 10000
// Advisory only, never a persistence constraint; calibrate after field trials.
fun unusualWeight(grams: Long): Boolean = grams < 100 || grams > 200000
fun newId(): String = UUID.randomUUID().toString()
fun now(): String = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(Date())
fun kilogramsInput(grams: Long): String = BigDecimal.valueOf(grams, 3).stripTrailingZeros().toPlainString().replace('.', ',')

class WeighingProblem(message: String) : IllegalArgumentException(message)
fun parseKilograms(text: String): Long {
    val normalized = text.trim()
    if (!Regex("[0-9]+([,.][0-9]{1,3})?").matches(normalized)) throw WeighingProblem("Masukkan berat kg dengan paling banyak 3 angka desimal.")
    return try { BigDecimal(normalized.replace(',', '.')).movePointRight(3).longValueExact() }
    catch (_: ArithmeticException) { throw WeighingProblem("Berat terlalu besar.") }
}
fun netWeight(gross: Long, tare: Long): Long {
    if (gross < 0 || tare < 0 || tare > gross) throw WeighingProblem("Tara tidak boleh melebihi bruto. Berat tidak boleh negatif.")
    return gross - tare
}
data class EffectiveEntry(val original: WeighingEntry, val correction: WeighingCorrection?) {
    val gross get() = correction?.grossWeightGrams ?: original.grossWeightGrams
    val tare get() = correction?.tareWeightGrams ?: original.tareWeightGrams
    val net get() = correction?.netWeightGrams ?: original.netWeightGrams
    val commodityId get() = correction?.commodityId ?: original.commodityId
    val gradeId get() = correction?.gradeId ?: original.gradeId
    val presetId get() = if (correction != null) correction.presetId else original.presetId
    val canceled get() = correction?.status == "CANCELED"
}
fun effectiveEntries(entries: List<WeighingEntry>, corrections: List<WeighingCorrection>): List<EffectiveEntry> {
    val latest = corrections.groupBy { it.entryId }.mapValues { (_, rows) -> rows.maxBy { it.revision } }
    return entries.sortedBy { it.sequenceNumber }.map { EffectiveEntry(it, latest[it.id]) }
}
data class WeighingTotals(val count: Int = 0, val gross: Long = 0, val tare: Long = 0, val net: Long = 0)
fun totals(entries: List<EffectiveEntry>): WeighingTotals = try {
    entries.filterNot { it.canceled }.fold(WeighingTotals()) { sum, entry ->
        if (netWeight(entry.gross, entry.tare) != entry.net) throw WeighingProblem("Berat bersih tidak sesuai.")
        WeighingTotals(sum.count + 1, Math.addExact(sum.gross, entry.gross), Math.addExact(sum.tare, entry.tare), Math.addExact(sum.net, entry.net))
    }
} catch (_: ArithmeticException) { throw WeighingProblem("Total berat terlalu besar.") }
fun reviewGroups(entries: List<EffectiveEntry>): Map<Pair<String, String>, WeighingTotals> =
    entries.filterNot { it.canceled }.groupBy { it.commodityId to it.gradeId }.mapValues { totals(it.value) }

fun transition(state: String, command: String, count: Int): String = when {
    command == "entry.add" && state in listOf("DRAFT", "IN_PROGRESS") -> "IN_PROGRESS"
    command == "entry.correct" && state == "FINALIZED" -> "FINALIZED"
    command == "entry.correct" && state in listOf("DRAFT", "IN_PROGRESS", "REVIEW") -> "IN_PROGRESS"
    command == "session.review" && state == "IN_PROGRESS" && count > 0 -> "REVIEW"
    command == "session.resume" && state == "REVIEW" -> "IN_PROGRESS"
    command == "session.finalize" && state == "REVIEW" && count > 0 -> "FINALIZED"
    command == "session.cancel" && state in listOf("DRAFT", "IN_PROGRESS", "REVIEW") -> "CANCELED"
    else -> throw WeighingProblem("Status sesi tidak mengizinkan perubahan ini.")
}

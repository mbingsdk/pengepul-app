package id.lame.app.weighing.ui

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import id.lame.app.ui.designsystem.*
import id.lame.app.weighing.domain.*

@Composable
fun FieldReview(state: FieldState, id: String, busy: Boolean, offline: Boolean,
    onFinish: () -> Unit, onResume: () -> Unit, onCorrect: (String) -> Unit, onHome: () -> Unit, retry: () -> Unit) {
    val session = state.sessions.find { it.id == id } ?: return
    val entries = state.entries(id); val total = totals(entries)
    var confirm by remember { mutableStateOf(false) }
    var showAudit by rememberSaveable(id) { mutableStateOf(false) }
    var quick by rememberSaveable(id) { mutableStateOf(true) }
    if (quick && session.state == "REVIEW") {
        FieldPage { FieldHeading("Review timbang"); Text(state.name(session.supplierId)) }
        LameSheet(if (confirm) "Selesaikan sesi?" else "Review cepat", { quick = false; confirm = false }, actions = {
            if (confirm) {
                LameButton("Ya, selesai", { confirm = false; onFinish() }, Modifier.fillMaxWidth(), !busy)
                LameSecondaryButton("Periksa lagi", { confirm = false }, Modifier.fillMaxWidth())
            } else {
                LameButton("Selesaikan timbang", { confirm = true }, Modifier.fillMaxWidth(), !busy && total.count > 0)
                LameSecondaryButton("Buka audit lengkap", { quick = false }, Modifier.fillMaxWidth())
                TextButton(onResume, Modifier.fillMaxWidth()) { Text("Lanjutkan timbang") }
            }
        }) {
            FieldSupplierLock(state.name(session.supplierId))
            LameValue("Berat bersih · ${total.count} kemasan", formatWeight(total.net))
            LameFact("Bruto / tara", "${formatWeight(total.gross)} / ${formatWeight(total.tare)}")
            reviewGroups(entries).forEach { (group, t) -> LameFact("${state.name(group.first)} · ${state.name(group.second)}", formatWeight(t.net)) }
            if (session.expectedCount != null && session.expectedCount != total.count) Text("Perkiraan ${session.expectedCount} kemasan, tercatat ${total.count}. Periksa selisihnya.", color = LameColors.warningText)
            Text(if (confirm) "Perubahan berikutnya dicatat sebagai koreksi terpisah." else "Harga acuan dan perkiraan nilai belum tersedia. Ini hasil timbang, bukan pembelian.", style = LameTypography.caption)
        }
        return
    }
    FieldPage {
        FieldHeading("Review timbang", back = onHome)
        FieldSupplierLock(state.name(session.supplierId))
        LameStatusChip(fieldSessionLabel(session.state))
        if (session.state == "FINALIZED") Text("Nota timbang belum tersedia. Rincian ini adalah catatan timbang; bukan nota pembelian.", style = LameTypography.caption, color = LameColors.textSecondary)
        LameCard(Modifier.fillMaxWidth()) {
            Text(if (session.state == "FINALIZED") "HASIL TIMBANG" else "RINGKASAN SESI", style = LameTypography.caption, color = LameColors.textSecondary)
            Text(formatWeight(total.net), style = LameTypography.numericHero)
            Text("Berat bersih · ${total.count} kemasan", style = LameTypography.label)
            HorizontalDivider(color = LameColors.border)
            Text("Bruto ${formatWeight(total.gross)} · Tara ${formatWeight(total.tare)}", style = LameTypography.numericTable)
            if (entries.any { it.canceled }) Text("${entries.count { it.canceled }} kemasan dibatalkan · tidak dihitung", style = LameTypography.caption)
        }
        Text("Per komoditas dan grade", style = LameTypography.titleMedium)
        reviewGroups(entries).entries.groupBy { it.key.first }.forEach { (commodity, groups) ->
            Text(state.name(commodity), style = LameTypography.label)
            groups.forEach { (group, t) ->
                Row(Modifier.fillMaxWidth().padding(vertical = LameSpacing.small), verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                    Column(Modifier.weight(1f)) {
                        Text(state.name(group.second), style = LameTypography.label)
                        Text("${t.count} kemasan", style = LameTypography.caption, color = LameColors.textSecondary)
                    }
                    Text(formatWeight(t.net), style = LameTypography.numericTable)
                }
                HorizontalDivider(color = LameColors.border)
            }
        }
        if (session.expectedCount != null && session.expectedCount != total.count)
            Text("Perkiraan ${session.expectedCount} kemasan, tercatat ${total.count}. Periksa selisihnya.", color = LameColors.warningText)
        if (session.state !in listOf("FINALIZED", "CANCELED")) {
            LameButton("Selesaikan timbang", { confirm = true }, Modifier.fillMaxWidth(), !busy && session.state == "REVIEW" && total.count > 0)
            LameSecondaryButton("Lanjutkan timbang", onResume, Modifier.fillMaxWidth(), !busy)
        }
        Text("Rincian kemasan", style = LameTypography.titleMedium)
        entries.forEach { entry ->
            LameListRow("#${entry.original.sequenceNumber} · ${state.name(entry.commodityId)} · ${state.name(entry.gradeId)}",
                "${formatWeight(entry.net)}${if (entry.canceled) " · Dibatalkan" else ""}")
            if (entry.correction != null) Text("Awal ${formatWeight(entry.original.netWeightGrams)} · ${entry.correction.reason}", style = LameTypography.caption)
            if (showAudit) state.corrections.filter { it.entryId == entry.original.id }.forEach { c ->
                Text("${c.capturedAt} · ${c.reason} · ${formatWeight(c.netWeightGrams)} · ${if (c.userId == state.workspace?.userId) "Anda" else c.userId}", style = LameTypography.caption)
            }
            if (session.state != "CANCELED") TextButton({ onCorrect(entry.original.id) }, enabled = !busy) {
                Text(if (session.state == "FINALIZED") "Buat koreksi #${entry.original.sequenceNumber}" else "Koreksi #${entry.original.sequenceNumber}")
            }
        }
        if (state.corrections.any { it.sessionId == id }) TextButton({ showAudit = !showAudit }) { Text(if (showAudit) "Tutup riwayat koreksi" else "Riwayat koreksi") }
        FieldSyncStatus(state, offline, retry = retry)
        LameSecondaryButton("Kembali ke beranda", onHome, Modifier.fillMaxWidth())
    }
    if (confirm) AlertDialog(onDismissRequest = { confirm = false }, containerColor = LameColors.canvas,
        title = { Text("Selesaikan sesi?") },
        text = { Text("${total.count} kemasan · ${formatWeight(total.net)}. Perubahan berikutnya dicatat sebagai koreksi terpisah.") },
        confirmButton = { LameButton("Ya, selesai", { confirm = false; onFinish() }, enabled = !busy) },
        dismissButton = { TextButton({ confirm = false }) { Text("Periksa lagi") } })
}

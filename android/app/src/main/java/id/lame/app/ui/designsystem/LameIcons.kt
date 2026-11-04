package id.lame.app.ui.designsystem

import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathParser

// One project-owned 24-unit, 1.8-unit outline family. These are UI icons, never brand art.
object LameIcons {
    private fun outline(name: String, data: String) = ImageVector.Builder(
        name, LameSize.icon, LameSize.icon, 24f, 24f,
    ).addPath(
        pathData = PathParser().parsePathString(data).toNodes(),
        stroke = SolidColor(LameColors.textPrimary), strokeLineWidth = 1.8f,
        strokeLineCap = StrokeCap.Round, strokeLineJoin = StrokeJoin.Round,
    ).build()
    val home = outline("Home", "M3,10 L12,3 L21,10 M5,9 L5,21 L10,21 L10,15 L14,15 L14,21 L19,21 L19,9")
    val close = outline("Close", "M6,6 L18,18 M6,18 L18,6")
    val erase = outline("Erase", "M9,5 L21,5 L21,19 L9,19 L2,12 Z M12,9 L18,15 M12,15 L18,9")
    val bell = outline("Bell", "M6,16 L6,10 Q6,4 12,4 Q18,4 18,10 L18,16 L20,18 L4,18 Z M10,21 L14,21 M12,2 L12,4")
    val keyboard = outline("Keyboard", "M3,5 L21,5 L21,19 L3,19 Z M6,9 L7,9 M11,9 L12,9 M16,9 L17,9 M6,12 L7,12 M11,12 L12,12 M16,12 L17,12 M7,16 L17,16")
    val weigh = outline("Weigh", "M5,6 L19,6 Q21,6 21,8 L21,19 Q21,21 19,21 L5,21 Q3,21 3,19 L3,8 Q3,6 5,6 Z M8,11 Q12,7 16,11 M12,13 L15,10")
    val history = outline("History", "M4,7 L4,3 M4,7 L8,7 M4,7 A9,9 0,1 1,3,14 M12,7 L12,12 L16,14")
    val info = outline("Info", "M21,12 A9,9 0,1 1,3,12 A9,9 0,1 1,21,12 M12,11 L12,17 M12,7 L12,7.1")
    val offline = outline("Offline", "M3,3 L21,21 M2,8 Q4,6 7,5 M10,4 Q17,3 22,8 M5,12 Q8,9 11,10 M15,10 Q17,10 19,12 M8,16 Q12,13 16,16 M12,20 L12,20.1")
    val warning = outline("Warning", "M12,3 L22,21 L2,21 Z M12,9 L12,14 M12,17 L12,17.1")
    val back = outline("Back", "M14,5 L7,12 L14,19 M7,12 L21,12")
    val next = outline("Next", "M9,5 L16,12 L9,19")
    val supplier = outline("Supplier", "M16,7 A4,4 0,1 1,8,7 A4,4 0,1 1,16,7 M4,21 L4,18 Q4,13 12,13 Q20,13 20,18 L20,21")
    val lock = outline("Lock", "M7,10 L7,7 A5,5 0,0 1,17,7 L17,10 M5,10 L19,10 L19,21 L5,21 Z M12,14 L12,17")
    val undo = outline("Undo", "M8,4 L3,9 L8,14 M3,9 L14,9 Q21,9 21,15 Q21,21 14,21")
    val receipt = outline("Receipt", "M5,3 L19,3 L19,21 L15,19 L12,21 L9,19 L5,21 Z M8,7 L16,7 M8,11 L16,11 M8,15 L13,15")
    val wallet = outline("Wallet", "M3,6 L19,6 L19,20 L3,20 Z M3,6 L3,4 L17,4 M15,10 L21,10 L21,16 L15,16 Z M17,13 L17,13.1")
    val stock = outline("Stock", "M3,7 L12,3 L21,7 L21,18 L12,22 L3,18 Z M3,7 L12,11 L21,7 M12,11 L12,22 M7,5 L16,9")
    val report = outline("Report", "M5,3 L16,3 L20,7 L20,21 L5,21 Z M16,3 L16,7 L20,7 M8,17 L8,13 M12,17 L12,9 M16,17 L16,12")
}

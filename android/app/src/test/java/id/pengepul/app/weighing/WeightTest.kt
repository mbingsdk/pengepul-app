package id.pengepul.app.weighing

import id.pengepul.app.weighing.domain.*
import org.junit.Assert.*
import org.junit.Test

class WeightTest {
    @Test fun decimalInputUsesExactGrams() {
        assertEquals(51400L, parseKilograms("51,4"))
        assertEquals(2200L, parseKilograms("2.200"))
        assertEquals(1L, parseKilograms("0,001"))
        assertEquals(Long.MAX_VALUE, parseKilograms("9223372036854775.807"))
        for (grams in listOf(0L, 1L, 51400L, Long.MAX_VALUE)) assertEquals(grams, parseKilograms(kilogramsInput(grams)))
        for (text in listOf("-1", "NaN", "1e3", "1.0001", "1,2.3", "9223372036854775.808", ""))
            assertThrows(WeighingProblem::class.java) { parseKilograms(text) }
    }
    @Test fun tareAndClosedStatesAreStrict() {
        assertEquals(49200L, netWeight(51400, 2200))
        assertEquals(0L, netWeight(0, 0))
        for ((gross, tare) in listOf(-1L to 0L, 10L to -1L, 10L to 11L))
            assertThrows(WeighingProblem::class.java) { netWeight(gross, tare) }
        assertEquals("IN_PROGRESS", transition("DRAFT", "entry.add", 0))
        assertEquals("REVIEW", transition("IN_PROGRESS", "session.review", 2))
        assertEquals("FINALIZED", transition("REVIEW", "session.finalize", 2))
        assertEquals("FINALIZED", transition("FINALIZED", "entry.correct", 2))
        for ((state, command) in listOf("FINALIZED" to "entry.add", "FINALIZED" to "session.resume", "CANCELED" to "entry.correct", "REVIEW" to "session.finalize"))
            assertThrows(WeighingProblem::class.java) { transition(state, command, 0) }
    }
}

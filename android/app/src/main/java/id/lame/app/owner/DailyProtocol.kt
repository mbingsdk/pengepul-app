package id.lame.app.owner

import id.lame.app.purchase.sync.timestampMillis
import kotlinx.serialization.json.*
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone
import java.util.UUID

data class DailyEvent(val reference: OwnerRow, val event: String, val actor: String, val posted: String,
    val commodity: String?, val grade: String?, val rupiah: Long?, val grams: Long?)
data class DailyTotal(val event: String, val commodity: String?, val grade: String?, val count: Long, val rupiah: Long?, val grams: Long?)
data class DailySection(val status: String, val events: List<DailyEvent> = emptyList(), val totals: List<DailyTotal> = emptyList())
data class DailyReport(val business: String,val date: String,val timezone: String,val observed: String,
    val start: String,val end: String,val snapshot: String,val sections: Map<String,DailySection>,val attention: List<OwnerRow>)
fun validDailyDate(value: String): Boolean {
    if(!Regex("[0-9]{4}-[0-9]{2}-[0-9]{2}").matches(value) || value.take(4).toInt() !in 1970..9998) return false
    val f=SimpleDateFormat("yyyy-MM-dd",Locale.ROOT).apply { isLenient=false;timeZone=TimeZone.getTimeZone("UTC") }
    return runCatching { f.format(f.parse(value)!!)==value }.getOrDefault(false)
}
private fun demand(b:Boolean) {if(!b)throw OwnerFault("INVALID_RESPONSE")}
private fun JsonObject.text(k:String)= (get(k) as? JsonPrimitive)?.also { demand(it.isString) }?.content ?: throw OwnerFault("INVALID_RESPONSE")
private fun JsonObject.integer(k:String):Long { val v=get(k) as? JsonPrimitive ?: throw OwnerFault("INVALID_RESPONSE");demand(!v.isString && Regex("-?(0|[1-9][0-9]*)").matches(v.content));return v.content.toLongOrNull() ?: throw OwnerFault("INVALID_RESPONSE") }
private fun JsonObject.number(k:String)=if(k in this)integer(k) else null
private fun identifier(s:String)=s.also { demand(runCatching {UUID.fromString(it).toString()==it}.getOrDefault(false)) }
private fun JsonObject.optional(k:String)=if(k in this)identifier(text(k)) else null
private fun JsonObject.keys(required:Set<String>,optional:Set<String> = emptySet()) {demand(keys.containsAll(required) && (keys-required-optional).isEmpty())}
fun decodeDaily(raw:String,business:String,date:String):DailyReport = try {
    val o=ownerJson.parseToJsonElement(raw).jsonObject
    o.keys(setOf("business_id","date","timezone","start_at","end_at","observed_at","snapshot_id","sections","needs_attention"))
    demand(identifier(o.text("business_id"))==business && o.text("date")==date && validDailyDate(date))
    val observed=o.text("observed_at");timestampMillis(observed)
    val start=o.text("start_at");val end=o.text("end_at");demand(timestampMillis(start)<timestampMillis(end))
    val zone=o.text("timezone");demand(zone.isNotBlank() && zone.length<=100)
    val snapshot=o.text("snapshot_id");demand(Regex("[0-9]+:[0-9]+:(?:[0-9]+(?:,[0-9]+)*)?").matches(snapshot))
    val kinds=mapOf("weighing" to "WEIGHING","purchases" to "PURCHASE","sales" to "SALE","supplier_finance" to "SUPPLIER_LEDGER","inventory" to "INVENTORY_MOVEMENTS","customer_receivables" to "CUSTOMER_RECEIVABLE_ENTRIES")
    fun ref(r:JsonObject):OwnerRow {demand(identifier(r.text("business_id"))==business);return OwnerRow(identifier(r.text("id")),r.text("kind"),r.optional("source_id"),r.optional("version_id"),r.optional("operation_id"))}
    val allowedEvents=mapOf(
        "weighing" to setOf("ENTRY","CORRECTION","SESSION_DRAFT","SESSION_IN_PROGRESS","SESSION_REVIEW","SESSION_FINALIZED","SESSION_CANCELED"),
        "purchases" to setOf("BASE_FINAL","ADJUSTMENT_PRICE","ADJUSTMENT_WEIGHING","purchase.create","purchase.segment.create","purchase.entries.assign","purchase.price.set","purchase.source.refresh","purchase.review","purchase.finalize","purchase.cancel","purchase.reopen","purchase.adjustment.create","purchase.adjustment.segment.create","purchase.adjustment.entries.assign","purchase.adjustment.price.set","purchase.adjustment.review","purchase.adjustment.apply","purchase.adjustment.cancel"),
        "sales" to setOf("FINAL"),"supplier_finance" to setOf("PAYMENT","ADVANCE","ADVANCE_APPLICATION"),
        "customer_receivables" to setOf("PAYMENT"),"inventory" to setOf("OPENING","PURCHASE_IN","PURCHASE_ADJUSTMENT","SALE_OUT","SORT","SHRINKAGE"))
    val sectionJSON=o.getValue("sections").jsonObject;sectionJSON.keys(ownerSections.toSet())
    val sections=ownerSections.associateWith { key ->
        val s=sectionJSON.getValue(key).jsonObject;s.keys(setOf("status","observed_at","data"))
        val status=s.text("status");demand(status in setOf("AVAILABLE","INACTIVE","ACCESS_REQUIRED"))
        demand(if(status=="ACCESS_REQUIRED")s["observed_at"]==JsonNull else s.text("observed_at")==observed)
        if(status!="AVAILABLE") {demand(s["data"]==JsonNull);DailySection(status)} else {
            val data=s.getValue("data").jsonObject;data.keys(setOf("events","totals"))
            val events=data.getValue("events").jsonArray.map { v ->
                val r=v.jsonObject;r.keys(setOf("business_id","id","kind","event_kind","actor_id","posted_at"),setOf("source_id","version_id","operation_id","commodity_id","grade_id","rupiah","grams"))
                val reference=ref(r);demand(reference.kind==kinds[key]);val event=r.text("event_kind");demand(event in allowedEvents.getValue(key))
                val at=r.text("posted_at");demand(timestampMillis(at)>=timestampMillis(start) && timestampMillis(at)<timestampMillis(end))
                val money=r.number("rupiah");val grams=r.number("grams")
                demand(if(key=="inventory")grams!=null && money==null && r.optional("commodity_id")!=null && r.optional("grade_id")!=null else grams==null)
                demand(if(key in setOf("sales","supplier_finance","customer_receivables"))money!=null && money>=0 else true)
                DailyEvent(reference,event,identifier(r.text("actor_id")),at,r.optional("commodity_id"),r.optional("grade_id"),money,grams)
            };demand(events.size<=10000)
            demand(events.distinctBy { listOf(it.event,it.reference.id,it.reference.source,it.reference.version,it.reference.operation,it.commodity,it.grade) }.size==events.size)
            val totals=data.getValue("totals").jsonArray.map { v ->val t=v.jsonObject;t.keys(setOf("event_kind","count"),setOf("commodity_id","grade_id","rupiah","grams"));DailyTotal(t.text("event_kind"),t.optional("commodity_id"),t.optional("grade_id"),t.integer("count"),t.number("rupiah"),t.number("grams")) }
            val expected=events.groupBy { Triple(it.event,it.commodity,it.grade) }.map { (k,es) ->
                fun sum(values:List<Long?>):Long? {val ns=values.filterNotNull();return if(ns.isEmpty())null else ns.fold(0L) { a,b -> if(b>0 && a>Long.MAX_VALUE-b || b<0 && a<Long.MIN_VALUE-b) throw OwnerFault("INVALID_RESPONSE"); a+b }}
                DailyTotal(k.first,k.second,k.third,es.size.toLong(),sum(es.map {it.rupiah}),sum(es.map {it.grams}))
            }
            demand(totals.size==expected.size && totals.toSet()==expected.toSet())
            DailySection(status,events,totals)
        }
    }
    val attention=o.getValue("needs_attention").jsonArray.map { v ->
        val a=v.jsonObject;a.keys(setOf("business_id","id","kind","code","priority","recorded_at"),setOf("source_id","version_id","operation_id"))
        val r=ref(a);val code=a.text("code");demand(code in ownerCodes && code.startsWith(r.kind+"_"))
        val section=if(r.kind=="PURCHASE")"purchases" else "sales";demand(sections.getValue(section).status=="AVAILABLE")
        val priority=a.integer("priority");demand(priority==if(code in setOf("PURCHASE_SOURCE_CHANGED","SALE_REVIEW_STALE"))1L else 2L)
        val at=a.text("recorded_at");timestampMillis(at);r.copy(code=code,priority=priority,recorded=at)
    };demand(attention.size<=20000 && attention.distinctBy {it.kind to it.id}.size==attention.size)
    DailyReport(business,date,zone,observed,start,end,snapshot,sections,attention)
} catch(e:OwnerFault){throw e} catch(_:Exception){throw OwnerFault("INVALID_RESPONSE")}

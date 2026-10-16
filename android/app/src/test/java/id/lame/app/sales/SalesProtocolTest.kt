package id.lame.app.sales
import id.lame.app.inventory.parseKg
import kotlinx.serialization.SerializationException
import org.junit.Assert.*
import org.junit.Test

class SalesProtocolTest {
 private fun id(n:Int)="00000000-0000-4000-8000-${n.toString().padStart(12,'0')}"
 private fun draft()=SalesDraft(id(3),1,id(2),listOf(SalesSegment(id(11),id(4),id(5),1,500),SalesSegment(id(12),id(4),id(5),1,1500),SalesSegment(id(13),id(6),id(7),1001,1001)))
 @Test fun exactSegmentsAndCanonicalBinding(){
  val d=draft();val c=SalesCustomer(id(2),1,"Pelanggan | satu\n",address="Jalan 1");val r=salesCandidate(id(1),d,c)
  assertEquals(1005L,r.grandTotalRupiah);assertEquals(1003L,d.segments.sumOf{it.grams});assertEquals(1L,d.segments[0].subtotal());assertEquals(2L,d.segments[1].subtotal())
  assertEquals(r,salesCandidate(id(1),d.copy(segments=d.segments.reversed()),c));assertTrue(r.canonical.endsWith("TOTAL|1005\n"))
  assertNotEquals(r.reviewHash,salesCandidate(id(1),d,c.copy(name="Updated")).reviewHash)
  assertNotEquals(r.reviewHash,salesCandidate(id(1),d.copy(segments=d.segments.mapIndexed{i,l->if(i==0)l.copy(grams=2)else l}),c).reviewHash)
  assertEquals(1003L,parseKg("1,003"));assertEquals(9007199254740993L,d.segments[0].copy(grams=9007199254740993, rupiahPerKg=1000).subtotal())
 }
 @Test fun zeroOverflowAndStrictIntegers(){
  val l=draft().segments[0]
  fun rejected(block:()->Unit){try{block();fail("accepted invalid value")}catch(_:SalesFault){}}
  rejected{l.copy(rupiahPerKg=0).subtotal()};assertEquals(0L,l.copy(rupiahPerKg=0,zeroConfirmed=true,zeroReason="Sample").subtotal())
  rejected{l.copy(grams=Long.MAX_VALUE,rupiahPerKg=1001).subtotal()}
  rejected{draft().copy(segments=listOf(l.copy(grams=Long.MAX_VALUE,rupiahPerKg=1000),l.copy(id=id(99),grams=1,rupiahPerKg=1000))).total()}
  rejected{salesAmount("9223372036854775808")};rejected{salesAmount("1.1")}
  for(n in listOf("1.5","1e3","\"1000\"","9223372036854775808"))try{salesJson.decodeFromString<ReceivablePosition>("""{"business_id":"${id(1)}","customer_id":"${id(2)}","receivable_rupiah":$n}""");fail(n)}catch(_:SerializationException){}
 }
 @Test fun receiptBindingsAndIndependentKinds(){
  val c=SalesCommand(id(1),id(8),id(9),"Received",payment=SalesPayment(id(10),id(2),705,"2026-10-16T01:00:00Z"))
  val r=SalesReceipt(c.businessId,c.operationId,"ACCEPTED",customerId=id(2),sourceId=id(10),actorId=id(7),deviceId=c.deviceId,reason=c.reason,amountRupiah=705,occurredAt="2026-10-16T01:00:00Z",acceptedAt="2026-10-16T01:00:01Z")
  r.validate(c,id(7));for(bad in listOf(r.copy(amountRupiah=706),r.copy(sourceId=id(11)),r.copy(actorId=id(8)),r.copy(deviceId=id(7))))try{bad.validate(c,id(7));fail()}catch(_:SalesFault){}
  assertEquals("customer.payment",salesScope(c.kind()));assertFalse(c.wire().contains("\"draft\""));assertEquals(c,salesJson.decodeFromString<SalesCommand>(c.wire()))
 }
}

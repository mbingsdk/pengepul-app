package id.lame.app.inventory
import org.junit.Assert.*
import org.junit.Test
import kotlinx.serialization.SerializationException
import java.util.UUID

class InventoryProtocolTest {
 @Test fun saleOutIsAnImmutableNegativeMovement(){
  fun id()=UUID.randomUUID().toString()
  val movement=InventoryMovement(id(),id(),-1003,id(),"SALE_OUT",actorId=id(),reason="Final sale",postedAt="2026-10-16T01:00:00Z")
  movement.validate()
  try{movement.copy(quantityGrams=1003).validate();fail("positive SALE_OUT")}catch(_:InventoryFault){}
 }
 @Test fun exactKgAndOverflow(){
  assertEquals(51400,parseKg("51,4"));assertEquals(1,parseKg("0.001"));assertEquals(0,parseKg("0",true))
  assertEquals(Long.MAX_VALUE,parseKg("9223372036854775,807"));assertEquals("-0,001 kg",inventoryKg(-1))
  for(v in listOf("1.000,1","1e2","-1","NaN","1.0001","9223372036854775,808",""))try{parseKg(v);fail(v)}catch(_:InventoryFault){}
  for(v in listOf("1.0","1e3","\"100\"","9223372036854775808"))try{inventoryJson.decodeFromString(Grams,v);fail(v)}catch(_:SerializationException){}
 }
 @Test fun massBalanceAndReceipt(){
  fun id()=UUID.randomUUID().toString()
  val op=InventoryOperation(id(),id(),id(),id(),"SORT",id(),id(),1000,50,listOf(InventoryOutput(id(),600),InventoryOutput(id(),350)),"Sortir")
  op.validate();InventoryReceipt(op,"actor","2026-10-15T00:00:00Z").validate(op,"actor")
  for(bad in listOf(op.copy(shrinkageGrams=49),op.copy(outputs=op.outputs+op.outputs[0]),op.copy(inputGrams=Long.MAX_VALUE,outputs=listOf(InventoryOutput(id(),Long.MAX_VALUE))))){try{bad.validate();fail()}catch(_:InventoryFault){}}
  try{InventoryReceipt(op.copy(sourceId=id()),"actor","2026-10-15T00:00:00Z").validate(op,"actor");fail()}catch(e:InventoryFault){assertEquals("RECEIPT_MISMATCH",e.code)}
 }
}

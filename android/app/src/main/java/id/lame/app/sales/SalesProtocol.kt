@file:UseSerializers(id.lame.app.inventory.Grams::class)
package id.lame.app.sales

import kotlinx.serialization.*
import kotlinx.serialization.json.*
import java.math.BigInteger
import id.lame.app.purchase.PurchaseMoney
import id.lame.app.purchase.PurchaseFault
import java.util.UUID
import id.lame.app.inventory.inventoryHash
import id.lame.app.inventory.inventoryId
import id.lame.app.inventory.inventoryTime

class SalesFault(val code:String):IllegalStateException(code)
@OptIn(ExperimentalSerializationApi::class)
val salesJson=Json { ignoreUnknownKeys=true; encodeDefaults=true; explicitNulls=false; namingStrategy=JsonNamingStrategy.SnakeCase }
fun salesId()=UUID.randomUUID().toString()
fun salesHash(s:String)=inventoryHash(s)
fun salesTime(s:String)=inventoryTime(s)
fun salesScope(kind:String)=when(kind){"CUSTOMER"->"customer.write";"DRAFT","REVIEW","FINALIZE"->"sales.write";"PAYMENT"->"customer.payment";else->throw SalesFault("INVALID_KIND")}
val salesScopes=setOf("sales.read","customer.write","sales.write","receivable.read","customer.payment")
fun salesText(s:String,max:Int,required:Boolean=false){if('\u0000' in s || s.toByteArray().size>max || (required && s.isBlank()))throw SalesFault("INVALID_REQUEST")}
fun salesLong(n:BigInteger):Long {if(n<BigInteger.valueOf(Long.MIN_VALUE)||n>BigInteger.valueOf(Long.MAX_VALUE))throw SalesFault("AMOUNT_OVERFLOW");return n.toLong()}
fun salesAmount(s:String,zero:Boolean=false):Long {if(!Regex("[0-9]+").matches(s)||s.length>19)throw SalesFault("INVALID_AMOUNT");val n=s.toLongOrNull()?:throw SalesFault("AMOUNT_OVERFLOW");if(n==0L&&!zero)throw SalesFault("INVALID_AMOUNT");return n}
@Serializable data class SalesCustomer(val id:String,val revision:Long,val name:String,val phone:String?=null,val address:String="",val notes:String="",val active:Boolean=true){
 fun validate(){inventoryId(id);if(revision<0)throw SalesFault("INVALID_REQUEST");salesText(name,500,true);phone?.let{salesText(it,100,true)};salesText(address,4000);salesText(notes,4000)}
}
@Serializable data class SalesSegment(val id:String,val commodityId:String,val gradeId:String,val grams:Long,val rupiahPerKg:Long?=null,val zeroConfirmed:Boolean=false,val zeroReason:String=""){
 fun validate(){listOf(id,commodityId,gradeId).forEach(::inventoryId);if(grams<=0 || (rupiahPerKg!=null&&rupiahPerKg<0))throw SalesFault("INVALID_AMOUNT");salesText(zeroReason,1000)
  if(rupiahPerKg==0L){if(!zeroConfirmed||zeroReason.isBlank())throw SalesFault("ZERO_CONFIRMATION_REQUIRED")}else if(zeroConfirmed||zeroReason.isNotEmpty())throw SalesFault("INVALID_REQUEST")}
 fun subtotal():Long {validate();val price=rupiahPerKg?:throw SalesFault("SALE_UNPRICED");return try { PurchaseMoney.line(listOf(grams),price).rupiah } catch(e:PurchaseFault){throw SalesFault(e.code)}}
}
@Serializable data class SalesDraft(val id:String,val revision:Long,val customerId:String,val segments:List<SalesSegment>){
 fun validate(){inventoryId(id);inventoryId(customerId);if(revision<0||segments.size>1000||segments.map{it.id}.distinct().size!=segments.size)throw SalesFault("INVALID_REQUEST");segments.forEach{it.validate()};salesLong(segments.fold(BigInteger.ZERO){n,s->n+BigInteger.valueOf(s.grams)})}
 fun total():Long {validate();return salesLong(segments.fold(BigInteger.ZERO){n,s->n+BigInteger.valueOf(s.subtotal())})}
}
@Serializable data class SalesCandidate(val canonical:String,val reviewHash:String,val grandTotalRupiah:Long)
fun salesCandidate(b:String,d:SalesDraft,c:SalesCustomer):SalesCandidate {
 inventoryId(b);d.validate();c.validate();if(d.revision<1||c.revision<1||c.id!=d.customerId||!c.active||d.segments.isEmpty())throw SalesFault("INVALID_REVIEW")
 fun hex(s:String)=s.toByteArray(Charsets.UTF_8).joinToString(""){"%02x".format(it.toInt() and 255)}
 val total=d.total();val canonical=buildString {
  append("sales-review-v1\n$b\n${d.id}\n${d.revision}\n${c.id}\n${c.revision}\n${hex(c.name)}\n${c.phone?.let(::hex)?:"-"}\n${hex(c.address)}\n${hex(c.notes)}\nIDR_PER_SEGMENT_HALF_UP_V1\n")
  d.segments.sortedBy{it.id}.forEach{append("${it.id}|${it.commodityId}|${it.gradeId}|${it.grams}|${it.rupiahPerKg}|${if(it.zeroConfirmed)1 else 0}|${hex(it.zeroReason)}|${it.subtotal()}\n")};append("TOTAL|$total\n")
 };return SalesCandidate(canonical,salesHash(canonical),total)
}
@Serializable data class SalesReview(val reviewId:String,val saleId:String,val draftRevision:Long,val customerId:String,val customerRevision:Long,val actorId:String,val canonical:String,val reviewHash:String,val grandTotalRupiah:Long,val createdAt:String)
@Serializable data class SalesDetail(val draft:SalesDraft,val state:String,val reviewCandidate:SalesCandidate?=null,val reviewError:String="",val final:SalesFinal?=null)
@Serializable data class SalesFinal(val receipt:SalesReceipt,val canonical:String)
@Serializable data class SalesReviewCommand(val saleId:String,val reviewId:String,val draftRevision:Long,val reviewHash:String)
@Serializable data class SalesFinalizeCommand(val saleId:String,val reviewId:String,val draftRevision:Long,val reviewHash:String,val customerId:String,val sourceId:String)
@Serializable data class SalesPayment(val sourceId:String,val customerId:String,val amountRupiah:Long,val occurredAt:String)
@Serializable data class SalesCommand(val businessId:String,val deviceId:String,val operationId:String,val reason:String,
 val customer:SalesCustomer?=null,val draft:SalesDraft?=null,val review:SalesReviewCommand?=null,val finalize:SalesFinalizeCommand?=null,val payment:SalesPayment?=null){
 fun kind():String=when {customer!=null->"CUSTOMER";draft!=null->"DRAFT";review!=null->"REVIEW";finalize!=null->"FINALIZE";payment!=null->"PAYMENT";else->throw SalesFault("INVALID_KIND")}
 fun entity():String=customer?.id?:draft?.id?:review?.saleId?:finalize?.saleId?:payment!!.customerId
 fun validate(){listOf(businessId,deviceId,operationId).forEach(::inventoryId);salesText(reason,500,true)
  if(listOf(customer,draft,review,finalize,payment).count{it!=null}!=1)throw SalesFault("INVALID_REQUEST")
  customer?.validate();draft?.validate();review?.let{listOf(it.saleId,it.reviewId).forEach(::inventoryId);if(it.draftRevision<1||!Regex("[0-9a-f]{64}").matches(it.reviewHash))throw SalesFault("INVALID_REVIEW")}
  finalize?.let{listOf(it.saleId,it.reviewId,it.customerId).forEach(::inventoryId);if(it.sourceId!=it.saleId||it.draftRevision<1||!Regex("[0-9a-f]{64}").matches(it.reviewHash))throw SalesFault("INVALID_REVIEW")}
  payment?.let{listOf(it.sourceId,it.customerId).forEach(::inventoryId);if(it.amountRupiah<=0)throw SalesFault("INVALID_AMOUNT");salesTime(it.occurredAt)}
 }
 fun wire():String {validate();return salesJson.encodeToString(this)}
}
@Serializable data class SalesReceipt(val businessId:String,val operationId:String,val status:String,val entityId:String?=null,val revision:Long?=null,
 val saleId:String?=null,val reviewId:String?=null,val draftRevision:Long?=null,val reviewHash:String?=null,val customerId:String?=null,val sourceId:String?=null,
 val customerRevision:Long?=null,val actorId:String?=null,val deviceId:String?=null,val reason:String?=null,val grandTotalRupiah:Long?=null,val amountRupiah:Long?=null,val occurredAt:String?=null,val acceptedAt:String?=null){
 fun validate(c:SalesCommand,actor:String){
  fun check(ok:Boolean){if(!ok)throw SalesFault("RECEIPT_MISMATCH")}
  check(businessId==c.businessId&&operationId==c.operationId)
  when(c.kind()){
   "CUSTOMER","DRAFT"->check(status=="ACCEPTED"&&entityId==c.entity()&&revision==Math.addExact(c.customer?.revision?:c.draft!!.revision,1L))
   "REVIEW"->{val r=c.review!!;check(status=="REVIEWED"&&saleId==r.saleId&&reviewId==r.reviewId&&draftRevision==r.draftRevision&&reviewHash==r.reviewHash)}
   "FINALIZE"->{val f=c.finalize!!;check(status=="FINALIZED"&&saleId==f.saleId&&sourceId==f.sourceId&&reviewId==f.reviewId&&draftRevision==f.draftRevision&&reviewHash==f.reviewHash&&customerId==f.customerId&&actorId==actor&&reason==c.reason&&customerRevision!=null&&customerRevision>0&&grandTotalRupiah!=null&&grandTotalRupiah>=0);salesTime(acceptedAt?:throw SalesFault("RECEIPT_MISMATCH"))}
   "PAYMENT"->{val p=c.payment!!;check(status=="ACCEPTED"&&sourceId==p.sourceId&&customerId==p.customerId&&deviceId==c.deviceId&&actorId==actor&&amountRupiah==p.amountRupiah&&reason==c.reason);check(salesTime(occurredAt?:"")==salesTime(p.occurredAt));salesTime(acceptedAt?:throw SalesFault("RECEIPT_MISMATCH"))}
  }
 }
}
@Serializable data class SalesGrant(val businessId:String,val userId:String,val deviceId:String,val role:String,val capabilities:List<String>,val grantExpiresAt:String)
@Serializable data class SalesCapabilities(val access:SalesGrant,val inventoryState:String,val receivableState:String)
data class VerifiedSalesAccess(val capabilities:SalesCapabilities,val serverTime:Long)
@Serializable data class SalesCustomers(val items:List<SalesCustomer>,val nextCursor:String)
@Serializable data class ReceivablePosition(val businessId:String,val customerId:String,val receivableRupiah:Long)
@Serializable data class ReceivableEffect(val kind:String,val sourceId:String,val customerId:String,val amountRupiah:Long,val actorId:String,val reason:String,val postedAt:String,val operationId:String?=null)
@Serializable data class ReceivableHistory(val businessId:String,val customerId:String,val items:List<ReceivableEffect>,val nextCursor:String)

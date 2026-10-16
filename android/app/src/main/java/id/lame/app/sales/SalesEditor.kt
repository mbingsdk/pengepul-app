package id.lame.app.sales
import kotlinx.serialization.Serializable
import id.lame.app.inventory.parseKg
import java.text.SimpleDateFormat
import java.util.*

fun salesNow()=SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'",Locale.US).apply{timeZone=TimeZone.getTimeZone("UTC")}.format(Date())
@Serializable data class SalesLineInput(val id:String=salesId(),val commodityId:String="",val gradeId:String="",val kilograms:String="",val price:String="",val zeroConfirmed:Boolean=false,val zeroReason:String=""){
 fun segment()=SalesSegment(id,commodityId,gradeId,parseKg(kilograms),price.takeIf{it.isNotBlank()}?.let{salesAmount(it,true)},zeroConfirmed,zeroReason)
}
@Serializable data class SalesEditor(val entityId:String=salesId(),val revision:Long=0,val customerId:String="",val name:String="",val phone:String="",val address:String="",val notes:String="",val active:Boolean=true,
 val lines:List<SalesLineInput> = emptyList(),val amount:String="",val reason:String="",val moneyReceived:Boolean=false,val sourceId:String=salesId(),val occurredAt:String=salesNow(),val review:SalesReviewCommand?=null){
 fun command(b:String,device:String,op:String,kind:String):SalesCommand {
  val base=SalesCommand(b,device,op,reason)
  return when(kind){
   "CUSTOMER"->base.copy(customer=SalesCustomer(entityId,revision,name,phone.takeIf{it.isNotBlank()},address,notes,active))
   "DRAFT"->base.copy(draft=SalesDraft(entityId,revision,customerId,lines.map{it.segment()}))
   "REVIEW"->base.copy(review=review?:throw SalesFault("ACCEPTED_REVIEW_REQUIRED"))
   "FINALIZE"->{val r=review?:throw SalesFault("ACCEPTED_REVIEW_REQUIRED");base.copy(finalize=SalesFinalizeCommand(r.saleId,r.reviewId,r.draftRevision,r.reviewHash,customerId,r.saleId))}
   "PAYMENT"->{if(!moneyReceived)throw SalesFault("PAYMENT_CONFIRMATION_REQUIRED");base.copy(payment=SalesPayment(sourceId,customerId,salesAmount(amount),occurredAt))}
   else->throw SalesFault("INVALID_KIND")
  }.also{it.validate()}
 }
}

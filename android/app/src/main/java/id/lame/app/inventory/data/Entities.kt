package id.lame.app.inventory.data
import androidx.room.*

@Entity(tableName="inventory_access",primaryKeys=["businessId"])
data class InventoryAccess(val businessId:String,val userId:String,val deviceId:String,val role:String,val scopes:String,val expiresAt:Long,val serverTime:Long,val fetchedAt:Long,val cutover:String,val blocked:Boolean=false)

@Entity(tableName="inventory_snapshot",primaryKeys=["businessId"],foreignKeys=[ForeignKey(entity=InventoryAccess::class,parentColumns=["businessId"],childColumns=["businessId"])])
data class InventorySnapshot(val businessId:String,val observedAt:String,val fetchedAt:Long,val knowledge:String="LAST_KNOWN")

@Entity(tableName="inventory_stocks",primaryKeys=["businessId","commodityId","gradeId"],foreignKeys=[ForeignKey(entity=InventoryAccess::class,parentColumns=["businessId"],childColumns=["businessId"])])
data class InventoryStockRow(val businessId:String,val commodityId:String,val gradeId:String,val grams:Long)

@Entity(tableName="inventory_history",primaryKeys=["businessId","sourceId","commodityId","gradeId"],foreignKeys=[ForeignKey(entity=InventoryAccess::class,parentColumns=["businessId"],childColumns=["businessId"])])
data class InventoryHistoryRow(val businessId:String,val sourceId:String,val commodityId:String,val gradeId:String,val grams:Long,val payload:String)

@Entity(tableName="inventory_catalog",primaryKeys=["businessId","id"],foreignKeys=[ForeignKey(entity=InventoryAccess::class,parentColumns=["businessId"],childColumns=["businessId"])])
data class InventoryCatalog(val businessId:String,val id:String,val kind:String,val parentId:String?,val name:String,val active:Boolean)

@Entity(tableName="inventory_operations",primaryKeys=["businessId","operationId"],foreignKeys=[ForeignKey(entity=InventoryAccess::class,parentColumns=["businessId"],childColumns=["businessId"])],indices=[Index(value=["businessId","sourceId"],unique=true)])
data class InventoryIntent(val businessId:String,val operationId:String,val sourceId:String,val deviceId:String,val actorId:String,val kind:String,val commodityId:String,val sourceGradeId:String,val inputGrams:Long,val lossGrams:Long,val payload:String,val requestHash:String)

@Entity(tableName="inventory_outbox",foreignKeys=[ForeignKey(entity=InventoryIntent::class,parentColumns=["businessId","operationId"],childColumns=["businessId","operationId"])],indices=[Index(value=["businessId","operationId"],unique=true)])
data class InventoryOutbox(@PrimaryKey(autoGenerate=true) val queueId:Long=0,val businessId:String,val operationId:String,val state:String="PENDING",val errorCode:String="")

@Entity(tableName="inventory_receipts",primaryKeys=["businessId","operationId"],foreignKeys=[ForeignKey(entity=InventoryIntent::class,parentColumns=["businessId","operationId"],childColumns=["businessId","operationId"])])
data class InventoryReceiptRow(val businessId:String,val operationId:String,val payload:String)

@Entity(tableName="inventory_issues",primaryKeys=["businessId","operationId","code"],foreignKeys=[ForeignKey(entity=InventoryIntent::class,parentColumns=["businessId","operationId"],childColumns=["businessId","operationId"])])
data class InventoryIssue(val businessId:String,val operationId:String,val code:String,val recordedAt:Long)

@Entity(tableName="inventory_drafts",primaryKeys=["businessId"],foreignKeys=[ForeignKey(entity=InventoryAccess::class,parentColumns=["businessId"],childColumns=["businessId"])])
data class InventoryDraft(val businessId:String,val operationId:String,val sourceId:String,val kind:String,val commodityId:String="",val sourceGradeId:String="",val inputKg:String="",val lossKg:String="",val outputs:String="[]",val reason:String="",val stage:String="EDIT")

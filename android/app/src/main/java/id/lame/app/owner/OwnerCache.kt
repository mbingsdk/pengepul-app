package id.lame.app.owner

import androidx.room.*
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

// One response per actor/tenant. Payload is validated server JSON, never credentials.
@Entity(tableName = "owner_overviews", primaryKeys = ["businessId", "actorId"])
data class OwnerCache(val businessId: String, val actorId: String, val binding: String,
    val snapshotId: String, val observedAt: String, val payload: String)
@Dao interface OwnerDao {
    @Query("SELECT * FROM owner_overviews WHERE businessId=:b AND actorId=:a") suspend fun get(b: String, a: String): OwnerCache?
    @Upsert suspend fun save(row: OwnerCache)
    @Query("DELETE FROM owner_overviews WHERE businessId=:b AND actorId=:a") suspend fun clear(b: String, a: String)
}
val OWNER_MIGRATION_7_8 = object : Migration(7, 8) {
    override fun migrate(db: SupportSQLiteDatabase) {
        db.execSQL("CREATE TABLE IF NOT EXISTS owner_overviews (businessId TEXT NOT NULL, actorId TEXT NOT NULL, binding TEXT NOT NULL, snapshotId TEXT NOT NULL, observedAt TEXT NOT NULL, payload TEXT NOT NULL, PRIMARY KEY(businessId,actorId))")
    }
}

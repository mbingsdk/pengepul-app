package id.pengepul.app.core.local

import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.RoomDatabase
import kotlinx.coroutines.flow.Flow
import id.pengepul.app.weighing.data.*

// Device-local metadata, independent of the provisioned business scope.
@Entity(tableName = "installation")
data class Installation(
    @PrimaryKey val singletonId: Int = 1,
    val deviceId: String,
)

@Dao
interface InstallationDao {
    @Query("SELECT * FROM installation WHERE singletonId = 1")
    fun observe(): Flow<Installation?>

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun initialize(installation: Installation)
}

@Database(entities = [Installation::class, Workspace::class, CatalogItem::class, WeighingSession::class, WeighingEntry::class, WeighingCorrection::class, OutboxOperation::class], version = 2, exportSchema = true)
abstract class AppDatabase : RoomDatabase() {
    abstract fun installationDao(): InstallationDao
    abstract fun weighingDao(): WeighingDao
}

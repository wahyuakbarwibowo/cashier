package com.wahyuakbarwibowo.aminmartkasir.data.local

import android.content.Context
import android.database.sqlite.SQLiteDatabase
import java.io.File
import java.nio.file.Files
import java.util.UUID

object TenantDatabaseFiles {
    private const val LEGACY_NAME = "kasir_database"
    private const val PREFS = "tenant_database_migration"
    private const val HANDLED = "legacy_handled"
    private const val PLATFORM_PREFIX = "platform-"
    private const val PREVIOUS_STORE = "previous_store"

    fun platformStore(userId: String): String = "$PLATFORM_PREFIX${UUID.fromString(userId)}"
    fun isPlatformStore(storeId: String): Boolean = storeId.startsWith(PLATFORM_PREFIX)

    fun name(storeId: String): String = if (isPlatformStore(storeId)) {
        "kasir_platform_${UUID.fromString(storeId.removePrefix(PLATFORM_PREFIX))}"
    } else {
        "kasir_${UUID.fromString(storeId)}"
    }

    fun needsChoice(context: Context, storeId: String): Boolean =
        !isPlatformStore(storeId) &&
            !context.getDatabasePath(name(storeId)).exists() &&
            !prefs(context).getBoolean("skip:$storeId", false) &&
            source(context, storeId) != null

    /** Toko dari server lama; datanya ditawarkan untuk disalin ke toko baru. */
    fun rememberPreviousStore(context: Context, storeId: String) {
        prefs(context).edit().putString(PREVIOUS_STORE, storeId).apply()
    }

    private fun source(context: Context, storeId: String): File? {
        val legacy = context.getDatabasePath(LEGACY_NAME)
        if (legacy.exists() && !prefs(context).getBoolean(HANDLED, false)) return legacy
        val previous = prefs(context).getString(PREVIOUS_STORE, null)?.takeIf { it != storeId } ?: return null
        return context.getDatabasePath(name(previous)).takeIf { it.exists() }
    }

    fun claimLegacy(context: Context, storeId: String) {
        require(needsChoice(context, storeId)) { "Data lama sudah dipilih atau toko sudah memiliki data." }
        val source = requireNotNull(source(context, storeId))
        val target = context.getDatabasePath(name(storeId))
        SQLiteDatabase.openDatabase(source.path, null, SQLiteDatabase.OPEN_READWRITE).use { db ->
            db.rawQuery("PRAGMA wal_checkpoint(TRUNCATE)", null).use { cursor ->
                check(cursor.moveToFirst() && cursor.getInt(0) == 0) { "Data lama masih dipakai; coba lagi." }
            }
        }
        val temporary = target.resolveSibling("${target.name}.copying")
        try {
            Files.copy(source.toPath(), temporary.toPath())
            if (source.name != LEGACY_NAME) resetCloudState(temporary)
            Files.move(temporary.toPath(), target.toPath())
            val edit = prefs(context).edit()
            if (source.name == LEGACY_NAME) edit.putBoolean(HANDLED, true) else edit.remove(PREVIOUS_STORE)
            edit.apply()
        } finally {
            Files.deleteIfExists(temporary.toPath())
        }
    }

    private fun resetCloudState(file: File) {
        SQLiteDatabase.openDatabase(file.path, null, SQLiteDatabase.OPEN_READWRITE).use { db ->
            // Skema < 14 belum punya syncedStock; MIGRATION_13_14 mengisinya 0 bila remoteId NULL.
            val columns = db.rawQuery("SELECT * FROM products LIMIT 0", null).use { it.columnNames.toSet() }
            if ("syncedStock" in columns) db.execSQL("UPDATE products SET syncedStock = 0")
            if ("pendingStockOpId" in columns) {
                db.execSQL("UPDATE products SET pendingStockOpId = NULL, pendingStockDelta = 0")
            }
            if ("remoteId" in columns) db.execSQL("UPDATE products SET remoteId = NULL, isSynced = 0")
        }
    }

    private fun prefs(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun keepLegacySeparate(context: Context, storeId: String) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean("skip:$storeId", true).apply()
    }
}

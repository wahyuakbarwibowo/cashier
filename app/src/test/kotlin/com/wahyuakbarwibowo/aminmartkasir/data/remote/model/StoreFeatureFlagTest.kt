package com.wahyuakbarwibowo.aminmartkasir.data.remote.model

import java.time.Instant
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class StoreFeatureFlagTest {
    private val now = Instant.parse("2026-10-21T00:00:00Z")

    @Test
    fun `enabled flag without expiry remains active`() {
        val flag = StoreFeatureFlag("store-1", "cloud_backup", true)

        assertTrue(flag.isActive(now))
    }

    @Test
    fun `expired or disabled flag is inactive`() {
        val expired = StoreFeatureFlag("store-1", "cloud_backup", true, "2026-10-20T23:59:59Z")
        val disabled = StoreFeatureFlag("store-1", "cloud_backup", false)

        assertFalse(expired.isActive(now))
        assertFalse(disabled.isActive(now))
    }

    @Test
    fun `malformed expiry fails closed`() {
        val malformed = StoreFeatureFlag("store-1", "cloud_backup", true, "not-a-time")

        assertFalse(malformed.isActive(now))
    }
}

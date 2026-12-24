package com.wahyuakbarwibowo.aminmartkasir.data.remote

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PasswordPolicyTest {
    @Test
    fun `password minimal 8 karakter dengan huruf dan angka`() {
        assertTrue(AuthManager.isPasswordStrong("kasir123"))
        assertFalse(AuthManager.isPasswordStrong("kas123"))     // terlalu pendek
        assertFalse(AuthManager.isPasswordStrong("kasirkasir")) // tanpa angka
        assertFalse(AuthManager.isPasswordStrong("12345678"))   // tanpa huruf
    }

    @Test
    fun `kontak menerima nomor HP Indonesia atau email`() {
        listOf("081234567890", "6281234567890", "+62 812-3456-7890", "kasir@toko.com")
            .forEach { assertTrue(it, AuthManager.isContactValid(it)) }
        listOf("", "0812", "12345678901", "021555123456", "kasir@", "a b@toko.com")
            .forEach { assertFalse(it, AuthManager.isContactValid(it)) }
    }
}

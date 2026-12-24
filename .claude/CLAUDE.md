# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**Aminmart Cashier** — Android POS + PPOB app for small retail businesses. Kotlin + Jetpack Compose + Room (SQLite). Offline-first: transactions live in a local DB per store; a Go API (`server/`, PostgreSQL) handles login, staff/tenant management, cloud backup, and product sync. UI in Indonesian.

## Development Commands

```bash
make build          # Build debug APK
make install        # Install debug APK to connected device
make dev            # clean + build + install + run (full cycle)
make run            # Launch app on connected device
make test           # Run all unit tests (gradlew testDebugUnitTest)
make lint           # Run lint checks
make logs           # View app logcat (filters to this process)
make db-pull        # Pull database file from device
make db-clear       # Clear all app data on device
```

Room migration tests (instrumented, need a device/emulator; schema JSON in `app/schemas/`):
```bash
./gradlew connectedDebugAndroidTest -Pandroid.testInstrumentationRunnerArguments.class=com.wahyuakbarwibowo.aminmartkasir.data.local.MigrationTest
```
Every new `Migration(n, n+1)` must be added to `MigrationTest`.

Single test class/method (no make target — call gradle directly):
```bash
./gradlew testDebugUnitTest --tests "com.wahyuakbarwibowo.aminmartkasir.SomeTest"
./gradlew testDebugUnitTest --tests "*.SomeTest.someMethod"
```

Signed release:
```bash
make release-signed   # Requires signing.properties (see signing.properties.example)
make bundle-signed    # Signed AAB
```

Package name: `com.wahyuakbarwibowo.aminmartkasir`
DB name: one file per store via `TenantDatabaseFiles.name(storeId)` (Room, version 19)

## Architecture

### Stack
- **Language**: Kotlin 2.3.10
- **UI**: Jetpack Compose (BOM 2025.01.00), Material3 1.3.1
- **Database**: Room 2.8.4 with KSP annotation processing
- **Architecture**: MVVM
- **Async**: Kotlin Coroutines
- **Navigation**: Navigation Compose 2.8.5
- **Charts**: Vico 2.0.0-alpha.27 (compose + compose-m3)

### Code Structure

```
app/src/main/kotlin/.../aminmartkasir/
├── data/
│   ├── local/
│   │   ├── AppDatabase.kt       # Room DB per store, version 19, explicit Migration objects
│   │   ├── dao/                 # 19 DAOs
│   │   └── entity/              # 20 Room entities
│   ├── remote/                  # API client: ApiClient, AuthManager, AccountManager, FeatureAccessManager
│   ├── sync/                    # ProductSyncWorker (WorkManager)
│   └── repository/              # Repository per domain
├── ui/
│   ├── screens/                 # Compose screens
│   ├── viewmodel/               # ViewModels + ViewModelFactory
│   ├── components/              # Shared composables
│   ├── navigation/              # Nav graph
│   ├── scanner/                 # Barcode camera; use rememberBarcodeScanner() for permission + scan
│   └── theme/
├── utils/
│   ├── BluetoothPrinterHelper.kt
│   ├── CurrencyUtils.kt
│   └── ExcelExportUtils.kt
└── MainActivity.kt              # Entry: initializes DB, sets content
```

### Database

`AppDatabase` keeps one instance per store (`synchronized` map). Get it via `AppDatabase.getDatabase(context, storeId)`. Current `version = 19`. **Schema changes use real `Migration` objects** (registered via `.addMigrations(...)` in `getDatabase`) for version 9 and above — adding entities/columns requires bumping `version` AND writing a `Migration(n, n+1)` object with the raw SQL. Do not wipe device data; data must survive upgrades. Versions 1-8 predate this policy and have no schema snapshots, so `.fallbackToDestructiveMigrationFrom(1..8)` is scoped to just those legacy starting versions to unblock devices stuck there — never widen that range going forward.

20 entities (19 DAOs) including: `ProductEntity`, `ProductVariantEntity`, `SaleEntity`, `SaleItemEntity`, `PurchaseEntity`, `ReceivableEntity`, `PayableEntity`, `PhoneHistoryEntity`, `DigitalProductEntity`, `DigitalCategoryEntity`, `ExpenseEntity`, `CustomerPointsHistoryEntity`, `StockHistoryEntity`, `ShiftEntity`.

### State Management

All screen state lives in ViewModels (no shared state/global store, except `AuthManager.state` for the signed-in profile). `ViewModelFactory` manually wires repositories into ViewModels — add new VMs there.

### Key Business Logic

- **Auto-Receivables**: When sale payment < total, `SaleRepository` auto-creates a `ReceivableEntity`. Payment method containing "hutang" allows partial/zero payments. Payments use atomic SQL (`paidAmount = paidAmount + :x`).
- **Stock writes**: Change stock only through DAO `@Transaction` helpers (`insertWithInitialStock`, `updateWithStockDelta`, `adjustStockWithHistory`, checkout in `SaleRepository`) so every change is a relative delta with a `StockHistoryEntity` row. Never write an absolute stock value read earlier.
- **Soft delete**: Customers, suppliers, expenses, receivables, payment methods, digital products/categories, and products are only marked `isDeleted = 1`. Every list/total query must filter `isDeleted = 0`; lookups by id do not (history still shows names). Backups use the `...ForBackup()` queries, which include deleted rows.
- **PPOB online**: `PpobRepository` saves a `pending` `PhoneHistoryEntity` (with `remoteId`) before calling the server. Totals and reports must exclude `status = 'failed'`; never treat a network error as failed.
- **Product Variants**: `ProductVariantEntity` links to `ProductEntity`. Dual pricing: unit vs package (`package_price` / `package_qty`).
- **Stock Validation**: `SaleRepository` re-checks stock inside the checkout transaction and throws when insufficient; line totals come from `productLineSubtotal()`.
- **Backdate**: Sales and digital transactions accept custom dates.
- **Thermal Printing**: `BluetoothPrinterHelper.kt` handles 58mm receipt layout via Android Bluetooth API.
- **Digital Categories**: Dynamic CRUD in `DigitalCategoryDao` — categories (PULSA, PLN, PDAM, etc.) are user-managed, not hardcoded.
- **Backup/Restore**: `BackupRepository` exports/imports full DB as JSON.
- **Shift Management**: `ShiftEntity` tracks cash drawer sessions (opening/counted cash, expected vs difference, open/closed status). Expected cash counts only payment methods with `PaymentMethodEntity.isCash`.
- **Global Search**: `GlobalSearchViewModel` runs DB-backed cross-entity search (products, sales, customers, etc.) from `GlobalSearchScreen`.

### Server (`server/`)

- Go `net/http` + pgx + PostgreSQL. SQL migrations in `server/migrations/` are embedded and applied at startup. Add a new numbered file; never edit an applied one.
- Access control lives in the Go handlers (`accounts.go`, `stores.go`, `data.go`); UI role checks (`AppMenus.kt`) are convenience only.
- Stores and users are soft-deleted (`deleted_at`); every query on them must filter `deleted_at IS NULL`. Never hard-delete them.
- The repo is public: never commit server addresses, SSH hosts, or credentials. Local config lives in gitignored `api.properties`, `server/deploy.env`, `dashboard/vercel.json`, `portal/vercel.json` (each has an `.example`).
- Test: `TEST_DATABASE_URL=<empty db> go test ./...`. Deploy: `server/deploy.sh` (see `docs/setup-server.md`).
- Plans (`warung`, `toko`, `juragan`) live on `stores.plan`; limits and features are enforced only in `server/plans.go`. An expired plan counts as `warung`.
- PPOB (`ppob.go`, `digiflazz.go`): one Digiflazz Buyer account; each store spends its own `stores.ppob_balance`. Change balances only through `moveBalance` (writes `ppob_ledger`). Enabled per store by `stores.ppob_enabled` (feature flag `ppob`, not tied to plans). The app creates the transaction id, which is also Digiflazz's `ref_id`. Refund only on a definite failure (`ppobOutcome`); anything unclear stays `pending` and is rechecked. Credentials live only in the server env file.
- Web: `dashboard/` (super admin; Svelte 5 + Vite + shadcn-svelte, `npm run build`) and `portal/` (store owners; plain static files, no build) are separate Vercel projects. Both run under a strict CSP: no inline scripts, no `data:` URIs, no external assets.
- Roles: `super_admin`, `admin`, `kasir`. `AuthManager` keeps a cached profile so the POS works offline; only a 401 ends the session.
- Product sync: metadata is last-write-wins on `sync_updated_at` (server clamps future timestamps). Stock is synced as deltas: `ProductEntity.syncedStock` is the last stock agreed with the cloud, `stock - syncedStock` is pushed to `.../stock` with a persisted `pendingStockOpId` so retries are applied once, and pulls keep unpushed local deltas. `PUT` on a product never changes stock.

### Navigation

Single `NavHost` in `ui/navigation/`. All routes are flat (no nested graphs). Screens receive `navController` and `viewModelFactory` as params.

## Skills

- `/commit` — Conventional Commits format commit
- `/pr` — Create GitHub PR to master

## Language

App UI and user-facing strings are in Indonesian. Code comments may also be in Indonesian.

## Versioning Workflow

Setiap perubahan kode yang di-commit **wajib** disertai bump versi di `app/build.gradle`:

- `versionCode` selalu +1.
- `versionName` (`MAJOR.MINOR.PATCH`): PATCH untuk bug fix, MINOR untuk fitur baru, MAJOR untuk perubahan besar/breaking.
- Tambahkan entri di `CHANGELOG.md` di bawah heading versi baru (Added/Changed/Fixed), di atas versi sebelumnya.
- Bump versi + changelog masuk **commit terpisah** (`chore: naikkan versi ke X.Y.Z`) setelah commit perubahan kodenya.
- Dikecualikan: perubahan yang tidak menyentuh kode aplikasi (dokumentasi, `.gitignore`, konfigurasi tooling).

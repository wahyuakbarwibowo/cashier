-- Paket per toko menggantikan saklar per fitur. Isi tiap paket ada di plans.go.
ALTER TABLE stores
    ADD COLUMN plan text NOT NULL DEFAULT 'warung' CHECK (plan IN ('warung', 'toko', 'juragan')),
    ADD COLUMN plan_expires_at timestamptz;

UPDATE stores s SET plan = 'toko', plan_expires_at = f.expires_at
FROM (SELECT store_id, CASE WHEN bool_or(expires_at IS NULL) THEN NULL ELSE max(expires_at) END AS expires_at
      FROM store_feature_flags WHERE enabled GROUP BY store_id) f
WHERE f.store_id = s.id;

DROP TABLE store_feature_flags;

ALTER TABLE tasks ADD COLUMN appearances jsonb NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(appearances) = 'array');

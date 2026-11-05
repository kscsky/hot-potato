ALTER TABLE runs ADD COLUMN sandbox_kind text NOT NULL DEFAULT 'none';
ALTER TABLE runs ADD COLUMN sandbox_ref text NOT NULL DEFAULT '';

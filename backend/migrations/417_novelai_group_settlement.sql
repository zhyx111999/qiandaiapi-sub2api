ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS novelai_custom_pricing_enabled BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.novelai_custom_pricing_enabled IS
    'Opt in to per-model pixel interval base prices for NovelAI image generation';

-- +goose Up

-- The catalogue's wording in other languages, one row per sentence or line of English.
-- Keyed by a fingerprint of the English, so a sentence is translated once however many
-- pages use it, and only new or changed English is sent to the translation service.
--
-- status: machine  = written by the translation service, nobody has read it
--         approved = a reviewer has read it (and may have corrected `body`)
--         rejected = a reviewer found it wrong; the English is shown instead
-- Whether unreviewed rows are published is a setting of the export (TRANSLATION_REVIEW).
CREATE TABLE catalog.translation (
    lang        text NOT NULL,
    source_hash text NOT NULL,
    english     text NOT NULL,
    body        text NOT NULL,
    status      text NOT NULL DEFAULT 'machine' CHECK (status IN ('machine', 'approved', 'rejected')),
    reviewed_by text,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (lang, source_hash)
);

-- +goose Down
DROP TABLE catalog.translation;

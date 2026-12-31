-- +goose Up

-- The text of an official notice, read from its PDF by the watcher (server/internal/pdfread):
-- the text layer where the PDF has one, OCR on this machine where it is a scan, with tables
-- rebuilt cell by cell from the ruled lines. Nothing is sent anywhere to read it.
-- It is kept so that whoever writes the plain sentence about a notice (a person today, a
-- language model later) starts from compact text and not from page images. It is never shown
-- to a visitor: OCR can misread, and words it was unsure of are marked [?: ...] in the text.
-- Notices are public documents; the table holds no personal data.
CREATE TABLE catalog.notice_text (
  source_item_id bigint PRIMARY KEY REFERENCES catalog.source_item(id) ON DELETE CASCADE,
  text           text NOT NULL,
  pages          int  NOT NULL CHECK (pages > 0),
  -- how many of them could not be read (a scan, and no OCR program on the machine that ran)
  pages_unread   int  NOT NULL DEFAULT 0 CHECK (pages_unread >= 0),
  -- text: every page had a text layer; ocr: at least one page was a scan
  method         text NOT NULL CHECK (method IN ('text', 'ocr')),
  -- OCR words marked as unsure, and the mean confidence (0-100) of the pages read by OCR
  doubtful       int  NOT NULL DEFAULT 0,
  confidence     real NOT NULL DEFAULT 0,
  read_at        timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE catalog.notice_text;

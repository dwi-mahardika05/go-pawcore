-- +goose Up
CREATE TABLE locales (
    code       TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT FALSE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE
);
-- English is the source language of every text; Indonesian is what visitors get by default.
INSERT INTO locales (code, name, active, is_default) VALUES
    ('en', 'English', TRUE, FALSE),
    ('id', 'Bahasa Indonesia', TRUE, TRUE);

CREATE TABLE translations (
    scope     TEXT NOT NULL CHECK (scope IN ('admin', 'landing')),
    locale    TEXT NOT NULL REFERENCES locales (code) ON DELETE CASCADE,
    key       TEXT NOT NULL,
    value     TEXT NOT NULL,
    is_manual BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (scope, locale, key)
);

CREATE TABLE translator_config (
    id            INT PRIMARY KEY CHECK (id = 1),
    url           TEXT NOT NULL,
    headers       TEXT NOT NULL,
    body          TEXT NOT NULL,
    response_path TEXT NOT NULL,
    api_key       TEXT NOT NULL DEFAULT ''
);
INSERT INTO translator_config (id, url, headers, body, response_path) VALUES (
    1,
    'https://api-free.deepl.com/v2/translate',
    '{"Authorization":"DeepL-Auth-Key {{api_key}}"}',
    '{"text":["{{text}}"],"source_lang":"{{source}}","target_lang":"{{target}}"}',
    'translations.0.text'
);

-- +goose Down
DROP TABLE IF EXISTS translator_config, translations, locales;

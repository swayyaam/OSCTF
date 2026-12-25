-- +goose Up

-- Site-wide customization an admin edits at runtime. Exactly one row, created here. An empty
-- string means "use the built-in default"; NULL means "use the value from the environment", so
-- an upgraded deployment behaves exactly as before until an admin changes something.
CREATE TABLE site_settings (
    singleton         boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    name              text NOT NULL DEFAULT '',
    logo              text NOT NULL DEFAULT '',
    accent_color      text NOT NULL DEFAULT '',
    default_theme     text NOT NULL DEFAULT 'system' CHECK (default_theme IN ('system', 'light', 'dark')),
    home_content      text NOT NULL DEFAULT '',
    footer_text       text NOT NULL DEFAULT '',
    registration_open boolean,
    team_max_size     integer CHECK (team_max_size BETWEEN 1 AND 100),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
INSERT INTO site_settings DEFAULT VALUES;

-- +goose Down
DROP TABLE site_settings;

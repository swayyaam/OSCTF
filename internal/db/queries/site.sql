-- name: GetSiteSettings :one
SELECT * FROM site_settings;

-- name: UpdateSiteSettings :one
UPDATE site_settings SET
    name              = coalesce(sqlc.narg('name'), name),
    logo              = coalesce(sqlc.narg('logo'), logo),
    accent_color      = coalesce(sqlc.narg('accent_color'), accent_color),
    default_theme     = coalesce(sqlc.narg('default_theme'), default_theme),
    home_content      = coalesce(sqlc.narg('home_content'), home_content),
    footer_text       = coalesce(sqlc.narg('footer_text'), footer_text),
    registration_open = coalesce(sqlc.narg('registration_open'), registration_open),
    team_max_size     = coalesce(sqlc.narg('team_max_size'), team_max_size),
    updated_at        = now()
RETURNING *;

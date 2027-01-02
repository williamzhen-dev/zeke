-- name: CreateArtist :one
INSERT INTO artists (name, email)
VALUES (@name, @email)
RETURNING *;

-- name: GetArtist :one
SELECT * FROM artists WHERE id = @id;

-- name: GetArtistByEmail :one
SELECT * FROM artists WHERE email = @email;

-- name: SetArtistPassword :exec
UPDATE artists SET password_hash = @password_hash::text WHERE id = @id;

-- name: GetUser :one
SELECT * FROM app_user WHERE id = $1;

-- name: GetUserByExternalID :one
SELECT * FROM app_user WHERE external_id = $1;

-- name: GetUserByEmail :one
SELECT * FROM app_user WHERE lower(email) = lower(@email::text);

-- name: UpsertUser :one
INSERT INTO app_user (external_id, email, name)
VALUES (@external_id, sqlc.narg('email'), sqlc.narg('name'))
ON CONFLICT (external_id) DO UPDATE SET email = EXCLUDED.email, name = EXCLUDED.name
RETURNING *;

-- name: CreateUser :one
INSERT INTO app_user (external_id, email, name, is_admin, active)
VALUES (@external_id, sqlc.narg('email'), sqlc.narg('name'), @is_admin, @active)
RETURNING *;

-- name: ListUsers :many
SELECT * FROM app_user
WHERE (sqlc.narg('kind')::user_kind IS NULL OR kind = sqlc.narg('kind'))
  AND (sqlc.narg('search')::text IS NULL
       OR position(lower(sqlc.narg('search')) in lower(coalesce(name, '') || ' ' || coalesce(email, ''))) > 0)
  AND (sqlc.narg('after')::text IS NULL OR id > sqlc.narg('after'))
ORDER BY id LIMIT sqlc.arg('limit');

-- name: SetPersonActive :one
UPDATE app_user SET active = @active WHERE id = @id AND kind = 'person' RETURNING *;

-- name: SetUserAdmin :one
UPDATE app_user SET is_admin = $2 WHERE id = $1 RETURNING *;

-- name: ListUserGroups :many
SELECT * FROM user_group ORDER BY name;

-- name: UpsertSSOGroup :one
INSERT INTO user_group (name, external_id) VALUES (@name, @external_id::text)
ON CONFLICT (external_id) DO UPDATE SET external_id = EXCLUDED.external_id
RETURNING *;

-- name: CreateUserGroup :one
INSERT INTO user_group (name, description) VALUES (@name, sqlc.narg('description')) RETURNING *;

-- name: AddGroupMember :exec
INSERT INTO user_group_member (group_id, user_id, source) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: RemoveSSOMemberships :exec
DELETE FROM user_group_member
WHERE user_id = $1 AND source = 'sso' AND NOT (group_id = ANY(@keep::text[]));

-- name: ListGroupsForUsers :many
SELECT m.user_id, sqlc.embed(g) FROM user_group_member m JOIN user_group g ON g.id = m.group_id
WHERE m.user_id = ANY(@ids::text[])
ORDER BY g.name, g.id;

-- name: ListUserGroupIDs :many
SELECT group_id FROM user_group_member WHERE user_id = $1 ORDER BY group_id;

-- name: HasGrants :one
-- Whether any of the principals holds a grant that has not expired, on anything.
SELECT EXISTS (
    SELECT 1 FROM permission_grant
    WHERE (user_id = ANY(@principals::text[]) OR group_id = ANY(@principals::text[]))
      AND (expires_at IS NULL OR expires_at > now())
);

-- name: ScopeLevel :one
SELECT level FROM permission_grant
WHERE scope = $1 AND scope_id = $2
  AND (user_id = ANY(@principals::text[]) OR group_id = ANY(@principals::text[]))
  AND (expires_at IS NULL OR expires_at > now())
ORDER BY level DESC LIMIT 1;

-- name: ProgramSeenViaProject :one
SELECT EXISTS (
    SELECT 1 FROM project p
    JOIN permission_grant g ON g.scope = 'project' AND g.scope_id = p.id
    WHERE p.program_id = $1
      AND (g.user_id = ANY(@principals::text[]) OR g.group_id = ANY(@principals::text[]))
      AND (g.expires_at IS NULL OR g.expires_at > now())
);



-- name: CreateGrant :one
INSERT INTO permission_grant (user_id, group_id, scope, scope_id, level, granted_by, expires_at)
VALUES (sqlc.narg('user_id'), sqlc.narg('group_id'), @scope, @scope_id, @level, sqlc.narg('granted_by'), sqlc.narg('expires_at'))
RETURNING *;

-- name: GetGrant :one
SELECT * FROM permission_grant WHERE id = $1;

-- name: DeleteGrant :execrows
DELETE FROM permission_grant WHERE id = $1;

-- name: ListGrants :many
SELECT * FROM permission_grant WHERE scope = $1 AND scope_id = $2 ORDER BY id;

-- name: DeleteExpiredGrants :many
DELETE FROM permission_grant WHERE expires_at <= now() RETURNING scope, scope_id;

-- name: AssetIDsInScope :many
SELECT a.id FROM asset a WHERE @scope::grant_scope = 'asset' AND a.id = @scope_id::text
UNION
SELECT ap.asset_id FROM asset_project ap WHERE @scope::grant_scope = 'project' AND ap.project_id = @scope_id::text
UNION
SELECT ap.asset_id FROM asset_project ap JOIN project p ON p.id = ap.project_id
WHERE @scope::grant_scope = 'program' AND p.program_id = @scope_id::text;

-- name: DeleteAssetAccess :exec
DELETE FROM asset_access WHERE asset_id = ANY(@asset_ids::text[]);

-- name: InsertAssetAccess :exec
-- One row per level, with the latest time a grant of that level ends (NULL: never). Readers
-- take the highest level that has not ended, so when a higher grant expires a lower one that
-- is still valid counts again without a refresh.
INSERT INTO asset_access (principal_id, asset_id, level, expires_at)
SELECT s.principal_id, s.asset_id, s.level,
       CASE WHEN bool_or(s.expires_at IS NULL) THEN NULL ELSE max(s.expires_at) END
FROM (
    SELECT coalesce(g.user_id, g.group_id) AS principal_id, g.scope_id AS asset_id, g.level, g.expires_at
    FROM permission_grant g
    WHERE g.scope = 'asset' AND g.scope_id = ANY(@asset_ids::text[])
    UNION ALL
    SELECT coalesce(g.user_id, g.group_id), ap.asset_id, g.level, g.expires_at
    FROM asset_project ap
    JOIN permission_grant g ON g.scope = 'project' AND g.scope_id = ap.project_id
    WHERE ap.asset_id = ANY(@asset_ids::text[])
    UNION ALL
    SELECT coalesce(g.user_id, g.group_id), ap.asset_id, g.level, g.expires_at
    FROM asset_project ap
    JOIN project p ON p.id = ap.project_id
    JOIN permission_grant g ON g.scope = 'program' AND g.scope_id = p.program_id
    WHERE ap.asset_id = ANY(@asset_ids::text[])
) s
WHERE s.expires_at IS NULL OR s.expires_at > now()
GROUP BY s.principal_id, s.asset_id, s.level;

-- Every read of asset_access must check expires_at: the sweeper only tidies up, it is not
-- what ends access.

-- name: AssetLevels :many
SELECT asset_id, max(level)::permission_level AS level FROM asset_access
WHERE asset_id = ANY(@asset_ids::text[]) AND principal_id = ANY(@principals::text[])
  AND (expires_at IS NULL OR expires_at > now())
GROUP BY asset_id;

-- name: FileLevels :many
SELECT rf.file_id, max(aa.level)::permission_level AS level FROM rendition_file rf
JOIN rendition r ON r.id = rf.rendition_id
JOIN asset_version v ON v.id = r.version_id
JOIN asset_access aa ON aa.asset_id = v.asset_id
WHERE rf.file_id = ANY(@file_ids::text[]) AND aa.principal_id = ANY(@principals::text[])
  AND (aa.expires_at IS NULL OR aa.expires_at > now())
GROUP BY rf.file_id;

-- name: CreateServiceAccount :one
INSERT INTO app_user (external_id, name, is_admin, kind)
VALUES (@external_id, @name::text, @is_admin, 'service')
RETURNING *;

-- name: ListServiceAccounts :many
SELECT * FROM app_user WHERE kind = 'service' ORDER BY name;

-- name: SetServiceAccountActive :one
UPDATE app_user SET active = @active WHERE id = @id AND kind = 'service' RETURNING *;

-- name: GetServiceAccountByName :one
SELECT * FROM app_user WHERE kind = 'service' AND name = @name::text;

-- name: BindServiceAccount :one
-- The first sign-in of a service account that was created by name: from here on it is found
-- by the subject of its token.
UPDATE app_user SET external_id = @external_id
WHERE external_id = @pending AND kind = 'service'
RETURNING *;

-- name: MakeServiceAccount :one
UPDATE app_user SET kind = 'service', name = @name::text, is_admin = @is_admin
WHERE id = @id AND kind = 'person'
RETURNING *;

-- name: ListGrantsForUsers :many
-- Each user's grants that have not expired: their own, and those of their groups.
SELECT m.user_id, sqlc.embed(g) FROM (
    SELECT u.id AS user_id, NULL::text AS group_id FROM app_user u WHERE u.id = ANY(@ids::text[])
    UNION ALL
    SELECT gm.user_id, gm.group_id FROM user_group_member gm WHERE gm.user_id = ANY(@ids::text[])
) m
JOIN permission_grant g ON (m.group_id IS NULL AND g.user_id = m.user_id) OR g.group_id = m.group_id
WHERE g.expires_at IS NULL OR g.expires_at > now()
ORDER BY g.scope, g.granted_at, g.id;

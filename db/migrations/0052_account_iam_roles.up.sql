INSERT INTO roles (code)
VALUES
    ('platform_system_superadmin'),
    ('platform_system_admin'),
    ('platform_user'),
    ('platform_viewer'),
    ('platform_contractor'),
    ('tenant_user'),
    ('tenant_viewer'),
    ('tenant_contractor')
ON CONFLICT (code) DO NOTHING;

INSERT INTO user_roles (
    user_id,
    role_id
)
SELECT
    ur.user_id,
    platform_role.id
FROM user_roles ur
JOIN roles legacy_role ON legacy_role.id = ur.role_id
JOIN roles platform_role ON platform_role.code = 'platform_system_admin'
WHERE legacy_role.code = 'tenant_admin'
ON CONFLICT (user_id, role_id) DO NOTHING;

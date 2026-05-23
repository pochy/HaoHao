DELETE FROM roles
WHERE code IN (
    'platform_system_superadmin',
    'platform_system_admin',
    'platform_user',
    'platform_viewer',
    'platform_contractor',
    'tenant_user',
    'tenant_viewer',
    'tenant_contractor'
);

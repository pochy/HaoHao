ALTER TABLE support_access_sessions
    DROP CONSTRAINT IF EXISTS support_access_sessions_operation_scope_check;

ALTER TABLE support_access_sessions
    DROP COLUMN IF EXISTS operation_scope;

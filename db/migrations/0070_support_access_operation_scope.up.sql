ALTER TABLE support_access_sessions
    ADD COLUMN operation_scope text NOT NULL DEFAULT 'general_support';

ALTER TABLE support_access_sessions
    ADD CONSTRAINT support_access_sessions_operation_scope_check
    CHECK (btrim(operation_scope) <> '');

DROP INDEX IF EXISTS iam_group_join_requests_requester_idx;
DROP INDEX IF EXISTS iam_group_join_requests_group_status_idx;
DROP INDEX IF EXISTS iam_group_join_requests_tenant_status_idx;
DROP INDEX IF EXISTS iam_group_join_requests_pending_user_group_key;
DROP INDEX IF EXISTS iam_group_join_requests_public_id_key;

DROP TABLE IF EXISTS iam_group_join_requests;

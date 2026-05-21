# 2026-05-21 Drive / Data Pipeline / LLM Preview Retrospective

## Summary

This session fixed several assumptions that were wrong in practice:

- `tenant_admin` is not just a tenant member. It must be able to read and write every file, folder, data pipeline, and pipeline output in its tenant, regardless of OpenFGA resource tuples.
- Sample data must be visible and useful to the intended tenant users. A sample script that creates rows under `tenant_id = acme` but only grants the uploader access is not a useful tenant sample.
- Data Pipeline asynchronous run jobs and preview APIs must not stampede ClickHouse or local LLM runtimes. Queueing and reuse are part of the runtime contract.
- `llm_extract_fields` preview is expensive. Re-running the LLM from step 3 every time the user previews steps 4, 5, or 6 is a bug in the editing experience.

## Incidents And Fixes

### Drive visibility and tenant admin access

Problem:

- `scripts/create-llm-extract-fields-pipeline-samples.mjs` created Drive files in the `acme` tenant, but only the uploader had file-level access.
- `acme-admin@example.com` and `account-smoke-20260521@example.com` could not see the sample files or open direct file URLs, even though they are `tenant_admin`.

Fix:

- The sample script now shares generated files with active tenant members by default.
- Drive authorization now treats `tenant_admin` as an in-tenant admin bypass for file/folder view, download, edit, delete, restore, share, and list filtering.

Rule to remember:

- Do not explain `tenant_admin` denial as "OpenFGA did not grant can_view". That is the wrong model for HaoHao.
- For HaoHao, `tenant_admin` can use all features and read/write all files and pipelines inside the tenant. Resource upload/share tuples do not restrict tenant admin access.

### Embedding runtime configuration

Problem:

- Local search indexing failed with `connect: connection refused` for `http://127.0.0.1:7997/v1/embeddings`.
- The Infinity embedding runtime was not running, and the `acme` tenant setting still pointed at the wrong runtime/model shape.

Fix:

- Started Infinity through the `openwebui` compose profile.
- Verified `/models` and `/embeddings`.
- Updated `acme` tenant settings to use `embeddingRuntime = infinity` and model `cl-nagoya/ruri-v3-310m`.

Rule to remember:

- When embedding calls fail, verify the runtime process and tenant runtime settings before debugging vector code.

### Outbox run queue and ClickHouse query limit

Problem:

- Data Pipeline runs failed with ClickHouse `Too many simultaneous queries. Maximum: 4`.
- A `processing` outbox event could remain stuck after a worker/backend interruption, so it was not automatically retried.

Fix:

- Data Pipeline run execution now acquires a tenant-scoped Postgres advisory lock before doing run materialization.
- Outbox claiming now reclaims stale `processing` events after the lock timeout window.

Rule to remember:

- The JOB system is expected to wait. It must not let multiple expensive pipeline executions for the same tenant hit ClickHouse at once.
- A stuck `processing` outbox event is a reliability bug, not just dirty local state.

### Preview queueing and cache reuse

Problem:

- Clicking `3. LLM extracts invoice fields` and then `4. Gate llm_confidence >= 0.8` started concurrent LLM requests.
- Even after queueing was added, previewing steps `3 -> 4 -> 5 -> 6` re-ran step 3 every time.

Fix:

- Pipeline preview now uses the same tenant-scoped advisory lock as run execution.
- Hybrid preview has a backend cache keyed by tenant, actor, full graph, Drive source file fingerprint, and OCR/LLM policy hash.
- Successful materialized node tables are reused across later previews of downstream or upstream selected nodes within the TTL.

Expected behavior:

```text
Preview 3:
  materialize input, extract_text, llm_extract_fields
  call LLM once

Preview 4:
  reuse cached llm_extract_fields
  materialize confidence_gate only

Preview 5:
  reuse cached confidence_gate
  materialize human_review only

Preview 6:
  reuse cached human_review
  materialize output only

Preview 4 after preview 6:
  return cached confidence_gate table immediately
```

Verified local behavior:

- Sequential `3 -> 4 -> 5 -> 6 -> 4`:
  - step 3 took about 20 seconds.
  - steps 4, 5, 6, and repeated 4 returned in tens of milliseconds.
- Cold-cache concurrent preview of steps 3 and 4:
  - total wall time was about one LLM call, not two.

Rule to remember:

- Frontend per-node preview cache is not enough. Cross-node reuse for expensive materialization belongs in backend because multiple users, tabs, and direct API callers can trigger preview.

## Practical Debugging Checklist

When a Drive/Data Pipeline issue looks confusing, check in this order:

1. Confirm tenant and role. If the actor is `tenant_admin`, resource-level OpenFGA denial should not block tenant resources.
2. Confirm DB row existence and tenant ownership.
3. Confirm API behavior as the target user, not only as the uploader.
4. For pipeline preview/run, inspect ClickHouse query limit errors and outbox state.
5. Check whether a `processing` outbox event is stale.
6. For LLM/embedding failures, verify the local runtime process and tenant runtime settings.
7. For repeated preview latency, check whether backend preview cache keys are stable across selected nodes.


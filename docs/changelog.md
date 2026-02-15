# Changelog and Versioning Policy

## Versioning Strategy (SemVer)

This project follows SemVer:
- `MAJOR`: incompatible API/behavior changes.
- `MINOR`: backward-compatible features.
- `PATCH`: backward-compatible fixes.

Current release process recommendation:
1. Tag releases as `vMAJOR.MINOR.PATCH`.
2. Update this file in each release PR.
3. Include migration notes for any behavior or config changes.

## Breaking Change Policy

A change is breaking if it modifies any of the following:
- Config keys, defaults, or validation semantics.
- Outbound webhook payload schema or required fields.
- Health/metrics endpoint behavior relied on by operators.
- SQLite schema compatibility without migration path.

Breaking changes must include:
- A `BREAKING CHANGES` section in release notes.
- Explicit migration steps.
- Rollback guidance.

## Migration Guides Between Versions

## Template: `vX.Y.Z` -> `vX.Y+1.0` (Minor)

1. Read release notes for new config keys.
2. Merge required updates into `config.yaml`.
3. Deploy new binary/container with existing DB mount.
4. Verify `/readyz` and webhook success rate.

## Template: `vX.Y.Z` -> `vX+1.0.0` (Major)

1. Backup `config.yaml` and SQLite DB.
2. Apply documented config/schema migration steps.
3. Deploy to staging and validate end-to-end delivery.
4. Promote to production with rollback window.

## Rollback Guidance

If migration fails:
1. Stop new instance.
2. Restore previous binary/image.
3. Restore previous config and DB backup if schema changed.
4. Validate `/healthz`, `/readyz`, and webhook delivery.

## Release Notes Structure

Use this structure for each release entry:

```markdown
## vX.Y.Z - YYYY-MM-DD

### Added
- ...

### Changed
- ...

### Fixed
- ...

### Breaking Changes
- ...

### Migration
- ...
```

## What to do if this fails

- If release behavior is unclear, pause rollout and add missing migration instructions before continuing.
- If SemVer classification is ambiguous, classify as breaking and treat as `MAJOR`.
- If rollback is needed, prefer image/config rollback first, then DB restore only when required.

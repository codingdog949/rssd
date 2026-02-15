# Changelog and Versioning Policy

## Versioning Strategy (SemVer)

本项目遵循 SemVer：
- `MAJOR`：不兼容 API/行为变更。
- `MINOR`：向后兼容的新功能。
- `PATCH`：向后兼容的问题修复。

当前建议发布流程：
1. 使用 `vMAJOR.MINOR.PATCH` 打标签。
2. 在每个发布 PR 中更新本文件。
3. 对任何行为或配置变更提供迁移说明。

## Breaking Change Policy

以下变更视为 breaking change：
- 配置键、默认值或校验语义变化。
- 出站 webhook payload 结构或必填字段变化。
- 运维依赖的健康/指标接口行为变化。
- SQLite schema 不兼容且无迁移路径。

breaking change 必须包含：
- 发布说明中的 `BREAKING CHANGES` 小节。
- 明确的迁移步骤。
- 回滚指南。

## Migration Guides Between Versions

## Template: `vX.Y.Z` -> `vX.Y+1.0` (Minor)

1. 阅读发布说明中的新增配置项。
2. 将必要更新合并到 `config.yaml`。
3. 使用原有 DB 挂载部署新二进制/容器。
4. 验证 `/readyz` 和 webhook 成功率。

## Template: `vX.Y.Z` -> `vX+1.0.0` (Major)

1. 备份 `config.yaml` 和 SQLite DB。
2. 按文档执行配置/schema 迁移步骤。
3. 在 staging 验证端到端投递。
4. 带回滚窗口发布到生产环境。

## Rollback Guidance

若迁移失败：
1. 停止新实例。
2. 恢复旧二进制/镜像。
3. 若 schema 发生变化，恢复旧配置和 DB 备份。
4. 验证 `/healthz`、`/readyz` 与 webhook 投递。

## Release Notes Structure

每个版本建议使用以下结构：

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

- 若发布行为定义不清，先暂停发布，补齐迁移说明再继续。
- 若 SemVer 分级存在争议，按 breaking change 处理并提升为 `MAJOR`。
- 若需要回滚，优先回滚镜像与配置，仅在必要时回滚 DB。

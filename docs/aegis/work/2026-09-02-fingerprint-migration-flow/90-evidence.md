# 旧指纹显式迁移闭环 - Evidence

## EvidenceBundleDraft

- Artifact key: frontend-build-final
- Type: build
- Source: frontend: npm run build
- Summary: TypeScript 与 Vite 生产构建通过；仅有既有 browserslist/chunk-size 警告。
- Verifier: Codex fresh run 2026-09-02

## EvidenceBundleDraft

- Artifact key: full-suite-baseline-gaps
- Type: test
- Source: go test ./... and frontend npm test -- --run
- Summary: 全量套件仍因本任务未触碰的 RPA/RPA-assistant 既有失败而非零；Go 失败集中于 rpaassistant/validator/shared-rpa，Vitest 为 2 个 rpa-assistant 测试。
- Verifier: Codex observed run 2026-09-02

## EvidenceBundleDraft

- Artifact key: backend-migration-regression-final
- Type: test
- Source: go test ./backend/internal/transport/protoipc ./backend/internal/browser ./backend -count=1
- Summary: 相关三包全量回归通过，覆盖原始证据、分离值解析、Manager 确认、原子持久化、默认值不回灌和启动提示。
- Verifier: Codex fresh run after review fixes 2026-09-02

## EvidenceBundleDraft

- Artifact key: frontend-migration-unit
- Type: test
- Source: frontend: npm test -- --run src/modules/browser/utils/fingerprintMigrationUi.test.ts
- Summary: 迁移按钮显示、旧指纹编辑禁用和保存失败按钮替换的纯 UI 状态测试通过。
- Verifier: Codex fresh run 2026-09-02

package database

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

// DB 数据库连接
type DB struct {
	conn *sql.DB
}

// migration 单个版本迁移
type migration struct {
	version int    // 版本号，单调递增，永不修改
	desc    string // 描述，便于日志追踪
	stmts   []string
}

// migrations 所有版本迁移，按 version 升序排列
// 规则：
//   - 只能追加新版本，绝对不能修改已有版本
//   - version 从 1 开始，每次发布新版本时递增
//   - 每个 version 对应一批幂等的 DDL 语句
var migrations = []migration{
	{
		version: 1,
		desc:    "初始化核心表结构",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS launch_codes (
				profile_id TEXT PRIMARY KEY,
				code       TEXT NOT NULL UNIQUE,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_launch_codes_code ON launch_codes(code)`,

			`CREATE TABLE IF NOT EXISTS browser_profiles (
				profile_id       TEXT PRIMARY KEY,
				profile_name     TEXT NOT NULL,
				user_data_dir    TEXT NOT NULL DEFAULT '',
				core_id          TEXT NOT NULL DEFAULT '',
				fingerprint_args TEXT NOT NULL DEFAULT '[]',
				proxy_id         TEXT NOT NULL DEFAULT '',
				proxy_config     TEXT NOT NULL DEFAULT '',
				launch_args      TEXT NOT NULL DEFAULT '[]',
				tags             TEXT NOT NULL DEFAULT '[]',
				keywords         TEXT NOT NULL DEFAULT '[]',
				created_at       DATETIME NOT NULL,
				updated_at       DATETIME NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_profiles_created_at ON browser_profiles(created_at)`,

			`CREATE TABLE IF NOT EXISTS browser_proxies (
				proxy_id     TEXT PRIMARY KEY,
				proxy_name   TEXT NOT NULL,
				proxy_config TEXT NOT NULL,
				dns_servers  TEXT NOT NULL DEFAULT '',
				sort_order   INTEGER NOT NULL DEFAULT 0,
				created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,

			`CREATE TABLE IF NOT EXISTS browser_cores (
				core_id    TEXT PRIMARY KEY,
				core_name  TEXT NOT NULL,
				core_path  TEXT NOT NULL,
				is_default INTEGER NOT NULL DEFAULT 0,
				sort_order INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,

			`CREATE TABLE IF NOT EXISTS browser_bookmarks (
				id         INTEGER PRIMARY KEY AUTOINCREMENT,
				name       TEXT NOT NULL,
				url        TEXT NOT NULL UNIQUE,
				sort_order INTEGER NOT NULL DEFAULT 0
			)`,
		},
	},
	{
		version: 2,
		desc:    "添加实例分组支持",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS browser_groups (
				group_id   TEXT PRIMARY KEY,
				group_name TEXT NOT NULL,
				parent_id  TEXT DEFAULT '',
				sort_order INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_groups_parent_id ON browser_groups(parent_id)`,
			`ALTER TABLE browser_profiles ADD COLUMN group_id TEXT DEFAULT ''`,
		},
	},
	{
		version: 3,
		desc:    "代理表添加分组和测速字段",
		stmts: []string{
			`ALTER TABLE browser_proxies ADD COLUMN group_name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_proxies ADD COLUMN last_latency_ms INTEGER NOT NULL DEFAULT -1`,
			`ALTER TABLE browser_proxies ADD COLUMN last_test_ok INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_proxies ADD COLUMN last_tested_at TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 4,
		desc:    "代理表添加 IP 健康结果字段",
		stmts: []string{
			`ALTER TABLE browser_proxies ADD COLUMN last_ip_health_json TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 5,
		desc:    "代理表添加 URL 来源与自动刷新字段",
		stmts: []string{
			`ALTER TABLE browser_proxies ADD COLUMN source_id TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_proxies ADD COLUMN source_url TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_proxies ADD COLUMN source_name_prefix TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_proxies ADD COLUMN source_auto_refresh INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_proxies ADD COLUMN source_refresh_interval_m INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_proxies ADD COLUMN source_last_refresh_at TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 6,
		desc:    "实例表添加代理绑定快照字段",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN proxy_bind_source_id TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_profiles ADD COLUMN proxy_bind_source_url TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_profiles ADD COLUMN proxy_bind_name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_profiles ADD COLUMN proxy_bind_updated_at TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 7,
		desc:    "实例表添加代理自动切换字段",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_enabled INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_group_name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_interval_m INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_last_proxy_id TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 8,
		desc:    "实例表添加代理切换模式字段",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_mode TEXT NOT NULL DEFAULT 'interval'`,
		},
	},
	{
		version: 9,
		desc:    "添加浏览器插件管理表",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS browser_extensions (
				extension_id     TEXT PRIMARY KEY,
				name             TEXT NOT NULL DEFAULT '',
				version          TEXT NOT NULL DEFAULT '',
				manifest_version INTEGER NOT NULL DEFAULT 0,
				description      TEXT NOT NULL DEFAULT '',
				source_type      TEXT NOT NULL DEFAULT '',
				source_url       TEXT NOT NULL DEFAULT '',
				install_dir      TEXT NOT NULL DEFAULT '',
				package_path     TEXT NOT NULL DEFAULT '',
				manifest_json    TEXT NOT NULL DEFAULT '',
				created_at       TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at       TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_extensions_updated_at ON browser_extensions(updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_extensions_source_type ON browser_extensions(source_type)`,
			`CREATE TABLE IF NOT EXISTS browser_profile_extensions (
				id            INTEGER PRIMARY KEY AUTOINCREMENT,
				profile_id    TEXT NOT NULL,
				extension_id  TEXT NOT NULL,
				mode          TEXT NOT NULL DEFAULT 'shared',
				enabled       INTEGER NOT NULL DEFAULT 1,
				exclusive_dir TEXT NOT NULL DEFAULT '',
				created_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE(profile_id, extension_id),
				FOREIGN KEY(extension_id) REFERENCES browser_extensions(extension_id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_profile_extensions_profile_id ON browser_profile_extensions(profile_id)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_profile_extensions_extension_id ON browser_profile_extensions(extension_id)`,
		},
	},
	{
		version: 10,
		desc:    "扩展插件添加自动绑定配置",
		stmts: []string{
			`ALTER TABLE browser_extensions ADD COLUMN auto_bind_enabled INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_extensions ADD COLUMN auto_bind_mode TEXT NOT NULL DEFAULT 'shared'`,
			`CREATE INDEX IF NOT EXISTS idx_browser_extensions_auto_bind ON browser_extensions(auto_bind_enabled)`,
		},
	},
	{
		version: 11,
		desc:    "代理订阅添加刷新筛选策略",
		stmts: []string{
			`ALTER TABLE browser_proxies ADD COLUMN source_filter_json TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 12,
		desc:    "实例表添加代理自动切换按分组轮换开关",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_rotate_by_group INTEGER NOT NULL DEFAULT 0`,
		},
	},
	{
		version: 13,
		desc:    "添加 RPA 工作流与任务表",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_workflows (
				workflow_id     TEXT PRIMARY KEY,
				name            TEXT NOT NULL DEFAULT '',
				remark          TEXT NOT NULL DEFAULT '',
				definition_json TEXT NOT NULL DEFAULT '{}',
				created_at      TEXT NOT NULL,
				updated_at      TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_workflows_updated_at ON rpa_workflows(updated_at)`,
			`CREATE TABLE IF NOT EXISTS rpa_tasks (
				task_id           TEXT PRIMARY KEY,
				task_name         TEXT NOT NULL,
				workflow_id       TEXT NOT NULL,
				remark            TEXT NOT NULL DEFAULT '',
				task_type         TEXT NOT NULL,
				start_time        TEXT NOT NULL DEFAULT '',
				status            TEXT NOT NULL DEFAULT 'pending',
				enabled           INTEGER NOT NULL DEFAULT 1,
				instance_run_mode TEXT NOT NULL DEFAULT 'sequential',
				interval_value    INTEGER NOT NULL DEFAULT 10,
				interval_unit     TEXT NOT NULL DEFAULT 'minute',
				last_run_at       TEXT NOT NULL DEFAULT '',
				run_count         INTEGER NOT NULL DEFAULT 0,
				created_at        TEXT NOT NULL,
				updated_at        TEXT NOT NULL,
				FOREIGN KEY(workflow_id) REFERENCES rpa_workflows(workflow_id) ON DELETE RESTRICT
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_tasks_workflow_id ON rpa_tasks(workflow_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_tasks_updated_at ON rpa_tasks(updated_at)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_tasks_enabled ON rpa_tasks(enabled)`,
			`CREATE TABLE IF NOT EXISTS rpa_task_instances (
				id         INTEGER PRIMARY KEY AUTOINCREMENT,
				task_id    TEXT NOT NULL,
				profile_id TEXT NOT NULL,
				sort_order INTEGER NOT NULL DEFAULT 0,
				created_at TEXT NOT NULL,
				UNIQUE(task_id, profile_id),
				FOREIGN KEY(task_id) REFERENCES rpa_tasks(task_id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_task_instances_task_id ON rpa_task_instances(task_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_task_instances_profile_id ON rpa_task_instances(profile_id)`,
		},
	},
	{
		version: 14,
		desc:    "添加 RPA 运行记录表",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_runs (
				run_id            TEXT PRIMARY KEY,
				task_id           TEXT NOT NULL,
				task_name         TEXT NOT NULL DEFAULT '',
				workflow_id       TEXT NOT NULL DEFAULT '',
				trigger_type      TEXT NOT NULL DEFAULT 'manual',
				instance_run_mode TEXT NOT NULL DEFAULT 'sequential',
				status            TEXT NOT NULL DEFAULT 'running',
				started_at        TEXT NOT NULL DEFAULT '',
				ended_at          TEXT NOT NULL DEFAULT '',
				duration_ms       INTEGER NOT NULL DEFAULT 0,
				error             TEXT NOT NULL DEFAULT '',
				created_at        TEXT NOT NULL,
				FOREIGN KEY(task_id) REFERENCES rpa_tasks(task_id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_runs_task_id ON rpa_runs(task_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_runs_created_at ON rpa_runs(created_at)`,
			`CREATE TABLE IF NOT EXISTS rpa_run_instances (
				run_instance_id TEXT PRIMARY KEY,
				run_id          TEXT NOT NULL,
				profile_id      TEXT NOT NULL,
				sort_order      INTEGER NOT NULL DEFAULT 0,
				status          TEXT NOT NULL DEFAULT 'running',
				started_at      TEXT NOT NULL DEFAULT '',
				ended_at        TEXT NOT NULL DEFAULT '',
				duration_ms     INTEGER NOT NULL DEFAULT 0,
				error           TEXT NOT NULL DEFAULT '',
				created_at      TEXT NOT NULL,
				FOREIGN KEY(run_id) REFERENCES rpa_runs(run_id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_run_instances_run_id ON rpa_run_instances(run_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_run_instances_profile_id ON rpa_run_instances(profile_id)`,
		},
	},
	{
		version: 15,
		desc:    "添加 RPA Designer 运行历史与存储快照",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_designer_runs (
				run_id       TEXT PRIMARY KEY,
				workflow_id  TEXT NOT NULL DEFAULT '',
				run_mode     TEXT NOT NULL DEFAULT 'workflow',
				start_node_id TEXT NOT NULL DEFAULT '',
				profile_id   TEXT NOT NULL DEFAULT '',
				target_url   TEXT NOT NULL DEFAULT '',
				status       TEXT NOT NULL DEFAULT 'running',
				started_at   TEXT NOT NULL DEFAULT '',
				ended_at     TEXT NOT NULL DEFAULT '',
				duration_ms  INTEGER NOT NULL DEFAULT 0,
				error        TEXT NOT NULL DEFAULT '',
				result_json  TEXT NOT NULL DEFAULT '{}',
				storage_json TEXT NOT NULL DEFAULT '{}',
				created_at   TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_runs_workflow_id ON rpa_designer_runs(workflow_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_runs_created_at ON rpa_designer_runs(created_at)`,
			`CREATE TABLE IF NOT EXISTS rpa_designer_storage (
				workflow_id  TEXT PRIMARY KEY,
				storage_json TEXT NOT NULL DEFAULT '{}',
				updated_run_id TEXT NOT NULL DEFAULT '',
				updated_at   TEXT NOT NULL DEFAULT ''
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_storage_updated_at ON rpa_designer_storage(updated_at)`,
		},
	},
	{
		version: 16,
		desc:    "添加 RPA Designer 存储版本记录",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_designer_storage_versions (
				version_id   TEXT PRIMARY KEY,
				workflow_id  TEXT NOT NULL DEFAULT '',
				source       TEXT NOT NULL DEFAULT 'manual',
				source_id    TEXT NOT NULL DEFAULT '',
				storage_json TEXT NOT NULL DEFAULT '{}',
				created_at   TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_storage_versions_workflow_id ON rpa_designer_storage_versions(workflow_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_storage_versions_created_at ON rpa_designer_storage_versions(created_at)`,
		},
	},
	{
		version: 17,
		desc:    "添加 RPA Designer 设置",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_designer_settings (
				workflow_id   TEXT PRIMARY KEY,
				settings_json TEXT NOT NULL DEFAULT '{}',
				updated_at    TEXT NOT NULL DEFAULT ''
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_settings_updated_at ON rpa_designer_settings(updated_at)`,
		},
	},
	{
		version: 18,
		desc:    "添加 RPA Designer 包",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_designer_packages (
				package_id      TEXT PRIMARY KEY,
				workflow_id     TEXT NOT NULL DEFAULT '',
				name            TEXT NOT NULL DEFAULT '',
				description     TEXT NOT NULL DEFAULT '',
				package_type    TEXT NOT NULL DEFAULT 'workflow-fragment',
				definition_json TEXT NOT NULL DEFAULT '{}',
				created_at      TEXT NOT NULL,
				updated_at      TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_packages_workflow_id ON rpa_designer_packages(workflow_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_packages_updated_at ON rpa_designer_packages(updated_at)`,
		},
	},
	{
		version: 19,
		desc:    "添加 RPA Designer 计划",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_designer_plans (
				plan_id      TEXT PRIMARY KEY,
				workflow_id  TEXT NOT NULL DEFAULT '',
				name         TEXT NOT NULL DEFAULT '',
				description  TEXT NOT NULL DEFAULT '',
				plan_status  TEXT NOT NULL DEFAULT 'draft',
				trigger_type TEXT NOT NULL DEFAULT 'interval',
				trigger_json TEXT NOT NULL DEFAULT '{}',
				created_at   TEXT NOT NULL,
				updated_at   TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_plans_workflow_id ON rpa_designer_plans(workflow_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_plans_updated_at ON rpa_designer_plans(updated_at)`,
		},
	},
	{
		version: 20,
		desc:    "添加 RPA Designer 工作流版本",
		stmts: []string{
			`CREATE TABLE IF NOT EXISTS rpa_designer_workflow_versions (
				version_id        TEXT PRIMARY KEY,
				workflow_id       TEXT NOT NULL DEFAULT '',
				version_no        INTEGER NOT NULL DEFAULT 1,
				name              TEXT NOT NULL DEFAULT '',
				remark            TEXT NOT NULL DEFAULT '',
				status            TEXT NOT NULL DEFAULT 'draft',
				definition_json   TEXT NOT NULL DEFAULT '{}',
				source_version_id TEXT NOT NULL DEFAULT '',
				created_at        TEXT NOT NULL,
				UNIQUE(workflow_id, version_no),
				FOREIGN KEY(workflow_id) REFERENCES rpa_workflows(workflow_id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_workflow_versions_workflow_id ON rpa_designer_workflow_versions(workflow_id)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_workflow_versions_created_at ON rpa_designer_workflow_versions(created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_designer_workflow_versions_status ON rpa_designer_workflow_versions(status)`,
		},
	},
	{
		version: 21,
		desc:    "添加 RPA 调度观测状态与运行实例 Designer 关联",
		stmts: []string{
			`ALTER TABLE rpa_run_instances ADD COLUMN designer_run_id TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE rpa_run_instances ADD COLUMN designer_status TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE rpa_run_instances ADD COLUMN designer_step_count INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE rpa_run_instances ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_run_instances_designer_run_id ON rpa_run_instances(designer_run_id)`,
			`CREATE TABLE IF NOT EXISTS rpa_scheduler_states (
				target_type       TEXT NOT NULL,
				target_id         TEXT NOT NULL,
				next_run_at       TEXT NOT NULL DEFAULT '',
				running           INTEGER NOT NULL DEFAULT 0,
				last_started_at   TEXT NOT NULL DEFAULT '',
				last_finished_at  TEXT NOT NULL DEFAULT '',
				last_error        TEXT NOT NULL DEFAULT '',
				last_error_at     TEXT NOT NULL DEFAULT '',
				retry_count       INTEGER NOT NULL DEFAULT 0,
				last_run_id       TEXT NOT NULL DEFAULT '',
				last_schedule_key TEXT NOT NULL DEFAULT '',
				updated_at        TEXT NOT NULL,
				PRIMARY KEY(target_type, target_id)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_scheduler_states_next_run_at ON rpa_scheduler_states(next_run_at)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_scheduler_states_running ON rpa_scheduler_states(running)`,
			`CREATE TABLE IF NOT EXISTS rpa_scheduler_policy (
				policy_id                    TEXT PRIMARY KEY,
				max_concurrent_tasks         INTEGER NOT NULL DEFAULT 2,
				max_concurrent_plans         INTEGER NOT NULL DEFAULT 2,
				max_retry_count              INTEGER NOT NULL DEFAULT 1,
				retry_backoff_seconds        INTEGER NOT NULL DEFAULT 30,
				missed_window_grace_seconds  INTEGER NOT NULL DEFAULT 300,
				compensate_missed_windows    INTEGER NOT NULL DEFAULT 1,
				updated_at                   TEXT NOT NULL
			)`,
			`INSERT OR IGNORE INTO rpa_scheduler_policy
				(policy_id, max_concurrent_tasks, max_concurrent_plans, max_retry_count,
				 retry_backoff_seconds, missed_window_grace_seconds, compensate_missed_windows, updated_at)
			VALUES ('global', 2, 2, 1, 30, 300, 1, CURRENT_TIMESTAMP)`,
		},
	},
	{
		version: 22,
		desc:    "添加代理路由配置与实例路由绑定",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN proxy_route_id TEXT NOT NULL DEFAULT ''`,
			`CREATE TABLE IF NOT EXISTS browser_proxy_routes (
				route_id            TEXT PRIMARY KEY,
				route_name          TEXT NOT NULL,
				enabled             INTEGER NOT NULL DEFAULT 1,
				default_target_type TEXT NOT NULL DEFAULT 'direct',
				default_proxy_id    TEXT NOT NULL DEFAULT '',
				default_country     TEXT NOT NULL DEFAULT '',
				rules_json          TEXT NOT NULL DEFAULT '[]',
				created_at          TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at          TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_proxy_routes_updated_at ON browser_proxy_routes(updated_at)`,
		},
	},
	{
		version: 23,
		desc:    "添加代理路由默认策略失效替换国家与地区",
		stmts: []string{
			`ALTER TABLE browser_proxy_routes ADD COLUMN default_fallback_country TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 24,
		desc:    "添加前置链式代理路由模式",
		stmts: []string{
			`ALTER TABLE browser_proxy_routes ADD COLUMN mode TEXT NOT NULL DEFAULT 'split'`,
			`ALTER TABLE browser_proxy_routes ADD COLUMN chain_json TEXT NOT NULL DEFAULT '{}'`,
		},
	},
	{
		version: 25,
		desc:    "添加链式检测策略、来源策略、隔离区与统一维护配置",
		stmts: []string{
			`ALTER TABLE browser_proxies ADD COLUMN probe_policy_json TEXT NOT NULL DEFAULT '{"mode":"inherit"}'`,
			`ALTER TABLE browser_proxies ADD COLUMN last_probe_meta_json TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_proxies ADD COLUMN allow_auto_probe_front INTEGER NOT NULL DEFAULT 1`,
			`CREATE TABLE IF NOT EXISTS browser_proxy_source_probe_policies (
				source_id         TEXT PRIMARY KEY,
				probe_policy_json TEXT NOT NULL DEFAULT '{"mode":"direct"}',
				fetch_policy_json TEXT NOT NULL DEFAULT '{"mode":"direct"}',
				source_meta_json  TEXT NOT NULL DEFAULT '',
				updated_at        TEXT NOT NULL DEFAULT ''
			)`,
			`ALTER TABLE browser_proxy_source_probe_policies ADD COLUMN source_meta_json TEXT NOT NULL DEFAULT ''`,
			`CREATE TABLE IF NOT EXISTS browser_proxy_source_quarantine (
				source_id       TEXT NOT NULL,
				node_key        TEXT NOT NULL,
				proxy_name      TEXT NOT NULL DEFAULT '',
				config_hash     TEXT NOT NULL DEFAULT '',
				reason          TEXT NOT NULL DEFAULT '',
				first_failed_at TEXT NOT NULL DEFAULT '',
				last_failed_at  TEXT NOT NULL DEFAULT '',
				retry_after     TEXT NOT NULL DEFAULT '',
				PRIMARY KEY (source_id, node_key)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_browser_proxy_source_quarantine_retry_after ON browser_proxy_source_quarantine(retry_after)`,
			`CREATE TABLE IF NOT EXISTS browser_proxy_maintenance_config (
				config_id  TEXT PRIMARY KEY,
				enabled    INTEGER NOT NULL DEFAULT 0,
				interval_m INTEGER NOT NULL DEFAULT 60,
				auto_delete INTEGER NOT NULL DEFAULT 1,
				updated_at TEXT NOT NULL DEFAULT ''
			)`,
			`INSERT OR IGNORE INTO browser_proxy_maintenance_config
				(config_id, enabled, interval_m, auto_delete, updated_at)
			 VALUES ('global', 0, 60, 1, CURRENT_TIMESTAMP)`,
		},
	},
	{
		version: 26,
		desc:    "代理池自动维护默认及最小周期调整为 60 分钟",
		stmts: []string{
			`UPDATE browser_proxy_maintenance_config SET interval_m=60 WHERE interval_m < 60`,
			`UPDATE browser_proxies SET source_refresh_interval_m=60 WHERE source_refresh_interval_m > 0 AND source_refresh_interval_m < 60`,
		},
	},
	{
		version: 27,
		desc:    "实例代理池切换保存完整轮换周期",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_used_proxy_ids TEXT NOT NULL DEFAULT '[]'`,
		},
	},
	{
		version: 28,
		desc:    "代理订阅保存资源显示名称",
		stmts: []string{
			`ALTER TABLE browser_proxies ADD COLUMN source_display_name TEXT NOT NULL DEFAULT ''`,
		},
	},
	{
		version: 29,
		desc:    "实例锁定与手动轮询固定节点",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN is_locked INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE browser_profiles ADD COLUMN auto_proxy_switch_fixed INTEGER NOT NULL DEFAULT 0`,
		},
	},
	{
		version: 30,
		desc:    "实例表添加结构化指纹契约 v2",
		stmts: []string{
			`ALTER TABLE browser_profiles ADD COLUMN fingerprint_intent_json TEXT NOT NULL DEFAULT '{}'`,
			`ALTER TABLE browser_profiles ADD COLUMN fingerprint_root_seed TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE browser_profiles ADD COLUMN fingerprint_legacy_snapshot TEXT NOT NULL DEFAULT '[]'`,
			`ALTER TABLE browser_profiles ADD COLUMN fingerprint_runtime_json TEXT NOT NULL DEFAULT '{}'`,
		},
	},
	{
		version: 31,
		desc:    "添加 RPA AI 接管运行记录、步骤、失败链与工具许可表",
		stmts: []string{`CREATE TABLE IF NOT EXISTS rpa_ai_agent_runs (
				run_id      TEXT PRIMARY KEY,
				workflow_id TEXT NOT NULL DEFAULT '',
				node_id     TEXT NOT NULL DEFAULT '',
				kind        TEXT NOT NULL DEFAULT 'node',
				objective   TEXT NOT NULL DEFAULT '',
				status      TEXT NOT NULL DEFAULT 'running',
				stop_reason TEXT NOT NULL DEFAULT '',
				summary     TEXT NOT NULL DEFAULT '',
				step_count  INTEGER NOT NULL DEFAULT 0,
				max_steps   INTEGER NOT NULL DEFAULT 0,
				duration_ms INTEGER NOT NULL DEFAULT 0,
				started_at  TEXT NOT NULL DEFAULT '',
				ended_at    TEXT NOT NULL DEFAULT '',
				created_at  TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_ai_agent_runs_workflow ON rpa_ai_agent_runs(workflow_id, created_at)`,
			`CREATE TABLE IF NOT EXISTS rpa_ai_agent_steps (
				id           INTEGER PRIMARY KEY AUTOINCREMENT,
				run_id       TEXT NOT NULL,
				step_index   INTEGER NOT NULL,
				tool         TEXT NOT NULL DEFAULT '',
				ok           INTEGER NOT NULL DEFAULT 0,
				summary      TEXT NOT NULL DEFAULT '',
				error        TEXT NOT NULL DEFAULT '',
				duration_ms  INTEGER NOT NULL DEFAULT 0,
				result_json  TEXT NOT NULL DEFAULT '{}',
				created_at   TEXT NOT NULL,
				UNIQUE(run_id, step_index),
				FOREIGN KEY(run_id) REFERENCES rpa_ai_agent_runs(run_id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_ai_agent_steps_run ON rpa_ai_agent_steps(run_id, step_index)`,
			`CREATE TABLE IF NOT EXISTS rpa_ai_failure_chains (
				id             INTEGER PRIMARY KEY AUTOINCREMENT,
				run_id         TEXT NOT NULL,
				workflow_id    TEXT NOT NULL DEFAULT '',
				node_id        TEXT NOT NULL DEFAULT '',
				node_type      TEXT NOT NULL DEFAULT '',
				classification TEXT NOT NULL DEFAULT '',
				bundle_json    TEXT NOT NULL DEFAULT '{}',
				outcome        TEXT NOT NULL DEFAULT '',
				summary        TEXT NOT NULL DEFAULT '',
				created_at     TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_ai_failure_chains_workflow ON rpa_ai_failure_chains(workflow_id, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_ai_failure_chains_run ON rpa_ai_failure_chains(run_id)`,
			`CREATE TABLE IF NOT EXISTS rpa_ai_tool_approvals (
				approval_id   TEXT PRIMARY KEY,
				run_id        TEXT NOT NULL DEFAULT '',
				node_id       TEXT NOT NULL DEFAULT '',
				tool          TEXT NOT NULL DEFAULT '',
				params_json   TEXT NOT NULL DEFAULT '{}',
				state         TEXT NOT NULL DEFAULT 'pending',
				issued_at     TEXT NOT NULL DEFAULT '',
				expires_at    TEXT NOT NULL DEFAULT '',
				decided_at    TEXT NOT NULL DEFAULT '',
				created_at    TEXT NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_rpa_ai_tool_approvals_run ON rpa_ai_tool_approvals(run_id)`,
		},
	},
	{
		version: 32,
		desc:    "AI Agent 步骤记录保存工具调用参数，用于轨迹固化",
		stmts: []string{
			`ALTER TABLE rpa_ai_agent_steps ADD COLUMN params_json TEXT NOT NULL DEFAULT '{}'`,
		},
	},
	{
		version: 33,
		desc:    "工作流表添加版本号列，保存时乐观并发控制",
		stmts: []string{
			`ALTER TABLE rpa_workflows ADD COLUMN revision INTEGER NOT NULL DEFAULT 0`,
		},
	},
	{
		version: 34,
		desc:    "任务表添加配置 JSON 列，支持任务级 AI 接管开关覆盖",
		stmts: []string{
			`ALTER TABLE rpa_tasks ADD COLUMN config_json TEXT NOT NULL DEFAULT '{}'`,
		},
	},
	{
		version: 35,
		desc:    "独立保存实际代理链路可用性",
		stmts: []string{
			`CREATE TABLE proxy_path_availability (path_key TEXT PRIMARY KEY, ok INTEGER NOT NULL, checked_at INTEGER NOT NULL)`,
			`CREATE TABLE proxy_path_preferences (scope_key TEXT PRIMARY KEY, path_key TEXT NOT NULL, checked_at INTEGER NOT NULL)`,
		},
	},
	{
		version: 36,
		desc:    "RPA 实例模板",
		stmts: []string{
			`ALTER TABLE rpa_runs ADD COLUMN instance_template_id TEXT NOT NULL DEFAULT ''`,
			`CREATE TABLE IF NOT EXISTS rpa_instance_templates (
				template_id TEXT PRIMARY KEY,
				name TEXT NOT NULL,
				remark TEXT NOT NULL DEFAULT '',
				profile_json TEXT NOT NULL,
				created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL
			)`,
		},
	},
	{
		version: 37,
		desc:    "RPA 多选实例模板及逐实例来源",
		stmts: []string{
			`ALTER TABLE rpa_run_instances ADD COLUMN instance_template_id TEXT NOT NULL DEFAULT ''`,
			`UPDATE rpa_run_instances SET instance_template_id = (
                SELECT instance_template_id FROM rpa_runs WHERE rpa_runs.run_id = rpa_run_instances.run_id
            ) WHERE instance_template_id = '' AND EXISTS (
                SELECT 1 FROM rpa_runs WHERE rpa_runs.run_id = rpa_run_instances.run_id AND rpa_runs.instance_template_id <> ''
            )`,
		},
	},
	// ── 新版本在此追加，格式：
	// {
	//     version: 4,
	//     desc:    "描述本次变更",
	//     stmts: []string{
	//         `ALTER TABLE xxx ADD COLUMN yyy TEXT NOT NULL DEFAULT ''`,
	//     },
	// },
}

// NewDB 创建新的数据库连接
func NewDB(dbPath string) (*DB, error) {
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}

	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)

	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	// WAL 模式：写不阻塞读
	if _, err := conn.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		return nil, fmt.Errorf("设置 WAL 模式失败: %w", err)
	}
	// 开启外键约束
	if _, err := conn.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		return nil, fmt.Errorf("开启外键约束失败: %w", err)
	}

	return &DB{conn: conn}, nil
}

// GetConn 获取数据库连接
func (db *DB) GetConn() *sql.DB {
	return db.conn
}

// Close 关闭数据库连接
func (db *DB) Close() error {
	if db.conn != nil {
		return db.conn.Close()
	}
	return nil
}

// Migrate 执行版本化迁移
// 原理：维护 schema_migrations 表记录已执行版本，每次启动只执行未执行的版本
func (db *DB) Migrate() error {
	// 确保版本记录表存在
	if _, err := db.conn.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			desc       TEXT NOT NULL DEFAULT '',
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		return fmt.Errorf("创建 schema_migrations 表失败: %w", err)
	}

	// 查询已执行的最大版本号
	var currentVersion int
	row := db.conn.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`)
	if err := row.Scan(&currentVersion); err != nil {
		return fmt.Errorf("查询当前 schema 版本失败: %w", err)
	}

	// 按版本顺序执行未执行的迁移
	for _, m := range migrations {
		if m.version <= currentVersion {
			continue // 已执行，跳过
		}

		// 每个版本在事务内执行，保证原子性
		if err := db.applyMigration(m); err != nil {
			return fmt.Errorf("迁移版本 %d (%s) 失败: %w", m.version, m.desc, err)
		}
	}

	if err := db.repairSchema(); err != nil {
		return fmt.Errorf("修复数据库结构失败: %w", err)
	}

	return nil
}

// applyMigration 在事务内执行单个版本的所有语句，并记录版本号
func (db *DB) applyMigration(m migration) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	for _, stmt := range m.stmts {
		if _, err := tx.Exec(stmt); err != nil {
			// ALTER TABLE 添加已存在列时忽略（兼容从旧版本直接升级的情况）
			if isColumnExistsError(err) {
				continue
			}
			return fmt.Errorf("执行语句失败 [%s]: %w", truncate(stmt, 60), err)
		}
	}

	// 记录版本号
	if _, err := tx.Exec(
		`INSERT INTO schema_migrations (version, desc) VALUES (?, ?)`,
		m.version, m.desc,
	); err != nil {
		return fmt.Errorf("记录迁移版本失败: %w", err)
	}

	return tx.Commit()
}

// repairSchema 重放所有幂等 DDL，修复 schema_migrations 记录与实际结构不一致的旧库。
func (db *DB) repairSchema() error {
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer tx.Rollback()

	for _, m := range migrations {
		for _, stmt := range m.stmts {
			if _, err := tx.Exec(stmt); err != nil {
				if isSchemaExistsError(err) {
					continue
				}
				return fmt.Errorf("执行修复语句失败 [%s]: %w", truncate(stmt, 60), err)
			}
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO schema_migrations (version, desc) VALUES (?, ?)`,
			m.version, m.desc,
		); err != nil {
			return fmt.Errorf("补齐迁移版本记录失败: %w", err)
		}
	}

	return tx.Commit()
}

// isColumnExistsError 检查是否是列已存在的错误（SQLite 错误信息）
func isColumnExistsError(err error) bool {
	return isSchemaExistsError(err)
}

func isSchemaExistsError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "duplicate column") || strings.Contains(s, "already exists")
}

// truncate 截断字符串用于日志展示
func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

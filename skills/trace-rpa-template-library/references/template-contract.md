# 模板图契约

权威数据源：`shared/rpa/workflow-templates.v1.json`。前端通过 `frontend/src/modules/browser/rpa/workflowTemplates.ts` 注入 runtime IDs；业务向导只按 logical ref 覆盖字段。

## WorkflowDefinition

```text
schemaVersion
nodes[]: id, type, label, x, y, config
edges[]: id, source, target, edgeType, label, pathStrategy
variables
settings: template, templateVersion, templateName
```

## 节点规则

- 用当前注册的稳定 `type`。
- 合并节点默认配置后再覆盖模板配置。
- label 描述业务角色，type 描述执行能力。
- description 写用户需要修改的内容和该节点在图中的作用。
- selector 占位必须可被结构自检识别，不能看似真实却无法运行。

## 边规则

- `normal`：普通顺序。
- `condition-true`：条件成立或循环继续。
- `condition-false`：条件不成立或循环结束。
- 循环必须有显式回边和结束出口。

## 数据规则

- 列表表格使用 `__table` / `__dataColumns`。
- 详情父子结果使用 `__detailResults`。
- 点击对象池使用 `__clickTargetPools`，每个模板使用稳定 poolId。
- SKU 当前结果使用 `__lastSkus`，详情基础字段使用 `__lastDetail`。
- 模板变量名应稳定、可读、可通过运行模板引用。

## 版本规则

- 改文案或默认视觉布局可保留版本。
- 改节点图、状态键、字段结构或导出结构时提升 `templateVersion`。
- 旧模板导入必须经过节点归一化；不要就地静默改变用户保存的业务含义。

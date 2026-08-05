# 内置模板模式

## 通用列表采集

```text
trigger -> element-scroll -> get-text(listCapture) -> export-data
```

适用于单页列表和懒加载列表。回填列表项、字段 selector 和导出列；持续滚动必须有空转、步数或超时保护。

## 电商列表到详情

```text
trigger -> switch-tab -> repeat-task
repeat-task 真 -> element-scroll -> get-text(list) -> event-click(collect-targets) -> repeat-task
repeat-task 假 -> event-click(loop-targets)
loop-targets 真 -> switch-tab(detail) -> get-text(detail-fields) -> get-text(dynamic) -> insert-data(detailMerge) -> close-tab -> loop-targets
loop-targets 假 -> export-data(detail-results)
```

对象池采集在滚动中追加去重；详情循环按真分支处理对象，假分支导出。已有 URL 时优先按 URL 打开详情，DOM 丢失时再按 selector/坐标/URL 回退。

## SKU 规格价格

```text
trigger -> get-text(detail-fields) -> get-text(dynamic) -> insert-data(detailMerge) -> export-data
```

动作组表达颜色、尺寸等规格；采集字段表达价格、库存。每次动作等待页面变化，跳过禁用组合，限制最大组合数。

## 表格导出

```text
trigger -> export-data
```

允许 JSON、CSV、纯文本；模板指定数据源、字段映射、字段顺序、冲突策略和预览行数。

## 注册与邮箱验证码

```text
email(generate) -> forms(email-address) -> event-click -> email(receive-code) -> forms(email-code) -> event-click
```

生成和收码使用同一 sessionKey。邮箱完成周期以验证码成功写入 Forms 为准；模板不能在收码时提前标记账号已使用。

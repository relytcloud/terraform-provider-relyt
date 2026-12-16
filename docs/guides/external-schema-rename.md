---
page_title: "外部 catalog 改名后更新外部 schema"
subcategory: "Guides"
description: |-
  外部 catalog 里的库改名后，如何用 Terraform 把 relyt_dwsu_external_schema 改成新名字，包括创建时没有设置 force_destroy 的情况。
---

# 外部 catalog 改名后更新外部 schema

## 适用场景

- 外部 catalog（如 Glue）里的库已经改名，数仓里的外部 schema 要改成指向新名字。
- `relyt_dwsu_external_schema` 创建时没有设置 `force_destroy`。
- 旧 schema 里已经有外部表，直接替换会在删除这一步报错：`cannot drop schema … because other objects depend on it`。

外部 schema 不支持原地修改：改了 `name` 或 `catalog` 后，plan 显示的是原地更新，apply 时报 `Not Support！ schema not support update!`。改名只能先删旧的、再建新的，也就是用 `-replace` 重建。

删除旧 schema 需要级联删除（`DROP SCHEMA … CASCADE`）。删除时 provider 读的是 Terraform state 里的 `force_destroy`，不是刚改的配置，所以这个开关必须先单独 apply 一次，写进 state。整个过程因此分两次 apply。

## 前提条件

1. Terraform provider 版本 ≥ **1.8.0**。
2. 实例所在地域的服务支持级联删除 schema。不确定时请联系技术支持。
3. 实例上有一个可用的 Extreme DPS。

## 影响说明（操作前请确认）

- **会删除**：旧 schema 下所有外部表的映射，以及依赖这些外部表的视图，**包括建在其他 schema 里的视图**。
- **不会删除**：外部 catalog 里的数据。外部表只是映射，删的是映射本身。
- **短暂不可用**：从删掉旧 schema 到新 schema 建好之间，访问这些外部表的查询会失败，请选业务低峰时段操作。

## 步骤 0：检查视图依赖

操作前请检查是否有视图引用了旧 schema 下的外部表，包括其他 schema 里的视图。如果有，先保存这些视图的定义：级联删除会把它们一并删掉，新 schema 建好后需要按新名称重建。

## 步骤 1：升级 provider

```terraform
terraform {
  required_providers {
    relyt = {
      source  = "relytcloud/relyt"
      version = ">= 1.8.0"
    }
  }
}
```

```shell
terraform init -upgrade
```

## 步骤 2：只加 `force_destroy`，先 apply 一次

这一步**只**加 `force_destroy = true`，`name` 和 `catalog` 都保持旧值，不要同时改：

```terraform
resource "relyt_dwsu_external_schema" "ex_schema" {
  name          = "<旧名称>"   # 先不改
  catalog       = "<catalog>"
  database      = "<database>"
  table_format  = "DELTA"
  force_destroy = true         # 新增
  properties = {
    # 保持不变
  }
}
```

```shell
terraform plan
terraform apply
```

plan 应该只显示一处原地更新：`~ force_destroy = false -> true`，汇总为 `0 to add, 1 to change, 0 to destroy`。这一步只写 Terraform state，不调用服务端，也不影响数仓。如果 plan 里还有其他变化，先停下来排查。

## 步骤 3：改成新名称，用 `-replace` 重建

把 `name`（或 `catalog`）改成外部 catalog 里的新名字。名字必须和外部 catalog 里的实际名称一致；`force_destroy = true` 保留：

```terraform
  name          = "<新名称>"
  force_destroy = true
```

然后带 `-replace` 执行：

```shell
terraform plan  -replace=relyt_dwsu_external_schema.ex_schema
terraform apply -replace=relyt_dwsu_external_schema.ex_schema
```

plan 应显示 `will be replaced, as requested`，汇总为 `1 to add, 0 to change, 1 to destroy`。Terraform 会先用 state 里的旧值级联删除旧 schema，再按新配置创建新 schema。

## 步骤 4：验证与收尾

1. 在数仓里确认新 schema 存在、能查询外部 catalog 中的表，旧 schema 已不存在。
2. 按步骤 0 保存的定义重建视图，把其中引用的旧 schema 名改成新名称。
3. 再执行一次 `terraform plan`，应显示 `No changes`。

`force_destroy = true` 可以留在配置里，以后删除或替换这个 schema 都不用再走步骤 2。如果希望删除时严格一些，也可以改回 `false` 再 apply 一次，同样只更新 state。

## 常见错误与处理

| 现象 | 原因 | 处理 |
|---|---|---|
| `Not Support！ schema not support update!` | 没带 `-replace` 就改了 `name` 或 `catalog`，或在步骤 2 里同时改了其他字段 | 按步骤 2、3 分开做，改名必须带 `-replace` |
| 删除报 `depend on it`，并提示先设置 `force_destroy = true` 再 apply | 跳过了步骤 2，或把 `force_destroy` 和改名放进了同一次 apply（删除用的是 state 里的旧值 `false`） | 什么都没被删除。先做步骤 2，再重新执行步骤 3 |
| `force_destroy is set but the service did not drop the dependent objects` | 所在地域的服务还不支持级联删除 | 联系技术支持确认 |
| `DPS_AVAILABLE_EXTREME_DPS_NOT_FOUND` | 实例上没有可用的 Extreme DPS | 启动一个 Extreme DPS 后重试 |
| 旧 schema 已删除，但创建新 schema 失败 | 新名称与外部 catalog 不一致，或访问 catalog 的权限、网络有问题 | 修正配置后直接 `terraform apply`，只会执行创建 |

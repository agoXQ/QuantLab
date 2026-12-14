# 配置与检查

## 项目选择

在目标工作树顶层执行 inspect。无 .devflow/config.yaml 时默认选用 .agents/skills/devflow-<阶段>/SKILL.md。提供配置时版本必填，允许以下结构。

```yaml
version: 1
stack:
  coding: .devflow/stack/go-tdd
skills:
  coding:
    mode: extend
    base: stack
    path: .devflow/skills/coding
  deploy:
    mode: override
    path: .devflow/skills/deploy
```

键仅限 prd、td、coding、test、deploy。stack 逐阶段映射到本地目录。省略阶段或使用 inherit 只选择技术栈，未映射时回退默认。extend 先按继承选择再补充 path，显式 base 可强制 default 或 stack。override 仅用 path。重复真实路径去重。扩展若与基础指引冲突，暂停并展示两处要求，由项目维护者澄清或改用覆盖。所有目录均相对目标仓，需有带 name、description 前言和非空正文的 SKILL.md。检查所有声明，禁止 YAML 别名、重复字段和外部路径。

## 交接与恢复

每个变更在主仓 openspec/changes/<id>/ 下维护 review.md 和 gates.json。新变更可从以下内容开始。

```json
{"version":1,"change":"demo","approvals":[],"tasks":{},"checks":{},"deliveries":{}}
```

以下是字段形状示例，不能作为真实证据使用。

```json
{
  "version": 1,
  "change": "demo",
  "approvals": [
    {"action":"td","date":"2026-12-12","status":"approved","reference":"用户对 PRD v1 的决定原文","scope":"从对应检查结果取得"}
  ],
  "tasks": {
    "1.1":{"red":"assertion","green":"pass","regression":"pass","evidence":"coding.md 第 1.1 项"}
  },
  "checks":{"AC-1.1":"pass"},
  "deliveries":{"backend":{"environment":"prod","artifact":"制品摘要","status":"success","smoke":"pass"}}
}
```

1. 运行 `python3 scripts/devflow.py check --root . --change demo --action td --json`。跨仓用 --change-root 指定规格主仓。0 表示结构检查通过，2 表示输入错误，3 表示缺证据。missing 给出缺口，scopes 提供当前范围标识。先完成上游材料与严格校验，再提交评审。
2. review.md 保留原始依据。只有用户明确批准同一版本后才把对应动作、日期、引用原文、状态和该动作的 scope 追加至 approvals，再检查。td 对应需求，coding 对应设计。任务行格式为 `- [ ] 1.1 行为`。仅勾选状态变化不改变设计摘要。撤回时追加 revoked。旧记录缺索引时逐条核实范围，不可确认则暂停。
3. test 检查任务完成及证据。red 为 assertion，文档走查用 scenario。coding.md 保留具体命令和结果。checks 为全部必要检查及规格的 AC 编号，逐项记录 pass、failed、blocked 或 untested。test-report.md 补充实测。
4. prepare-release 对应产品验收，production 对应生产授权。两者审批记录增加 repo 字段，值为目标工作树目录名。前者绑定报告、检查和工作树内容，后者再绑定环境、制品及部署指引。仓库目录名须唯一。交付前填入 deliveries 的环境和制品，生成 release.md，成功后才补充 status 和 smoke。archive 逐仓核验成功结果。仅纯文档交付可设 environment 为 documentation 并填写 reason，此路径不能通过 production。
5. 校验器不验证用户身份、审批真实性、语义冲突或操作权限。Agent 必须核对实际决定、变更版本、证据与当前交付目标。禁止以手改通过字段代替测试。

验收摘要包含仓库绝对路径、Git 已跟踪与未忽略文件的内容和执行位，排除当前变更目录。切换路径或修改无关文件也可能需要复核。实现文件须在验收前固定，未提交改动先核实。暂不支持包含符号链接或子模块的发布工作树。指引解析和阶段检查不运行部署命令。

## 安装与回退

在业务仓根运行 devflow init 或 devflow update。无参操作从远端 HEAD 读取一次快照。--source 可传 HTTPS、SSH 或本地 Git 目录。成功后记住自定义远端，本地目录只用于本次，未提交文件不会被安装。使用 Git 自身的凭据管理，地址中不要嵌入令牌。只接入可信来源，安装后的指引和代码会影响后续开发。

- 预演用 --dry-run，仍需访问来源。需要复现预演时用 --version 指定输出的完整提交号。遇到活动需求可查看计划，切换被阻止时先完成归档。跨仓需另查规格主仓。
- 回退用 devflow update --version 加兼容的旧提交。--locked 按 .devflow/lock.yaml 恢复缺失的受管内容，仍需能访问对应提交。用户修改保留并报告冲突。不要手改锁。
- 首次接管已有手工副本时，先比较冲突清单，将专属内容迁移至 .devflow/skills，备份并移开同名手工文件后再次预演。项目规则写在 AGENTS.md 的 devflow 注释区段之外。已有其他 schema 时用 openspec new change <id> --schema devflow。
- 安装后将托管文件和锁随项目一起评审。业务依赖文件不变，框架依赖副本在 .devflow/requirements.txt。version 与 doctor 只查看本地状态。doctor 不替代 openspec schema validate devflow。
- 返回码 2 表示参数、依赖或文件无效，3 表示冲突或活动变更，4 表示取源失败，5 表示已恢复，6 表示事务需要人工核对。遇到 6 时先排除另一个进程正在写入的可能。用 git rev-parse --git-path devflow-active 定位恢复目录，备份整个目录，对照 before.json 的目标路径、编号文件和原权限逐项比较。null 代表原本不存在。保留并发编辑，人工合并后移走恢复目录，再运行 doctor 和预演。

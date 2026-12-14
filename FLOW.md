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

- 预演用 --dry-run，仍需访问来源。需要复现预演时用 --version 指定输出的完整提交号。活动需求按原版保留，跨仓传 --change-root 指向规格主仓。
- 回退用 devflow update --version 加兼容的旧提交。--locked 按 .devflow/lock.yaml 恢复缺失的受管内容，仍需能访问对应提交。用户修改保留并报告冲突。不要手改锁。
- 首次接管已有手工副本时，先比较冲突清单，将专属内容迁移至 .devflow/skills，备份并移开同名手工文件后再次预演。项目规则写在 AGENTS.md 的 devflow 注释区段之外。已有其他 schema 时用 openspec new change <id> --schema devflow。
- 安装后将托管文件和锁随项目一起评审。业务依赖文件不变，框架依赖副本在 .devflow/requirements.txt。version 与 doctor 只查看本地状态。doctor 不替代 openspec schema validate devflow。
- 返回码 2 表示参数、依赖或文件无效，3 表示冲突、无法安全保留或证据不足，4 表示取源失败，5 表示已恢复，6 表示事务需要人工核对。遇到 6 时先排除另一个进程正在写入的可能。用 git rev-parse --git-path devflow-active 定位恢复目录，备份整个目录，对照 before.json 的目标路径、编号文件和原权限逐项比较。null 代表原本不存在。保留并发编辑，人工合并后移走恢复目录，再运行 doctor 和预演。

## 在途升级与迁移

先确认独立框架检出的启动器已更新，`devflow --help` 应有 migrate。旧启动器执行的是本地的旧逻辑，即使能下载新版本也可能拒绝更新。切换前检查本地受管文件、可用原锁及跨仓关联，使用 devflow update --dry-run --verbose 查看计划。预演不修改当前项目。普通 update、重复 init 与指定版本切换走同一保护流程。保持项目源码、Git 暂存区和变更目录原状。

- 受支持的旧安装包括 703df66 的共享目录流程、5383767 和 f7074ff 的工作区流程。保留原版规则清单和必要指引，不运行历史脚本。当前项目的自定义指引和业务内容仍要按实际状态复核。版本材料损坏时先从对应项目的可信备份恢复 .devflow/versions 与匹配的锁，禁止改写摘要。安装器无法安全保留旧任务时返回非零。
- 在目标仓运行 `devflow version --change <id> --verbose` 和 `devflow inspect --change <id> --json`。跨仓的 update、inspect、version、migrate、check 均传 --change-root。每个目标分别确认有效版本。不要在已绑定的兄弟工作树中批量替换框架。遇到 shared-v1 的未绑定旧需求按保留指引继续，不强制迁入工作树。
- 读取 inspect 返回的 guide、reviewTemplate、schema 和阶段 sources。若 schema 位于 .devflow/versions 下，对仅支持固定目录的 OpenSpec，在临时目录复制规格主仓的 openspec/config.yaml、正式规格、当前变更及保留的 schema 到 openspec/schemas/devflow。按原模板执行 instructions、严格校验或预演归档。重新核对主仓无并发修改、逐仓归档检查通过后，才按授权同步对应产物与归档结果。不得覆盖全局 schema 或直接执行快照中的代码。
- 迁移仅处理一个需求。执行 `devflow migrate --change <id> --dry-run`。需创建工作区时同时加 --base <已复核的完整 HEAD> --path <新的仓外绝对路径>。先核实旧任务修改归属和提交，目录混杂时停止。核实计划后保留其他参数，把 --dry-run 换为 --apply <计划摘要>。过期计划必须重新预演。新工作树须核对实际安装内容与目标版本一致后再开发。迁移不会批准已变化的验收或生产范围。
- 默认使用中文摘要，--verbose 提供完整提交、文件及审批范围。自动化加 --json，JSON 里的 version 为格式号，release 为可空的发布名，commit 为准确的提交，effective 对应具体需求。未标版本使用短号辨认。正式发布后核实唯一 vX.Y.Z 标签精确指向发布提交，默认分支有新提交时无参更新仍选择 HEAD，不能用最近标签冒充当前版本。标签需按实际发布授权另行创建。

## 同仓并行开发

单任务无绑定时继续用原流程。出现多个活动需求或仓库已有隔离占用时，Coding 起每个变更在每个目标仓使用独立工作区。历史任务先核实归属再迁移，保持原目录不动。需要支持目录锁的 POSIX 系统和支持 worktree list --porcelain -z 的 Git。仅在信任的仓库运行，Git 操作可能触发项目钩子。先把框架及项目配置纳入基线。

下文命令为参数示例。使用目标仓已安装的 scripts/devflow.py，所有 workspace、candidate 和 check 都带 --change <id> --change-root <规格主仓绝对路径> --root <目标工作树绝对路径>。OpenSpec 材料只写在规格主仓。执行各阶段前重新 inspect。

### 创建和恢复

1. 首次在目标主工作树使用 workspace --action start --base <已核实的完整提交号> --path <仓外新目录>。Codex 使用 ~/.codex/worktrees/<唯一名>/<repo>，创建后将工作树关联到当前会话。同一请求可重试。检查返回的 repo、branch、path 和 generation。逐仓使用唯一主目录名。
2. 重开用 workspace --action status。从主工作树定位，切到返回路径后复查，通过 coding 检查后再写代码。A 和 B 可以从相同提交出发。不要从 B 的开发分支启动 A。仅单发一个变更，依赖先上线。
3. 变更目录的 isolation.json 与 Git 公共目录 devflow-isolation 下的索引必须一致。锁冲突等写入完成后重查。遇到 pending、路径缺失或记录不一致，暂停写入，备份两侧记录并核实 git worktree list --porcelain、分支和实际修改。恢复原路径并按事务意图补齐一致的绑定，核实完成后再移走 pending。不得删索引退回单任务。
4. 目标基线前进时，在 review.md 记录真实迁移决定。用 workspace --action replace --generation <旧代次> --reason <决定引用> --base <新基线> --path <新目录>。旧目录保留，人工迁入已核实修改，重新验证。不要直接在原绑定合并其他任务分支。

### 候选、测试与构建

在绑定工作树提交本任务修改，执行 candidate --action inspect。检查完整差异与提交清单。共享的未发布提交、合并提交或脏目录会阻塞。手工复制、改写历史和外部依赖的来源仍需人工核实。确认后在 review.md 独占一行记录以下内容，替换所有占位符。

```text
reviewed <repo> <generation> <commit> <digest> <实际复核依据>
```

通过 test 检查后，两次调用 candidate --action export --commit <完整提交号> --path <全新运行目录>，分别测试和构建。目录按仓库、变更、提交与运行编号区分，禁止嵌套和复用。只提取已提交的普通文件，运行目录不带 .git。核对两次返回的树和提交一致。在 test-report.md 记录命令、依赖、环境、结果和制品来源。失败输出不复用。

保留 isolation.json 中自动生成的 history 与 exports。将运行实测信息写入 gates.json 的 deliveries[repo]，以下为字段示意，编号取自两次返回的 run。file 是构建目录内制品的相对路径，artifact 是制品字节的 SHA-256 小写十六进制值，保留实物直到归档。

```json
{"commit":"候选提交","base":"生产当前提交","environment":"prod","testRun":1,"buildRun":2,
 "testCommand":"测试命令","buildCommand":"构建命令","dependencyLock":"锁文件摘要或无锁原因",
 "result":"pass","file":"dist/app","artifact":"制品摘要","attempt":"唯一尝试编号","guard":"cas"}
```

### 发布和归档

- prepare-release 和 production 分别用 --observed-base <从环境实测并映射的完整提交号>，不可用期望值代替。无法确定、前置依赖未交付或版本不一致即停止。核实环境、备份、回滚与人工授权。guard 选择 cas 表示执行平台按预期版本条件更新，mutex 表示持有环境互斥锁期间重读、检查、执行。CLI 只检查声明和文件，不能代替实际部署方的并发控制。
- 在 release.md 记录每次尝试。实际执行后给本次 delivery 补 status、smoke 和 receipt（可核对的回执引用），完整复制到 isolation.json 的 repos[repo].attempts 末尾。失败停止，按授权恢复并记录 recovery 与实测版本。结果未知先查询。重试保留旧记录、换新 attempt、移除旧结果并重新授权。不得伪造回执。纯文档沿用原规则并补 commit，无需生产基线或构建。
- 完成交接记录后逐仓 check --action archive --seal。该显式选项写入 archive-seals.json，普通检查只读。最后一次须返回 allSealed 为 true，证据变化需重查。主仓完成 openspec archive <id> 并核实正式规格后，逐仓 workspace --action release --path <主仓归档目录绝对路径>。若中断，从未完成的仓库继续，可重复释放。保留分支、工作区和其他变更。仅在所有活动绑定完成或安全移交后切换框架版本。

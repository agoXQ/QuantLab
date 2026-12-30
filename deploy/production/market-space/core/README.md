# 三表维护工具

限定 QuantLab 生产 PG16 既有表空间。只部署 `build.py` 产生的 pyz，不复制测试夹具。依赖 Python 3.10 标准库、系统 Docker CLI、systemd、curl、findmnt 与现有 PostgreSQL 容器内工具。维护人员先核实变更记录、当前制品、审批、宿主机和既有备份。工具做运行状态检查，无法代替人工授权。禁止将备份或完整清理清单写进仓库。

## 核验和打包

在本目录执行 `python3 -B -m unittest discover`。本地 Docker 预先存在 postgres:16 时分别运行 `python3 -B lab_backup.py`、`python3 -B lab_moves.py`、`python3 -B lab_runner.py`。测试使用一次性隔离数据库和合成小样本。运行 `python3 -B build.py /absolute/new/path/core.pyz`，记录 SHA-256 并复查产物只含运行时文件。

## 操作顺序

每次仅运行一个动作。以 `python3 -I /受限路径/core.pyz --help` 查看参数。默认动作 inspect 仅做只读预检，返回现场 base、制品 artifact、物理位置前缀、规模、余量与任务状态。base 是同机服务、容器和站点指纹。交付流程单独校验对应 Git 基线。

1. 其余动作均需匹配本轮 `--artifact`、`--base` 和相同的 `--run`，每次使用唯一 `--attempt`。持有文件锁和采集锁，在低负载、距下次冲突任务大于 11 分钟时启动。单步停止线 8 分钟，取消和回滚会产生附加时间。表锁可能影响在线读写。
2. backup 在系统盘备份根创建独占的 market-core-批号 目录。记录返回的 backup_sha，之后指定 `--backup-sha`。超限或内容不匹配时保留现场并停止。此对象备份不覆盖整套实例，不能应对两盘同时丢失。
3. apply 和 reverse 都要指定同一运行批次上一步成功回执的绝对路径 `--acceptance` 和摘要 `--acceptance-sha`，第 1 步使用 backup 回执。若提交状态未知，先查会话是否退出，再用新连接 verify 复核，禁止未查证直接用前缀推进。apply 依次指定 `--step` 1 至 5。前两步为指标、日线和各自的两个索引。后三步依次移动板块查询索引、主键和表。每步查阅独立回执后才可继续。发生错误立即停止，记录尝试号。先查原会话是否仍在执行，待结果确定后以 inspect 加 verify 和回执逐对象复核。0～5 表示已提交前缀，非法混合状态必须人工核查。未完成验收时禁止重放或清理。
4. 需要逆向操作时，复核反向授权、最新数据、备份和余量。reverse 指定当前前缀为步骤号，逐步递减。按回退当时的最新摘要移动，保留合法新增行，不覆盖旧转储。若目标盘故障，停止操作并进入独立恢复流程。verify 比对本次备份，后续新增行会导致不一致，应独立核对增量，不可当作旧快照回填。
5. 最后一步后先执行 verify，保存前缀 5 的成功回执和摘要。三表均出现正常新增交易日后，preview 和 cleanup 需提供 `--acceptance` 绝对回执路径及 `--acceptance-sha`，以及 `--plan` 和 `--plan-sha`。核实旧数据历史摘要及新交易日。如果正常修订改变了历史，停止清理并另行核查。先预览，再逐项复核；当前没有确定冗余项时使用空清单 `{"items":[]}`。清理出错单独处置，已提交的表不重复移动。

清单是权限 0600 的 JSON 文件。每项包含 copy、keep、review 和 references。review 记录用途结束与替代验证的依据，references 必须是空数组。copy 和 keep 均需 path、dev、ino、nlink、mode、uid、gid、size、mtime_ns、ctime_ns、sha256、purpose 及 role，role 分别为 expired-copy 和 verified-replacement。清单由授权人员按逐文件核实结果生成。未列、仍引用或保留用途不明的文件不清理，原 48 条备份链接及其目标必须保持完整。

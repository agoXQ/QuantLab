# 冻结行情读取 · 开发测试记录

2026-12-27，绑定工作树 generation 1，开发起点 `0fc5aa0`，包 `app/backtest/infrastructure/frozen`。这里为解码器及预算竞争的局部证据，完整服务、真实 PG 及资源对照单列。测试以 `sql.OpenDB` 的内存连接提供 bytea，使用真实内容校验、zlib、gob、尾页和读者代码。未使用外部行情或数据库。

前五行的命令均从上述包目录运行 `go test -count=1 -v -run '^(正则)$' .`。正则取下表中的字面内容，红、绿两列分别指改动前后的实际运行，17.1 两个红例分开执行。详细输出保留全部子用例。

| 项目 | 行为失败、最小实现 | 回归 |
|---|---|---|
| 17.1 · AC-3.1 | [旧前缀与资格红例](decode-171-red.log) `TestDecodeMovement\|TestFrozenReplayWindowCapability`，原计数缺失，读者未声明格式 2 资格。[阶段红例](decode-171-sink-red.log) `TestDecodeStats` 未发出窗结束与失败事件。改为单次调用一个输出对象，按实际扩容统计旧行，另计首次物化与输出容量。新增只读资格标记。 | [通过](decode-171-green.log) `TestDecodeStats\|TestDecodeMovement\|TestFrozenReplayWindowCapability\|TestBoundedGobScratch`。10、22、22、6 行原无预留路径重搬 96 行，物化 60 行。 |
| 19.1 · AC-1.1、AC-1.2、AC-3.1 | [红例](decode-191-red.log) `TestSegmentAdmission` 的三至四块合格调用未分配槽位。按原清单过滤，检查已验证有序池、锁和预算，预扣后才建固定槽位，继续由 EndWindow 退回。 | [通过](decode-191-green.log) `TestSegmentAdmission\|TestSegmentCharge\|TestDecodeStats\|TestDecodeMovement\|TestCacheBudgetConcurrent\|TestSpareIncludedUntilEndWindow`。覆盖差 1 B、乘加上界、零至五块、变池、重复代码、忙读者、退回原读法。 |
| 19.2 · AC-1.1、AC-2.1 | [红例](decode-192-red.log) `TestSegmentMerge\|TestSegmentSparseAndScratch` 仍重搬 96 行。首段已在输出，只存最多两段独立中间切片，末段直接从解码区复制并清空槽位。末块缺股由 EOF 排空。 | [通过](decode-192-green.log) `TestSegmentMerge\|TestSegmentSparseAndScratch\|TestDecodeStats\|TestDecodeMovement\|TestSegmentAdmission\|TestBoundedGobScratch`。重搬 54 行，4 次正文、4 次解码，首次物化 60 行，中间段 44 行，合并后 60 行。 |
| 19.3 · AC-1.1、AC-2.1 | [红例](decode-193-red.log) `TestSegmentCarryAndFallback\|TestSegmentDirectFallback` 跨页命中原路径 12 次输出分配、重搬 556 行，重复尾组未触发回退。增加页游标按同股连续段复制，失去资格从未消费位置恢复，保留重验。 | [通过](decode-193-green.log) `TestSegmentCarryAndFallback\|TestSegmentDirectFallback\|TestSegmentMerge\|TestSegmentSparseAndScratch`。同一输入跨两窗 4 次输出分配，重搬 260 行。直接和尾页混组、重复、逆序、禁用和摘要变更均核对。 |
| 19.4 · AC-1.1、AC-1.2 | [红例](decode-194-red.log) `TestSegmentFailures` 在末块缺股收束时未响应取消，错误地交付行情。排空中及返回前检查上下文，经原错误分支丢弃私有输出与后缀。解码流关闭错误也必须返回失败。 | [通过](decode-194-green.log) `TestSegmentFailures\|TestSegmentStreamClose\|TestSegmentCarryAndFallback\|TestSegmentDirectFallback\|TestBoundedGobScratch`。缺块、错误摘要、错误校验和、关闭失败、尾页已存但未到 EOF 时取消、重复退出及有效重试。 |
| 20.2 读者侧补充 · AC-1.2、AC-3.1 | [故障注入](decode-202-red.log) 单独使用 [overlay](decode-overlap.json) 将进程额度已用尽时的预扣失败错误地当作允许分配。首位读者在首个正文读取处停下，第二位读者违规进入分段路径，测试拒绝。 | [原实现竞态复验](decode-race.log) 忙读者及争最后一个槽的另一读者均能回退并完成请求。取消占额方后另一读者可以申请，已用量最终为零。 |

20.2 的红例命令在证据目录路径记为 `TDD` 时为 `go test -count=1 -v -overlay "$TDD/decode-overlap.json" -run '^(TestSegmentConcurrentBudget)$' .`。仅负例使用 [故障版本](decode-overlap.go.txt)。重构后执行下列命令，见[竞态日志](decode-race.log)和[静态检查](decode-static.log)。本组 16 个顶层用例各 3 次，未跳过，不将竞态测试用于性能判断。

```sh
go test -race -count=3 -v -run '^Test(Segment.*|DecodeMovement|DecodeStats|FrozenReplayWindowCapability|BoundedGobScratch|CacheBudgetConcurrent|ReaderWindowOwnership|SpareIncludedUntilEndWindow)$' .
go vet .
git diff --check -- .
test -z "$(gofmt -l store.go decode.go observe.go segments.go segments_test.go)"
```

`decode_segment_windows` 仅计算实际缓存过中间段、无形状回退且整窗成功的次数。`decode_moved_rows` 只计前缀重搬，`decode_materialized_rows` 计初次物化，`decode_copied_rows` 计分段最终合并行数，三者口径重叠，不能相加。正常窗口的首次物化行与 `used` 一致。原因码 1–6 依次表示禁用、无受控窗口、有序池不符、块数不合适、预算不足和形状回退。

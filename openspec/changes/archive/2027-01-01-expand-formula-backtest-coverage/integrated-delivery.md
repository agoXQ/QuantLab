# 联合交付核验与第三代批次关闭记录

2027-01-01 · 用户原文「确认，结束第三代原发布批次，按已整合上线的实际结果收口，完成归档。」

第三代原计划 formula-c2bede82-3a15b44d-01 在生产写入前停止。其原包未执行，现已关闭，不重发。原提交、制品摘要、授权与 attempt 标识仅供追溯。交付结果和冒烟结果仅描述下列实际上线版本的功能核验。两个仓库的 originalArtifactDeployed 均为 false。

|生产批次|后端提交|前端提交|生产回执 SHA-256|
|---|---|---|---|
|[filter-6a7984ba-9109c653-04](../2026-12-31-scope-filter-to-strategy-run/evidence/production04/deployed.json)|6a7984bae9a56a0b7970b8e7a9040eac5a837ff4|9109c653d279317d33b3bbbf22878471ad173993|d26d822be4c01bbe7422367ac280933e57d4bda42f53c333e7c06e58d704c792|
|[stock-directory-c436ac7a-6be5dbe3-01](../2026-12-31-align-stock-directory/evidence/gen3-release/deployed.json)|c436ac7a2aee4032302f171c712d6422327e797c|6be5dbe3f2c967cc936970b6f1044a4eae17c705|23d12940bcfdf6ecd07c887b5289be066661c538599a57b0ec232efddb97f9ac|

前一批整合两仓候选并交付公式回测，后一批更新行情、网关及网页。两个原始回执的仓内摘要与生产复核值一致。两仓 dev 已包含上述提交。本次仅发布规格归档，未执行生产备份、迁移、切换或回滚。

[线上核验](release.md)及[168 项对照](release-evidence-g3/resume-0101/matrix.md)记录 129 项常规支持、7 项部分支持和 32 项暂缓。已生效的 [FILTER 规则](../../../specs/strategy-run-filter/spec.md)替代历史 AC-05 中跨起点继承 FILTER 事件的断言。INDEX_CLOSE 按实际报价覆盖开放。历史规格、测试报告及审批保持原貌。全市场多年独立复算和并发吞吐专项未作为此次验收条件。

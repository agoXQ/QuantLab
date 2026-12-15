# QuantLab Skills 候选包

在已复核的技能版本上使用 Python 3.10+ 和 Node 运行。流水线接收 skills-v 开头的版本标签和独立的输出目录，不负责推送或部署。

    node --test distribution/skills/evaluation.test.mjs
    python3 -m unittest distribution/test_release.py
    python3 distribution/release.py skills-v1.0.0-rc.1 ../QuantLab-FE/public/skills

输出目录必须由构建方控制，不能指向安装目录。按顺序构建，保留旧版本目录及 releases.json。校验源码不含私有资料，再从独立目录重建并比较。构建器只收录约定的 Markdown，拒绝软链接、越界引用、脚本文件及常见凭证和个人信息格式。模式检查无法替代人工复核。

每版包含六个 ZIP、manifest.json 和 SHA256SUMS。在该版目录执行 shasum -a 256 -c SHA256SUMS。清单记录工具与权限、契约、更新说明及已验证客户端列表。候选版列表为空。客户端验收后需复核并生成新版本。单项和整包采用相同目录结构，安装、检查加载及撤销连接见每项 INSTALL.md。

站点静态目录为 public/skills，下载文件须保留 .zip 扩展名。发布前先同步各版本目录，再切换 releases.json。回退时将 current 指向已校验的旧版本，保留 versions 中的历史记录。紧急关闭下载入口用 VITE_SKILLS_RELEASE=false 重新构建前端，纯工具教程继续可见。需同时停用直链时在静态服务禁止 /skills/ 访问。网页和协议同路径分流见 app/mcp/README.md。

在可信的本地发行副本上演练回退时，可运行 python3 distribution/release.py --rollback 1.0.0-rc.1 /path/to/staged/skills。只允许清单已列出的版本。脚本复核历史 manifest.json、六个压缩包与 SHA256SUMS，通过后原子替换 releases.json。历史目录保持原样。再次选择原版本可恢复。校验和只能检查目录内文件是否一致，制品来源需另行复核。不要把构建和回退同时指向同一目录。

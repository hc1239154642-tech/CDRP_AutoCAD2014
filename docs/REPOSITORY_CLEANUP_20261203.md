# Git 仓库清理记录 · 2026-12-03

## 清理范围

仅修改 `r3/convergence-batch-03` 当前集成分支；不改写历史、不删除基线源码、不清理用户验收证据。

## 已整理

1. 8 个已被后续测试包替代的旧 ZIP/EXE 从当前树移除，共 39.81 MiB；文件名、大小和 Blob SHA 已归档。
2. 6 份不同提交点的源码 Manifest 移入 `docs/archive/source-manifests/`，原始 JSON 字节不变。
3. 3 份历史测试输出移入 `docs/archive/test-receipts/`；空的 `tests/go_vet.txt` 删除。
4. 新增 `.gitignore`，屏蔽本地 `.build_portable/`、`release/`、`releases/`、Python 缓存和虚拟环境。
5. 更新根目录 README，区分 R3 当前构建状态与旧版功能测试包。

## 有意保留

- `source/UI_index.html` 与 `source/ui/index.html`：内容相同，但旧版 `BUILD_WINDOWS.bat`、R2/R3 合同检查及 CI 都依赖双文件一致性。此次不冒险删除。
- Go、Python、PowerShell、AutoLISP、HTML 源码和所有可执行回归测试。
- 现存三个较新的 M04/M06 功能测试包。
- 不同阶段的审计记录与源码 Manifest 历史。
- PR #1、#5、#6、#7 的集成链；PR #2、#3、#4 已关闭，保留其审查历史。

## 验收边界

本次是 Git 工作树整理，不是源代码功能验收。未声称 Actions 已通过、Windows EXE 已构建或 AutoCAD 2014 已实机验收。历史文件仍可按归档 Blob SHA 从 Git 对象库恢复。由于没有执行历史重写，Git pack/clone 的历史对象体积不会因此立即减少。

## 分支清理核对

### 当前集成链，必须保留
- `main`：默认分支。
- `dev/r3-source-reconciliation`：PR #1 目标分支，也是 PR #5 的基线。
- `r3/convergence-batch-01`：PR #6 的目标分支。
- `r3/convergence-batch-02`：PR #7 的目标分支。
- `r3/convergence-batch-03`：本次清理分支。

PR #1、#5、#6、#7 仍属于连续集成链，未关闭。

### 已关闭的历史 PR
- PR #2：PDF concurrency guard。
- PR #3：AutoCAD 2014 host acceptance。
- PR #4：Windows x64 portable release。

### 可考虑删除的旧远端分支
以下两个分支与当前集成 HEAD 比较时 ahead=0，分别 behind 177 / 176 个提交，没有独有提交：
- `m04-source-integration`
- `portable-m04-frame-size-test`

它们没有作为 PR #1、#5、#6、#7 的基线。当前 Git 连接没有提供删除远端分支的操作，因此本次没有擅自删除引用。确认本地没有未推送工作后，可在 GitHub Branches 页面删除，或在本地执行：
```powershell
git push origin --delete m04-source-integration
git push origin --delete portable-m04-frame-size-test
```

其余存在独有提交的分支暂时保留，避免丢失尚未合并的恢复代码。

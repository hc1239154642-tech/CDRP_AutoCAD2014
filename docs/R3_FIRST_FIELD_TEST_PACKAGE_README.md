# CDRP R3 首轮 AutoCAD 2014 实机测试包

## 包内文件
- `CDRP_AutoCAD2014_R3_PORTABLE_x64.exe`：Windows x64 便携测试程序，PDF Worker 已嵌入；目标机无需单独安装 Python。
- `PORTABLE_BUILD_MANIFEST.json`：源码提交、EXE/Worker 哈希、构建依赖版本和验收边界。
- `README.md`：产品操作、构建条件及当前验收边界。
- `docs/R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md`：首轮实机验收清单。
- `tools/collect_r3_field_evidence.ps1`：只读采集测试证据。
- `tools/run_l5_host_acceptance.ps1`：对一次性 DWG 副本执行 L5 只读宿主测量。

## 测试前
1. 在 Windows x64 测试机解压到可写目录，建议使用短英文路径，例如 `C:\CDRP_R3_TEST`。
2. 先核对 `PORTABLE_BUILD_MANIFEST.json` 中的 `host_sha256`，并与 ZIP 同目录的 `.sha256` 文件核验。
3. 准备 AutoCAD 2014 和对应的 `accoreconsole.exe`；记录 AutoCAD 版本、语言、位数及路径。
4. 仅使用复制出来的测试 DWG。不要把唯一生产文件作为首轮测试输入。
5. 按首轮清单逐项记录预期、实际结果、截图、日志和最小失败样本。

## 当前验收边界
- 该包是第一轮实机测试候选，不是正式发布版。
- `autocad_2014_real_plot` 必须保持 `NOT RUN`，`pdf_visual_acceptance` 必须保持 `NOT APPROVED`，直至真实人工验收。
- M04 写入与 M06 正式打印仍处于关闭状态；不得将只读扫描、结构检查或 PDF 后处理误报为真实 CAD 打印通过。
- PDF Worker 使用 PyMuPDF 1.26.7（AGPLv3 或商业许可）。在许可审查完成前，本包仅限内部测试，不得公开分发。
- 如程序出现异常，先保留原始 DWG、日志和证据，不要反复对唯一源文件重试。

## GitHub 版本测试包下载

正式测试候选通过版本标签构建后，会在仓库 Releases 发布资产：
- `CDRP_AutoCAD2014_v<版本号>_FULL.zip`：完整便携测试包（EXE、Manifest、README、实机清单、证据脚本）。
- 同名 `.sha256`：ZIP 完整性校验。
- `CDRP_AutoCAD2014_R3_PORTABLE_x64.exe`：独立 EXE，便于单独下载。
- `PORTABLE_BUILD_MANIFEST.json`：源码提交、EXE/Worker 哈希、构建与许可门禁。

Release 由 `v*` 语义版本标签触发；只发布预发布版本（Pre-release），不会冒充正式稳定版。构建失败或 Runner 未分配时不会生成 Release 资产。当前 PyMuPDF 许可审查未关闭，包只限私有仓库内部测试，不得公开分发。

## 本机自行构建（GitHub Runner 不可用时）
在干净检出的 `r3/convergence-batch-03` 工作树中，使用 Windows PowerShell 5.1 执行：

```powershell
git switch r3/convergence-batch-03
git pull --ff-only
powershell -NoProfile -ExecutionPolicy Bypass -File .\tools\package_r3_field_test.ps1 -BuildId local-20261203
```

构建机需要 Git、Go 1.23.2+、Python x64（3.10+，建议 3.12）和网络访问，以安装锁定版本的 PyInstaller、PyMuPDF、Pillow。脚本会先构建并测试 Worker，再测试 Go/Python 契约，最后生成便携 EXE 和 ZIP。若构建失败，不会生成可交付 ZIP。

输出位置：`release/R3_local-20261203/`，包含 EXE、Manifest、ZIP 和 ZIP SHA-256 校验文件。
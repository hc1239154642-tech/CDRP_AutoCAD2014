# CAD Drawing Repair Pro（CDRP）· AutoCAD 2014

**R3 集成候选｜Windows x64 首轮实机测试候选**

CDRP 是面向 AutoCAD 2014 的批量图纸检查、图框与打印流程辅助工具。当前 R3 集成包含 L5 只读宿主测量、M04 图框几何对齐预览、M06 批量任务与 PDF 流程检查。所有未完成实机验证的功能均按候选状态处理。

**当前下载**　[R3 Windows x64 测试包](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/actions/runs/47077931002/artifacts/15704831990) · [使用方法和 SHA-256](docs/R3_USAGE_ZH.md) · [项目开发复盘](docs/R3_RETROSPECTIVE_ZH.md)

## 使用边界

- 首轮测试只使用复制出来的 DWG 和独立输出目录，禁止拿唯一生产图纸试错。
- 当前 M04 写入及 M06 正式打印权限保持关闭。
- PDF 结构检查不等于视觉验收，也不等于 AutoCAD 实际出图验收。
- PyMuPDF 1.26.7 涉及 AGPLv3 或商业许可；许可审查关闭前，构建物仅限内部测试，不得公开分发。
- 当前仓库不提供真实 DWG、PC3、CTB/STB 或字体验收样本；测试者必须使用已授权的本机副本。

## Windows x64 本机测试包构建

### 环境

- Windows x64
- Git
- Go 1.23.2 或更高兼容版本（以 `source/go.mod` 为准）
- Python x64 3.10+，建议 3.12
- 可访问 PyPI 的网络，用于安装锁定版本的 PyInstaller、PyMuPDF、Pillow

### 构建

在干净工作树的 PowerShell 5.1 中执行：

```powershell
git switch r3/convergence-batch-03
git pull --ff-only
powershell -NoProfile -ExecutionPolicy Bypass -File .\tools\package_r3_field_test.ps1 -BuildId local-20261203
```

脚本会先构建并独立验证 PDF Worker，再执行 Go、Python 和源码合同测试，检查 Windows PE32+ / AMD64 文件头、恢复原始 Worker 并核验 SHA-256，最后组装 ZIP 与校验文件。

输出目录：`release/R3_local-20261203/`

预期文件：
- `CDRP_AutoCAD2014_R3_PORTABLE_x64.exe`
- `PORTABLE_BUILD_MANIFEST.json`
- `CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_local-20261203.zip`
- ZIP 对应的 `.sha256`

构建失败时不得使用旧版 M04/M06 测试包替代 R3 包。

## GitHub 版本测试包

通过 `vMAJOR.MINOR.PATCH` 版本标签触发 Windows x64 构建后，GitHub Releases 将提供 `CDRP_AutoCAD2014_v<版本号>_FULL.zip`、SHA-256、EXE 和构建 Manifest。该包是内部实机测试候选，不等于正式发布版；必须先完成 Windows 构建、许可门禁及 AutoCAD 2014 实机验收。

## 实机验收

按 [R3 首轮 AutoCAD 2014 实机验收清单](docs/R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md) 执行。测试包内容与限制见 [测试包说明](docs/R3_FIRST_FIELD_TEST_PACKAGE_README.md)。

实机验收必须核对：
1. EXE、Worker、Manifest 和 ZIP 的 SHA-256 与字节数。
2. AutoCAD 2014 / Core Console 进程身份、版本、位数及测试图纸路径。
3. L5 只读测试的超时、DWG 前后哈希及锁文件检查。
4. M04 图框尺寸、方向、插入变换、裁剪及重开回读。
5. M06 PDF 页数、纸张、方向、输出完整性及人工视觉核验。
6. 原始 DWG 字节保持不变；所有失败样本与日志独立归档。

**当前状态：** Windows x64 构建仍受 GitHub Runner 未分配阻断；AutoCAD 2014 GUI、真实 DWG、PC3/CTB 和实际打印尚未完成实机验收。不要将源码静态检查或构建脚本存在误报为实机通过。

## 仓库结构

- `source/`：唯一运行源码、Go 单元测试、AutoLISP/C# 资源、内嵌 UI 和 PDF Worker 占位资源。
- `tests/`：Python 集成与 UI 合同测试。
- `tools/`：构建、打包、源码合同检查及只读现场验收脚本。
- `.github/workflows/`：Linux 源码 CI 与 Windows x64 测试包构建。
- `docs/`：仅保留首轮实机验收清单和测试包说明。

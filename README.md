# CAD Drawing Repair Pro · AutoCAD 2014

**R3 集成候选** · **AutoCAD 2014 实机验收尚未完成**

当前研发主线为 `r3/convergence-batch-03`，通过 PR #7 叠加到 R3 集成链。仓库中的旧版操作说明和历史测试包不代表当前 R3 构建结果。

选定一批 DWG 后，CDRP 会读取每张图的外部参照。你可以按图纸筛选并勾选图框，选取新的图框 DWG，预览修改，再生成修复副本。旧图框路径由扫描读取。

## 当前构建与历史测试包

当前 R3 尚未生成可交付的 Windows EXE/ZIP：GitHub Actions 任务此前均未分配 Runner，不能把旧版包当作 R3 实机测试包。构建与打包步骤见 [R3 首轮实机测试包说明](docs/R3_FIRST_FIELD_TEST_PACKAGE_README.md)。

仓库暂时保留三份较新的历史功能测试包，均属于 R3 之前的测试构建，不代表当前 R3 验收通过：

| 功能范围 | 历史测试包 |
| --- | --- |
| M04 图框尺寸规则 | [M04 FRAME SIZE PORTABLE TEST](releases/CDRP_AutoCAD2014_M04_FRAME_SIZE_PORTABLE_TEST.zip) |
| M06 模型空间 | [M06 MODEL PORTABLE TEST](releases/CDRP_AutoCAD2014_M06_MODEL_PORTABLE_TEST.zip) |
| M06 打图融合 | [M06 PLOT FUSION TEST](releases/CDRP_AutoCAD2014_M06_PLOT_FUSION_TEST.zip) |

更早的中间构建包已从当前工作树清理，文件名、大小和 Git Blob SHA 保存在 [历史测试包归档清单](docs/archive/legacy-test-packages/README.md)。原始 v0.1.5 M04 初始包仍可从 [历史提交](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/blob/7f55ad7b2ac6fe90631097711c5e34c6e6d0a88e/releases/CDRP_AutoCAD2014_v0.1.5_M04_TEST.zip) 查看。

## 旧版 v0.1.5 M04 操作参考

以下操作说明对应历史测试版本；R3 的当前功能与权限边界以首轮测试清单和构建 Manifest 为准。

## 快速开始

1. 启动 EXE，指定 AutoCAD 2014 的 `accoreconsole.exe`。导入测试 DWG 或项目文件夹，需要时勾选「包含子文件夹」。
2. 进入「M04 普通图框替换」，启用 M04，再点击「只读扫描并生成预览」。参照表显示名称、Saved Path、路径类型、加载状态和 Found At。
3. 按图纸或路径筛选，勾选要替换的直接参照，选择新图框 B，然后点击「生成替换预览」。
4. 核对逐图变更后，点击「确认并生成修复副本」。在原图目录查看带 `_CDRP_FIXED` 的副本，在结果栏查看重开验证和实际加载路径。

## 副本与验证

| 结果 | 含义 |
| --- | --- |
| `XREF_LOAD_VERIFIED` | 保存后重开同目录的验证副本，确认 Saved Path 和实际加载路径都指向新图框，并回读插入变换、裁剪、参照类型和其他直接外参。 |
| `NEEDS_REVIEW` | 写入或回读遇到问题。结果栏列出副本位置和原因，详细记录见软件的本机日志目录。 |

程序修改现有直接参照的路径，保留原插入实例和源 DWG。嵌套或已卸载外参可查看。修复副本和临时扫描副本使用原图目录，该目录须允许创建文件。M04 的「输出目录」用于 CSV 报告，留空时使用本机日志目录。

## 仓库导航

| 要找的内容 | 位置 |
| --- | --- |
| 安装、操作与实机检查 | [完整使用说明](README_先读.md) |
| M04 计划、写入和验证 | [Go 控制器](source/engine.go) · [AutoLISP](source/core.lsp) · [外参路径读取器](source/xref_report.cs) |
| 界面与本地接口 | [界面](source/ui/index.html) · [服务端](source/server.go) |
| Go 回归、构建及静态检查 | [测试记录](tests/) · [Windows 构建脚本](source/BUILD_WINDOWS.bat) |
| 本轮交付范围 | [修复记录与验收状态](docs/修复记录与验收状态.md) |

## R3 当前验收边界

- 当前分支源码已进入集中集成审查，但 GitHub Actions Runner 尚未实际执行 CI 步骤。
- 当前 R3 Windows x64 EXE 和首轮 ZIP 尚未生成；不得用上述历史测试包代替。
- AutoCAD 2014 GUI、真实 DWG、PC3/CTB 和实际 `-PLOT` 尚未完成实机验收。
- M04 写入和 M06 打印权限继续关闭。
- PyMuPDF 许可审查完成前，任何生成的候选包仅限内部测试。

历史测试日志已归档到 [test receipts](docs/archive/test-receipts/README.md)，历史源码身份清单已归档到 [source manifests](docs/archive/source-manifests/README.md)。

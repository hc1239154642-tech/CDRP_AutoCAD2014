# CAD Drawing Repair Pro · AutoCAD 2014 批量图框替换

**v0.1.5 M04 / TEST** · **Windows AutoCAD 2014 实机验收待完成**

选定一批 DWG 后，CDRP 会读取每张图的外部参照。你可以按图纸筛选并勾选图框，选取新的图框 DWG，预览修改，再生成修复副本。旧图框路径由扫描读取。

## 下载 Windows 测试版

| 内容 | 下载入口 |
| --- | --- |
| 完整测试包，含 x64、x86 EXE、源码和校验清单 | [下载 v0.1.5 M04 TEST ZIP](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/releases/download/v0.1.5-m04-test/CDRP_AutoCAD2014_v0.1.5_M04_TEST.zip) |
| 发布说明及验收状态 | [GitHub Release](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/releases/tag/v0.1.5-m04-test) |

这是私有仓库，下载时请登录有访问权限的 GitHub 账号。解压后进入 `bin/`，按系统架构启动对应 EXE。测试所需的 AutoCAD 2014 和 .NET 环境见 [完整使用说明](README_先读.md)。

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

## 测试状态

Go 回归和静态检查已通过，Windows x64、x86 EXE 已交叉构建。模拟测试覆盖了正确加载、错载、报告缺失和裁剪变化。请先使用测试图纸，在 Windows AutoCAD 2014 中核对重开的图框、插入点、比例、旋转和裁剪显示。本轮范围为普通图框替换，项目文件夹整体复制迁移未纳入。

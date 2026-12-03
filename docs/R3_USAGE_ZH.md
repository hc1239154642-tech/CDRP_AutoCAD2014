# AutoCAD 2014 R3 首轮实机测试使用说明

## 下载与启动

1. 登录 GitHub，打开 [Windows x64 构建产物](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/actions/runs/47077931002/artifacts/15704831990)。解压外层 Actions 压缩包，再解压其中的 `CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_ci-47077931002-1-5e76a9a7693f2aa0bdf3c020e27456bb27cfa29d.zip`。内层包同时包含程序、清单、说明和证据采集脚本。此构建供内部实机测试；Actions 记录的产物到期日为 2026-12-17。到期后可使用已保存的同哈希交付副本，或按 README 从固定提交重新构建并使用新清单。
2. 在 PowerShell 运行 `Get-FileHash -Algorithm SHA256 -LiteralPath '.\CDRP_AutoCAD2014_R3_FIRST_FIELD_TEST_ci-47077931002-1-5e76a9a7693f2aa0bdf3c020e27456bb27cfa29d.zip'`。内层 ZIP 的 SHA-256 为 `4fef756ac2d39e1718742c721a4a5408126afb3c13596f24b0043c6f91109ae1`。
3. 在 Windows x64 解压目录运行 `CDRP_AutoCAD2014_R3_PORTABLE_x64.exe`。这是便携程序，内置 PDF Worker。EXE 为 44,401,152 字节，SHA-256 为 `26073f2d06e23f4e1a7dbadb702120ce7e819292f234f11c1823758405889513`。程序身份可对照包内 PORTABLE_BUILD_MANIFEST.json。
4. 指定 AutoCAD 2014 的 accoreconsole.exe，导入已保存的 DWG 测试副本。中文脚本运行要求 Windows ANSI 代码页 936。先做一张图的只读扫描，再扩展到多图。交互命令 CDRP_SCAN 要求图纸已经命名且修改已保存。
5. 在 M04 选择已测量的源图、INSERT 和目标块，核对块基点、外轮廓及变换。改过 DWG 后重新测量。M06 可检查任务清单和已有 PDF；按[首轮实机清单](R3_AUTOCAD2014_FIRST_FIELD_TEST_CHECKLIST.md)记录结果。当前候选的 M04 写入、M06 正式打印关闭。AutoCAD 2014 真机打印、PDF 视觉验收仍待完成。

[构建源码](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/tree/5e76a9a7693f2aa0bdf3c020e27456bb27cfa29d) · [Linux CI](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/actions/runs/47077931094) · [Windows CI](https://github.com/hc1239154642-tech/CDRP_AutoCAD2014/actions/runs/47077931002)

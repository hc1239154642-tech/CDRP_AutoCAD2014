# 历史测试回执归档

以下文件原来放在 `tests/` 根目录，实际是一次性运行输出，不是可执行测试源码，现统一移入此目录：

- `go_test_verbose.txt`：历史 Go 测试输出；仅说明记录时那次运行结果，不代表当前 HEAD 已重新通过。
- `node_check.txt`：历史嵌入式 JavaScript 语法检查回执。
- `windows_build.txt`：历史 Windows x64/x86 PE 交叉构建信息；不代表 AutoCAD 2014 GUI 或实际打印通过。

空的 `tests/go_vet.txt` 没有内容，已删除。当前测试源码继续留在 `tests/`，CI 结果应以对应提交的真实 Actions job 日志为准。

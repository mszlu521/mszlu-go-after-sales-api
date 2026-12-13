# Go 售后工单 API 源码

项目使用 Go 1.23.1 语言版本，示例代码在 Go 1.25.7、Windows/amd64 环境中运行。命令示例包含 Windows PowerShell 与 macOS/Linux bash/zsh。

在课程源码包解压后的项目根目录运行：

```sh
go test -count=1 ./...
go vet ./...
go run . -db ./workbench.sqlite3 -migrate
go run . -db ./workbench.sqlite3 -port 8097
```

服务固定监听 `127.0.0.1:8097`，数据库只使用明确传入的 SQLite 文件。迁移是显式、可重复的 `001_after_sales` SQL 迁移。首次迁移会拒绝包含既有业务表但没有本课程版本记录的 SQLite 文件，测试会在拒绝前后比较文件字节。仍请为工单服务新建专用文件。本服务只连接该 SQLite 文件；课程中的任务 API 使用第 10 门设置的本机 MySQL 练习库。

演练 bearer token 是公开测试值，只能在本机 loopback 使用。工单、账号、审核原因和所有时间记录都是合成数据。按 Ctrl+C 会停止接收新请求，等待最多五秒处理在途请求，再关闭数据库连接。应用日志只记录 HTTP 方法、路由模板、状态和耗时，不记录 token、工单 ID 或请求正文；GORM SQL 日志关闭。退出服务后，SQLite 文件保留工单和审核轨迹；测试每次使用独立临时目录。

`ARCHITECTURE.md` 展示任务 API 与工单 API 的数据流。工单 API 使用本机演练账号；任务 API 样例没有用户归属字段。

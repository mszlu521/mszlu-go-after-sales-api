# Windows、macOS 与 Linux 命令

命令按 Windows PowerShell 与 macOS/Linux bash/zsh 分别列出。示例代码在 Windows/amd64、Go 1.25.7 环境中运行。首次执行测试时，Go 会从模块代理下载依赖；服务本身只使用本机 SQLite 文件，不连接外部 API 或数据库服务器。

各命令都从课程源码包解压后、包含 go.mod 的项目根目录运行。

## Windows PowerShell 7

```powershell
go version
go test -count=1 ./...
go vet ./...
go run . -db .\workbench.sqlite3 -migrate
go run . -db .\workbench.sqlite3 -port 8097
```

另开一个 PowerShell 窗口检查服务：

```powershell
curl.exe -i http://127.0.0.1:8097/healthz
curl.exe -i -X POST http://127.0.0.1:8097/v1/tickets -H "Authorization: Bearer learner-a-token" -H "Idempotency-Key: request-1001" -H "Content-Type: application/json" --data-binary '{"subject":"源码下载异常","body":"下载链接返回 503"}'
curl.exe -i http://127.0.0.1:8097/v1/tickets -H "Authorization: Bearer learner-a-token"
$ticket = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8097/v1/tickets -Headers @{ Authorization = 'Bearer learner-a-token'; 'Idempotency-Key' = 'request-1002' } -ContentType 'application/json' -Body '{"subject":"退货政策确认","body":"请核对订单退货政策和有效时间。"}'
$ticket | ConvertTo-Json -Depth 5
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8097/v1/tickets -Headers @{ Authorization = 'Bearer learner-a-token'; 'Idempotency-Key' = 'request-1002' } -ContentType 'application/json' -Body '{"subject":"退货政策确认","body":"请核对订单退货政策和有效时间。"}'
Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:8097/v1/tickets/$($ticket.id)" -Headers @{ Authorization = 'Bearer learner-a-token' }
Invoke-RestMethod -Method Get -Uri http://127.0.0.1:8097/v1/review-queue -Headers @{ Authorization = 'Bearer operator-token' }
Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:8097/v1/tickets/$($ticket.id)/review" -Headers @{ Authorization = 'Bearer operator-token' } -ContentType 'application/json' -Body '{"decision":"resolved","reason":"信息与政策核验完成","expectedVersion":1}'
Invoke-RestMethod -Method Get -Uri "http://127.0.0.1:8097/v1/tickets/$($ticket.id)/audit" -Headers @{ Authorization = 'Bearer learner-a-token' }
```

## macOS zsh

```zsh
go version
go test -count=1 ./...
go vet ./...
go run . -db ./workbench.sqlite3 -migrate
go run . -db ./workbench.sqlite3 -port 8097
```

## Linux bash

```bash
go version
go test -count=1 ./...
go vet ./...
go run . -db ./workbench.sqlite3 -migrate
go run . -db ./workbench.sqlite3 -port 8097
```

macOS/Linux 可用 curl 执行与 PowerShell 相同的请求：

```sh
curl -i http://127.0.0.1:8097/healthz
curl -i -X POST http://127.0.0.1:8097/v1/tickets -H 'Authorization: Bearer learner-a-token' -H 'Idempotency-Key: request-1001' -H 'Content-Type: application/json' --data-binary '{"subject":"源码下载异常","body":"下载链接返回 503"}'
curl -i http://127.0.0.1:8097/v1/tickets -H 'Authorization: Bearer learner-a-token'
curl -i -X POST http://127.0.0.1:8097/v1/tickets -H 'Authorization: Bearer learner-a-token' -H 'Idempotency-Key: request-1002' -H 'Content-Type: application/json' --data-binary '{"subject":"退货政策确认","body":"请核对订单退货政策和有效时间。"}'
```

从第二条创建响应中复制实际 `id`，替换下面 `<ticket-id>` 后逐条执行：

```sh
curl -i -X POST http://127.0.0.1:8097/v1/tickets -H 'Authorization: Bearer learner-a-token' -H 'Idempotency-Key: request-1002' -H 'Content-Type: application/json' --data-binary '{"subject":"退货政策确认","body":"请核对订单退货政策和有效时间。"}'
curl -i http://127.0.0.1:8097/v1/tickets/<ticket-id> -H 'Authorization: Bearer learner-a-token'
curl -i http://127.0.0.1:8097/v1/review-queue -H 'Authorization: Bearer operator-token'
curl -i -X POST http://127.0.0.1:8097/v1/tickets/<ticket-id>/review -H 'Authorization: Bearer operator-token' -H 'Content-Type: application/json' --data-binary '{"decision":"resolved","reason":"信息与政策核验完成","expectedVersion":1}'
curl -i http://127.0.0.1:8097/v1/tickets/<ticket-id>/audit -H 'Authorization: Bearer learner-a-token'
```

首次提交返回 `201`，同 owner/key/内容重放返回 `200` 和相同工单 ID。同一 key 携带不同内容返回 `409`；learner-b 查询 learner-a 的工单返回 `404`。用 operator token 查看队列并提交版本 1 的审核请求，之后的重复/旧版本审核返回 `409`。按 `Ctrl+C` 停止服务；程序停止接收新请求，最多等待五秒处理在途请求，再关闭数据库。看到 `shutdown complete` 后再启动，并查询工单和审计。Windows PowerShell 7 交付测试向自有进程组发送 Ctrl+Break 检查该路径。应用日志只含 HTTP 方法、路由模板、状态和耗时；不记录 bearer、工单 ID 或正文，GORM SQL 日志保持静默。

执行退出与迁移演练时使用新的临时数据库路径，源码包目录只保存课程文件。这里的 SQLite 实验覆盖单机退出、迁移和读回；目标 MySQL、多进程、多机锁及正式身份需要单独运行对应环境。

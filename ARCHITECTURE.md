# 两个服务如何保存任务和工单

任务 API 与工单 API 分别管理自己的记录。

```text
课程任务数据库（MySQL）
  tasks.id / title / done
        │ HTTP GET /tasks/:id
        ▼
  学习者确认任务编号和标题
        │ HTTP POST /v1/tickets
        │ Bearer 身份 + 幂等键
        ▼
工单数据库（SQLite）
  tickets.owner_id / subject / body / status / version
  idempotency_records(owner_id, idempotency_key)
  audit_events(ticket_id, actor_id, event_type)
```

任务服务的练习接口没有登录和用户归属字段，因此课程数据库中的任务列表属于本机练习数据。工单服务从 bearer token 取得演练账号；详情 SQL 同时匹配工单编号和 `owner_id`。

创建请求在一个事务中写入工单、幂等记录和创建事件。审核请求比较工单状态与 `expectedVersion`，更新状态、增加版本并写入审核事件。源任务在这一流程中只读；工单数据库不保存任务服务的数据库连接。

任务 API 当前连接第 10 门课程指定的本机 MySQL 练习库；工单 API 使用命令行 `-db` 指定的 SQLite 文件。两个数据库有各自的表和数据。本课程的示例没有跨库事务，也不替任务 API 增加账号认证。

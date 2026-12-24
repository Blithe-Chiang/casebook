# Casebook 架构

## 分层

```text
main.go + internal/gui
        │
        ▼
internal/library
   ├── catalog.db
   ├── derived/search.db
   ├── scan / watcher / queue
   └── hidden worker process
             ├── internal/worker
             ├── mailparse
             └── internal/ocr
                   ├── macOS Vision
                   └── Windows.Media.Ocr
```

| 包 | 职责 |
|---|---|
| `internal/gui` | MyGo 原生桌面界面、标签与虚拟目录交互、整理队列 |
| `internal/library` | 资料库、跨平台锁、增量发现、SQLite 目录与派生索引、任务调度 |
| `internal/worker` | 同一可执行文件的隐藏 worker 入口；MSG 和图片二进制校验与提取 |
| `internal/ocr` | macOS Vision / Windows.Media.Ocr 的系统原生 OCR 调用 |
| `internal/config` | 最近打开的资料库列表；不包含索引内容 |
| `internal/applog` | 仅写启动/错误元数据的普通日志，不记录正文 |

## 数据目录

```text
Library/
├── 用户原文件（Casebook 只读）
└── .casebook/
    ├── library.json       格式版本与稳定 Library ID
    ├── lock               操作系统独占锁
    ├── catalog.db         Item、状态、标签、虚拟目录和关系
    ├── derived/search.db  正文、OCR 文本与 FTS5 索引
    └── tmp/jobs/          隔离 worker 的临时请求与结果
```

`catalog.db` 是人工元数据权威存储。删除 `derived/search.db` 不会丢失标签或虚拟目录，应用会在下次打开时重新排队生成派生索引。

## 身份与增量策略

- Item 使用随机稳定 ID，不依赖路径或 hash。
- 文件未变化时只比较大小和纳秒级修改时间，不重新哈希。
- 同路径内容变化时保留 Item ID、标签和虚拟位置，替换当前内容索引。
- 旧路径消失且新路径具有唯一相同 hash 时，视为移动并保留身份。
- 多个相同 hash 候选存在时不做任意匹配。
- 内容完全相同的两个现存文件仍是两个 Item，标签互不合并。

## 处理隔离

GUI 不加载解析器动态库。每个待处理项由主可执行文件以隐藏参数重新启动为 worker，通过 `.casebook/tmp/jobs/` 中的一次性 JSON 文件交换结果。worker 有 5 分钟超时；主进程终止后，未完成项在下次打开时回到 `queued`。

macOS 使用 Vision framework，Windows 使用系统 `Windows.Media.Ocr`。安装包不包含外部 OCR 引擎、模型或 DLL。

## 离线边界

应用不导入或启动 HTTP 服务，不监听端口，不包含遥测、更新器、WebView 或在线资源。唯一的外部程序边界是用户点击“打开原文件”后由操作系统接管。

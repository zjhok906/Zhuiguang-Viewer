# 构建与核对

公开目录 `source/` 是本次修订的程序源码、嵌入的界面和 Go 回归测试。未包含用户照片、个人测试资料、密钥或专用版。

使用 Go **1.24.13**，在 `source/` 中运行：

```bash
go test -buildvcs=false -count=1 ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o Zhuiguang-Windows-x64.exe .
```

上述参数和 Go 版本与 Windows 正式包一致。要核对 EXE 的 SHA-256，请从对应正式源码 ZIP 解压构建，并保留文件原有的 LF 行尾；Windows Git 工作区若自动换成 CRLF，嵌入程序的网页资源就会改变，即使构建参数相同也可能得到不同哈希。

程序是便携式的。发布包所附部分格式解码器在 `codecs/`，与 EXE 同目录；请同时保留 `授权说明/`。这些是已有独立上游依赖，许可文本随发布包提供。 对外分发自建程序时，请将 [LICENSE](LICENSE)、[源码授权范围及改版说明](source/CPAL-NOTICE.md)、对应源码来源与适用的第三方许可一并提供。自建 EXE 可配合相应的 Windows 便携发布包；不安装解码组件时，依赖它的特殊格式可能受限。

测试中的私有样本不是构建所需输入。测试未提供可选 RAW 或元数据样本时，会明确跳过相应的样本断言。

需要验证 PhotoCraft、CMYK、RAW 或元数据时，使用你有权使用的样张和相应的辅助程序。自动验收脚本与测试报告已按源代码公开；第三方模型测试可用协议样机，不需要把任何真实 API 密钥写入仓库。

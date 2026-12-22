# 追光看图 v0.28.2｜证件照单位切换与取景精度修正

旧版把相同尺寸从毫米切换到像素时，可能产生取整漂移，并重置手动取景。这版将等价的单位切换与真实的尺寸编辑区别处理，保留手动调整和无效转换前的设置；不改变原照片、不缩小照片来掩盖问题。

- Windows 先在正式 v0.28.1 复现裁切尺寸变化，再在新程序通过同一目标断言、调整取景、拒绝不合法换算、保存模板和真实 150 DPI JPEG 导出。
- 已重新打开含 61 个文件的验收便携包，完成 PSD/JPEG 混合批转（原尺寸 PNG）、三种 Nikon Z8 NEF 的 16 位 TIFF/ICC、本地抠图、排版、作业找回、原位换图、助手 MCP、界面操作与菜单回归。全套测试有 205 项逻辑操作和 138 个菜单按钮。
- 模型测试为本机 OpenAI-compatible 协议模拟服务，未调用真实第三方模型；Windows 文件关联为模拟注册表。PSD 特殊图层、仅缩略图文件、其他 RAW 机型和实际打印机留边不在这次专项验证范围。
- Windows x64 便携版请完整解压并保留 `codecs/` 与 `授权说明/`，再双击 `追光看图.exe`。完整源码和 SHA256 校验表与程序一同提供。

[旧版单位缺陷复现（历史 QA）](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51012288938) · [Windows 正式包全套验收](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51030900962) · [CPAL 1.0](LICENSE) · 商业合作：zhang_906@outlook.com

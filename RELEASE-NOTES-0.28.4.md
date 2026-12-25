# 追光看图 v0.28.4｜PSD 16位合成图与ICC保真
## 本次改进
- 原尺寸 RGB PSD 向 PNG/TIFF 转换时保存16位色彩分量与有效的RGB ICC。不经过几何调整的路径优先保留原始高精度。
- 根据合成透明度标记/负图层数识别合成Alpha，避免把普通保存选择通道当透明；验证已知白底预乘合成去预乘。完全透明像素的隐藏颜色无法从合成恢复。
- 验证全部声明通道、ZIP/RLE/raw结构与ICC资源、标签表边界，异常明确失败；CMYK ICC不错误附到近似RGB结果。
- Windows“关于”同步为v0.28.4。
## 限定与验收
已用自造16位合成透明PSD、官方Display P3配置及真实独立颜色样本复核PNG/TIFF。以ImageMagick独立读图对照48×4透明组件，最大差0；P3源ICC逐字节保留。先前确切业务候选见[Windows原生像素验收](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51757204091)（14项核心测试、原生PE和接口）和[补充Windows全应用验收](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/51759327223)（全部8个遗漏测试、真实RAW/PhotoCraft、便携包解包及205逻辑/138菜单）。版本字样更新另做原生核对后才可发布。
这不是全部PSD图层、PSB变体、隐藏颜色或所有ICC语义保证；缩放/旋转仍由原有8位路径处理。模型协议走本机模拟，文件关联走模拟注册表；未在用户电脑或真实打印硬件验收。
保留CPAL1.0原作者署名、商业合作信息及既有依赖许可证。

# 追光看图 v0.28.1｜证件照排版边界修正

自定义证件照把 A4 纸排到边缘时，预览显示放得下，导出却可能报错。这版让预览和导出按同一套像素坐标排版，只校正边缘位置，不缩小照片。

- A4 已实际导出两组：40.4 × 48 mm、150 DPI、5 份；19.2 × 48 mm、300 DPI、10 份。两组均核了成品像素和内嵌 DPI。
- Windows 回归读取了 3072 × 2048 PSD 的原尺寸合成图；未将仅有缩略图的 PSD 或 PSD 批量转换列作本次已测。
- Windows 回归用 Nikon Z8 无损、高效率、高效率★ 三种 NEF 批量显影，核对 8280 × 5520、16 位 TIFF 和 ICC。其他机型不包含在这组验收内。
- 下载 Windows x64 ZIP 后请完整解压，保留 `codecs`，双击 `追光看图.exe`。源码与 SHA256 校验表一并提供。

[Windows 原生验收记录](https://github.com/zjhok906/Zhuiguang-Viewer/actions/runs/49483544960) · [CPAL 1.0](https://github.com/zjhok906/Zhuiguang-Viewer/blob/a77930c1f90932407e1875125709a322572223d0/LICENSE) · 商业合作：zhang_906@outlook.com

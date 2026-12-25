# wcocr.dll

`wcocr.dll` is the Windows x64 bridge used to call a locally installed
WeChat or Weixin OCR component. It does not contain Tencent's OCR engine,
models, or runtime.

- Source package: https://github.com/fanchenggang/wechat-ocr-go
- Packaged commit: `af4445e6b424e8c4a3ce1eb5fe8e372369442784`
- Upstream project: https://github.com/swigger/wechat-ocr
- SHA-256: `a349ce3dd72014cadf2e11882334292d76010b91fbe32ac28e015943f2055a90`

The source package includes an Apache License 2.0 for its own files. See
`LICENSE` in this directory. That license notice does not by itself establish
redistribution rights for Tencent's WeChat components or for every binary
dependency used to build `wcocr.dll`; confirm those rights before an external
release. This package does not include Tencent's OCR engine, models, or runtime.
The DLL imports the Microsoft Visual C++ runtime on the user's machine.

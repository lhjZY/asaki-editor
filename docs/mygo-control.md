# MyGo 编辑控件

[mygoeditor](../adapters/mygoeditor) 是可直接嵌入 MyGo 窗口的编辑控件，负责绘制、命中测试、输入法、键盘、鼠标、浮动工具栏、链接对话框和代码块菜单。原文、选区和历史仍在[内核](../editor.go)中，控件不保存第二份。

## 支持的版本

| 项目 | 要求 |
| --- | --- |
| Go | 1.27.3 |
| MyGo | 官方 `github.com/egoist/mygo` v1.0.0-beta.14，使用 v1 的信号与保留式界面 |
| 平台 | macOS arm64 已运行；Windows amd64 可编译，尚未运行 |

不支持 Evil MyGo。它与官方 v1 共用导入路径，但控件注册、输入和绘制接口不同。仍在 Evil MyGo 上的应用需要先迁到官方 v1 才能嵌入。

## 嵌入

```go
e := editor.New(markdown)
v := mygoeditor.New(e)
v.OnEvent = func(ev editor.Event) { /* 保存、打开链接 */ }

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	v.View()
})
```

`View` 在当前位置创建控件，占满父容器。每个 `View` 值只对应一个控件；多个编辑器各自 `New`，互不共享原文、选区、历史、动画或事件。控件移除和重新挂载的规则见[移除与重新挂载](#移除与重新挂载)。[embed 示例](../examples/embed/main.go)在一个页面放了只读参考和可编辑笔记两个控件。

## 宿主接口

| 接口 | 用途 |
| --- | --- |
| `Engine` | 内核。宿主直接调用 `Load`、`Select`、`Saved`、`ReadOnly` 等，控件随之重绘 |
| `OnEvent` | 每个内核事件调用一次，包括 `Changed`、`SelectionChanged`、`FocusChanged`、`SaveRequested`、`OpenLinkRequested`、`ModifiedChanged`。显示保存状态的宿主听 `ModifiedChanged`，异步保存完成后调用 `Saved` 也会收到 |
| `OnKey` | 按键先交给宿主，返回 true 表示已处理，控件不再响应。用来增加或占用快捷键 |
| `OnChange` | 每次输入处理完调用一次，在这次的事件之后，不论是否产生事件，例如组字。宿主直接改内核（`Load`、`Saved`）时也调用一次。宿主在 `OnEvent` 里同步做的修改（例如立即应答保存）并入同一次。用于刷新显示，不要据此做自动保存或写入，那些按 `OnEvent` 的 `Changed` 做 |
| `OnSettingsChange` | 控件自身改了设置时调用，例如 ⌘= 调字号、⇧⌘M 开关动效。宿主据此保存 |
| `Settings()` / `SetSettings(c)` | 读写[设置](../settings/settings.go)，越界的值先收回范围 |
| `SetTheme(t)` / `Theme()` | 传入[主题](../theme/theme.go)，`nil` 表示跟随系统浅色与深色 |
| `Focus()` | 把键盘焦点交给控件 |
| `ScrollOffset()` / `SetScrollOffset(y)` / `RevealCaret()` | 读取或恢复滚动位置，或滚到光标处 |
| `Embedded` | 嵌在页面中时设为 true，左右留白最少 12px，上下 8px；默认按独立窗口留白 |
| `Element()` | 控件的 MyGo 元素，可用来取位置 |

## 移除与重新挂载

控件所在的界面被移除时，控件放下它在窗口中持有的一切：

- 先解除 `Engine.Notify`，此后控件安排过的异步回调、重绘和浮层更新都不再执行，控件不再调用宿主的任何回调。
- 后台语法高亮（超过 32 KB 的代码块）不再唤醒控件。正在进行的高亮做完后丢弃结果，排队和未取用的结果一并清除。
- 未完成的输入法组字被丢弃，不写入原文。浮动工具栏关闭。
- 内核标为失焦，宿主在移除过程中同步收到 `FocusChanged`。宿主在这个回调里对内核的修改（例如 `Load`）留在内核中，下次挂载时交给 `OnEvent`。

原文、选区和撤销历史留在内核中。同一个 `View` 可以再次调用 `View()` 挂载，重新接上通知、焦点和高亮，移除时没做完的代码块高亮会重新提交；离开期间宿主改动产生的事件在挂载后交给 `OnEvent`。

## 切换文档

宿主用 `Engine.Load` 换入另一篇文档时，打开着的链接对话框和浮动工具栏随即关闭。链接对话框、浮动工具栏、右键菜单和代码语言菜单在打开时记下内核、内容版本和选区（代码语言菜单另记围栏行的标识），执行前重新核对，文本或选区已变就什么也不做，不会改到新文档。按住工具栏按钮期间宿主换了文档，松开时同样不生效。一个 `View` 始终对应创建它的内核，换文档用 `Load`，不要替换 `Engine` 字段。

## 只读

设置 `Engine.ReadOnly` 后，键入、粘贴、剪切、格式、链接对话框、代码语言和任务勾选都不生效，右键菜单中的对应项置灰。选择、复制、⌘ + 单击打开链接照常可用。

## 依赖与许可

| 模块 | 版本 | 许可 |
| --- | --- | --- |
| github.com/egoist/mygo | v1.0.0-beta.14 | MIT |
| github.com/ebitengine/purego | v0.11.1 | Apache-2.0 |
| github.com/go-text/typesetting | v0.3.5 | Unlicense 或 BSD-3-Clause |
| github.com/ekesti/limn | v0.5.0 | MIT |
| github.com/rivo/uniseg | v0.4.7 | MIT |
| golang.org/x/text | v0.43.0 | BSD-3-Clause |

分词词表来自 ICU，许可见 [wordseg/LICENSES](../wordseg/LICENSES)。编辑器仓库本身还没有许可证文件。

## 模块路径与发布

内核、输入适配器和控件分属三个模块：`github.com/lhjZY/asaki-editor`、`github.com/lhjZY/asaki-editor/adapters/mygo` 和 `github.com/lhjZY/asaki-editor/adapters/mygoeditor`。仓库推送到 GitHub 的 lhjZY/asaki-editor 之前，消费方需用 replace 指向本地目录。发布时三个模块按 Go 子模块的标签规则分别打标签，例如 `v0.1.0`、`adapters/mygo/v0.1.0` 与 `adapters/mygoeditor/v0.1.0`，控件的 go.mod 随之改为依赖已发布的版本，去掉 replace。

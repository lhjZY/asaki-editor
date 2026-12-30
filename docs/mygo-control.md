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
| `Sample` | 在设置页等处演示编辑器：由宿主在 `Engine` 上播放按键，控件照有焦点时的样子绘制，包括光标、按键提示和视觉反馈，但不接受焦点和任何输入，辅助功能也看不到。在 `View()` 之前设置 |
| `Element()` | 控件的 MyGo 元素，可用来取位置 |
| `SetImages(images)` | 给出图片来源并开启图片，`nil` 关闭，见[图片](#图片) |
| `OnImages` | 用户粘贴或拖入了图片，交给宿主保存。在 `View()` 之前设置 |
| `InsertImages(at, images...)` | 把保存好的图片插入正文。返回 false 表示只读、地址不合规则、未开启图片，或原来的文档已经换走 |
| `RefreshImages(addresses...)` | 重新询问这些地址的尺寸和内容，不带参数时为全部。用于图片同步完成或内容改变 |

## 图片

显示规则和编辑行为见 [D30](markdown-editing.md#图片)，拖动调整大小见 [D31](markdown-editing.md#调整大小)，宿主不需要接入。用户设定的宽度在正文里，由 `Line.Image()` 的 `Width` 给出；宿主自己从正文提取标题、摘要或建立搜索时要去掉它。控件只认正文里的地址，不读文件，也不知道图片存在哪里。

```go
v.SetImages(&mygoeditor.Images{
	// 主线程调用，立即返回。只查已知的尺寸，不读文件。
	Size: func(address string) (width, height int, ok bool) { return store.Size(address) },
	// 后台线程调用，最多同时四个。
	Read: func(address string) (mygoeditor.Picture, error) {
		data, err := store.Read(address)
		return mygoeditor.Picture{Data: data}, err
	},
})
v.OnImages = func(in mygoeditor.ImageInput) {
	go func() {
		images := store.Add(in.PNG, in.Files) // 返回 []editor.Image
		ctx.Post(func() {
			if !v.InsertImages(in.At, images...) {
				// 文档已换走或只读：图片已保存，由宿主决定去处。
			}
		})
	}()
}
```

`ctx` 是宿主视图里的 `ui.Current()`。

- `Size` 返回的一个单位显示为一个 DIP。返回 `ok` 为 false 时先占固定高度，读到后再换成实际尺寸，会改变下方文字的位置，因此宿主应尽量保存尺寸。
- `Read` 返回 `Data`（PNG、JPEG 或 GIF，GIF 只显示第一帧）或 `Bitmap`（宿主自己解码的位图，用于其他格式或缩略图）。返回错误时显示为缺失，不会自动重试。图片还在下载时也返回错误，下载完成后调用 `RefreshImages`，不要让 `Read` 等待网络。
- 控件解码时把图片缩到约 2560 像素宽、1600 万像素以内。`Read` 可能因为内存回收再次读取同一地址。
- `ImageInput.Files` 只含按扩展名认出的图片文件，包括 WebP、HEIC、TIFF 等控件不能解码的格式，宿主决定收哪些。`ImageInput.PNG` 是没有文件的图片，例如截图。
- `ImageInput.At` 随正文修改移动。多张图片分几次插入时继续使用同一个 `At`，后来的排在前一张之后。`Load` 换入不同文档后它就失效；同一篇从磁盘重新载入时保留。判断依据是 `Engine.Document`，宿主要在 `Load` 之前设好新文档的标识，没有标识时一律算换了文档。
- 组字期间调用 `InsertImages` 会等组字结束再插入，返回 true 表示已接受。宿主也可以直接调用内核的 `InsertImagesAt`，但那样会中断组字，页面也不会为正在看的内容保持位置。
- 设置了 `OnImages` 后，拖到控件上的文件都由控件接收，其中不是图片的文件被忽略，不再交给窗口的 `OnFileDrop`。

MyGo beta.14 的限制：图片数据（不是文件）的拖放事件不带位置，所以不接受从浏览器直接拖来的图片，复制后粘贴可以。Windows 的图片剪贴板和文件拖放由 MyGo 实现，尚未在 Windows 上运行验证。


## 语言

控件自己的文字（右键菜单、浮动工具栏、链接对话框、代码块菜单、图片与目录的提示）在[文案表](../adapters/mygoeditor/messages)里，有简体中文和英文。宿主用 MyGo 的 `i18n` 登记过文案表后，控件显示应用当前的语言，切换时原地更新，打开的对话框、选区和撤销记录都保留。宿主没有登记文案表时显示简体中文。

宿主要改其中一句，在自己的文案表里用 `asakiEditor.<键>` 覆盖，例如 `"asakiEditor.more": "更多操作"`。

## 移除与重新挂载

控件所在的界面被移除时，控件放下它在窗口中持有的一切：

- 先解除 `Engine.Notify`，此后控件安排过的异步回调、重绘和浮层更新都不再执行，控件不再调用宿主的任何回调。
- 后台语法高亮（超过 32 KB 的代码块）不再唤醒控件。正在进行的高亮做完后丢弃结果，排队和未取用的结果一并清除。图片的读取同样处理，已读的位图随之释放，再次挂载时重新读取。等待组字结束的图片在移除时插入。
- 未完成的输入法组字被丢弃，不写入原文。浮动工具栏关闭。
- 内核标为失焦，宿主在移除过程中同步收到 `FocusChanged`。宿主在这个回调里对内核的修改（例如 `Load`）留在内核中，下次挂载时交给 `OnEvent`。

原文、选区和撤销历史留在内核中。同一个 `View` 可以再次调用 `View()` 挂载，重新接上通知、焦点和高亮，移除时没做完的代码块高亮会重新提交；离开期间宿主改动产生的事件在挂载后交给 `OnEvent`。

## 切换文档

宿主用 `Engine.Load` 换入另一篇文档时，打开着的链接对话框和浮动工具栏随即关闭。链接对话框、浮动工具栏、右键菜单和代码语言菜单在打开时记下内核、内容版本和选区（代码语言菜单另记围栏行的标识），执行前重新核对，文本或选区已变就什么也不做，不会改到新文档。按住工具栏按钮期间宿主换了文档，松开时同样不生效。一个 `View` 始终对应创建它的内核，换文档用 `Load`，不要替换 `Engine` 字段。

## 只读

设置 `Engine.ReadOnly` 后，键入、粘贴、剪切、图片的粘贴与拖入、格式、链接对话框、代码语言和任务勾选都不生效，按键提示不显示，右键菜单中的对应项置灰。选择、复制、⌘ + 单击打开链接照常可用。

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

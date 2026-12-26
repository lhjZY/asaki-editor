module github.com/lhjZY/asaki-editor/examples/playground

go 1.27.3

require (
	github.com/egoist/mygo v1.0.0-beta.14
	github.com/lhjZY/asaki-editor v0.11.1
	github.com/lhjZY/asaki-editor/adapters/mygoeditor v0.11.1
)

require (
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/ekesti/limn v0.5.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/lhjZY/asaki-editor/adapters/mygo v0.11.1 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace github.com/lhjZY/asaki-editor => ../..

replace github.com/lhjZY/asaki-editor/adapters/mygo => ../../adapters/mygo

replace github.com/lhjZY/asaki-editor/adapters/mygoeditor => ../../adapters/mygoeditor

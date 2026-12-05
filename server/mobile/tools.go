//go:build tools

// gomobile bind に必要な依存を go.mod に残しておくためのファイル。
package mobile

import _ "golang.org/x/mobile/bind"

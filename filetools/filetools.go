// Package filetools は、エージェントのファイルの道具（Read・Write・Edit・MultiEdit・LS）です。
//
// この版は、テストを先に書くための仮のものです。道具は norma のものをそのまま返すので、
// 判定のあとにリンクへ差し替えると、範囲の外に届きます（#201）。
package filetools

import actool "github.com/Autumn-27/norma/tool"

// Scope は、ファイルの道具が開ける場所を返す。on が false なら、どこでも開ける。
type Scope func() (on bool, readWrite, readOnly []string)

func NewRead(Scope) actool.CoreTool      { return actool.NewRead() }
func NewWrite(Scope) actool.CoreTool     { return actool.NewWrite() }
func NewEdit(Scope) actool.CoreTool      { return actool.NewEdit() }
func NewMultiEdit(Scope) actool.CoreTool { return actool.NewMultiEdit() }
func NewLS(Scope) actool.CoreTool        { return actool.NewLS() }

//go:build !windows

package desktop

import (

	"claude-launcher-ng2/core"
)

func coreMove(env core.MoveEnv, path, base, cat, name string) string {
	return core.MoveProject(env, path, core.MoveTarget{Base: base, Category: cat, NewCategory: true, Name: name}).State
}

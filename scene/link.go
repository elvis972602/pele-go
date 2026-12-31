package scene

import "github.com/elvis972602/pele-go/internal/scenelink"

func init() {
	scenelink.RootAttrs = parseRootAttrs
	scenelink.CommonAttrs = applyCommonAttrs
	scenelink.TSpan = parseTSpanAttrs
	scenelink.Icon = newIconNode
	scenelink.Element = buildElementNode
	scenelink.HitIndex = (*Scene).buildHitIndex
	scenelink.FlattenPath = flattenPath
}

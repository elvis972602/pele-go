package agentflow

var kindSlot = map[string]int{
	"tool":      0,
	"task":      1,
	"decision":  2,
	"input":     3,
	"refdoc":    4,
	"connector": 5,
	"action":    6,
}

const kindCount = 7

func containerSlotCount(paletteLength int) int {
	c := paletteLength - kindCount
	if c < 1 {
		return 1
	}
	return c
}

func containerSlot(n, paletteLength int) int {
	slot := kindCount + (n % containerSlotCount(paletteLength))
	if paletteLength > 0 {
		return slot % paletteLength
	}
	return slot
}

func assignColorSlots(nodes []*graphNode, kindOf func(string) string, containerOrder map[string]int, paletteLength int) {
	fallback := len(containerOrder)
	for _, node := range nodes {
		if node.IsGroup || node.Shape == "collapsedGroup" {
			n, ok := containerOrder[node.ID]
			if !ok {
				n = fallback
				fallback++
			}
			node.ColorIndex = containerSlot(n, paletteLength)
			node.HasColorIdx = true
			continue
		}
		if kind := kindOf(node.ID); kind != "" {
			if _, ok := kindSlot[kind]; ok {
				node.Kind = kind
			}
		}
	}
}

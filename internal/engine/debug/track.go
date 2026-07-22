package debug

import (
	"fmt"
	"runtime"
)

func DebugTrack() {
	pc, _, _, ok := runtime.Caller(1)
	if ok {
		info := runtime.FuncForPC(pc)
		if info != nil {
			f, l := info.FileLine(pc)
			fmt.Printf("Called by: %v:%v\n", f, l)
		}
	}
}

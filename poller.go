package main

import (
	"time"

	"github.com/egoist/mygo"
)

func mygoQuit() {
	mygo.App.Quit()
}

func startQueuePoller() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			snap := snapshotLine()
			mygo.RunOnMain(func() {
				queueSnapshot.Set(snap)
				clockTick.Update(func(v int) int { return v + 1 })
			})
		}
	}()
}

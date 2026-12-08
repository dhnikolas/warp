package tui

import (
	"fmt"
	"time"

	"github.com/jroimartin/gocui"
)

const maxLogLines = 300

func setupLogs(g *gocui.Gui, logs <-chan string, done <-chan struct{}, maxX, maxY int) error {
	v, err := g.SetView("logs", 0, 3, maxX-sidebarWidth, maxY-16)
	if err != nil {
		if !isNewView(err) {
			return err
		}

		v.Title = " Logs "
		v.Wrap = true
		v.Autoscroll = true

		go func() {
			ring := make([]string, 0, maxLogLines)
			dirty := false
			ticker := time.NewTicker(150 * time.Millisecond)
			defer ticker.Stop()

			flush := func() {
				if !dirty {
					return
				}
				dirty = false
				snapshot := make([]string, len(ring))
				copy(snapshot, ring)

				g.Update(func(*gocui.Gui) error {
					v.Clear()
					_, vy := v.Size()
					start := 0
					if vy > 0 && len(snapshot) > vy {
						start = len(snapshot) - vy
					}
					for _, line := range snapshot[start:] {
						fmt.Fprint(v, line)
					}

					return nil
				})
			}

			for {
				select {
				case <-done:
					return
				case msg, ok := <-logs:
					if !ok {
						return
					}
					if len(ring) >= maxLogLines {
						copy(ring, ring[1:])
						ring[len(ring)-1] = msg
					} else {
						ring = append(ring, msg)
					}
					dirty = true
				case <-ticker.C:
					flush()
				}
			}
		}()
	}

	return nil
}

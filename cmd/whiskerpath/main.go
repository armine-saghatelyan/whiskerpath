// Command whiskerpath shows a developer's learning path as a trail map with
// a small ASCII cat walking along it.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"whiskerpath/internal/app"
	"whiskerpath/internal/mapview"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	a := app.New()
	a.RunMap = mapview.Run
	if err := a.Run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "whiskerpath: %v\n", err)
		if errors.Is(err, app.ErrUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

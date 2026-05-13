package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
)

func main() {
	if err := Execute(); err != nil {
		var ee *cliexit.Error
		if errors.As(err, &ee) {
			if ee.Err != nil {
				fmt.Fprintln(os.Stderr, ee.Err.Error())
			}
			os.Exit(ee.Code)
		}
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

package main

import (
	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/tools/gcrhrules/cmd"
)

func main() {
	cli.Run(cmd.MainCommandByArgs)
}

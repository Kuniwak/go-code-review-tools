package main

import (
	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/tools/gcrhdiff/cmd"
)

func main() {
	cli.Run(cmd.MainCommandByArgs)
}

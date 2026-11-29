// Command e1ctl controls a Sogou E1 recorder over USB (adb) on Linux.
package main

import (
	"os"

	"e1ctl/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}

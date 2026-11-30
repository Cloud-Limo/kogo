package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Cloud-Limo/kogo/prelude/kogo/io"
	"github.com/Cloud-Limo/kogo/probes/out/a2sorted/probe/a2sorted"
)

func main() {
	var out strings.Builder
	c := io.NewConsole(os.Stdin, &out)
	sorted := a2sorted.ByName(c, []string{"e", "d", "c", "b", "a"})
	fmt.Println(sorted)
	fmt.Print(out.String())
	fmt.Println("lines:", strings.Count(out.String(), "\n"))
}

package a

import (
	"fmt"
	"os"

	"example.com/coupling/b"
	"example.com/coupling/c"
)

func Run() {
	fmt.Fprintln(os.Stdout, b.Describe(c.Value{}))
}

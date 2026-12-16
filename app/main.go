// Command talk-to-learn is the program and composition root (building block bb-app): it reads the
// configuration and wires the parts together.
package main

import "fmt"

// version is set at build time.
var version = "dev"

func main() {
	fmt.Println("talk-to-learn", version)
}

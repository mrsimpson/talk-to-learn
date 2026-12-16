package main

import "fmt"

// WHY: the real version is injected at build time; "dev" is only the fallback.
var version = "dev"

func main() {
	fmt.Println("talk-to-learn", version)
}

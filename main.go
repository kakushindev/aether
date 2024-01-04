package main

import (
	_ "github.com/joho/godotenv/autoload"
	cmd "github.com/kakushindev/aether/cmd/main"
)

func main() {
	cmd.Run()
}
